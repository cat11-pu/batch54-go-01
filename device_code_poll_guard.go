package task

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

const (
	GrantStatePending  = "pending"
	GrantStateApproved = "approved"
	GrantStateDenied   = "denied"
	GrantStateRedeemed = "redeemed"

	PollResultSlowDown = "slow_down"
	PollResultPending  = "authorization_pending"
	PollResultApproved = "approved"

	InitialInterval = 5 * time.Second
	IntervalStep    = 5 * time.Second
	MaxInterval     = 60 * time.Second
	PendingTTL      = 600 * time.Second
	ApprovedTTL     = 300 * time.Second
	MaxDeviceGrants = 3
)

var (
	ErrInvalidDevice        = errors.New("invalid device id")
	ErrInvalidScope         = errors.New("invalid scope")
	ErrUnknownDeviceCode    = errors.New("unknown device code")
	ErrUnknownUserCode      = errors.New("unknown user code")
	ErrGrantState           = errors.New("grant state conflict")
	ErrAuthorizationPending = errors.New("authorization pending")
	ErrAccessDenied         = errors.New("access denied")
	ErrExpiredToken         = errors.New("grant expired")
	ErrAlreadyRedeemed      = errors.New("grant already redeemed")
	ErrDeviceGrantLimit     = errors.New("device grant limit exceeded")
)

var codeSequence uint64

// DeviceGrant is returned to the device that starts a device authorization.
type DeviceGrant struct {
	DeviceCode string
	UserCode   string
	Scopes     []string
	State      string
	IssuedAt   time.Time
	ExpiresAt  time.Time
	Interval   time.Duration
}

// PollResult is the outcome of one device poll.
type PollResult struct {
	State        string
	NextInterval time.Duration
}

// AccessToken is issued once when an approved grant is redeemed.
type AccessToken struct {
	Value    string
	Subject  string
	Scopes   []string
	IssuedAt time.Time
}

// GrantRecord is the persisted view of one grant.
type GrantRecord struct {
	DeviceID   string
	UserCode   string
	Scopes     []string
	State      string
	Subject    string
	IssuedAt   time.Time
	ExpiresAt  time.Time
	Interval   time.Duration
	LastPollAt time.Time
	Redeemed   bool
}

// PollState is the full snapshot of the poll guard.
type PollState struct {
	Grants map[string]GrantRecord
}

// Store persists poll state snapshots.
type Store interface {
	PersistPollState(PollState) error
	LoadPollState() (PollState, error)
}

// MemoryGrantStore is an in-memory Store.
type MemoryGrantStore struct {
	mu   sync.Mutex
	last PollState
}

// NewMemoryGrantStore returns an empty in-memory Store.
func NewMemoryGrantStore() *MemoryGrantStore { return &MemoryGrantStore{} }

// PersistPollState stores a snapshot.
func (m *MemoryGrantStore) PersistPollState(s PollState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = clonePollState(s)
	return nil
}

// LoadPollState loads the last stored snapshot.
func (m *MemoryGrantStore) LoadPollState() (PollState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return clonePollState(m.last), nil
}

// DeviceCodePollGuard drives device authorization polling.
type DeviceCodePollGuard struct {
	mu     sync.Mutex
	store  Store
	clock  func() time.Time
	grants map[string]GrantRecord
}

// NewDeviceCodePollGuard builds a poll guard.
func NewDeviceCodePollGuard(store Store, clock func() time.Time) *DeviceCodePollGuard {
	g := &DeviceCodePollGuard{
		store:  store,
		clock:  clock,
		grants: make(map[string]GrantRecord),
	}
	if store != nil {
		if s, err := store.LoadPollState(); err == nil {
			g.grants = clonePollState(s).Grants
		}
	}
	return g
}

// Begin starts a device authorization for a device.
func (g *DeviceCodePollGuard) Begin(deviceID string, scopes []string) (DeviceGrant, error) {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return DeviceGrant{}, ErrInvalidDevice
	}

	normalizedScopes, err := normalizeScopes(scopes)
	if err != nil {
		return DeviceGrant{}, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if countActiveLocked(g.grants, deviceID) >= MaxDeviceGrants {
		return DeviceGrant{}, ErrDeviceGrantLimit
	}

	now := g.clock()
	next := cloneGrants(g.grants)
	deviceCode := newUniqueDeviceCodeLocked(next)
	userCode := newUniqueUserCodeLocked(next)
	record := GrantRecord{
		DeviceID:   deviceID,
		UserCode:   userCode,
		Scopes:     normalizedScopes,
		State:      GrantStatePending,
		IssuedAt:   now,
		ExpiresAt:  now.Add(PendingTTL),
		Interval:   InitialInterval,
		LastPollAt: time.Time{},
	}
	next[HashDeviceCode(deviceCode)] = record
	if err := g.commitLocked(next); err != nil {
		return DeviceGrant{}, err
	}

	return DeviceGrant{
		DeviceCode: deviceCode,
		UserCode:   userCode,
		Scopes:     cloneStrings(normalizedScopes),
		State:      GrantStatePending,
		IssuedAt:   now,
		ExpiresAt:  now.Add(PendingTTL),
		Interval:   InitialInterval,
	}, nil
}

// Approve approves a pending grant by its user code.
func (g *DeviceCodePollGuard) Approve(userCode, subject string) error {
	normalized := NormalizeUserCode(userCode)

	g.mu.Lock()
	defer g.mu.Unlock()

	key, ok := findGrantByUserCodeLocked(g.grants, normalized)
	if !ok {
		return ErrUnknownUserCode
	}

	now := g.clock()
	next := cloneGrants(g.grants)
	record := next[key]
	if record.State != GrantStatePending {
		return ErrGrantState
	}
	if now.After(record.ExpiresAt) {
		return ErrExpiredToken
	}

	record.State = GrantStateApproved
	record.Subject = subject
	record.ExpiresAt = now.Add(ApprovedTTL)
	next[key] = record
	return g.commitLocked(next)
}

// Poll returns the current state of a pending or approved grant.
func (g *DeviceCodePollGuard) Poll(deviceCode string) (PollResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	key := HashDeviceCode(deviceCode)
	record, ok := g.grants[key]
	if !ok {
		return PollResult{}, ErrUnknownDeviceCode
	}

	now := g.clock()
	switch record.State {
	case GrantStateDenied:
		return PollResult{}, ErrAccessDenied
	case GrantStateRedeemed:
		return PollResult{}, ErrAlreadyRedeemed
	case GrantStateApproved:
		if now.After(record.ExpiresAt) {
			return PollResult{}, ErrExpiredToken
		}
		return PollResult{State: PollResultApproved, NextInterval: 0}, nil
	case GrantStatePending:
		if now.After(record.ExpiresAt) {
			return PollResult{}, ErrExpiredToken
		}

		lastPollAt := record.LastPollAt
		if lastPollAt.IsZero() {
			lastPollAt = record.IssuedAt
		}

		next := cloneGrants(g.grants)
		if now.Sub(lastPollAt) < record.Interval {
			if record.Interval < MaxInterval {
				record.Interval += IntervalStep
				if record.Interval > MaxInterval {
					record.Interval = MaxInterval
				}
			}
			record.LastPollAt = now
			next[key] = record
			if err := g.commitLocked(next); err != nil {
				return PollResult{}, err
			}
			return PollResult{State: PollResultSlowDown, NextInterval: record.Interval}, nil
		}

		record.LastPollAt = now
		next[key] = record
		if err := g.commitLocked(next); err != nil {
			return PollResult{}, err
		}
		return PollResult{State: PollResultPending, NextInterval: record.Interval}, nil
	default:
		return PollResult{}, ErrGrantState
	}
}

// Redeem exchanges an approved grant for an access token.
func (g *DeviceCodePollGuard) Redeem(deviceCode string) (AccessToken, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	key := HashDeviceCode(deviceCode)
	record, ok := g.grants[key]
	if !ok {
		return AccessToken{}, ErrUnknownDeviceCode
	}

	now := g.clock()
	switch record.State {
	case GrantStateDenied:
		return AccessToken{}, ErrAccessDenied
	case GrantStateRedeemed:
		return AccessToken{}, ErrAlreadyRedeemed
	case GrantStatePending:
		if now.After(record.ExpiresAt) {
			return AccessToken{}, ErrExpiredToken
		}
		return AccessToken{}, ErrAuthorizationPending
	case GrantStateApproved:
		if now.After(record.ExpiresAt) {
			return AccessToken{}, ErrExpiredToken
		}
	default:
		return AccessToken{}, ErrGrantState
	}

	next := cloneGrants(g.grants)
	record.State = GrantStateRedeemed
	record.Redeemed = true
	next[key] = record
	if err := g.commitLocked(next); err != nil {
		return AccessToken{}, err
	}

	return AccessToken{
		Value:    newTokenValue(),
		Subject:  record.Subject,
		Scopes:   cloneStrings(record.Scopes),
		IssuedAt: now,
	}, nil
}

// Cancel denies a pending or approved grant by its user code.
func (g *DeviceCodePollGuard) Cancel(userCode string) error {
	normalized := NormalizeUserCode(userCode)

	g.mu.Lock()
	defer g.mu.Unlock()

	key, ok := findGrantByUserCodeLocked(g.grants, normalized)
	if !ok {
		return ErrUnknownUserCode
	}

	record := g.grants[key]
	if record.State != GrantStatePending && record.State != GrantStateApproved {
		return ErrGrantState
	}

	next := cloneGrants(g.grants)
	record.State = GrantStateDenied
	next[key] = record
	return g.commitLocked(next)
}

// State returns the lifecycle state of a grant.
func (g *DeviceCodePollGuard) State(deviceCode string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	record, ok := g.grants[HashDeviceCode(deviceCode)]
	if !ok {
		return "", ErrUnknownDeviceCode
	}
	return record.State, nil
}

// ActiveCount counts grants of a device that are not yet redeemed or denied.
func (g *DeviceCodePollGuard) ActiveCount(deviceID string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return countActiveLocked(g.grants, deviceID)
}

// Snapshot returns a deep copy of the poll state.
func (g *DeviceCodePollGuard) Snapshot() (PollState, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return clonePollState(PollState{Grants: g.grants}), nil
}

// Restore replaces the poll state with a snapshot.
func (g *DeviceCodePollGuard) Restore(s PollState) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.commitLocked(clonePollState(s).Grants)
}

// NormalizeUserCode folds a user-supplied code into the unambiguous alphabet.
func NormalizeUserCode(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return r
	}, raw)
	cleaned = strings.ToUpper(cleaned)
	cleaned = strings.Map(func(r rune) rune {
		switch r {
		case 'O':
			return '0'
		case 'I', 'L':
			return '1'
		default:
			return r
		}
	}, cleaned)
	return cleaned
}

// HashDeviceCode returns the lowercase SHA-256 hex digest of a raw device code.
func HashDeviceCode(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func normalizeScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, ErrInvalidScope
	}

	seen := make(map[string]struct{}, len(scopes))
	for _, raw := range scopes {
		scope := strings.TrimSpace(raw)
		if scope != "" {
			seen[scope] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil, ErrInvalidScope
	}

	out := make([]string, 0, len(seen))
	for scope := range seen {
		out = append(out, scope)
	}
	sort.Strings(out)
	return out, nil
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	return append([]string(nil), values...)
}

func cloneGrants(grants map[string]GrantRecord) map[string]GrantRecord {
	out := make(map[string]GrantRecord, len(grants))
	for key, record := range grants {
		record.Scopes = cloneStrings(record.Scopes)
		out[key] = record
	}
	return out
}

func clonePollState(s PollState) PollState {
	if s.Grants == nil {
		return PollState{Grants: make(map[string]GrantRecord)}
	}
	return PollState{Grants: cloneGrants(s.Grants)}
}

func countActiveLocked(grants map[string]GrantRecord, deviceID string) int {
	count := 0
	for _, record := range grants {
		if record.DeviceID != deviceID || record.Redeemed {
			continue
		}
		if record.State == GrantStatePending || record.State == GrantStateApproved {
			count++
		}
	}
	return count
}

func findGrantByUserCodeLocked(grants map[string]GrantRecord, normalized string) (string, bool) {
	for key, record := range grants {
		if NormalizeUserCode(record.UserCode) == normalized {
			return key, true
		}
	}
	return "", false
}

func (g *DeviceCodePollGuard) commitLocked(grants map[string]GrantRecord) error {
	if g.store != nil {
		if err := g.store.PersistPollState(clonePollState(PollState{Grants: grants})); err != nil {
			return err
		}
	}
	g.grants = grants
	return nil
}

func newUniqueDeviceCodeLocked(grants map[string]GrantRecord) string {
	for {
		code := "dc_" + randomHex(24)
		if _, exists := grants[HashDeviceCode(code)]; !exists {
			return code
		}
	}
}

func newUniqueUserCodeLocked(grants map[string]GrantRecord) string {
	for {
		code := randomUserCode()
		if _, exists := findGrantByUserCodeLocked(grants, NormalizeUserCode(code)); !exists {
			return code
		}
	}
}

func randomHex(byteCount int) string {
	raw := make([]byte, byteCount)
	if _, err := rand.Read(raw); err != nil {
		seq := atomic.AddUint64(&codeSequence, 1)
		fallback := sha256.Sum256([]byte(fmt.Sprintf("random-%d", seq)))
		raw = fallback[:]
	}
	return hex.EncodeToString(raw)
}

func randomUserCode() string {
	const alphabet = "ABCDEFGHJKMNPQRTUVWXYZ23456789"
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		seq := atomic.AddUint64(&codeSequence, 1)
		sum := sha256.Sum256([]byte(fmt.Sprintf("user-%d", seq)))
		raw = sum[:8]
	}

	var b strings.Builder
	b.Grow(9)
	for i, value := range raw {
		if i == 4 {
			b.WriteByte('-')
		}
		b.WriteByte(alphabet[int(value)%len(alphabet)])
	}
	return b.String()
}

func newTokenValue() string {
	return "at_" + randomHex(24)
}
