package task

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"
)

// LogoutIssuer is the fixed issuer identifier stamped on every logout token.
const LogoutIssuer = "https://idp.gsb.local"

const (
	SessionStateActive   = "active"
	SessionStateFanout   = "fanout_pending"
	SessionStateComplete = "completed"

	DeliveryPending = "pending"
	DeliveryAcked   = "acked"

	MaxSessionRPs = 32
	FanoutWindow  = 300 * time.Second
)

var (
	ErrInvalidSession  = errors.New("invalid session id")
	ErrInvalidRP       = errors.New("invalid relying party")
	ErrSessionExists   = errors.New("session already registered")
	ErrSessionNotFound = errors.New("session not found")
	ErrSessionCapacity = errors.New("session relying party capacity exceeded")
	ErrSessionClosed   = errors.New("session already completed")
	ErrUnknownRP       = errors.New("unknown relying party")
	ErrTokenMismatch   = errors.New("logout token mismatch")
	ErrTokenNotIssued  = errors.New("logout token not issued")
)

// LogoutToken is the front-channel logout token issued for a session.
type LogoutToken struct {
	Issuer    string
	Subject   string
	SessionID string
	Audience  []string
	JTI       string
	IssuedAt  time.Time
}

// Delivery describes one relying party delivery attempt.
type Delivery struct {
	RPID     string
	JTI      string
	State    string
	Attempts int
}

// DeliveryReport is returned by Fanout for one session.
type DeliveryReport struct {
	SessionID string
	JTI       string
	Delivered int
	Pending   int
	Completed bool
}

// SessionRecord is the persisted view of one logout session.
type SessionRecord struct {
	SID      string
	State    string
	RPs      []string
	JTI      string
	IssuedAt time.Time
	Acked    map[string]bool
}

// LogoutState is the full snapshot of the fanout registry.
type LogoutState struct {
	Sessions map[string]SessionRecord
}

// Store persists logout state snapshots.
type Store interface {
	SaveLogoutState(LogoutState) error
	LoadLogoutState() (LogoutState, error)
}

// MemoryStore is an in-memory Store.
type MemoryStore struct {
	mu   sync.Mutex
	last LogoutState
	saved bool
}

// NewMemoryStore returns an empty in-memory Store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{} }

// SaveLogoutState stores a snapshot.
func (m *MemoryStore) SaveLogoutState(s LogoutState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = copyLogoutState(s)
	m.saved = true
	return nil
}

// LoadLogoutState loads the last stored snapshot.
func (m *MemoryStore) LoadLogoutState() (LogoutState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.saved {
		return LogoutState{Sessions: map[string]SessionRecord{}}, nil
	}
	return copyLogoutState(m.last), nil
}

// session is the internal ledger for one logout session.
type session struct {
	sid      string
	state    string
	rps      []string
	jti      string
	issuedAt time.Time
	acked    map[string]bool
	attempts map[string]int
	lastSeq  map[string]int
	ackSeq   int
}

// LogoutFanout drives front-channel logout issuance and delivery.
type LogoutFanout struct {
	mu       sync.Mutex
	store    Store
	clock    func() time.Time
	sessions map[string]*session
}

// NewLogoutFanout builds a fanout coordinator.
func NewLogoutFanout(store Store, clock func() time.Time) *LogoutFanout {
	return &LogoutFanout{store: store, clock: clock, sessions: map[string]*session{}}
}

// RegisterSession records a session and its relying parties.
func (f *LogoutFanout) RegisterSession(sid string, rps []string) error {
	if sid == "" {
		return ErrInvalidSession
	}
	if len(rps) == 0 {
		return ErrInvalidRP
	}
	seen := make(map[string]struct{}, len(rps))
	normalized := make([]string, 0, len(rps))
	for _, rp := range rps {
		if rp == "" {
			return ErrInvalidRP
		}
		if _, ok := seen[rp]; ok {
			continue
		}
		seen[rp] = struct{}{}
		normalized = append(normalized, rp)
	}
	sort.Strings(normalized)
	if len(normalized) > MaxSessionRPs {
		return ErrSessionCapacity
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.sessions[sid]; ok {
		return ErrSessionExists
	}
	f.sessions[sid] = &session{
		sid:      sid,
		state:    SessionStateActive,
		rps:      normalized,
		acked:    make(map[string]bool, len(normalized)),
		attempts: make(map[string]int, len(normalized)),
		lastSeq:  make(map[string]int, len(normalized)),
	}
	return nil
}

// Issue returns the logout token for a session.
func (f *LogoutFanout) Issue(sid string) (LogoutToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[sid]
	if !ok {
		return LogoutToken{}, ErrSessionNotFound
	}
	if s.state == SessionStateComplete {
		return LogoutToken{}, ErrSessionClosed
	}
	if s.jti == "" {
		s.jti = newJTI()
		s.issuedAt = f.clock()
	}
	return LogoutToken{
		Issuer:    LogoutIssuer,
		Subject:   s.sid,
		SessionID: s.sid,
		Audience:  append([]string(nil), s.rps...),
		JTI:       s.jti,
		IssuedAt:  s.issuedAt,
	}, nil
}

// Fanout delivers the logout token to relying parties that have not acked.
func (f *LogoutFanout) Fanout(sid string) (DeliveryReport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[sid]
	if !ok {
		return DeliveryReport{}, ErrSessionNotFound
	}
	if s.state == SessionStateComplete {
		return DeliveryReport{}, ErrSessionClosed
	}
	if s.jti == "" {
		return DeliveryReport{}, ErrTokenNotIssued
	}
	s.state = SessionStateFanout
	delivered := 0
	pending := 0
	for _, rp := range s.rps {
		if s.acked[rp] {
			continue
		}
		pending++
		if s.lastSeq[rp] != s.ackSeq {
			continue
		}
		s.attempts[rp]++
		s.lastSeq[rp] = s.ackSeq + 1
		delivered++
	}
	return DeliveryReport{
		SessionID: s.sid,
		JTI:       s.jti,
		Delivered: delivered,
		Pending:   pending,
		Completed: pending == 0,
	}, nil
}

// Ack records a relying party confirmation for a logout token.
func (f *LogoutFanout) Ack(rpID, jti string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	var s *session
	for _, cand := range f.sessions {
		if cand.jti != "" && cand.jti == jti {
			s = cand
			break
		}
	}
	if s == nil {
		return ErrTokenMismatch
	}
	if s.state == SessionStateComplete {
		return ErrSessionClosed
	}
	if !s.hasRP(rpID) {
		return ErrUnknownRP
	}
	if s.acked[rpID] {
		return nil
	}
	s.acked[rpID] = true
	s.ackSeq++
	if len(s.acked) == len(s.rps) {
		s.state = SessionStateComplete
	}
	return nil
}

// Pending lists unconfirmed deliveries ordered by relying party id.
func (f *LogoutFanout) Pending(sid string) []Delivery {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[sid]
	if !ok {
		return nil
	}
	var out []Delivery
	for _, rp := range s.rps {
		if s.acked[rp] {
			continue
		}
		out = append(out, Delivery{
			RPID:     rp,
			JTI:      s.jti,
			State:    DeliveryPending,
			Attempts: s.attempts[rp],
		})
	}
	return out
}

// State returns the lifecycle state of a session.
func (f *LogoutFanout) State(sid string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[sid]
	if !ok {
		return "", ErrSessionNotFound
	}
	return s.state, nil
}

// RPs returns the registered relying parties of a session.
func (f *LogoutFanout) RPs(sid string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[sid]
	if !ok {
		return nil
	}
	return append([]string(nil), s.rps...)
}

// Expire completes sessions whose delivery window has elapsed.
func (f *LogoutFanout) Expire(now time.Time) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var expired []string
	for _, s := range f.sessions {
		if s.state == SessionStateComplete || s.jti == "" {
			continue
		}
		if now.Before(s.issuedAt.Add(FanoutWindow)) {
			continue
		}
		s.state = SessionStateComplete
		expired = append(expired, s.sid)
	}
	sort.Strings(expired)
	return expired
}

// Snapshot returns a deep copy of the registry state.
func (f *LogoutFanout) Snapshot() (LogoutState, error) {
	f.mu.Lock()
	state := f.snapshotLocked()
	f.mu.Unlock()
	if f.store != nil {
		if err := f.store.SaveLogoutState(state); err != nil {
			return LogoutState{}, err
		}
	}
	return copyLogoutState(state), nil
}

// Restore replaces the registry state with a snapshot.
func (f *LogoutFanout) Restore(s LogoutState) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	sessions := make(map[string]*session, len(s.Sessions))
	for sid, rec := range s.Sessions {
		rps := append([]string(nil), rec.RPs...)
		restored := &session{
			sid:      rec.SID,
			state:    rec.State,
			rps:      rps,
			jti:      rec.JTI,
			issuedAt: rec.IssuedAt,
			acked:    make(map[string]bool, len(rps)),
			attempts: make(map[string]int, len(rps)),
			lastSeq:  make(map[string]int, len(rps)),
		}
		for _, rp := range rps {
			if rec.Acked[rp] {
				restored.acked[rp] = true
			}
		}
		sessions[sid] = restored
	}
	f.sessions = sessions
	return nil
}

// snapshotLocked builds a deep copy of the registry; caller must hold f.mu.
func (f *LogoutFanout) snapshotLocked() LogoutState {
	state := LogoutState{Sessions: make(map[string]SessionRecord, len(f.sessions))}
	for sid, s := range f.sessions {
		acked := make(map[string]bool, len(s.acked))
		for rp, ok := range s.acked {
			acked[rp] = ok
		}
		state.Sessions[sid] = SessionRecord{
			SID:      s.sid,
			State:    s.state,
			RPs:      append([]string(nil), s.rps...),
			JTI:      s.jti,
			IssuedAt: s.issuedAt,
			Acked:    acked,
		}
	}
	return state
}

func copyLogoutState(s LogoutState) LogoutState {
	out := LogoutState{Sessions: make(map[string]SessionRecord, len(s.Sessions))}
	for sid, rec := range s.Sessions {
		acked := make(map[string]bool, len(rec.Acked))
		for rp, ok := range rec.Acked {
			acked[rp] = ok
		}
		out.Sessions[sid] = SessionRecord{
			SID:      rec.SID,
			State:    rec.State,
			RPs:      append([]string(nil), rec.RPs...),
			JTI:      rec.JTI,
			IssuedAt: rec.IssuedAt,
			Acked:    acked,
		}
	}
	return out
}

func newJTI() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

// hasRP reports whether rpID is registered for the session.
func (s *session) hasRP(rpID string) bool {
	i := sort.SearchStrings(s.rps, rpID)
	return i < len(s.rps) && s.rps[i] == rpID
}
