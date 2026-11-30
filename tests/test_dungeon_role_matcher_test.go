package task

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-19"
)

func newMatcher() *impl.RoleMatcher {
	return impl.NewRoleMatcher(impl.MatchConfig{MaxGroups: 64})
}

func addDungeon(t *testing.T, m *impl.RoleMatcher, id string) {
	t.Helper()
	info := impl.DungeonInfo{
		ID:         id,
		MinILvl:    120,
		Quota:      impl.Quota{Tank: 1, Healer: 1, DPS: 2},
		LockPeriod: time.Hour,
	}
	if err := m.RegisterDungeon(info); err != nil {
		t.Fatalf("register dungeon %q: %v", id, err)
	}
}

func mustQueue(t *testing.T, m *impl.RoleMatcher, playerID, dungeonID string, role impl.Role, ilvl int) impl.QueueEntry {
	t.Helper()
	entry, err := m.Queue(playerID, dungeonID, role, ilvl)
	if err != nil {
		t.Fatalf("queue %q as %q: %v", playerID, role, err)
	}
	return entry
}

func TestQueueRejectsEmptyPlayer(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	_, err := m.Queue("", "crypt", impl.RoleTank, 150)
	if !errors.Is(err, impl.ErrInvalidPlayer) {
		t.Fatalf("want ErrInvalidPlayer, got %v", err)
	}
}

func TestQueueRejectsUnknownDungeon(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	_, err := m.Queue("p1", "nowhere", impl.RoleTank, 150)
	if !errors.Is(err, impl.ErrUnknownDungeon) {
		t.Fatalf("want ErrUnknownDungeon, got %v", err)
	}
}

func TestQueueRejectsInvalidRole(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	_, err := m.Queue("p1", "crypt", impl.Role("mage"), 150)
	if !errors.Is(err, impl.ErrInvalidRole) {
		t.Fatalf("want ErrInvalidRole, got %v", err)
	}
}

func TestQueueRejectsLowItemLevel(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	_, err := m.Queue("p1", "crypt", impl.RoleTank, 100)
	if !errors.Is(err, impl.ErrItemLevelTooLow) {
		t.Fatalf("want ErrItemLevelTooLow, got %v", err)
	}
	ok, reason := m.Eligible("p1", "crypt")
	if ok || reason != impl.ReasonLowILvl {
		t.Fatalf("want (false, %q), got (%v, %q)", impl.ReasonLowILvl, ok, reason)
	}
}

func TestQueueRejectsDuplicatePlayer(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	mustQueue(t, m, "p1", "crypt", impl.RoleTank, 150)
	_, err := m.Queue("p1", "crypt", impl.RoleDPS, 150)
	if !errors.Is(err, impl.ErrAlreadyQueued) {
		t.Fatalf("want ErrAlreadyQueued, got %v", err)
	}
	if got := len(m.Queued("crypt")); got != 1 {
		t.Fatalf("want 1 queued entry, got %d", got)
	}
}

func TestEligibleReportsOKThenQueued(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	ok, reason := m.Eligible("p1", "crypt")
	if !ok || reason != impl.ReasonOK {
		t.Fatalf("want (true, %q), got (%v, %q)", impl.ReasonOK, ok, reason)
	}
	mustQueue(t, m, "p1", "crypt", impl.RoleHealer, 150)
	ok, reason = m.Eligible("p1", "crypt")
	if ok || reason != impl.ReasonQueued {
		t.Fatalf("want (false, %q), got (%v, %q)", impl.ReasonQueued, ok, reason)
	}
}

func TestEligibleReportsLockReason(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	if err := m.Lock("p1", "crypt", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("lock: %v", err)
	}
	ok, reason := m.Eligible("p1", "crypt")
	if ok || reason != impl.ReasonLocked {
		t.Fatalf("want (false, %q), got (%v, %q)", impl.ReasonLocked, ok, reason)
	}
}

func TestFormFillsSlotsInQueueOrder(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	mustQueue(t, m, "p3", "crypt", impl.RoleDPS, 150)
	mustQueue(t, m, "p1", "crypt", impl.RoleTank, 150)
	mustQueue(t, m, "p2", "crypt", impl.RoleHealer, 150)
	mustQueue(t, m, "p4", "crypt", impl.RoleDPS, 150)
	g, err := m.Form("crypt")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	if g.GroupID == "" || g.DungeonID != "crypt" {
		t.Fatalf("unexpected group header: %+v", g)
	}
	want := []impl.RoleSlot{
		{Role: impl.RoleTank, PlayerID: "p1", ILvl: 150},
		{Role: impl.RoleHealer, PlayerID: "p2", ILvl: 150},
		{Role: impl.RoleDPS, PlayerID: "p3", ILvl: 150},
		{Role: impl.RoleDPS, PlayerID: "p4", ILvl: 150},
	}
	if !reflect.DeepEqual(g.Slots, want) {
		t.Fatalf("want %+v, got %+v", want, g.Slots)
	}
}

func TestFormRejectsIncompleteGroup(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	mustQueue(t, m, "p1", "crypt", impl.RoleTank, 150)
	_, err := m.Form("crypt")
	if !errors.Is(err, impl.ErrNoGroup) {
		t.Fatalf("want ErrNoGroup, got %v", err)
	}
	if got := len(m.Queued("crypt")); got != 1 {
		t.Fatalf("want queue preserved with 1 entry, got %d", got)
	}
}

func TestFormClaimsQueuedPlayers(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	mustQueue(t, m, "p1", "crypt", impl.RoleTank, 150)
	mustQueue(t, m, "p2", "crypt", impl.RoleHealer, 150)
	mustQueue(t, m, "p3", "crypt", impl.RoleDPS, 150)
	mustQueue(t, m, "p4", "crypt", impl.RoleDPS, 150)
	g, err := m.Form("crypt")
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	if got := len(m.Queued("crypt")); got != 0 {
		t.Fatalf("want empty queue, got %d", got)
	}
	got, ok := m.Group(g.GroupID)
	if !ok || len(got.Slots) != 4 {
		t.Fatalf("want stored group with 4 slots, got %+v ok=%v", got, ok)
	}
	if m.Pending("p1") {
		t.Fatalf("p1 must not be pending after being claimed")
	}
	ok, reason := m.Eligible("p1", "crypt")
	if ok || reason != impl.ReasonInGroup {
		t.Fatalf("want (false, %q), got (%v, %q)", impl.ReasonInGroup, ok, reason)
	}
}

func TestCancelRemovesQueuedPlayer(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	mustQueue(t, m, "p1", "crypt", impl.RoleTank, 150)
	if err := m.Cancel("p1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if got := len(m.Queued("crypt")); got != 0 {
		t.Fatalf("want empty queue after cancel, got %d", got)
	}
	ok, reason := m.Eligible("p1", "crypt")
	if !ok || reason != impl.ReasonOK {
		t.Fatalf("want (true, %q), got (%v, %q)", impl.ReasonOK, ok, reason)
	}
}

func TestCancelRejectsUnknownPlayer(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	if err := m.Cancel("ghost"); !errors.Is(err, impl.ErrNotQueued) {
		t.Fatalf("want ErrNotQueued, got %v", err)
	}
}

func TestLockRejectsPastDeadline(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	err := m.Lock("p1", "crypt", time.Now().Add(-time.Minute))
	if !errors.Is(err, impl.ErrInvalidLock) {
		t.Fatalf("want ErrInvalidLock, got %v", err)
	}
}

func TestBackfillRejectsUnknownGroup(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	err := m.Backfill("group-missing", "p1")
	if !errors.Is(err, impl.ErrUnknownGroup) {
		t.Fatalf("want ErrUnknownGroup, got %v", err)
	}
}

func TestConcurrentQueueSingleEntryPerPlayer(t *testing.T) {
	m := newMatcher()
	addDungeon(t, m, "crypt")
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = m.Queue("p1", "crypt", impl.RoleTank, 150)
		}(i)
	}
	wg.Wait()
	wins := 0
	duplicates := 0
	for _, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, impl.ErrAlreadyQueued):
			duplicates++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wins != 1 || duplicates != 7 {
		t.Fatalf("want 1 winner and 7 duplicates, got %d/%d", wins, duplicates)
	}
	if got := len(m.Queued("crypt")); got != 1 {
		t.Fatalf("want 1 queued entry, got %d", got)
	}
}
