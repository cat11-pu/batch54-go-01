package task

import (
	"errors"
	"net"
	"net/netip"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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

// Watch learns ARP bindings and quarantines conflicting addresses.
type Watch struct {
	cfg WatchConfig
}

// NewWatch builds an empty binding watch with the given bounds.
func NewWatch(cfg WatchConfig) *Watch {
	return &Watch{cfg: cfg}
}

// Learn applies one observed ARP event.
func (w *Watch) Learn(ev ArpEvent, now time.Time) (Verdict, error) {
	return VerdictIgnore, errNotImplemented
}

// BindStatic installs a protected static binding.
func (w *Watch) BindStatic(ip netip.Addr, mac net.HardwareAddr, iface string) error {
	return errNotImplemented
}

// SetTrustedPort marks an uplink interface as trusted.
func (w *Watch) SetTrustedPort(iface string, trusted bool) error {
	return errNotImplemented
}

// Quarantine isolates an address until the given deadline.
func (w *Watch) Quarantine(ip netip.Addr, until time.Time) error {
	return errNotImplemented
}

// Unquarantine lifts the isolation of an address.
func (w *Watch) Unquarantine(ip netip.Addr) error {
	return errNotImplemented
}

// Quarantined reports the isolation deadline of an address.
func (w *Watch) Quarantined(ip netip.Addr) (time.Time, bool) {
	return time.Time{}, false
}

// Lookup returns the current binding of an address.
func (w *Watch) Lookup(ip netip.Addr) (ArpBinding, bool) {
	return ArpBinding{}, false
}

// Sweep ages out stale entries and expired tombstones.
func (w *Watch) Sweep(now time.Time) int {
	return 0
}

// TrustedPorts lists trusted interfaces in name order.
func (w *Watch) TrustedPorts() []string {
	return nil
}

// Stats returns a point-in-time watch view.
func (w *Watch) Stats() WatchStats {
	return WatchStats{}
}

// Snapshot serializes the watch state.
func (w *Watch) Snapshot() ([]byte, error) {
	return nil, errNotImplemented
}

// Restore loads a previously serialized watch state.
func (w *Watch) Restore(data []byte) error {
	return errNotImplemented
}
