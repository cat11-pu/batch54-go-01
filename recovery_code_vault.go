package task

import (
	"errors"
	"time"
)

var errNotImplemented = errors.New("not implemented")

const (
	// DefaultBatchSize is the batch size used by Regenerate.
	DefaultBatchSize = 10
	// MaxBatchSize caps how many codes one batch may contain.
	MaxBatchSize = 10
	// MaxFailures is the per-code failure threshold that triggers locking.
	MaxFailures = 5
)

var (
	ErrBatchSize      = errors.New("invalid batch size")
	ErrBatchExists    = errors.New("active batch already exists")
	ErrInvalidCode    = errors.New("invalid recovery code")
	ErrCodeConsumed   = errors.New("recovery code already consumed")
	ErrCodeLocked     = errors.New("recovery code locked")
	ErrCodeSuperseded = errors.New("recovery code superseded")
	ErrVaultRollback  = errors.New("vault state rollback rejected")
)

// RecoveryCode is one one-time recovery code handed to the user.
type RecoveryCode struct {
	UserID string
	Code   string
	Batch  int
	State  string
}

// Remaining reports how many codes are left in the active batch.
type Remaining struct {
	UserID string
	Count  int
	Batch  int
}

// CodeRecord is the hash-only storage form of one recovery code.
type CodeRecord struct {
	Hash     string
	State    string
	Batch    int
	Failures int
}

// UserVault holds all batches of one user.
type UserVault struct {
	Batch int
	Codes []CodeRecord
}

// VaultState is the portable form of the whole vault.
type VaultState struct {
	Users map[string]UserVault
}

// RecoveryVault stores hashed recovery codes and their lifecycle.
type RecoveryVault struct {
	clock func() time.Time
}

// NewRecoveryVault builds an empty vault driven by clock.
func NewRecoveryVault(clock func() time.Time) *RecoveryVault {
	return &RecoveryVault{clock: clock}
}

// Generate issues a fresh batch of recovery codes for a user.
func (v *RecoveryVault) Generate(userID string, count int) ([]RecoveryCode, error) {
	return nil, errNotImplemented
}

// Consume redeems one recovery code atomically.
func (v *RecoveryVault) Consume(userID, code string) (Remaining, error) {
	return Remaining{}, errNotImplemented
}

// Remaining counts unused codes in the user's active batch.
func (v *RecoveryVault) Remaining(userID string) int {
	return 0
}

// Regenerate replaces the active batch with ten fresh codes.
func (v *RecoveryVault) Regenerate(userID string) ([]RecoveryCode, error) {
	return nil, errNotImplemented
}

// Disable burns one unused code without redeeming it.
func (v *RecoveryVault) Disable(userID, code string) error {
	return errNotImplemented
}

// Snapshot captures the hash-only vault state.
func (v *RecoveryVault) Snapshot() (VaultState, error) {
	return VaultState{}, errNotImplemented
}

// Restore replaces the vault state with a previously captured snapshot.
func (v *RecoveryVault) Restore(state VaultState) error {
	return errNotImplemented
}

// Batch reports the active batch number of one user, or zero.
func (v *RecoveryVault) Batch(userID string) int {
	return 0
}

// Status reports the lifecycle state of one code.
func (v *RecoveryVault) Status(userID, code string) (string, error) {
	return "", errNotImplemented
}
