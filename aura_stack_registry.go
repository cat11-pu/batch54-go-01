package task

import (
	"errors"
	"sync"
	"time"
)

const (
	AuraModeRefresh     = "refresh"
	AuraModeExtend      = "extend"
	AuraModeStack       = "stack"
	AuraModeIndependent = "independent"

	DefaultMaxLayers = 5
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidTarget   = errors.New("invalid target id")
	ErrInvalidAura     = errors.New("invalid aura id")
	ErrInvalidSource   = errors.New("invalid source id")
	ErrInvalidStacks   = errors.New("invalid stack count")
	ErrInvalidDuration = errors.New("invalid duration")
	ErrUnknownPolicy   = errors.New("unknown aura policy")
	ErrInvalidPolicy   = errors.New("invalid stack policy")
	ErrLayerNotFound   = errors.New("aura layer not found")
)

// StackPolicy describes how repeated applications of one aura are merged.
type StackPolicy struct {
	Mode      string
	MaxStacks int
	Priority  int
}

// ApplyResult reports how many stacks were accepted by one Apply call.
type ApplyResult struct {
	Accepted  int
	Total     int
	Replaced  bool
	ExpiresAt time.Time
}

// Expired is one layer removed by Expire.
type Expired struct {
	TargetID string
	AuraID   string
	SourceID string
	Stacks   int
}

// LayerView is the read-only view of one active aura layer.
type LayerView struct {
	TargetID  string
	AuraID    string
	SourceID  string
	Stacks    int
	Priority  int
	Remaining time.Duration
}

// AuraLayer is the persisted form of one active layer.
type AuraLayer struct {
	TargetID  string
	AuraID    string
	SourceID  string
	Stacks    int
	Priority  int
	ExpiresAt time.Time
}

// AuraState is the full snapshot of the registry.
type AuraState struct {
	Layers []AuraLayer
}

// AuraStack stores aura layers for targets and resolves stacking policy.
type AuraStack struct {
	mu        sync.Mutex
	policies  map[string]StackPolicy
	maxLayers int
	clock     func() time.Time
	layers    map[string]*AuraLayer
}

// NewAuraStack builds a registry with the given policies and global layer cap.
func NewAuraStack(policies map[string]StackPolicy, maxLayers int, clock func() time.Time) *AuraStack {
	copied := make(map[string]StackPolicy, len(policies))
	for id, p := range policies {
		copied[id] = p
	}
	if maxLayers <= 0 {
		maxLayers = DefaultMaxLayers
	}
	if clock == nil {
		clock = time.Now
	}
	return &AuraStack{
		policies:  copied,
		maxLayers: maxLayers,
		clock:     clock,
		layers:    make(map[string]*AuraLayer),
	}
}

// SetPolicy registers or replaces the stacking policy of an aura.
func (a *AuraStack) SetPolicy(auraID string, p StackPolicy) error { return errNotImplemented }

// Policy returns the registered stacking policy of an aura.
func (a *AuraStack) Policy(auraID string) StackPolicy { return StackPolicy{} }

// Apply adds stacks of an aura to a target.
func (a *AuraStack) Apply(targetID, auraID, sourceID string, stacks int, dur time.Duration) (ApplyResult, error) {
	return ApplyResult{}, errNotImplemented
}

// Refresh restarts the duration of an existing layer from the current time.
func (a *AuraStack) Refresh(targetID, auraID, sourceID string) error { return errNotImplemented }

// Expire removes layers whose deadline has passed and reports them.
func (a *AuraStack) Expire(targetID string, now time.Time) []Expired { return nil }

// Stacks returns the current stack count of an aura on a target.
func (a *AuraStack) Stacks(targetID, auraID string) int { return 0 }

// RemoveBySource removes every aura of one source on a target.
func (a *AuraStack) RemoveBySource(targetID, sourceID string) int { return 0 }

// Layers lists the active layers of a target in aura then source order.
func (a *AuraStack) Layers(targetID string) []LayerView { return nil }

// Sources lists the sources currently holding a layer of an aura on a target.
func (a *AuraStack) Sources(targetID, auraID string) []string { return nil }

// Snapshot returns a deep copy of the registry state.
func (a *AuraStack) Snapshot() AuraState { return AuraState{} }

// Restore replaces the registry state with a snapshot.
func (a *AuraStack) Restore(s AuraState) error { return errNotImplemented }
