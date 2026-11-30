package task

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-r1"
)

func newPsiGuard() *impl.PressureGuard {
	return impl.NewPressureGuard(impl.PressurePolicy{
		SomeHigh: 65,
		SomeLow:  40,
		FullHigh: 85,
		FullLow:  60,
		Cooldown: 30 * time.Second,
		Sources:  []string{"cgroup-memory", "node-exporter"},
	})
}

func psiSample(some, full float64) impl.PressureSample {
	return impl.PressureSample{Some: some, Full: full}
}

func TestObserveAcceptsWhitelistedSource(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(10, 5)); err != nil {
		t.Fatalf("observe whitelisted source: %v", err)
	}
	st := g.Stats()
	if st.Accepted != 1 || st.Rejected != 0 {
		t.Fatalf("want accepted=1 rejected=0, got %+v", st)
	}
}

func TestSomeLineEntersAboveAtThreshold(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(70, 10)); err != nil {
		t.Fatalf("observe above SomeHigh: %v", err)
	}
	if st := g.Stats(); st.Transitions != 1 {
		t.Fatalf("want 1 transition after crossing SomeHigh, got %d", st.Transitions)
	}
	if got := g.Decide(time.Now()); got != impl.ActionSoft {
		t.Fatalf("want ActionSoft, got %q", got)
	}
}

func TestSomeLineHoldsBetweenThresholds(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("node-exporter", psiSample(70, 10)); err != nil {
		t.Fatalf("observe above SomeHigh: %v", err)
	}
	if err := g.Observe("node-exporter", psiSample(50, 10)); err != nil {
		t.Fatalf("observe between SomeLow and SomeHigh: %v", err)
	}
	if st := g.Stats(); st.Transitions != 1 {
		t.Fatalf("want state to stay elevated with 1 transition, got %d", st.Transitions)
	}
	if got := g.Decide(time.Now()); got != impl.ActionSoft {
		t.Fatalf("want ActionSoft while elevated, got %q", got)
	}
}

func TestSomeLineReturnsNormalBelowLow(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("node-exporter", psiSample(70, 10)); err != nil {
		t.Fatalf("observe above SomeHigh: %v", err)
	}
	if err := g.Observe("node-exporter", psiSample(40, 10)); err != nil {
		t.Fatalf("observe at SomeLow: %v", err)
	}
	if st := g.Stats(); st.Transitions != 2 {
		t.Fatalf("want 2 transitions after dropping to SomeLow, got %d", st.Transitions)
	}
	if got := g.Decide(time.Now()); got != impl.ActionNone {
		t.Fatalf("want ActionNone after recovery, got %q", got)
	}
}

func TestFullLineHysteresisIndependent(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(10, 90)); err != nil {
		t.Fatalf("observe above FullHigh: %v", err)
	}
	if got := g.Decide(time.Now()); got != impl.ActionHard {
		t.Fatalf("want ActionHard, got %q", got)
	}
	if err := g.Observe("cgroup-memory", psiSample(10, 70)); err != nil {
		t.Fatalf("observe between FullLow and FullHigh: %v", err)
	}
	if got := g.Decide(time.Now()); got != impl.ActionHard {
		t.Fatalf("full line must stay elevated, got %q", got)
	}
	if st := g.Stats(); st.Transitions != 1 {
		t.Fatalf("want 1 transition on full line, got %d", st.Transitions)
	}
	if err := g.Observe("cgroup-memory", psiSample(10, 60)); err != nil {
		t.Fatalf("observe at FullLow: %v", err)
	}
	if got := g.Decide(time.Now()); got != impl.ActionNone {
		t.Fatalf("want ActionNone after full line recovery, got %q", got)
	}
}

func TestDecideSoftWhenOnlySomeAbove(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("node-exporter", psiSample(80, 20)); err != nil {
		t.Fatalf("observe: %v", err)
	}
	if got := g.Decide(time.Now()); got != impl.ActionSoft {
		t.Fatalf("want ActionSoft when only some line is elevated, got %q", got)
	}
}

func TestDecideHardWhenFullAbove(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(80, 90)); err != nil {
		t.Fatalf("observe: %v", err)
	}
	if got := g.Decide(time.Now()); got != impl.ActionHard {
		t.Fatalf("want ActionHard to win when both lines are elevated, got %q", got)
	}
}

func TestEnterRequiresEligibility(t *testing.T) {
	g := newPsiGuard()
	if err := g.Enter(time.Now()); !errors.Is(err, impl.ErrNotEligible) {
		t.Fatalf("want ErrNotEligible without elevated pressure, got %v", err)
	}
	if g.Active() {
		t.Fatal("guard must not become active after a rejected enter")
	}
}

func TestEnterActivatesAndCountsAction(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(70, 10)); err != nil {
		t.Fatalf("observe: %v", err)
	}
	now := time.Now()
	if err := g.Enter(now); err != nil {
		t.Fatalf("enter eligible reclaim: %v", err)
	}
	if !g.Active() {
		t.Fatal("want Active true after Enter")
	}
	if got := g.Decide(now.Add(time.Second)); got != impl.ActionNone {
		t.Fatalf("want ActionNone while reclaim is active, got %q", got)
	}
	if st := g.Stats(); st.Actions != 1 || !st.Active {
		t.Fatalf("want actions=1 active=true, got %+v", st)
	}
}

func TestExitRequiresActive(t *testing.T) {
	g := newPsiGuard()
	if err := g.Exit(time.Now()); !errors.Is(err, impl.ErrNotActive) {
		t.Fatalf("want ErrNotActive when no reclaim is running, got %v", err)
	}
}

func TestCooldownRemainingAfterExit(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(70, 10)); err != nil {
		t.Fatalf("observe: %v", err)
	}
	t0 := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	if err := g.Enter(t0); err != nil {
		t.Fatalf("enter: %v", err)
	}
	if err := g.Exit(t0.Add(2 * time.Second)); err != nil {
		t.Fatalf("exit: %v", err)
	}
	if got := g.CooldownRemaining(t0.Add(2 * time.Second)); got != 30*time.Second {
		t.Fatalf("want 30s remaining right after exit, got %v", got)
	}
	if got := g.CooldownRemaining(t0.Add(17 * time.Second)); got != 15*time.Second {
		t.Fatalf("want 15s remaining after 15s, got %v", got)
	}
	if got := g.CooldownRemaining(t0.Add(40 * time.Second)); got != 0 {
		t.Fatalf("want 0 remaining after cooldown, got %v", got)
	}
}

func TestSetThresholdValidation(t *testing.T) {
	g := newPsiGuard()
	if err := g.SetThreshold("memory", 50); !errors.Is(err, impl.ErrInvalidThreshold) {
		t.Fatalf("want ErrInvalidThreshold for unknown level, got %v", err)
	}
	if err := g.SetThreshold("some", 0); !errors.Is(err, impl.ErrInvalidThreshold) {
		t.Fatalf("want ErrInvalidThreshold for zero value, got %v", err)
	}
	if err := g.SetThreshold("some", 120); !errors.Is(err, impl.ErrInvalidThreshold) {
		t.Fatalf("want ErrInvalidThreshold for out-of-range value, got %v", err)
	}
	if err := g.SetThreshold("some_low", 70); !errors.Is(err, impl.ErrInvalidThreshold) {
		t.Fatalf("want ErrInvalidThreshold when low is not below high, got %v", err)
	}
	if err := g.SetThreshold("some", 50); err != nil {
		t.Fatalf("set some high to 50: %v", err)
	}
	if v, ok := g.Threshold("some"); !ok || v != 50 {
		t.Fatalf("want some=50, got %v ok=%v", v, ok)
	}
	if err := g.SetThreshold("some_low", 45); err != nil {
		t.Fatalf("set some low to 45: %v", err)
	}
	if v, ok := g.Threshold("some_low"); !ok || v != 45 {
		t.Fatalf("want some_low=45, got %v ok=%v", v, ok)
	}
	if _, ok := g.Threshold("bogus"); ok {
		t.Fatal("unknown level must not be reported as known")
	}
}

func TestSnapshotRestoreKeepsCooldownAndStats(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(70, 10)); err != nil {
		t.Fatalf("observe: %v", err)
	}
	t0 := time.Date(2026, 3, 2, 11, 0, 0, 0, time.UTC)
	if err := g.Enter(t0); err != nil {
		t.Fatalf("enter: %v", err)
	}
	if err := g.Exit(t0.Add(5 * time.Second)); err != nil {
		t.Fatalf("exit: %v", err)
	}
	snap, err := g.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(snap) == 0 {
		t.Fatal("snapshot must not be empty")
	}
	if !json.Valid(snap) {
		t.Fatalf("snapshot must be valid json: %q", snap)
	}
	h := newPsiGuard()
	if err := h.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if h.Stats() != g.Stats() {
		t.Fatalf("stats must survive restore: want %+v, got %+v", g.Stats(), h.Stats())
	}
	if h.Active() {
		t.Fatal("restored guard must not be active")
	}
	if got := h.CooldownRemaining(t0.Add(15 * time.Second)); got != 20*time.Second {
		t.Fatalf("cooldown must stay continuous across restore: want 20s, got %v", got)
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	g := newPsiGuard()
	if err := g.Restore([]byte(`{"some_state":`)); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("want ErrCorruptSnapshot for malformed json, got %v", err)
	}
}

func TestStatsCountersAccumulate(t *testing.T) {
	g := newPsiGuard()
	if err := g.Observe("cgroup-memory", psiSample(10, 5)); err != nil {
		t.Fatalf("observe normal: %v", err)
	}
	if err := g.Observe("node-exporter", psiSample(70, 10)); err != nil {
		t.Fatalf("observe elevated: %v", err)
	}
	if err := g.Observe("node-exporter", psiSample(50, 10)); err != nil {
		t.Fatalf("observe holding: %v", err)
	}
	if err := g.Enter(time.Now()); err != nil {
		t.Fatalf("enter: %v", err)
	}
	st := g.Stats()
	if st.Accepted != 3 || st.Transitions != 1 || st.Actions != 1 || !st.Active {
		t.Fatalf("want accepted=3 transitions=1 actions=1 active=true, got %+v", st)
	}
}
