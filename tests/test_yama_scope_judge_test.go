package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-11"
)

var (
	parentID = impl.ProcID{PID: 10, StartTime: 1}
	childID  = impl.ProcID{PID: 20, StartTime: 2}
	otherID  = impl.ProcID{PID: 30, StartTime: 3}
)

// parentRel holds a parent (10) and its child (20).
var parentRel = impl.Lineage{Entries: []impl.LineageEntry{
	{Self: childID, Parent: parentID},
	{Self: parentID},
}}

func TestSetScopeAcceptsValidLevels(t *testing.T) {
	a := impl.NewAncestorScope(1)
	if got := a.Scope(); got != 1 {
		t.Fatalf("initial scope = %d, want 1", got)
	}
	for _, level := range []uint8{0, 2, 3} {
		if err := a.SetScope(level); err != nil {
			t.Fatalf("SetScope(%d): %v", level, err)
		}
		if got := a.Scope(); got != level {
			t.Fatalf("scope = %d, want %d", got, level)
		}
	}
}

func TestSetScopeRejectsOutOfRange(t *testing.T) {
	a := impl.NewAncestorScope(2)
	if err := a.SetScope(4); !errors.Is(err, impl.ErrInvalidScope) {
		t.Fatalf("want ErrInvalidScope, got %v", err)
	}
	if got := a.Scope(); got != 2 {
		t.Fatalf("scope changed to %d after rejected SetScope", got)
	}
}

func TestScopeZeroAllowsUnrelated(t *testing.T) {
	a := impl.NewAncestorScope(0)
	ok, reason := a.Allowed(30, 20, parentRel)
	if !ok || reason != "scope 0 allows all" {
		t.Fatalf("want allow with scope 0, got ok=%v reason=%q", ok, reason)
	}
}

func TestScopeThreeDeniesAncestor(t *testing.T) {
	a := impl.NewAncestorScope(3)
	ok, reason := a.Allowed(10, 20, parentRel)
	if ok || reason != "scope 3 denies all" {
		t.Fatalf("want deny with scope 3, got ok=%v reason=%q", ok, reason)
	}
}

func TestScopeOneAllowsParentChild(t *testing.T) {
	a := impl.NewAncestorScope(1)
	ok, reason := a.Allowed(10, 20, parentRel)
	if !ok || reason != "scope 1 ancestor" {
		t.Fatalf("want parent allowed, got ok=%v reason=%q", ok, reason)
	}
}

func TestScopeOneDeniesChildParent(t *testing.T) {
	a := impl.NewAncestorScope(1)
	ok, reason := a.Allowed(20, 10, parentRel)
	if ok || reason != "scope 1 not ancestor" {
		t.Fatalf("want child denied, got ok=%v reason=%q", ok, reason)
	}
}

func TestScopeTwoDeniesAncestorWithoutCapability(t *testing.T) {
	a := impl.NewAncestorScope(2)
	ok, reason := a.Allowed(10, 20, parentRel)
	if ok || reason != "scope 2 ancestor without CAP_SYS_PTRACE" {
		t.Fatalf("want deny without capability, got ok=%v reason=%q", ok, reason)
	}
}

func TestScopeTwoAllowsCapableAncestor(t *testing.T) {
	a := impl.NewAncestorScope(2)
	if err := a.SetCapable(10, true); err != nil {
		t.Fatalf("SetCapable: %v", err)
	}
	if !a.Capable(10) {
		t.Fatalf("Capable(10) = false, want true")
	}
	ok, reason := a.Allowed(10, 20, parentRel)
	if !ok || reason != "scope 2 ancestor with CAP_SYS_PTRACE" {
		t.Fatalf("want allow with capability, got ok=%v reason=%q", ok, reason)
	}
}

func TestScopeTwoDeniesCapableNonAncestor(t *testing.T) {
	a := impl.NewAncestorScope(2)
	if err := a.SetCapable(30, true); err != nil {
		t.Fatalf("SetCapable: %v", err)
	}
	rel := impl.Lineage{Entries: []impl.LineageEntry{
		{Self: childID, Parent: parentID},
		{Self: parentID},
		{Self: otherID},
	}}
	ok, reason := a.Allowed(30, 20, rel)
	if ok || reason != "scope 2 not ancestor" {
		t.Fatalf("want deny for capable non ancestor, got ok=%v reason=%q", ok, reason)
	}
}

func TestAllowedUnknownTracer(t *testing.T) {
	a := impl.NewAncestorScope(1)
	ok, reason := a.Allowed(99, 20, parentRel)
	if ok || reason != "unknown tracer" {
		t.Fatalf("want unknown tracer denial, got ok=%v reason=%q", ok, reason)
	}
}

func TestIsAncestorWalksMultiLevelChain(t *testing.T) {
	a := impl.NewAncestorScope(1)
	rel := impl.Lineage{Entries: []impl.LineageEntry{
		{Self: otherID, Parent: childID},
		{Self: childID, Parent: parentID},
		{Self: parentID},
	}}
	if err := a.Reload(rel); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if !a.IsAncestor(parentID, otherID) {
		t.Fatalf("IsAncestor(grandparent, grandchild) = false, want true")
	}
	if a.IsAncestor(otherID, parentID) {
		t.Fatalf("IsAncestor(grandchild, grandparent) = true, want false")
	}
	if a.IsAncestor(parentID, parentID) {
		t.Fatalf("IsAncestor(self, self) = true, want false")
	}
}

func TestReloadRejectsDuplicateIdentity(t *testing.T) {
	a := impl.NewAncestorScope(1)
	bad := impl.Lineage{Entries: []impl.LineageEntry{
		{Self: parentID},
		{Self: parentID, Parent: childID},
	}}
	if err := a.Reload(bad); !errors.Is(err, impl.ErrInvalidLineage) {
		t.Fatalf("want ErrInvalidLineage, got %v", err)
	}
	if n := len(a.Snapshot().Entries); n != 0 {
		t.Fatalf("snapshot changed to %d entries after rejected reload", n)
	}
}

func TestReloadRejectsCycles(t *testing.T) {
	a := impl.NewAncestorScope(1)
	bad := impl.Lineage{Entries: []impl.LineageEntry{
		{Self: parentID, Parent: childID},
		{Self: childID, Parent: parentID},
	}}
	if err := a.Reload(bad); !errors.Is(err, impl.ErrInvalidLineage) {
		t.Fatalf("want ErrInvalidLineage for cycle, got %v", err)
	}
}

func TestSnapshotIsDeepCopy(t *testing.T) {
	a := impl.NewAncestorScope(1)
	if err := a.Reload(parentRel); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	snap := a.Snapshot()
	if len(snap.Entries) != 2 {
		t.Fatalf("snapshot has %d entries, want 2", len(snap.Entries))
	}
	snap.Entries[0].Self.PID = 777
	again := a.Snapshot()
	if again.Entries[0].Self.PID != 20 {
		t.Fatalf("internal state mutated through snapshot: pid=%d", again.Entries[0].Self.PID)
	}
}

func TestStatsCountsAndReset(t *testing.T) {
	a := impl.NewAncestorScope(1)
	if err := a.Reload(parentRel); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if ok, _ := a.Allowed(10, 20, parentRel); !ok {
		t.Fatalf("ancestor verdict should be allowed")
	}
	if ok, _ := a.Allowed(20, 10, parentRel); ok {
		t.Fatalf("descendant verdict should be denied")
	}
	st := a.Stats()
	if st.Allowed != 1 || st.Denied != 1 || st.Reloads != 1 {
		t.Fatalf("stats = %+v, want allowed=1 denied=1 reloads=1", st)
	}
	a.ResetStats()
	st = a.Stats()
	if st.Allowed != 0 || st.Denied != 0 || st.Reloads != 0 || st.ScopeChange != 0 {
		t.Fatalf("stats after reset = %+v, want all zero", st)
	}
}
