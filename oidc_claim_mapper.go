package task

import (
	"errors"
	"time"
)

var errNotImplemented = errors.New("not implemented")

const (
	// MaxAttrValues caps how many values one identity attribute may carry.
	MaxAttrValues = 16
)

var (
	ErrNoActiveMapping      = errors.New("no active mapping version")
	ErrVersionNotFound      = errors.New("mapping version not found")
	ErrRequiredClaimMissing = errors.New("required claim missing")
	ErrClaimConflict        = errors.New("claim conflict")
	ErrInvalidRule          = errors.New("invalid rule")
	ErrStateRollback        = errors.New("state rollback rejected")
)

// ClaimRule maps one claim condition onto a local role or attribute.
type ClaimRule struct {
	ID        string
	ClaimPath string
	Op        string
	Match     []string
	Target    string
	Value     string
	Effect    string
}

// Identity is the local identity produced from one claim set.
type Identity struct {
	Subject string
	Roles   []string
	Attrs   map[string][]string
}

// MapperState is the portable form of all versions and session pins.
type MapperState struct {
	ActiveVersion int
	StagedVersion int
	Versions      map[int][]ClaimRule
	Pins          map[string]int
}

// ClaimMapper evaluates versioned claim rules and pins sessions to a version.
type ClaimMapper struct {
	clock func() time.Time
}

// NewClaimMapper builds an empty mapper driven by clock.
func NewClaimMapper(clock func() time.Time) *ClaimMapper {
	return &ClaimMapper{clock: clock}
}

// Apply evaluates the active rule set against one claim set.
func (m *ClaimMapper) Apply(claims map[string]any) (Identity, error) {
	return Identity{}, errNotImplemented
}

// Stage validates a rule set and stores it as the next version.
func (m *ClaimMapper) Stage(rules []ClaimRule) (int, error) {
	return 0, errNotImplemented
}

// Activate makes a staged version the active one.
func (m *ClaimMapper) Activate(version int) error {
	return errNotImplemented
}

// MapForSession evaluates claims with the version pinned to a session.
func (m *ClaimMapper) MapForSession(sessionID string, claims map[string]any) (Identity, error) {
	return Identity{}, errNotImplemented
}

// Pin fixes a session to the currently active mapping version.
func (m *ClaimMapper) Pin(sessionID string) int {
	return 0
}

// Snapshot captures the full mapper state.
func (m *ClaimMapper) Snapshot() (MapperState, error) {
	return MapperState{}, errNotImplemented
}

// Restore replaces the mapper state with a previously captured snapshot.
func (m *ClaimMapper) Restore(state MapperState) error {
	return errNotImplemented
}

// Version reports the active mapping version.
func (m *ClaimMapper) Version() int {
	return 0
}

// Rules returns the stored rule set of one version.
func (m *ClaimMapper) Rules(version int) ([]ClaimRule, error) {
	return nil, errNotImplemented
}
