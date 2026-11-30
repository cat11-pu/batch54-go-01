package task

import (
	"errors"
	"sync"
	"time"
)

const (
	GenStateCurrent  = "current_active"
	GenStatePending  = "pending_verification"
	GenStateNext     = "next_active"
	GenStateDraining = "draining"
	GenStateRevoked  = "revoked"

	RotationTTL        = 90 * 24 * time.Hour
	RequestKeyTTL      = 24 * time.Hour
	MaxLiveGenerations = 2
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidAccount       = errors.New("invalid account id")
	ErrInvalidRequestKey    = errors.New("invalid request key")
	ErrAccountNotFound      = errors.New("account not found")
	ErrGenerationNotFound   = errors.New("generation not found")
	ErrProofMismatch        = errors.New("generation proof mismatch")
	ErrUnverifiedGeneration = errors.New("generation not verified")
	ErrGenerationLimit      = errors.New("live generation limit exceeded")
	ErrGenerationState      = errors.New("generation state conflict")
	ErrGenerationRevoked    = errors.New("generation already revoked")
	ErrNoActiveGeneration   = errors.New("no active generation")
)

// KeyGeneration is one generation of a service account key.
type KeyGeneration struct {
	AccountID   string
	Gen         int
	State       string
	Fingerprint string
	Verified    bool
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// RotationRequest records one idempotent rotation request.
type RotationRequest struct {
	RequestKey string
	AccountID  string
	Gen        int
	CreatedAt  time.Time
}

// AccountRecord is the persisted view of one service account.
type AccountRecord struct {
	AccountID   string
	Generations []KeyGeneration
	Requests    []RotationRequest
}

// RotationState is the full snapshot of the rotator.
type RotationState struct {
	Accounts map[string]AccountRecord
}

// Store persists rotation state snapshots.
type Store interface {
	SaveRotationState(RotationState) error
	LoadRotationState() (RotationState, error)
}

// MemoryKeyStore is an in-memory Store.
type MemoryKeyStore struct {
	mu   sync.Mutex
	last RotationState
}

// NewMemoryKeyStore returns an empty in-memory Store.
func NewMemoryKeyStore() *MemoryKeyStore { return &MemoryKeyStore{} }

// SaveRotationState stores a snapshot.
func (m *MemoryKeyStore) SaveRotationState(s RotationState) error { return errNotImplemented }

// LoadRotationState loads the last stored snapshot.
func (m *MemoryKeyStore) LoadRotationState() (RotationState, error) {
	return RotationState{}, errNotImplemented
}

// KeyRotator drives service account key rotation.
type KeyRotator struct {
	mu    sync.Mutex
	store Store
	clock func() time.Time
}

// NewKeyRotator builds a key rotator.
func NewKeyRotator(store Store, clock func() time.Time) *KeyRotator {
	return &KeyRotator{store: store, clock: clock}
}

// Rotate starts a new key generation or returns the one bound to the request key.
func (r *KeyRotator) Rotate(accountID, requestKey string) (KeyGeneration, error) {
	return KeyGeneration{}, errNotImplemented
}

// Verify checks the holder proof of a pending generation.
func (r *KeyRotator) Verify(accountID string, gen int, proof []byte) error {
	return errNotImplemented
}

// Activate promotes a verified generation and drains the previous one.
func (r *KeyRotator) Activate(accountID string, gen int) error { return errNotImplemented }

// Revoke revokes one generation.
func (r *KeyRotator) Revoke(accountID string, gen int) error { return errNotImplemented }

// ActiveKey returns the current active generation of an account.
func (r *KeyRotator) ActiveKey(accountID string) (KeyGeneration, error) {
	return KeyGeneration{}, errNotImplemented
}

// Generation returns one generation of an account.
func (r *KeyRotator) Generation(accountID string, gen int) (KeyGeneration, error) {
	return KeyGeneration{}, errNotImplemented
}

// Generations returns all generations of an account ordered by generation number.
func (r *KeyRotator) Generations(accountID string) []KeyGeneration { return nil }

// Expire revokes draining generations whose hard expiry has passed.
func (r *KeyRotator) Expire(now time.Time) []KeyGeneration { return nil }

// Snapshot returns a deep copy of the rotation state.
func (r *KeyRotator) Snapshot() (RotationState, error) {
	return RotationState{}, errNotImplemented
}

// Restore replaces the rotation state with a snapshot.
func (r *KeyRotator) Restore(s RotationState) error { return errNotImplemented }
