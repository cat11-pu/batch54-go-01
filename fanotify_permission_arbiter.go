package task

import (
	"errors"
	"time"
)

// errNotImplemented marks behaviour that is still to be provided.
var errNotImplemented = errors.New("not implemented")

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
type PermissionArbiter struct{}

// NewPermissionArbiter builds an empty arbiter.
func NewPermissionArbiter() *PermissionArbiter {
	return &PermissionArbiter{}
}

// Register adds a group with the given permission mask.
func (a *PermissionArbiter) Register(g GroupID, mask uint64) error {
	return errNotImplemented
}

// Submit queues ev for group g.
func (a *PermissionArbiter) Submit(g GroupID, ev PermissionEvent) (EventID, error) {
	return 0, errNotImplemented
}

// Respond records the decision for one queued event.
func (a *PermissionArbiter) Respond(g GroupID, id EventID, allow bool) error {
	return errNotImplemented
}

// Drain waits up to d and returns the verdicts of the queued events.
func (a *PermissionArbiter) Drain(g GroupID, d time.Duration) ([]Verdict, error) {
	return nil, errNotImplemented
}

// SetDefault chooses the verdict used when an event expires.
func (a *PermissionArbiter) SetDefault(v Verdict) error {
	return errNotImplemented
}

// Pending reports how many events of g are queued and not yet drained.
func (a *PermissionArbiter) Pending(g GroupID) int {
	return 0
}

// Revoke drops the queue and registration of g.
func (a *PermissionArbiter) Revoke(g GroupID) error {
	return errNotImplemented
}

// Aggregate merges the recorded verdicts of one object across all groups.
func (a *PermissionArbiter) Aggregate(obj string) Verdict {
	return VerdictNone
}

// Registered reports whether g is currently registered.
func (a *PermissionArbiter) Registered(g GroupID) bool {
	return false
}

// Groups returns the registered group ids in ascending order.
func (a *PermissionArbiter) Groups() []GroupID {
	return nil
}
