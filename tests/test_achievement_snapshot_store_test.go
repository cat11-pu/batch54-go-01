package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-12"
)

var snapBase = time.Date(2026, 5, 4, 9, 30, 0, 0, time.UTC)

func newStore() *impl.ProgressSnapshot {
	return impl.NewProgressSnapshot("store-main")
}

func mustEnsure(t *testing.T, s *impl.ProgressSnapshot, playerID string) {
	t.Helper()
	if err := s.Ensure(playerID); err != nil {
		t.Fatalf("ensure %s: %v", playerID, err)
	}
}

func mustTake(t *testing.T, s *impl.ProgressSnapshot, playerID string, at time.Time) impl.SnapshotView {
	t.Helper()
	view, err := s.Take(playerID, at)
	if err != nil {
		t.Fatalf("take %s: %v", playerID, err)
	}
	return view
}

func TestEnsureIsIdempotent(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	mustEnsure(t, s, "p1")
	view := mustTake(t, s, "p1", snapBase)
	if view.SnapshotID == "" {
		t.Fatalf("want non-empty snapshot id")
	}
	if view.PlayerID != "p1" {
		t.Fatalf("want player p1, got %q", view.PlayerID)
	}
}

func TestTakeRejectsUnknownPlayer(t *testing.T) {
	s := newStore()
	if _, err := s.Take("ghost", snapBase); !errors.Is(err, impl.ErrUnknownPlayer) {
		t.Fatalf("want ErrUnknownPlayer, got %v", err)
	}
}

func TestTakeAssignsIncreasingVersions(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	first := mustTake(t, s, "p1", snapBase)
	second := mustTake(t, s, "p1", snapBase.Add(time.Minute))
	if first.Version != 1 || second.Version != 2 {
		t.Fatalf("want versions 1 and 2, got %d and %d", first.Version, second.Version)
	}
	if first.SnapshotID == second.SnapshotID {
		t.Fatalf("snapshot ids must differ, both %q", first.SnapshotID)
	}
}

func TestSnapshotViewReturnsCopy(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	if _, err := s.Increment("p1", "quest", 3); err != nil {
		t.Fatalf("increment: %v", err)
	}
	view := mustTake(t, s, "p1", snapBase)
	view.Counters["quest"] = 99
	view.Claimed["quest"] = true

	counters, err := s.Counters("p1")
	if err != nil {
		t.Fatalf("counters: %v", err)
	}
	if counters["quest"] != 3 {
		t.Fatalf("snapshot mutation leaked into store: got %d", counters["quest"])
	}
}

func TestIncrementAccumulatesCounter(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	first, err := s.Increment("p1", "raid", 3)
	if err != nil {
		t.Fatalf("first increment: %v", err)
	}
	second, err := s.Increment("p1", "raid", 4)
	if err != nil {
		t.Fatalf("second increment: %v", err)
	}
	if first != 3 || second != 7 {
		t.Fatalf("want 3 then 7, got %d then %d", first, second)
	}
}

func TestConcurrentTakeProducesUniqueVersions(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")

	const total = 16
	versions := make(chan uint64, total)
	ids := make(chan string, total)

	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			view, err := s.Take("p1", snapBase)
			if err != nil {
				return
			}
			versions <- view.Version
			ids <- view.SnapshotID
		}()
	}
	wg.Wait()
	close(versions)
	close(ids)

	seenVersions := make(map[uint64]bool, total)
	for v := range versions {
		if seenVersions[v] {
			t.Fatalf("duplicate version %d from concurrent take", v)
		}
		seenVersions[v] = true
	}
	seenIDs := make(map[string]bool, total)
	for id := range ids {
		if seenIDs[id] {
			t.Fatalf("duplicate snapshot id %q", id)
		}
		seenIDs[id] = true
	}
	if len(seenVersions) != total || len(seenIDs) != total {
		t.Fatalf("want %d snapshots, got %d versions and %d ids", total, len(seenVersions), len(seenIDs))
	}
}

func TestDiffOnlyChangedKeys(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	base := mustTake(t, s, "p1", snapBase)
	if _, err := s.Increment("p1", "a", 2); err != nil {
		t.Fatalf("increment a: %v", err)
	}
	if _, err := s.Increment("p1", "c", 5); err != nil {
		t.Fatalf("increment c: %v", err)
	}
	next := mustTake(t, s, "p1", snapBase.Add(time.Minute))

	diff, err := s.Diff(base.SnapshotID, next.SnapshotID)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if len(diff.Changes) != 2 {
		t.Fatalf("want 2 changes, got %+v", diff.Changes)
	}
	if diff.Changes[0].Key != "a" || diff.Changes[0].From != 0 || diff.Changes[0].To != 2 {
		t.Fatalf("unexpected change 0: %+v", diff.Changes[0])
	}
	if diff.Changes[1].Key != "c" || diff.Changes[1].From != 0 || diff.Changes[1].To != 5 {
		t.Fatalf("unexpected change 1: %+v", diff.Changes[1])
	}
}

func TestDiffOrdersChangesByKey(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	base := mustTake(t, s, "p1", snapBase)
	if _, err := s.Increment("p1", "zeta", 1); err != nil {
		t.Fatalf("increment zeta: %v", err)
	}
	if _, err := s.Increment("p1", "alpha", 1); err != nil {
		t.Fatalf("increment alpha: %v", err)
	}
	next := mustTake(t, s, "p1", snapBase.Add(time.Minute))

	diff, err := s.Diff(base.SnapshotID, next.SnapshotID)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if len(diff.Changes) != 2 {
		t.Fatalf("want 2 changes, got %+v", diff.Changes)
	}
	if diff.Changes[0].Key != "alpha" || diff.Changes[1].Key != "zeta" {
		t.Fatalf("changes not sorted by key: %+v", diff.Changes)
	}
}

func TestDiffRejectsUnknownSnapshot(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	base := mustTake(t, s, "p1", snapBase)
	if _, err := s.Diff("missing-snapshot", base.SnapshotID); !errors.Is(err, impl.ErrUnknownSnapshot) {
		t.Fatalf("want ErrUnknownSnapshot, got %v", err)
	}
}

func TestMergeAppliesDeltaToTarget(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	mustEnsure(t, s, "p2")

	base := mustTake(t, s, "p1", snapBase)
	if _, err := s.Increment("p1", "a", 5); err != nil {
		t.Fatalf("increment: %v", err)
	}
	next := mustTake(t, s, "p1", snapBase.Add(time.Minute))

	diff, err := s.Diff(base.SnapshotID, next.SnapshotID)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if diff.Version != 2 {
		t.Fatalf("want diff version 2, got %d", diff.Version)
	}
	if err := s.Merge("p2", diff); err != nil {
		t.Fatalf("merge: %v", err)
	}
	counters, err := s.Counters("p2")
	if err != nil {
		t.Fatalf("counters: %v", err)
	}
	if len(counters) != 1 || counters["a"] != 5 {
		t.Fatalf("want single counter a=5, got %+v", counters)
	}
	if got := s.Version("p2"); got != 2 {
		t.Fatalf("want version 2 after merge, got %d", got)
	}
}

func TestMergeRejectsUnknownPlayer(t *testing.T) {
	s := newStore()
	delta := impl.SnapshotDiff{
		BaseID:  "base",
		NextID:  "next",
		Version: 1,
		Changes: []impl.CounterChange{{Key: "a", From: 0, To: 1}},
	}
	if err := s.Merge("ghost", delta); !errors.Is(err, impl.ErrUnknownPlayer) {
		t.Fatalf("want ErrUnknownPlayer, got %v", err)
	}
}

func TestClaimRejectsSecondClaim(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	if err := s.Claim("p1", "first_clear"); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if err := s.Claim("p1", "first_clear"); !errors.Is(err, impl.ErrAlreadyClaimed) {
		t.Fatalf("want ErrAlreadyClaimed, got %v", err)
	}
}

func TestRestoreRollsBackCounters(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	if _, err := s.Increment("p1", "kill", 2); err != nil {
		t.Fatalf("increment: %v", err)
	}
	snap := mustTake(t, s, "p1", snapBase)
	if _, err := s.Increment("p1", "kill", 3); err != nil {
		t.Fatalf("second increment: %v", err)
	}
	if err := s.Restore("p1", snap.SnapshotID); err != nil {
		t.Fatalf("restore: %v", err)
	}
	counters, err := s.Counters("p1")
	if err != nil {
		t.Fatalf("counters: %v", err)
	}
	if counters["kill"] != 2 {
		t.Fatalf("want kill=2 after restore, got %d", counters["kill"])
	}
}

func TestRestoreRejectsUnknownSnapshot(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")
	if err := s.Restore("p1", "missing-snapshot"); !errors.Is(err, impl.ErrUnknownSnapshot) {
		t.Fatalf("want ErrUnknownSnapshot, got %v", err)
	}
}

func TestPruneKeepsNewestSnapshots(t *testing.T) {
	s := newStore()
	mustEnsure(t, s, "p1")

	ids := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		view := mustTake(t, s, "p1", snapBase.Add(time.Duration(i)*time.Minute))
		ids = append(ids, view.SnapshotID)
	}
	removed, err := s.Prune(2)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if removed != 3 {
		t.Fatalf("want 3 removed snapshots, got %d", removed)
	}
	left := s.SnapshotIDs("p1")
	if len(left) != 2 {
		t.Fatalf("want 2 remaining snapshots, got %v", left)
	}
	if left[0] != ids[3] || left[1] != ids[4] {
		t.Fatalf("want newest two %v, got %v", ids[3:], left)
	}
}
