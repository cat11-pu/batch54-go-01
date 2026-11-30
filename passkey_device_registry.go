package task

import (
	"errors"
	"sync"
	"time"
)

const (
	ChallengeStateIssued = "challenge_issued"
	SlotStateAttested    = "attested"
	SlotStateActive      = "active"
	SlotStateRevoked     = "revoked"

	MaxUserSlots = 8
	ChallengeTTL = 120 * time.Second
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidUser         = errors.New("invalid user id")
	ErrInvalidDevice       = errors.New("invalid device id")
	ErrInvalidCredential   = errors.New("invalid credential id")
	ErrUnknownChallenge    = errors.New("unknown challenge")
	ErrChallengeExpired    = errors.New("challenge expired")
	ErrChallengeUsed       = errors.New("challenge already consumed")
	ErrCredentialReused    = errors.New("credential id already registered")
	ErrBackupFlagMismatch  = errors.New("backup flag mismatch")
	ErrSlotCapacity        = errors.New("credential slot capacity exceeded")
	ErrUnknownCredential   = errors.New("unknown credential")
	ErrCredentialRevoked   = errors.New("credential already revoked")
	ErrSignCountRegression = errors.New("signature counter regression")
)

// RegisterOptions carries per-registration preferences.
type RegisterOptions struct {
	SyncGroup          string
	RequireResidentKey bool
}

// Challenge is a one-time registration challenge.
type Challenge struct {
	ID        string
	UserID    string
	DeviceID  string
	Value     string
	State     string
	ExpiresAt time.Time
}

// Attestation is the credential attestation submitted for a challenge.
type Attestation struct {
	CredentialID      string
	ClientDataJSON    []byte
	AttestationObject []byte
	BackupEligible    bool
	BackupState       bool
	SignCount         uint32
}

// CredentialSlot is one registered passkey credential.
type CredentialSlot struct {
	UserID         string
	DeviceID       string
	CredentialID   string
	SyncGroup      string
	BackupEligible bool
	BackupState    bool
	SignCount      uint32
	State          string
	CreatedAt      time.Time
	LastUsedAt     time.Time
}

// GroupDelta reports the effect of revoking one credential in a sync group.
type GroupDelta struct {
	UserID      string
	Revoked     string
	SyncGroup   string
	Remaining   []string
	ActiveCount int
}

// ChallengeRecord is the persisted view of one challenge.
type ChallengeRecord struct {
	ID        string
	UserID    string
	DeviceID  string
	SyncGroup string
	State     string
	ExpiresAt time.Time
}

// RegistryState is the full snapshot of the registry.
type RegistryState struct {
	Slots      map[string]CredentialSlot
	Challenges map[string]ChallengeRecord
}

// PasskeyRegistry drives multi-device passkey registration.
type PasskeyRegistry struct {
	mu    sync.Mutex
	clock func() time.Time
}

// NewPasskeyRegistry builds a registry.
func NewPasskeyRegistry(clock func() time.Time) *PasskeyRegistry {
	return &PasskeyRegistry{clock: clock}
}

// BeginRegister issues a one-time registration challenge.
func (r *PasskeyRegistry) BeginRegister(userID, deviceID string, opts RegisterOptions) (Challenge, error) {
	return Challenge{}, errNotImplemented
}

// FinishRegister consumes a challenge and stores an active credential slot.
func (r *PasskeyRegistry) FinishRegister(challengeID string, att Attestation) (CredentialSlot, error) {
	return CredentialSlot{}, errNotImplemented
}

// List returns the active credential slots of a user ordered by registration time.
func (r *PasskeyRegistry) List(userID string) []CredentialSlot { return nil }

// Get returns one credential slot of a user.
func (r *PasskeyRegistry) Get(userID, credentialID string) (CredentialSlot, error) {
	return CredentialSlot{}, errNotImplemented
}

// Revoke revokes one credential and reports the remaining sync group.
func (r *PasskeyRegistry) Revoke(userID, credentialID string) (GroupDelta, error) {
	return GroupDelta{}, errNotImplemented
}

// Touch advances the signature counter of a credential.
func (r *PasskeyRegistry) Touch(userID, credentialID string, signCount uint32) error {
	return errNotImplemented
}

// Count returns the number of active slots of a user.
func (r *PasskeyRegistry) Count(userID string) int { return 0 }

// Snapshot returns a deep copy of the registry state.
func (r *PasskeyRegistry) Snapshot() (RegistryState, error) {
	return RegistryState{}, errNotImplemented
}

// Restore replaces the registry state with a snapshot.
func (r *PasskeyRegistry) Restore(s RegistryState) error { return errNotImplemented }
