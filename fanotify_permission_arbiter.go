package task

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
	ErrBadMask          = errors.New("mask not supported")
	ErrGroupExists      = errors.New("group already registered")
	ErrUnknownGroup     = errors.New("group not registered")
	ErrMaskNotPermitted = errors.New("event mask not permitted by group")
	ErrQueueFull        = errors.New("event queue full")
	ErrUnknownEvent     = errors.New("event not queued for group")
	ErrAlreadyDecided   = errors.New("event already decided")
	ErrExpired          = errors.New("event already expired")
	ErrNoPending        = errors.New("no pending events")
	ErrBadVerdict       = errors.New("verdict invalid")
	ErrBadEvent         = errors.New("event invalid")
)

// Permission masks a fanotify group may register for.
const (
	MaskOpenPerm   uint64 = 0x00010000
	MaskAccessPerm uint64 = 0x00020000
)

// QueueCapacity is the per-group ring buffer size.
const QueueCapacity = 256

// GroupID identifies one fanotify group.
type GroupID uint32

// EventID identifies one queued permission event.
type EventID uint64

// PermissionEvent is a single permission request awaiting a verdict.
type PermissionEvent struct {
	Mask   uint64
	Object string
	PID    int32
}

// Verdict is the decision attached to an event.
type Verdict uint8

const (
	VerdictNone Verdict = iota
	VerdictAllowed
	VerdictDenied
)

// PermissionArbiter queues permission events per group and turns responses
// into verdicts.
type PermissionArbiter struct {
	mu             sync.Mutex
	groups         map[GroupID]*groupState
	nextEventID    EventID
	defaultVerdict Verdict
	aggregate      map[string]map[GroupID]Verdict
	history        map[EventID]eventHistory
	notify         chan struct{}
}

type groupState struct {
	drainMu sync.Mutex
	mask    uint64
	queue   []*queuedEvent
	byID    map[EventID]*queuedEvent
}

type queuedEvent struct {
	id      EventID
	group   GroupID
	event   PermissionEvent
	verdict Verdict
	decided bool
	expired bool
}

type eventStatus uint8

const (
	eventDecided eventStatus = iota + 1
	eventExpired
)

type eventHistory struct {
	group  GroupID
	status eventStatus
}

// NewPermissionArbiter builds an empty arbiter.
func NewPermissionArbiter() *PermissionArbiter {
	a := &PermissionArbiter{}
	a.init()
	return a
}

// Register adds a group with the given permission mask.
func (a *PermissionArbiter) Register(g GroupID, mask uint64) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()

	if mask == 0 || mask&^(MaskOpenPerm|MaskAccessPerm) != 0 {
		return ErrBadMask
	}
	if _, ok := a.groups[g]; ok {
		return ErrGroupExists
	}
	a.groups[g] = &groupState{
		mask: mask,
		byID: make(map[EventID]*queuedEvent),
	}
	return nil
}

// Submit queues ev for group g.
func (a *PermissionArbiter) Submit(g GroupID, ev PermissionEvent) (EventID, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()

	gs, ok := a.groups[g]
	if !ok {
		return 0, ErrUnknownGroup
	}
	if ev.Mask&^gs.mask != 0 {
		return 0, ErrMaskNotPermitted
	}
	if ev.Object == "" {
		return 0, ErrBadEvent
	}
	if len(gs.queue) >= QueueCapacity {
		return 0, ErrQueueFull
	}

	a.nextEventID++
	rec := &queuedEvent{
		id:    a.nextEventID,
		group: g,
		event: ev,
	}
	gs.queue = append(gs.queue, rec)
	gs.byID[rec.id] = rec
	return rec.id, nil
}

// Respond records the decision for one queued event.
func (a *PermissionArbiter) Respond(g GroupID, id EventID, allow bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()

	gs, groupExists := a.groups[g]
	if groupExists {
		if rec, ok := gs.byID[id]; ok {
			if rec.expired {
				return ErrExpired
			}
			if rec.decided {
				return ErrAlreadyDecided
			}

			rec.decided = true
			if allow {
				rec.verdict = VerdictAllowed
			} else {
				rec.verdict = VerdictDenied
			}
			a.history[id] = eventHistory{group: g, status: eventDecided}
			a.recordVerdictLocked(rec.event.Object, g, rec.verdict)
			a.signalLocked()
			return nil
		}
	}

	if history, ok := a.history[id]; ok && history.group == g {
		if history.status == eventExpired {
			return ErrExpired
		}
		return ErrAlreadyDecided
	}
	if !groupExists {
		return ErrUnknownGroup
	}
	return ErrUnknownEvent
}

// Drain waits up to d and returns the verdicts of the queued events.
func (a *PermissionArbiter) Drain(g GroupID, d time.Duration) ([]Verdict, error) {
	a.mu.Lock()
	a.initLocked()
	gs, ok := a.groups[g]
	if !ok {
		a.mu.Unlock()
		return nil, ErrUnknownGroup
	}
	if len(gs.queue) == 0 {
		a.mu.Unlock()
		return nil, ErrNoPending
	}
	a.mu.Unlock()

	gs.drainMu.Lock()
	defer gs.drainMu.Unlock()

	deadline := time.Now().Add(d)

	a.mu.Lock()
	if a.groups[g] != gs {
		a.mu.Unlock()
		return nil, ErrUnknownGroup
	}
	if len(gs.queue) == 0 {
		a.mu.Unlock()
		return nil, ErrNoPending
	}
	a.mu.Unlock()

	for {
		a.mu.Lock()
		if a.groups[g] != gs {
			a.mu.Unlock()
			return nil, ErrUnknownGroup
		}
		count := len(gs.queue)
		if count == 0 {
			a.mu.Unlock()
			return nil, ErrNoPending
		}

		allDecided := true
		for i := 0; i < count; i++ {
			if !gs.queue[i].decided {
				allDecided = false
				break
			}
		}
		if allDecided {
			verdicts := a.finishDrainLocked(gs, count, false)
			a.mu.Unlock()
			return verdicts, nil
		}

		now := time.Now()
		if !now.Before(deadline) {
			verdicts := a.finishDrainLocked(gs, count, true)
			a.mu.Unlock()
			return verdicts, nil
		}
		wait := deadline.Sub(now)
		notify := a.notify
		a.mu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-notify:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// SetDefault chooses the verdict used when an event expires.
func (a *PermissionArbiter) SetDefault(v Verdict) error {
	if v != VerdictAllowed && v != VerdictDenied {
		return ErrBadVerdict
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()
	a.defaultVerdict = v
	return nil
}

// Pending reports how many events of g are queued and not yet drained.
func (a *PermissionArbiter) Pending(g GroupID) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()
	gs, ok := a.groups[g]
	if !ok {
		return 0
	}
	return len(gs.queue)
}

// Revoke drops the queue and registration of g.
func (a *PermissionArbiter) Revoke(g GroupID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()
	if _, ok := a.groups[g]; !ok {
		return ErrUnknownGroup
	}
	delete(a.groups, g)
	a.signalLocked()
	return nil
}

// Aggregate merges the recorded verdicts of one object across all groups.
func (a *PermissionArbiter) Aggregate(obj string) Verdict {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()

	byGroup, ok := a.aggregate[obj]
	if !ok || len(byGroup) == 0 {
		return VerdictNone
	}
	result := VerdictAllowed
	for _, verdict := range byGroup {
		if verdict == VerdictDenied {
			return VerdictDenied
		}
		if verdict != VerdictAllowed {
			result = VerdictNone
		}
	}
	return result
}

// Registered reports whether g is currently registered.
func (a *PermissionArbiter) Registered(g GroupID) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()
	_, ok := a.groups[g]
	return ok
}

// Groups returns the registered group ids in ascending order.
func (a *PermissionArbiter) Groups() []GroupID {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.initLocked()

	groups := make([]GroupID, 0, len(a.groups))
	for g := range a.groups {
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i] < groups[j]
	})
	return groups
}

func (a *PermissionArbiter) init() {
	a.groups = make(map[GroupID]*groupState)
	a.defaultVerdict = VerdictDenied
	a.aggregate = make(map[string]map[GroupID]Verdict)
	a.history = make(map[EventID]eventHistory)
	a.notify = make(chan struct{})
}

func (a *PermissionArbiter) initLocked() {
	if a.groups == nil {
		a.init()
	}
}

func (a *PermissionArbiter) signalLocked() {
	close(a.notify)
	a.notify = make(chan struct{})
}

func (a *PermissionArbiter) recordVerdictLocked(obj string, g GroupID, verdict Verdict) {
	byGroup, ok := a.aggregate[obj]
	if !ok {
		byGroup = make(map[GroupID]Verdict)
		a.aggregate[obj] = byGroup
	}
	if previous, exists := byGroup[g]; exists && previous == VerdictDenied {
		return
	}
	byGroup[g] = verdict
}

func (a *PermissionArbiter) finishDrainLocked(gs *groupState, count int, expire bool) []Verdict {
	verdicts := make([]Verdict, count)
	for i := 0; i < count; i++ {
		rec := gs.queue[i]
		if !rec.decided && expire {
			rec.decided = true
			rec.expired = true
			rec.verdict = a.defaultVerdict
			a.history[rec.id] = eventHistory{group: rec.group, status: eventExpired}
			a.recordVerdictLocked(rec.event.Object, rec.group, rec.verdict)
		}
		if _, ok := a.history[rec.id]; !ok {
			a.history[rec.id] = eventHistory{group: rec.group, status: eventDecided}
		}
		verdicts[i] = rec.verdict
		delete(gs.byID, rec.id)
	}

	if count == len(gs.queue) {
		gs.queue = nil
	} else {
		remaining := make([]*queuedEvent, len(gs.queue)-count)
		copy(remaining, gs.queue[count:])
		gs.queue = remaining
	}
	return verdicts
}
