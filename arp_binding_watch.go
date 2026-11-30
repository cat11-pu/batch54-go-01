package task

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrInvalidInput    = errors.New("invalid input")
	ErrStaticProtected = errors.New("static binding protected")
	ErrQuarantined     = errors.New("address quarantined")
	ErrNotFound        = errors.New("not found")
)

// BindingKind classifies one learned binding.
type BindingKind int

const (
	KindNone BindingKind = iota
	KindDynamic
	KindStatic
	KindObserved
)

// ArpEvent is one observed ARP announcement.
type ArpEvent struct {
	IP         netip.Addr
	MAC        net.HardwareAddr
	Iface      string
	Gratuitous bool
}

// ArpBinding is one IP to MAC binding held by the watch.
type ArpBinding struct {
	IP         netip.Addr
	MAC        net.HardwareAddr
	Iface      string
	Kind       BindingKind
	UpdatedAt  time.Time
	Tombstoned bool
	Conflicts  int
}

// Verdict is the outcome of learning one event.
type Verdict int

const (
	VerdictIgnore Verdict = iota
	VerdictLearned
	VerdictObserved
	VerdictConflict
	VerdictQuarantined
)

// WatchConfig bounds the binding watch.
type WatchConfig struct {
	Aging              time.Duration
	TombstoneTTL       time.Duration
	MaxTombstones      int
	ConflictWindow     time.Duration
	ConflictThreshold  int
	QuarantineDuration time.Duration
}

// WatchStats is a point-in-time view of the watch.
type WatchStats struct {
	Static      int
	Dynamic     int
	Observed    int
	Quarantined int
	Tombstones  int
	Conflicts   int
}

type bindingRecord struct {
	binding       ArpBinding
	conflictTimes []time.Time
	firstConflict time.Time
}

type tombstoneRecord struct {
	binding       ArpBinding
	createdAt     time.Time
	firstConflict time.Time
}

type watchState struct {
	bindings    map[netip.Addr]*bindingRecord
	tombstones  map[netip.Addr]*tombstoneRecord
	quarantines map[netip.Addr]time.Time
	trusted     map[string]struct{}
	clock       time.Time
}

func newWatchState() *watchState {
	return &watchState{
		bindings:    make(map[netip.Addr]*bindingRecord),
		tombstones:  make(map[netip.Addr]*tombstoneRecord),
		quarantines: make(map[netip.Addr]time.Time),
		trusted:     make(map[string]struct{}),
	}
}

func cloneMAC(mac net.HardwareAddr) net.HardwareAddr {
	if mac == nil {
		return nil
	}
	out := make(net.HardwareAddr, len(mac))
	copy(out, mac)
	return out
}

func cloneTimes(times []time.Time) []time.Time {
	if times == nil {
		return nil
	}
	out := make([]time.Time, len(times))
	copy(out, times)
	return out
}

func (r *bindingRecord) clone() *bindingRecord {
	if r == nil {
		return nil
	}
	out := *r
	out.binding.MAC = cloneMAC(r.binding.MAC)
	out.conflictTimes = cloneTimes(r.conflictTimes)
	return &out
}

func (r *tombstoneRecord) clone() *tombstoneRecord {
	if r == nil {
		return nil
	}
	out := *r
	out.binding.MAC = cloneMAC(r.binding.MAC)
	return &out
}

func (s *watchState) clone() *watchState {
	out := &watchState{
		bindings:    make(map[netip.Addr]*bindingRecord, len(s.bindings)),
		tombstones:  make(map[netip.Addr]*tombstoneRecord, len(s.tombstones)),
		quarantines: make(map[netip.Addr]time.Time, len(s.quarantines)),
		trusted:     make(map[string]struct{}, len(s.trusted)),
		clock:       s.clock,
	}
	for ip, rec := range s.bindings {
		out.bindings[ip] = rec.clone()
	}
	for ip, rec := range s.tombstones {
		out.tombstones[ip] = rec.clone()
	}
	for ip, until := range s.quarantines {
		out.quarantines[ip] = until
	}
	for iface := range s.trusted {
		out.trusted[iface] = struct{}{}
	}
	return out
}

// Watch learns ARP bindings and quarantines conflicting addresses.
type Watch struct {
	cfg   WatchConfig
	mu    sync.Mutex
	state atomic.Pointer[watchState]
}

// NewWatch builds an empty binding watch with the given bounds.
func NewWatch(cfg WatchConfig) *Watch {
	w := &Watch{cfg: cfg}
	w.state.Store(newWatchState())
	return w
}

func (w *Watch) loadState() *watchState {
	if w == nil {
		return newWatchState()
	}
	if st := w.state.Load(); st != nil {
		return st
	}
	return newWatchState()
}

func advanceClock(clock *time.Time, now time.Time) {
	if clock.IsZero() || now.After(*clock) {
		*clock = now
	}
}

func sameMAC(a, b net.HardwareAddr) bool {
	return bytes.Equal(a, b)
}

func validEvent(ev ArpEvent) bool {
	return ev.IP.IsValid() && len(ev.MAC) != 0 && ev.Iface != ""
}

func conflictThreshold(cfg WatchConfig) int {
	if cfg.ConflictThreshold <= 0 {
		return 1
	}
	return cfg.ConflictThreshold
}

func pruneConflicts(times []time.Time, now time.Time, window time.Duration) []time.Time {
	if window < 0 {
		window = 0
	}
	cutoff := now.Add(-window)
	kept := make([]time.Time, 0, len(times)+1)
	for _, at := range times {
		if !at.Before(cutoff) {
			kept = append(kept, at)
		}
	}
	return kept
}

// Learn applies one observed ARP event.
func (w *Watch) Learn(ev ArpEvent, now time.Time) (Verdict, error) {
	if !validEvent(ev) {
		return VerdictIgnore, ErrInvalidInput
	}

	mac := cloneMAC(ev.MAC)

	w.mu.Lock()
	defer w.mu.Unlock()

	next := w.loadState().clone()
	advanceClock(&next.clock, now)

	if until, ok := next.quarantines[ev.IP]; ok {
		if until.After(now) {
			w.state.Store(next)
			return VerdictQuarantined, nil
		}
		delete(next.quarantines, ev.IP)
	}

	_, trustedPort := next.trusted[ev.Iface]
	rec, exists := next.bindings[ev.IP]
	if !exists {
		delete(next.tombstones, ev.IP)
		kind := KindDynamic
		verdict := VerdictLearned
		if trustedPort {
			kind = KindObserved
			verdict = VerdictObserved
		}
		next.bindings[ev.IP] = &bindingRecord{
			binding: ArpBinding{
				IP:        ev.IP,
				MAC:       mac,
				Iface:     ev.Iface,
				Kind:      kind,
				UpdatedAt: now,
			},
		}
		w.state.Store(next)
		return verdict, nil
	}

	rec = rec.clone()
	if sameMAC(rec.binding.MAC, mac) {
		rec.binding.UpdatedAt = now
		if trustedPort {
			if rec.binding.Kind != KindStatic {
				rec.binding.Kind = KindObserved
			}
			next.bindings[ev.IP] = rec
			w.state.Store(next)
			return VerdictObserved, nil
		}
		next.bindings[ev.IP] = rec
		w.state.Store(next)
		if rec.binding.Kind == KindObserved {
			return VerdictObserved, nil
		}
		return VerdictLearned, nil
	}

	rec.binding.Conflicts++
	if rec.firstConflict.IsZero() {
		rec.firstConflict = now
	}
	rec.conflictTimes = append(pruneConflicts(rec.conflictTimes, now, w.cfg.ConflictWindow), now)

	if trustedPort && rec.binding.Kind != KindStatic {
		rec.binding.Kind = KindObserved
	}
	next.bindings[ev.IP] = rec

	verdict := VerdictConflict
	if rec.binding.Kind == KindDynamic && !trustedPort &&
		len(rec.conflictTimes) >= conflictThreshold(w.cfg) {
		next.quarantines[ev.IP] = now.Add(w.cfg.QuarantineDuration)
		verdict = VerdictQuarantined
	}

	w.state.Store(next)
	return verdict, nil
}

// BindStatic installs a protected static binding.
func (w *Watch) BindStatic(ip netip.Addr, mac net.HardwareAddr, iface string) error {
	if !ip.IsValid() || len(mac) == 0 || iface == "" {
		return ErrInvalidInput
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	next := w.loadState().clone()
	next.bindings[ip] = &bindingRecord{
		binding: ArpBinding{
			IP:        ip,
			MAC:       cloneMAC(mac),
			Iface:     iface,
			Kind:      KindStatic,
			UpdatedAt: time.Now(),
		},
	}
	delete(next.tombstones, ip)
	w.state.Store(next)
	return nil
}

// SetTrustedPort marks an uplink interface as trusted.
func (w *Watch) SetTrustedPort(iface string, trusted bool) error {
	if iface == "" {
		return ErrInvalidInput
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	next := w.loadState().clone()
	if trusted {
		next.trusted[iface] = struct{}{}
	} else {
		delete(next.trusted, iface)
	}
	w.state.Store(next)
	return nil
}

// Quarantine isolates an address until the given deadline.
func (w *Watch) Quarantine(ip netip.Addr, until time.Time) error {
	if !ip.IsValid() {
		return ErrInvalidInput
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	next := w.loadState().clone()
	if until.IsZero() || (!next.clock.IsZero() && !until.After(next.clock)) {
		delete(next.quarantines, ip)
		w.state.Store(next)
		return nil
	}
	if old, ok := next.quarantines[ip]; !ok || until.After(old) {
		next.quarantines[ip] = until
	}
	w.state.Store(next)
	return nil
}

// Unquarantine lifts the isolation of an address.
func (w *Watch) Unquarantine(ip netip.Addr) error {
	if !ip.IsValid() {
		return ErrInvalidInput
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	next := w.loadState().clone()
	delete(next.quarantines, ip)
	w.state.Store(next)
	return nil
}

// Quarantined reports the isolation deadline of an address.
func (w *Watch) Quarantined(ip netip.Addr) (time.Time, bool) {
	if !ip.IsValid() {
		return time.Time{}, false
	}
	st := w.loadState()
	until, ok := st.quarantines[ip]
	if !ok {
		return time.Time{}, false
	}
	if !st.clock.IsZero() && !until.After(st.clock) {
		return time.Time{}, false
	}
	return until, true
}

// Lookup returns the current binding or tombstone of an address.
func (w *Watch) Lookup(ip netip.Addr) (ArpBinding, bool) {
	if !ip.IsValid() {
		return ArpBinding{}, false
	}
	st := w.loadState()
	if rec, ok := st.bindings[ip]; ok {
		out := rec.binding
		out.MAC = cloneMAC(rec.binding.MAC)
		return out, true
	}
	if rec, ok := st.tombstones[ip]; ok {
		out := rec.binding
		out.MAC = cloneMAC(rec.binding.MAC)
		return out, true
	}
	return ArpBinding{}, false
}

func (w *Watch) effectiveTombstoneTTL() time.Duration {
	if w.cfg.TombstoneTTL > 0 {
		return w.cfg.TombstoneTTL
	}
	if w.cfg.Aging > 0 {
		return 2 * w.cfg.Aging
	}
	return 0
}

func tombstoneOrder(a, b *tombstoneRecord) bool {
	if !a.firstConflict.Equal(b.firstConflict) {
		return a.firstConflict.Before(b.firstConflict)
	}
	if !a.createdAt.Equal(b.createdAt) {
		return a.createdAt.Before(b.createdAt)
	}
	return a.binding.IP.Compare(b.binding.IP) < 0
}

func purgeTombstones(st *watchState, now time.Time, ttl time.Duration) {
	if ttl < 0 {
		ttl = 0
	}
	for ip, rec := range st.tombstones {
		if now.Sub(rec.createdAt) > ttl {
			delete(st.tombstones, ip)
		}
	}
}

func trimTombstones(st *watchState, max int) {
	if max < 0 {
		max = 0
	}
	for len(st.tombstones) > max {
		var oldest netip.Addr
		var oldestRec *tombstoneRecord
		for ip, rec := range st.tombstones {
			if oldestRec == nil || tombstoneOrder(rec, oldestRec) {
				oldest = ip
				oldestRec = rec
			}
		}
		delete(st.tombstones, oldest)
	}
}

// Sweep ages out stale entries and expired tombstones.
func (w *Watch) Sweep(now time.Time) int {
	w.mu.Lock()
	defer w.mu.Unlock()

	next := w.loadState().clone()
	advanceClock(&next.clock, now)

	for ip, until := range next.quarantines {
		if !until.After(now) {
			delete(next.quarantines, ip)
		}
	}

	removed := 0
	for ip, rec := range next.bindings {
		b := rec.binding
		if b.Kind == KindStatic {
			continue
		}
		if until, ok := next.quarantines[ip]; ok && until.After(now) {
			continue
		}
		if !now.After(b.UpdatedAt.Add(w.cfg.Aging)) {
			continue
		}

		delete(next.bindings, ip)
		removed++

		if b.Conflicts > 0 {
			first := rec.firstConflict
			if first.IsZero() {
				first = b.UpdatedAt
			}
			b.Tombstoned = true
			next.tombstones[ip] = &tombstoneRecord{
				binding:       b,
				createdAt:     now,
				firstConflict: first,
			}
		}
	}

	purgeTombstones(next, now, w.effectiveTombstoneTTL())
	trimTombstones(next, w.cfg.MaxTombstones)
	w.state.Store(next)
	return removed
}

// TrustedPorts lists trusted interfaces in name order.
func (w *Watch) TrustedPorts() []string {
	st := w.loadState()
	out := make([]string, 0, len(st.trusted))
	for iface := range st.trusted {
		out = append(out, iface)
	}
	sort.Strings(out)
	return out
}

// Stats returns a point-in-time watch view.
func (w *Watch) Stats() WatchStats {
	st := w.loadState()
	var out WatchStats
	for _, rec := range st.bindings {
		switch rec.binding.Kind {
		case KindStatic:
			out.Static++
		case KindDynamic:
			out.Dynamic++
		case KindObserved:
			out.Observed++
		}
		out.Conflicts += rec.binding.Conflicts
	}
	for _, rec := range st.tombstones {
		out.Tombstones++
		out.Conflicts += rec.binding.Conflicts
	}
	for _, until := range st.quarantines {
		if st.clock.IsZero() || until.After(st.clock) {
			out.Quarantined++
		}
	}
	return out
}

const snapshotVersion = 1

type snapshotEnvelope struct {
	Version  int    `json:"version"`
	Checksum string `json:"checksum"`
	Payload  string `json:"payload"`
}

type snapshotBinding struct {
	IP            string      `json:"ip"`
	MAC           []byte      `json:"mac"`
	Iface         string      `json:"iface"`
	Kind          BindingKind `json:"kind"`
	UpdatedAt     time.Time   `json:"updated_at"`
	Conflicts     int         `json:"conflicts"`
	ConflictTimes []time.Time `json:"conflict_times,omitempty"`
	FirstConflict time.Time   `json:"first_conflict"`
}

type snapshotTombstone struct {
	IP            string      `json:"ip"`
	MAC           []byte      `json:"mac"`
	Iface         string      `json:"iface"`
	Kind          BindingKind `json:"kind"`
	UpdatedAt     time.Time   `json:"updated_at"`
	Conflicts     int         `json:"conflicts"`
	CreatedAt     time.Time   `json:"created_at"`
	FirstConflict time.Time   `json:"first_conflict"`
}

type snapshotQuarantine struct {
	IP    string    `json:"ip"`
	Until time.Time `json:"until"`
}

type snapshotState struct {
	Clock       time.Time            `json:"clock"`
	Bindings    []snapshotBinding    `json:"bindings"`
	Tombstones  []snapshotTombstone  `json:"tombstones"`
	Quarantine  []snapshotQuarantine `json:"quarantine"`
	TrustedPort []string             `json:"trusted_ports"`
}

func bindingSnapshot(rec *bindingRecord) snapshotBinding {
	return snapshotBinding{
		IP:            rec.binding.IP.String(),
		MAC:           append([]byte(nil), rec.binding.MAC...),
		Iface:         rec.binding.Iface,
		Kind:          rec.binding.Kind,
		UpdatedAt:     rec.binding.UpdatedAt,
		Conflicts:     rec.binding.Conflicts,
		ConflictTimes: cloneTimes(rec.conflictTimes),
		FirstConflict: rec.firstConflict,
	}
}

// Snapshot serializes the watch state.
func (w *Watch) Snapshot() ([]byte, error) {
	st := w.loadState()
	ss := snapshotState{
		Clock:       st.clock,
		Bindings:    make([]snapshotBinding, 0, len(st.bindings)),
		Tombstones:  make([]snapshotTombstone, 0, len(st.tombstones)),
		Quarantine:  make([]snapshotQuarantine, 0, len(st.quarantines)),
		TrustedPort: make([]string, 0, len(st.trusted)),
	}

	for _, rec := range st.bindings {
		ss.Bindings = append(ss.Bindings, bindingSnapshot(rec))
	}
	sort.Slice(ss.Bindings, func(i, j int) bool {
		return ss.Bindings[i].IP < ss.Bindings[j].IP
	})

	for _, rec := range st.tombstones {
		ss.Tombstones = append(ss.Tombstones, snapshotTombstone{
			IP:            rec.binding.IP.String(),
			MAC:           append([]byte(nil), rec.binding.MAC...),
			Iface:         rec.binding.Iface,
			Kind:          rec.binding.Kind,
			UpdatedAt:     rec.binding.UpdatedAt,
			Conflicts:     rec.binding.Conflicts,
			CreatedAt:     rec.createdAt,
			FirstConflict: rec.firstConflict,
		})
	}
	sort.Slice(ss.Tombstones, func(i, j int) bool {
		return ss.Tombstones[i].IP < ss.Tombstones[j].IP
	})

	for ip, until := range st.quarantines {
		ss.Quarantine = append(ss.Quarantine, snapshotQuarantine{
			IP:    ip.String(),
			Until: until,
		})
	}
	sort.Slice(ss.Quarantine, func(i, j int) bool {
		return ss.Quarantine[i].IP < ss.Quarantine[j].IP
	})

	for iface := range st.trusted {
		ss.TrustedPort = append(ss.TrustedPort, iface)
	}
	sort.Strings(ss.TrustedPort)

	payload, err := json.Marshal(ss)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(payload)
	envelope := snapshotEnvelope{
		Version:  snapshotVersion,
		Checksum: hex.EncodeToString(sum[:]),
		Payload:  base64.StdEncoding.EncodeToString(payload),
	}
	return json.Marshal(envelope)
}

func invalidSnapshot(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

func validKind(kind BindingKind) bool {
	return kind == KindDynamic || kind == KindStatic || kind == KindObserved
}

// Restore loads a previously serialized watch state.
func (w *Watch) Restore(data []byte) error {
	if len(data) == 0 {
		return invalidSnapshot("empty snapshot")
	}

	var envelope snapshotEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return invalidSnapshot("bad envelope: %v", err)
	}
	if envelope.Version != snapshotVersion || envelope.Checksum == "" || envelope.Payload == "" {
		return invalidSnapshot("bad envelope fields")
	}
	payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
	if err != nil {
		return invalidSnapshot("bad payload encoding: %v", err)
	}
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], mustDecodeHex(envelope.Checksum)) {
		return invalidSnapshot("checksum mismatch")
	}

	var ss snapshotState
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ss); err != nil {
		return invalidSnapshot("bad payload: %v", err)
	}
	if err := ensureEOF(dec); err != nil {
		return invalidSnapshot("trailing payload: %v", err)
	}

	next := newWatchState()
	next.clock = ss.Clock

	for _, sb := range ss.Bindings {
		ip, ok := parseSnapshotAddr(sb.IP)
		if !ok || len(sb.MAC) == 0 || sb.Iface == "" || !validKind(sb.Kind) || sb.Conflicts < 0 {
			return invalidSnapshot("invalid binding")
		}
		if _, exists := next.bindings[ip]; exists {
			return invalidSnapshot("duplicate binding %s", ip)
		}
		if _, exists := next.tombstones[ip]; exists {
			return invalidSnapshot("binding overlaps tombstone %s", ip)
		}
		next.bindings[ip] = &bindingRecord{
			binding: ArpBinding{
				IP:        ip,
				MAC:       cloneMAC(sb.MAC),
				Iface:     sb.Iface,
				Kind:      sb.Kind,
				UpdatedAt: sb.UpdatedAt,
				Conflicts: sb.Conflicts,
			},
			conflictTimes: cloneTimes(sb.ConflictTimes),
			firstConflict: sb.FirstConflict,
		}
	}

	for _, stb := range ss.Tombstones {
		ip, ok := parseSnapshotAddr(stb.IP)
		if !ok || len(stb.MAC) == 0 || stb.Iface == "" || !validKind(stb.Kind) || stb.Conflicts <= 0 {
			return invalidSnapshot("invalid tombstone")
		}
		if _, exists := next.bindings[ip]; exists {
			return invalidSnapshot("tombstone overlaps binding %s", ip)
		}
		if _, exists := next.tombstones[ip]; exists {
			return invalidSnapshot("duplicate tombstone %s", ip)
		}
		next.tombstones[ip] = &tombstoneRecord{
			binding: ArpBinding{
				IP:         ip,
				MAC:        cloneMAC(stb.MAC),
				Iface:      stb.Iface,
				Kind:       stb.Kind,
				UpdatedAt:  stb.UpdatedAt,
				Tombstoned: true,
				Conflicts:  stb.Conflicts,
			},
			createdAt:     stb.CreatedAt,
			firstConflict: stb.FirstConflict,
		}
	}

	for _, sq := range ss.Quarantine {
		ip, ok := parseSnapshotAddr(sq.IP)
		if !ok {
			return invalidSnapshot("invalid quarantine address")
		}
		if _, exists := next.quarantines[ip]; exists {
			return invalidSnapshot("duplicate quarantine %s", ip)
		}
		next.quarantines[ip] = sq.Until
	}

	for _, iface := range ss.TrustedPort {
		if iface == "" {
			return invalidSnapshot("empty trusted port")
		}
		if _, exists := next.trusted[iface]; exists {
			return invalidSnapshot("duplicate trusted port %s", iface)
		}
		next.trusted[iface] = struct{}{}
	}

	trimTombstones(next, w.cfg.MaxTombstones)

	w.mu.Lock()
	w.state.Store(next)
	w.mu.Unlock()
	return nil
}

func parseSnapshotAddr(s string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(s)
	if err != nil || !ip.IsValid() {
		return netip.Addr{}, false
	}
	return ip, true
}

func mustDecodeHex(s string) []byte {
	out, err := hex.DecodeString(s)
	if err != nil {
		return nil
	}
	return out
}

func ensureEOF(dec *json.Decoder) error {
	var extra any
	err := dec.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("multiple values")
	}
	return err
}
