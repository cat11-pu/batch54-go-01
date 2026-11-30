// Package task implements the spectator follow-target switcher used by the
// tournament observer client: attachment, cooldown and quota limited target
// switching, follow-chain visibility and fallback after a target leaves.
package task

import (
	"errors"
	"sync"
	"time"
)

// errNotImplemented marks behaviour that is still missing.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the follow-target switcher.
var (
	ErrInvalidTarget    = errors.New("target id is invalid")
	ErrTargetExists     = errors.New("target is already registered")
	ErrUnknownTarget    = errors.New("unknown target")
	ErrUnknownSpectator = errors.New("unknown spectator")
	ErrSelfFollow       = errors.New("cannot follow yourself")
	ErrCrossMatch       = errors.New("target belongs to another match")
	ErrTargetHidden     = errors.New("target is hidden")
	ErrTargetOffline    = errors.New("target has left the match")
	ErrFollowCycle      = errors.New("follow relation would create a cycle")
	ErrCooldown         = errors.New("switch is still cooling down")
	ErrSwitchLimit      = errors.New("switch quota is exhausted")
	ErrAlreadyAttached  = errors.New("spectator is already attached")
)

// SpectatorID identifies one observer watching a match.
type SpectatorID string

// MatchID identifies one running match.
type MatchID string

// TargetID identifies one observable participant.
type TargetID string

// Target is one participant the observer client may follow.
type Target struct {
	ID      TargetID
	Match   MatchID
	Hidden  bool
	Offline bool
}

// SwitcherConfig configures one follow-target switcher.
type SwitcherConfig struct {
	Cooldown    time.Duration
	MaxSwitches int
}

// SwitchResult reports one accepted target switch.
type SwitchResult struct {
	From      TargetID
	To        TargetID
	Remaining int
	At        time.Time
}

// FollowState is the read-only view of one spectator.
type FollowState struct {
	Spectator SpectatorID
	Match     MatchID
	Current   TargetID
	History   []TargetID
	Switches  int
}

type spectatorState struct {
	match        MatchID
	current      TargetID
	history      []TargetID
	switches     int
	cooldownTill time.Time
}

// FollowTarget tracks the current follow target of every spectator.
type FollowTarget struct {
	mu         sync.RWMutex
	cfg        SwitcherConfig
	targets    map[TargetID]Target
	spectators map[SpectatorID]*spectatorState
	edges      map[TargetID]TargetID
}

// NewFollowTarget builds an empty switcher with the given limits.
func NewFollowTarget(cfg SwitcherConfig) *FollowTarget {
	return &FollowTarget{
		cfg:        cfg,
		targets:    make(map[TargetID]Target),
		spectators: make(map[SpectatorID]*spectatorState),
		edges:      make(map[TargetID]TargetID),
	}
}

// RegisterTarget adds one observable participant.
func (f *FollowTarget) RegisterTarget(t Target) error {
	return errNotImplemented
}

// Targets lists the registered targets of one match in ascending order.
func (f *FollowTarget) Targets(matchID string) []TargetID {
	return nil
}

// TargetCount reports how many targets are registered.
func (f *FollowTarget) TargetCount() int {
	return 0
}

// Attach joins a spectator to a match and binds the initial target.
func (f *FollowTarget) Attach(spectatorID, matchID, targetID string) error {
	return errNotImplemented
}

// Switch moves one spectator to another target under cooldown and quota rules.
func (f *FollowTarget) Switch(spectatorID, targetID string, at time.Time) (SwitchResult, error) {
	return SwitchResult{}, errNotImplemented
}

// Follow links one participant to another for chain visibility.
func (f *FollowTarget) Follow(spectatorID, targetID string) error {
	return errNotImplemented
}

// Detach removes one spectator from the match.
func (f *FollowTarget) Detach(spectatorID string) error {
	return errNotImplemented
}

// Cooldown reports the next allowed switch time of one spectator.
func (f *FollowTarget) Cooldown(spectatorID string) (time.Time, bool) {
	return time.Time{}, false
}

// Visible reports whether the target is reachable through the follow chain.
func (f *FollowTarget) Visible(spectatorID, targetID string) bool {
	return false
}

// Depart marks a target as gone and rolls its watchers back.
func (f *FollowTarget) Depart(targetID string) int {
	return 0
}

// Current returns the current target of one spectator.
func (f *FollowTarget) Current(spectatorID string) (TargetID, bool) {
	return "", false
}

// Remaining returns the switch quota left for one spectator.
func (f *FollowTarget) Remaining(spectatorID string) int {
	return 0
}

// State returns a snapshot of one spectator.
func (f *FollowTarget) State(spectatorID string) (FollowState, bool) {
	return FollowState{}, false
}

// Followers lists the participants directly following one target.
func (f *FollowTarget) Followers(targetID string) []SpectatorID {
	return nil
}
