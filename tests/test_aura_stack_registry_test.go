package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-06"
)

type fixedClock struct {
	now time.Time
}

func (c *fixedClock) Now() time.Time { return c.now }

func (c *fixedClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func auraPolicies() map[string]impl.StackPolicy {
	return map[string]impl.StackPolicy{
		"haste": {Mode: impl.AuraModeRefresh, MaxStacks: 1, Priority: 1},
		"might": {Mode: impl.AuraModeStack, MaxStacks: 5, Priority: 2},
		"regen": {Mode: impl.AuraModeExtend, MaxStacks: 1, Priority: 1},
		"burn":  {Mode: impl.AuraModeIndependent, MaxStacks: 3, Priority: 1},
	}
}

func newAuraStack() (*impl.AuraStack, *fixedClock) {
	clock := &fixedClock{now: time.Unix(1700000000, 0).UTC()}
	return impl.NewAuraStack(auraPolicies(), 5, clock.Now), clock
}

func mustApply(t *testing.T, a *impl.AuraStack, target, aura, source string, stacks int, dur time.Duration) impl.ApplyResult {
	t.Helper()
	res, err := a.Apply(target, aura, source, stacks, dur)
	if err != nil {
		t.Fatalf("apply %s/%s from %s: %v", target, aura, source, err)
	}
	return res
}

func onlyLayer(t *testing.T, a *impl.AuraStack, target string) impl.LayerView {
	t.Helper()
	layers := a.Layers(target)
	if len(layers) != 1 {
		t.Fatalf("want exactly 1 layer on %q, got %d", target, len(layers))
	}
	return layers[0]
}

func TestSetPolicyRejectsUnknownMode(t *testing.T) {
	a, _ := newAuraStack()
	err := a.SetPolicy("haste", impl.StackPolicy{Mode: "merge", MaxStacks: 2, Priority: 1})
	if !errors.Is(err, impl.ErrInvalidPolicy) {
		t.Fatalf("want ErrInvalidPolicy, got %v", err)
	}
}

func TestSetPolicyRejectsNegativeMaxStacks(t *testing.T) {
	a, _ := newAuraStack()
	err := a.SetPolicy("might", impl.StackPolicy{Mode: impl.AuraModeStack, MaxStacks: -1, Priority: 1})
	if !errors.Is(err, impl.ErrInvalidPolicy) {
		t.Fatalf("want ErrInvalidPolicy, got %v", err)
	}
}

func TestApplyRejectsEmptyTarget(t *testing.T) {
	a, _ := newAuraStack()
	_, err := a.Apply("", "haste", "src-a", 1, 3*time.Second)
	if !errors.Is(err, impl.ErrInvalidTarget) {
		t.Fatalf("want ErrInvalidTarget, got %v", err)
	}
}

func TestApplyRejectsEmptySource(t *testing.T) {
	a, _ := newAuraStack()
	_, err := a.Apply("t1", "haste", "", 1, 3*time.Second)
	if !errors.Is(err, impl.ErrInvalidSource) {
		t.Fatalf("want ErrInvalidSource, got %v", err)
	}
}

func TestApplyRejectsZeroStacks(t *testing.T) {
	a, _ := newAuraStack()
	_, err := a.Apply("t1", "haste", "src-a", 0, 3*time.Second)
	if !errors.Is(err, impl.ErrInvalidStacks) {
		t.Fatalf("want ErrInvalidStacks, got %v", err)
	}
}

func TestApplyRejectsZeroDuration(t *testing.T) {
	a, _ := newAuraStack()
	_, err := a.Apply("t1", "haste", "src-a", 1, 0)
	if !errors.Is(err, impl.ErrInvalidDuration) {
		t.Fatalf("want ErrInvalidDuration, got %v", err)
	}
}

func TestApplyRejectsUnknownAuraPolicy(t *testing.T) {
	a, _ := newAuraStack()
	_, err := a.Apply("t1", "ghost", "src-a", 1, 3*time.Second)
	if !errors.Is(err, impl.ErrUnknownPolicy) {
		t.Fatalf("want ErrUnknownPolicy, got %v", err)
	}
}

func TestApplyRefreshRestartsDeadline(t *testing.T) {
	a, clock := newAuraStack()
	mustApply(t, a, "t1", "haste", "src-a", 1, 3*time.Second)
	clock.Advance(2 * time.Second)
	mustApply(t, a, "t1", "haste", "src-a", 1, 3*time.Second)
	if got := a.Stacks("t1", "haste"); got != 1 {
		t.Fatalf("refresh must keep single stack, got %d", got)
	}
	if got := onlyLayer(t, a, "t1").Remaining; got != 3*time.Second {
		t.Fatalf("refresh must restart duration, want 3s got %v", got)
	}
}

func TestApplyExtendAddsToRemaining(t *testing.T) {
	a, clock := newAuraStack()
	mustApply(t, a, "t1", "regen", "src-a", 1, 3*time.Second)
	clock.Advance(2 * time.Second)
	mustApply(t, a, "t1", "regen", "src-a", 1, 10*time.Second)
	if got := onlyLayer(t, a, "t1").Remaining; got != 11*time.Second {
		t.Fatalf("extend must add duration, want 11s got %v", got)
	}
}

func TestApplyStackAccumulates(t *testing.T) {
	a, clock := newAuraStack()
	res := mustApply(t, a, "t1", "might", "src-a", 2, 5*time.Second)
	if res.Accepted != 2 {
		t.Fatalf("want accepted 2, got %d", res.Accepted)
	}
	clock.Advance(1 * time.Second)
	res = mustApply(t, a, "t1", "might", "src-b", 2, 5*time.Second)
	if res.Accepted != 2 || res.Total != 4 {
		t.Fatalf("want accepted 2 total 4, got %+v", res)
	}
	if got := a.Stacks("t1", "might"); got != 4 {
		t.Fatalf("want 4 stacks, got %d", got)
	}
	if got := onlyLayer(t, a, "t1").Remaining; got != 5*time.Second {
		t.Fatalf("want remaining 5s, got %v", got)
	}
}

func TestStacksSeparatesTargets(t *testing.T) {
	a, _ := newAuraStack()
	mustApply(t, a, "t1", "might", "src-a", 1, 5*time.Second)
	mustApply(t, a, "t2", "might", "src-a", 2, 5*time.Second)
	if got := a.Stacks("t1", "might"); got != 1 {
		t.Fatalf("target t1 want 1 stack, got %d", got)
	}
	if got := a.Stacks("t2", "might"); got != 2 {
		t.Fatalf("target t2 want 2 stacks, got %d", got)
	}
}

func TestStacksSeparatesAuras(t *testing.T) {
	a, _ := newAuraStack()
	mustApply(t, a, "t1", "might", "src-a", 2, 5*time.Second)
	mustApply(t, a, "t1", "haste", "src-b", 1, 5*time.Second)
	if got := a.Stacks("t1", "might"); got != 2 {
		t.Fatalf("might want 2 stacks, got %d", got)
	}
	if got := a.Stacks("t1", "haste"); got != 1 {
		t.Fatalf("haste want 1 stack, got %d", got)
	}
}

func TestExpireRemovesDueLayer(t *testing.T) {
	a, clock := newAuraStack()
	mustApply(t, a, "t1", "might", "src-a", 1, 3*time.Second)
	clock.Advance(4 * time.Second)
	expired := a.Expire("t1", clock.Now())
	if len(expired) != 1 {
		t.Fatalf("want 1 expired layer, got %d", len(expired))
	}
	if expired[0].AuraID != "might" || expired[0].SourceID != "src-a" || expired[0].Stacks != 1 {
		t.Fatalf("unexpected expired entry: %+v", expired[0])
	}
	if got := a.Stacks("t1", "might"); got != 0 {
		t.Fatalf("expired layer must be removed, got %d stacks", got)
	}
}

func TestRemoveBySourceCountsLayers(t *testing.T) {
	a, _ := newAuraStack()
	mustApply(t, a, "t1", "haste", "src-x", 1, 5*time.Second)
	mustApply(t, a, "t1", "might", "src-x", 2, 5*time.Second)
	if got := a.RemoveBySource("t1", "src-x"); got != 2 {
		t.Fatalf("want 2 removed layers, got %d", got)
	}
	if got := len(a.Layers("t1")); got != 0 {
		t.Fatalf("want no layers left, got %d", got)
	}
}

func TestSnapshotRestoreKeepsLayers(t *testing.T) {
	a, clock := newAuraStack()
	mustApply(t, a, "t1", "might", "src-a", 2, 10*time.Second)
	state := a.Snapshot()
	b := impl.NewAuraStack(auraPolicies(), 5, clock.Now)
	if err := b.Restore(state); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := b.Stacks("t1", "might"); got != 2 {
		t.Fatalf("want 2 stacks after restore, got %d", got)
	}
	if got := onlyLayer(t, b, "t1").Remaining; got != 10*time.Second {
		t.Fatalf("want 10s remaining after restore, got %v", got)
	}
}
