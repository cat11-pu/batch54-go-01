package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidScope   = errors.New("invalid scope level")
	ErrInvalidLineage = errors.New("invalid lineage")
	ErrUnknownPID     = errors.New("unknown process")
)

// ProcID identifies one process instance by pid and kernel start time.
type ProcID struct {
	PID       uint32
	StartTime uint64
}

// LineageEntry links one process instance to its parent instance.
type LineageEntry struct {
	Self   ProcID
	Parent ProcID
}

// Lineage is a snapshot of parent relationships ordered as loaded.
type Lineage struct {
	Entries []LineageEntry
}

// ScopeStats counts verdicts and state transitions since the last reset.
type ScopeStats struct {
	Allowed     uint64
	Denied      uint64
	Reloads     uint64
	ScopeChange uint64
}

// AncestorScope decides ptrace attachment under a Yama scope level.
type AncestorScope struct {
	mu      sync.RWMutex
	scope   uint8
	lineage Lineage
	caps    map[uint32]bool
	stats   ScopeStats
}

// NewAncestorScope returns a judge positioned at level.
func NewAncestorScope(level uint8) *AncestorScope {
	return &AncestorScope{}
}

// SetScope switches the scope level.
func (a *AncestorScope) SetScope(level uint8) error { return errNotImplemented }

// Scope reports the current scope level.
func (a *AncestorScope) Scope() uint8 { return 0 }

// Allowed decides whether tracer may attach to tracee using rel.
func (a *AncestorScope) Allowed(tracer, tracee uint32, rel Lineage) (bool, string) {
	return false, ""
}

// SetCapable records whether pid holds CAP_SYS_PTRACE.
func (a *AncestorScope) SetCapable(pid uint32, has bool) error { return errNotImplemented }

// Capable reports the recorded capability bit of pid.
func (a *AncestorScope) Capable(pid uint32) bool { return false }

// Reload replaces the relationship snapshot atomically.
func (a *AncestorScope) Reload(r Lineage) error { return errNotImplemented }

// Snapshot returns a deep copy of the current relationship snapshot.
func (a *AncestorScope) Snapshot() Lineage { return Lineage{} }

// Stats returns a copy of the counters.
func (a *AncestorScope) Stats() ScopeStats { return ScopeStats{} }

// IsAncestor reports whether tracer is an ancestor of tracee in the current snapshot.
func (a *AncestorScope) IsAncestor(tracer, tracee ProcID) bool { return false }

// ResetStats zeroes the counters.
func (a *AncestorScope) ResetStats() {}
