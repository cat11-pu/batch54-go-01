package task

import (
	"errors"
	"sync"
)

var (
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
	statsMu sync.Mutex
	stats   ScopeStats
}

// NewAncestorScope returns a judge positioned at level.
func NewAncestorScope(level uint8) *AncestorScope {
	a := &AncestorScope{
		caps: make(map[uint32]bool),
	}
	if level <= 3 {
		a.scope = level
	}
	return a
}

// SetScope switches the scope level.
func (a *AncestorScope) SetScope(level uint8) error {
	if level > 3 {
		return ErrInvalidScope
	}
	a.mu.Lock()
	changed := a.scope != level
	a.scope = level
	a.mu.Unlock()
	if changed {
		a.statsMu.Lock()
		a.stats.ScopeChange++
		a.statsMu.Unlock()
	}
	return nil
}

// Scope reports the current scope level.
func (a *AncestorScope) Scope() uint8 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.scope
}

// Allowed decides whether tracer may attach to tracee using rel.
func (a *AncestorScope) Allowed(tracer, tracee uint32, rel Lineage) (bool, string) {
	a.mu.RLock()
	level := a.scope
	snapshot := a.lineage
	tracerCapable := a.caps[tracer]
	a.mu.RUnlock()

	switch level {
	case 0:
		a.recordVerdict(true)
		return true, "scope 0 allows all"
	case 3:
		a.recordVerdict(false)
		return false, "scope 3 denies all"
	}

	entries := rel.Entries
	if len(entries) == 0 {
		entries = snapshot.Entries
	}

	latestByPID, parentOf := buildIndexes(entries)

	tracerID, ok := latestByPID[tracer]
	if !ok {
		a.recordVerdict(false)
		return false, "unknown tracer"
	}
	traceeID, ok := latestByPID[tracee]
	if !ok {
		a.recordVerdict(false)
		return false, "unknown tracee"
	}

	ancestor := walksParentChain(parentOf, tracerID, traceeID)

	switch level {
	case 1:
		if ancestor {
			a.recordVerdict(true)
			return true, "scope 1 ancestor"
		}
		a.recordVerdict(false)
		return false, "scope 1 not ancestor"
	case 2:
		if !ancestor {
			a.recordVerdict(false)
			return false, "scope 2 not ancestor"
		}
		if tracerCapable {
			a.recordVerdict(true)
			return true, "scope 2 ancestor with CAP_SYS_PTRACE"
		}
		a.recordVerdict(false)
		return false, "scope 2 ancestor without CAP_SYS_PTRACE"
	}

	a.recordVerdict(false)
	return false, ErrInvalidScope.Error()
}

// SetCapable records whether pid holds CAP_SYS_PTRACE.
func (a *AncestorScope) SetCapable(pid uint32, has bool) error {
	if pid == 0 {
		return ErrUnknownPID
	}
	a.mu.Lock()
	if a.caps == nil {
		a.caps = make(map[uint32]bool)
	}
	a.caps[pid] = has
	a.mu.Unlock()
	return nil
}

// Capable reports the recorded capability bit of pid.
func (a *AncestorScope) Capable(pid uint32) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.caps[pid]
}

// Reload replaces the relationship snapshot atomically.
func (a *AncestorScope) Reload(r Lineage) error {
	if err := validateLineage(r); err != nil {
		return err
	}

	next := Lineage{Entries: make([]LineageEntry, len(r.Entries))}
	copy(next.Entries, r.Entries)

	a.mu.Lock()
	a.lineage = next
	a.mu.Unlock()

	a.statsMu.Lock()
	a.stats.Reloads++
	a.statsMu.Unlock()
	return nil
}

// Snapshot returns a deep copy of the current relationship snapshot.
func (a *AncestorScope) Snapshot() Lineage {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := Lineage{}
	if len(a.lineage.Entries) > 0 {
		out.Entries = append([]LineageEntry(nil), a.lineage.Entries...)
	}
	return out
}

// Stats returns a copy of the counters.
func (a *AncestorScope) Stats() ScopeStats {
	a.statsMu.Lock()
	defer a.statsMu.Unlock()
	return a.stats
}

// IsAncestor reports whether tracer is an ancestor of tracee in the current snapshot.
func (a *AncestorScope) IsAncestor(tracer, tracee ProcID) bool {
	a.mu.RLock()
	_, parentOf := buildIndexes(a.lineage.Entries)
	a.mu.RUnlock()
	return walksParentChain(parentOf, tracer, tracee)
}

// ResetStats zeroes the counters.
func (a *AncestorScope) ResetStats() {
	a.statsMu.Lock()
	a.stats = ScopeStats{}
	a.statsMu.Unlock()
}

// validateLineage checks identity uniqueness, zero pids and parent cycles
// without touching any live state.
func validateLineage(r Lineage) error {
	known := make(map[ProcID]bool, len(r.Entries))
	parentOf := make(map[ProcID]ProcID, len(r.Entries))
	for _, entry := range r.Entries {
		if entry.Self.PID == 0 {
			return ErrInvalidLineage
		}
		if known[entry.Self] {
			return ErrInvalidLineage
		}
		known[entry.Self] = true
		parentOf[entry.Self] = entry.Parent
	}

	for node := range parentOf {
		visited := make(map[ProcID]struct{})
		current := node
		for {
			if _, seen := visited[current]; seen {
				return ErrInvalidLineage
			}
			visited[current] = struct{}{}
			parent, ok := parentOf[current]
			if !ok || parent.PID == 0 {
				break
			}
			current = parent
		}
	}
	return nil
}

// buildIndexes maps each pid to its newest instance and each exact identity
// to its parent identity.
func buildIndexes(entries []LineageEntry) (map[uint32]ProcID, map[ProcID]ProcID) {
	latestByPID := make(map[uint32]ProcID, len(entries))
	parentOf := make(map[ProcID]ProcID, len(entries))
	for _, entry := range entries {
		previous, ok := latestByPID[entry.Self.PID]
		if !ok || entry.Self.StartTime > previous.StartTime {
			latestByPID[entry.Self.PID] = entry.Self
		}
		parentOf[entry.Self] = entry.Parent
	}
	return latestByPID, parentOf
}

// walksParentChain returns true when ancestor appears above descendant on
// the parent chain; a process is not its own ancestor.
func walksParentChain(parentOf map[ProcID]ProcID, ancestor, descendant ProcID) bool {
	visited := make(map[ProcID]struct{})
	current := descendant
	for {
		if _, seen := visited[current]; seen {
			return false
		}
		visited[current] = struct{}{}
		parent, ok := parentOf[current]
		if !ok || parent.PID == 0 {
			return false
		}
		if parent == ancestor {
			return true
		}
		current = parent
	}
}

func (a *AncestorScope) recordVerdict(allowed bool) {
	a.statsMu.Lock()
	if allowed {
		a.stats.Allowed++
	} else {
		a.stats.Denied++
	}
	a.statsMu.Unlock()
}
