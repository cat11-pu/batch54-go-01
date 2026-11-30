// Package task implements the spectator follow-target switcher used by the
// tournament observer client: attachment, cooldown and quota limited target
// switching, follow-chain visibility and fallback after a target leaves.
package task

import (
	"errors"
	"sort"
	"sync"
	"time"
)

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
	if t.ID == "" {
		return ErrInvalidTarget
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.targets[t.ID]; ok {
		return ErrTargetExists
	}
	f.targets[t.ID] = t
	return nil
}

// Targets lists the registered targets of one match in ascending order.
func (f *FollowTarget) Targets(matchID string) []TargetID {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out []TargetID
	for id, t := range f.targets {
		if t.Match == MatchID(matchID) {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// TargetCount reports how many targets are registered.
func (f *FollowTarget) TargetCount() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return len(f.targets)
}

// Attach joins a spectator to a match and binds the initial target.
func (f *FollowTarget) Attach(spectatorID, matchID, targetID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	sid := SpectatorID(spectatorID)
	if _, ok := f.spectators[sid]; ok {
		return ErrAlreadyAttached
	}
	t, ok := f.targets[TargetID(targetID)]
	if !ok {
		return ErrUnknownTarget
	}
	if spectatorID == targetID {
		return ErrSelfFollow
	}
	if t.Match != MatchID(matchID) {
		return ErrCrossMatch
	}
	if t.Hidden {
		return ErrTargetHidden
	}
	if t.Offline {
		return ErrTargetOffline
	}
	f.spectators[sid] = &spectatorState{
		match:   MatchID(matchID),
		current: t.ID,
		history: []TargetID{t.ID},
	}
	f.edges[TargetID(spectatorID)] = t.ID
	return nil
}

// Switch moves one spectator to another target under cooldown and quota rules.
func (f *FollowTarget) Switch(spectatorID, targetID string, at time.Time) (SwitchResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.spectators[SpectatorID(spectatorID)]
	if !ok {
		return SwitchResult{}, ErrUnknownSpectator
	}
	t, ok := f.targets[TargetID(targetID)]
	if !ok {
		return SwitchResult{}, ErrUnknownTarget
	}
	if t.Match != st.match {
		return SwitchResult{}, ErrCrossMatch
	}
	if st.current == t.ID {
		return SwitchResult{
			From:      st.current,
			To:        t.ID,
			Remaining: f.cfg.MaxSwitches - st.switches,
			At:        at,
		}, nil
	}
	if t.Hidden {
		return SwitchResult{}, ErrTargetHidden
	}
	if t.Offline {
		return SwitchResult{}, ErrTargetOffline
	}
	if !st.cooldownTill.IsZero() && at.Before(st.cooldownTill) {
		return SwitchResult{}, ErrCooldown
	}
	if st.switches >= f.cfg.MaxSwitches {
		return SwitchResult{}, ErrSwitchLimit
	}
	from := st.current
	st.current = t.ID
	st.history = append(st.history, t.ID)
	st.switches++
	st.cooldownTill = at.Add(f.cfg.Cooldown)
	f.edges[TargetID(spectatorID)] = t.ID
	return SwitchResult{
		From:      from,
		To:        t.ID,
		Remaining: f.cfg.MaxSwitches - st.switches,
		At:        at,
	}, nil
}

// Follow links one participant to another for chain visibility.
func (f *FollowTarget) Follow(spectatorID, targetID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	from := TargetID(spectatorID)
	st, isSpectator := f.spectators[SpectatorID(spectatorID)]
	fromTarget, isTarget := f.targets[from]
	if !isSpectator && !isTarget {
		return ErrUnknownSpectator
	}
	t, ok := f.targets[TargetID(targetID)]
	if !ok {
		return ErrUnknownTarget
	}
	if spectatorID == targetID {
		return ErrSelfFollow
	}
	fromMatch := fromTarget.Match
	if isSpectator {
		fromMatch = st.match
	}
	if t.Match != fromMatch {
		return ErrCrossMatch
	}
	if t.Hidden {
		return ErrTargetHidden
	}
	if t.Offline {
		return ErrTargetOffline
	}
	if cur, ok := f.edges[from]; ok && cur == t.ID {
		return nil
	}
	visited := make(map[TargetID]bool)
	for node := t.ID; ; {
		if node == from {
			return ErrFollowCycle
		}
		if visited[node] {
			break
		}
		visited[node] = true
		next, ok := f.edges[node]
		if !ok {
			break
		}
		node = next
	}
	f.edges[from] = t.ID
	if isSpectator {
		st.current = t.ID
		st.history = append(st.history, t.ID)
	}
	return nil
}

// Detach removes one spectator from the match.
func (f *FollowTarget) Detach(spectatorID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	sid := SpectatorID(spectatorID)
	if _, ok := f.spectators[sid]; !ok {
		return ErrUnknownSpectator
	}
	delete(f.spectators, sid)
	delete(f.edges, TargetID(spectatorID))
	return nil
}

// Cooldown reports the next allowed switch time of one spectator.
func (f *FollowTarget) Cooldown(spectatorID string) (time.Time, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	st, ok := f.spectators[SpectatorID(spectatorID)]
	if !ok || st.cooldownTill.IsZero() {
		return time.Time{}, false
	}
	return st.cooldownTill, true
}

// Visible reports whether the target is reachable through the follow chain.
func (f *FollowTarget) Visible(spectatorID, targetID string) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	t, ok := f.targets[TargetID(targetID)]
	if !ok || t.Hidden || t.Offline {
		return false
	}
	st, ok := f.spectators[SpectatorID(spectatorID)]
	if !ok || st.current == "" {
		return false
	}
	visited := make(map[TargetID]bool)
	for node := st.current; node != ""; {
		if node == t.ID {
			return true
		}
		if visited[node] {
			return false
		}
		visited[node] = true
		next, ok := f.edges[node]
		if !ok {
			return false
		}
		node = next
	}
	return false
}

// Depart marks a target as gone and rolls its watchers back.
func (f *FollowTarget) Depart(targetID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	tid := TargetID(targetID)
	t, ok := f.targets[tid]
	if !ok {
		return 0
	}
	t.Offline = true
	f.targets[tid] = t
	rolled := 0
	for sid, st := range f.spectators {
		if st.current != tid {
			continue
		}
		rolled++
		fallback := TargetID("")
		for i := len(st.history) - 1; i >= 0; i-- {
			h := st.history[i]
			ht, ok := f.targets[h]
			if !ok || ht.Hidden || ht.Offline || ht.Match != st.match {
				continue
			}
			fallback = h
			break
		}
		st.current = fallback
		if fallback == "" {
			delete(f.edges, TargetID(sid))
		} else {
			f.edges[TargetID(sid)] = fallback
		}
	}
	return rolled
}

// Current returns the current target of one spectator.
func (f *FollowTarget) Current(spectatorID string) (TargetID, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	st, ok := f.spectators[SpectatorID(spectatorID)]
	if !ok || st.current == "" {
		return "", false
	}
	return st.current, true
}

// Remaining returns the switch quota left for one spectator.
func (f *FollowTarget) Remaining(spectatorID string) int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	st, ok := f.spectators[SpectatorID(spectatorID)]
	if !ok {
		return 0
	}
	return f.cfg.MaxSwitches - st.switches
}

// State returns a snapshot of one spectator.
func (f *FollowTarget) State(spectatorID string) (FollowState, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	st, ok := f.spectators[SpectatorID(spectatorID)]
	if !ok {
		return FollowState{}, false
	}
	history := make([]TargetID, len(st.history))
	copy(history, st.history)
	return FollowState{
		Spectator: SpectatorID(spectatorID),
		Match:     st.match,
		Current:   st.current,
		History:   history,
		Switches:  st.switches,
	}, true
}

// Followers lists the participants directly following one target.
func (f *FollowTarget) Followers(targetID string) []SpectatorID {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var out []SpectatorID
	for from, to := range f.edges {
		if to == TargetID(targetID) {
			out = append(out, SpectatorID(from))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
