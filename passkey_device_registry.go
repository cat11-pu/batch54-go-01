package task

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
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
	// slots is keyed by the globally unique credential ID.
	slots      map[string]CredentialSlot
	challenges map[string]ChallengeRecord
}

// NewPasskeyRegistry builds a registry.
func NewPasskeyRegistry(clock func() time.Time) *PasskeyRegistry {
	return &PasskeyRegistry{
		clock:      clock,
		slots:      make(map[string]CredentialSlot),
		challenges: make(map[string]ChallengeRecord),
	}
}

// randomToken returns a non-empty, unpredictable hex token.
func randomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failing is unrecoverable for security-sensitive state.
		panic(err)
	}
	return hex.EncodeToString(buf)
}

// BeginRegister issues a one-time registration challenge.
func (r *PasskeyRegistry) BeginRegister(userID, deviceID string, opts RegisterOptions) (Challenge, error) {
	if userID == "" {
		return Challenge{}, ErrInvalidUser
	}
	if deviceID == "" {
		return Challenge{}, ErrInvalidDevice
	}

	now := r.clock()
	challenge := Challenge{
		ID:        randomToken(),
		UserID:    userID,
		DeviceID:  deviceID,
		Value:     randomToken(),
		State:     ChallengeStateIssued,
		ExpiresAt: now.Add(ChallengeTTL),
	}

	r.mu.Lock()
	r.challenges[challenge.ID] = ChallengeRecord{
		ID:        challenge.ID,
		UserID:    userID,
		DeviceID:  deviceID,
		SyncGroup: opts.SyncGroup,
		State:     ChallengeStateIssued,
		ExpiresAt: challenge.ExpiresAt,
	}
	r.mu.Unlock()

	return challenge, nil
}

// FinishRegister consumes a challenge and stores an active credential slot.
func (r *PasskeyRegistry) FinishRegister(challengeID string, att Attestation) (CredentialSlot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	record, ok := r.challenges[challengeID]
	if !ok {
		return CredentialSlot{}, ErrUnknownChallenge
	}
	if !r.clock().Before(record.ExpiresAt) {
		return CredentialSlot{}, ErrChallengeExpired
	}
	if record.State != ChallengeStateIssued {
		return CredentialSlot{}, ErrChallengeUsed
	}
	if att.CredentialID == "" {
		return CredentialSlot{}, ErrInvalidCredential
	}
	if _, exists := r.slots[att.CredentialID]; exists {
		return CredentialSlot{}, ErrCredentialReused
	}
	if !att.BackupEligible && att.BackupState {
		return CredentialSlot{}, ErrBackupFlagMismatch
	}

	activeSlots := 0
	for _, slot := range r.slots {
		if slot.UserID == record.UserID && slot.State != SlotStateRevoked {
			activeSlots++
		}
	}
	if activeSlots >= MaxUserSlots {
		return CredentialSlot{}, ErrSlotCapacity
	}

	now := r.clock()
	slot := CredentialSlot{
		UserID:         record.UserID,
		DeviceID:       record.DeviceID,
		CredentialID:   att.CredentialID,
		SyncGroup:      record.SyncGroup,
		BackupEligible: att.BackupEligible,
		BackupState:    att.BackupState,
		SignCount:      att.SignCount,
		State:          SlotStateActive,
		CreatedAt:      now,
	}

	// Challenge consumption and slot insertion happen in the same critical
	// section so a concurrent FinishRegister can never write a second slot.
	record.State = SlotStateAttested
	r.challenges[challengeID] = record
	r.slots[slot.CredentialID] = slot

	return slot, nil
}

// List returns the active credential slots of a user ordered by registration time.
func (r *PasskeyRegistry) List(userID string) []CredentialSlot {
	r.mu.Lock()
	defer r.mu.Unlock()

	slots := make([]CredentialSlot, 0)
	for _, slot := range r.slots {
		if slot.UserID == userID && slot.State == SlotStateActive {
			slots = append(slots, slot)
		}
	}
	sort.Slice(slots, func(i, j int) bool {
		if !slots[i].CreatedAt.Equal(slots[j].CreatedAt) {
			return slots[i].CreatedAt.Before(slots[j].CreatedAt)
		}
		return slots[i].CredentialID < slots[j].CredentialID
	})
	return slots
}

// Get returns one credential slot of a user.
func (r *PasskeyRegistry) Get(userID, credentialID string) (CredentialSlot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	slot, ok := r.slots[credentialID]
	if !ok || slot.UserID != userID {
		return CredentialSlot{}, ErrUnknownCredential
	}
	return slot, nil
}

// Revoke revokes one credential and reports the remaining sync group.
func (r *PasskeyRegistry) Revoke(userID, credentialID string) (GroupDelta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	slot, ok := r.slots[credentialID]
	if !ok || slot.UserID != userID {
		return GroupDelta{}, ErrUnknownCredential
	}
	if slot.State == SlotStateRevoked {
		return GroupDelta{}, ErrCredentialRevoked
	}

	slot.State = SlotStateRevoked
	r.slots[credentialID] = slot

	remaining := make([]string, 0)
	activeCount := 0
	for _, other := range r.slots {
		if other.UserID != userID || other.State == SlotStateRevoked {
			continue
		}
		activeCount++
		if other.SyncGroup == slot.SyncGroup {
			remaining = append(remaining, other.CredentialID)
		}
	}
	sort.Strings(remaining)

	return GroupDelta{
		UserID:      userID,
		Revoked:     credentialID,
		SyncGroup:   slot.SyncGroup,
		Remaining:   remaining,
		ActiveCount: activeCount,
	}, nil
}

// Touch advances the signature counter of a credential.
func (r *PasskeyRegistry) Touch(userID, credentialID string, signCount uint32) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	slot, ok := r.slots[credentialID]
	if !ok || slot.UserID != userID {
		return ErrUnknownCredential
	}
	if signCount <= slot.SignCount {
		return ErrSignCountRegression
	}

	slot.SignCount = signCount
	slot.LastUsedAt = r.clock()
	r.slots[credentialID] = slot
	return nil
}

// Count returns the number of active slots of a user.
func (r *PasskeyRegistry) Count(userID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	count := 0
	for _, slot := range r.slots {
		if slot.UserID == userID && slot.State == SlotStateActive {
			count++
		}
	}
	return count
}

// Snapshot returns a deep copy of the registry state.
func (r *PasskeyRegistry) Snapshot() (RegistryState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	snapshot := RegistryState{
		Slots:      make(map[string]CredentialSlot, len(r.slots)),
		Challenges: make(map[string]ChallengeRecord, len(r.challenges)),
	}
	for credentialID, slot := range r.slots {
		snapshot.Slots[credentialID] = slot
	}
	for challengeID, record := range r.challenges {
		snapshot.Challenges[challengeID] = record
	}
	return snapshot, nil
}

// Restore replaces the registry state with a snapshot.
func (r *PasskeyRegistry) Restore(s RegistryState) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	slots := make(map[string]CredentialSlot, len(s.Slots))
	for credentialID, slot := range s.Slots {
		slots[credentialID] = slot
	}
	challenges := make(map[string]ChallengeRecord, len(s.Challenges))
	for challengeID, record := range s.Challenges {
		challenges[challengeID] = record
	}

	r.slots = slots
	r.challenges = challenges
	return nil
}
