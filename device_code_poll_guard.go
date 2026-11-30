package task

import (
	"errors"
	"sync"
	"time"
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
	errNotImplemented = errors.New("not implemented")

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
func (m *MemoryGrantStore) PersistPollState(s PollState) error { return errNotImplemented }

// LoadPollState loads the last stored snapshot.
func (m *MemoryGrantStore) LoadPollState() (PollState, error) {
	return PollState{}, errNotImplemented
}

// DeviceCodePollGuard drives device authorization polling.
type DeviceCodePollGuard struct {
	mu    sync.Mutex
	store Store
	clock func() time.Time
}

// NewDeviceCodePollGuard builds a poll guard.
func NewDeviceCodePollGuard(store Store, clock func() time.Time) *DeviceCodePollGuard {
	return &DeviceCodePollGuard{store: store, clock: clock}
}

// Begin starts a device authorization for a device.
func (g *DeviceCodePollGuard) Begin(deviceID string, scopes []string) (DeviceGrant, error) {
	return DeviceGrant{}, errNotImplemented
}

// Approve approves a pending grant by its user code.
func (g *DeviceCodePollGuard) Approve(userCode, subject string) error { return errNotImplemented }

// Poll returns the current state of a pending or approved grant.
func (g *DeviceCodePollGuard) Poll(deviceCode string) (PollResult, error) {
	return PollResult{}, errNotImplemented
}

// Redeem exchanges an approved grant for an access token.
func (g *DeviceCodePollGuard) Redeem(deviceCode string) (AccessToken, error) {
	return AccessToken{}, errNotImplemented
}

// Cancel denies a pending or approved grant by its user code.
func (g *DeviceCodePollGuard) Cancel(userCode string) error { return errNotImplemented }

// State returns the lifecycle state of a grant.
func (g *DeviceCodePollGuard) State(deviceCode string) (string, error) {
	return "", errNotImplemented
}

// ActiveCount counts grants of a device that are not yet redeemed or denied.
func (g *DeviceCodePollGuard) ActiveCount(deviceID string) int { return 0 }

// Snapshot returns a deep copy of the poll state.
func (g *DeviceCodePollGuard) Snapshot() (PollState, error) {
	return PollState{}, errNotImplemented
}

// Restore replaces the poll state with a snapshot.
func (g *DeviceCodePollGuard) Restore(s PollState) error { return errNotImplemented }

// NormalizeUserCode folds a user-supplied code into the unambiguous alphabet.
func NormalizeUserCode(raw string) string { return "" }

// HashDeviceCode returns the lowercase SHA-256 hex digest of a raw device code.
func HashDeviceCode(raw string) string { return "" }
