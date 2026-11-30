package task

import (
	"errors"
	"time"
)

var errNotImplemented = errors.New("not implemented")

const (
	// TokenTTL is the fixed lifetime of every token signed by the ring.
	TokenTTL = 300 * time.Second
	// RetireGracePeriod is added after the last issued token expires before
	// an epoch becomes eligible for retirement.
	RetireGracePeriod = 60 * time.Second
	// MaxPublishedKeys caps how many epochs may still verify tokens.
	MaxPublishedKeys = 3
)

var (
	ErrGenerationRollback = errors.New("generation rollback")
	ErrKeyRingCapacity    = errors.New("key ring capacity exceeded")
	ErrRetireTooEarly     = errors.New("retire too early")
	ErrEpochNotFound      = errors.New("epoch not found")
	ErrInvalidTransition  = errors.New("invalid state transition")
	ErrNoSigningKey       = errors.New("no signing key available")
	ErrUnknownKey         = errors.New("unknown key")
	ErrInvalidToken       = errors.New("invalid token")
	ErrInvalidSignature   = errors.New("invalid signature")
	ErrTokenExpired       = errors.New("token expired")
	ErrRetiredEpochRevive = errors.New("retired epoch cannot be revived")
)

// KeyRingEpoch is one signing key generation and its lifecycle state.
type KeyRingEpoch struct {
	Generation   int
	Kid          string
	PublicKey    []byte
	State        string
	StagedAt     time.Time
	PublishedAt  time.Time
	LastSignedAt time.Time
}

// JWK is one entry of the published key set.
type JWK struct {
	Kty string
	Use string
	Kid string
	Alg string
	N   string
}

// Claims is the decoded payload of a token issued by the ring.
type Claims struct {
	Subject    string    `json:"subject"`
	KeyID      string    `json:"kid"`
	Generation int       `json:"gen"`
	IssuedAt   time.Time `json:"iat"`
	ExpiresAt  time.Time `json:"exp"`
}

// RingState is the portable form of the whole key ring.
type RingState struct {
	Epochs  []KeyRingEpoch
	Current int
}

// KeyRingRollout drives the generation rollout of JWT signing keys.
type KeyRingRollout struct {
	clock func() time.Time
}

// NewKeyRingRollout builds an empty key ring driven by clock.
func NewKeyRingRollout(clock func() time.Time) *KeyRingRollout {
	return &KeyRingRollout{clock: clock}
}

// Stage registers a new key generation without making it usable.
func (r *KeyRingRollout) Stage(gen int, pub []byte) (KeyRingEpoch, error) {
	return KeyRingEpoch{}, errNotImplemented
}

// Publish promotes a staged generation so that it can sign and verify.
func (r *KeyRingRollout) Publish(gen int) error {
	return errNotImplemented
}

// Sign issues a token with the highest usable generation.
func (r *KeyRingRollout) Sign(claims []byte) (string, string, error) {
	return "", "", errNotImplemented
}

// Verify checks a token and returns its claims.
func (r *KeyRingRollout) Verify(token string) (Claims, error) {
	return Claims{}, errNotImplemented
}

// Retire removes a generation once its tokens can no longer be valid.
func (r *KeyRingRollout) Retire(gen int, watermark time.Time) error {
	return errNotImplemented
}

// JWKS returns the currently published verification keys.
func (r *KeyRingRollout) JWKS() []JWK {
	return nil
}

// Snapshot captures the full ring state.
func (r *KeyRingRollout) Snapshot() (RingState, error) {
	return RingState{}, errNotImplemented
}

// Restore replaces the ring state with a previously captured snapshot.
func (r *KeyRingRollout) Restore(state RingState) error {
	return errNotImplemented
}

// CurrentGeneration returns the highest known generation, or zero.
func (r *KeyRingRollout) CurrentGeneration() int {
	return 0
}

// Status reports the lifecycle state of one generation.
func (r *KeyRingRollout) Status(gen int) (string, error) {
	return "", errNotImplemented
}
