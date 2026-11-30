package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-24"
)

func validatorCfg() impl.ValidatorConfig {
	return impl.ValidatorConfig{FacingArc: 90, MaxPending: 16}
}

func newValidator() *impl.CommandVerdict {
	return impl.NewCommandVerdict(validatorCfg())
}

func mustActor(t *testing.T, c *impl.CommandVerdict, id string, hp, resource int, x, y float64) {
	t.Helper()
	if err := c.RegisterActor(id, hp, resource, impl.Vec2{X: x, Y: y}); err != nil {
		t.Fatalf("register actor %s: %v", id, err)
	}
}

func mustClock(t *testing.T, c *impl.CommandVerdict, at time.Time) {
	t.Helper()
	if err := c.SyncClock(at); err != nil {
		t.Fatalf("sync clock: %v", err)
	}
}

func shot(target impl.ActorID) impl.CombatCommand {
	return impl.CombatCommand{Skill: "shot", Cost: 10, Range: 5, Cooldown: 5 * time.Second, Target: target}
}

func mustSubmit(t *testing.T, c *impl.CommandVerdict, actor string, cmd impl.CombatCommand, seq uint64) impl.Verdict {
	t.Helper()
	v, err := c.Submit(actor, cmd, seq)
	if err != nil {
		t.Fatalf("submit %s seq %d: %v", cmd.Skill, seq, err)
	}
	return v
}

func TestSubmitReturnsOKVerdict(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	base := time.Date(2026, 4, 1, 21, 0, 0, 0, time.UTC)
	mustClock(t, c, base)

	v := mustSubmit(t, c, "a", shot("b"), 1)
	if !v.OK || v.Code != impl.CodeOK {
		t.Fatalf("verdict = %+v, want ok", v)
	}
	if v.ID == "" || v.Actor != "a" || v.Seq != 1 || v.Skill != "shot" {
		t.Fatalf("verdict = %+v, want id actor a seq 1 skill shot", v)
	}
	got, ok := c.VerdictOf(v.ID)
	if !ok || got.Seq != 1 || got.Skill != "shot" || !got.OK {
		t.Fatalf("verdict lookup = %+v ok=%v, want the issued verdict", got, ok)
	}
	st, err := c.Stats("a")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if st.Passed != 1 || st.Rejected != 0 {
		t.Fatalf("stats = %+v, want passed 1 rejected 0", st)
	}
}

func TestSubmitRejectsUnknownActor(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "b", 100, 0, 2, 0)
	mustClock(t, c, time.Unix(100, 0))
	if _, err := c.Submit("ghost", shot("b"), 1); !errors.Is(err, impl.ErrUnknownActor) {
		t.Fatalf("unknown actor: want ErrUnknownActor, got %v", err)
	}
	if _, ok := c.Resource("ghost"); ok {
		t.Fatalf("resource reported ok for an unknown actor")
	}
}

func TestSubmitRejectsUnknownTarget(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustClock(t, c, time.Unix(100, 0))
	if _, err := c.Submit("a", shot("nobody"), 1); !errors.Is(err, impl.ErrUnknownTarget) {
		t.Fatalf("unknown target: want ErrUnknownTarget, got %v", err)
	}
}

func TestSubmitRejectsDeadTarget(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	if err := c.SetAlive("b", false); err != nil {
		t.Fatalf("set alive: %v", err)
	}
	mustClock(t, c, time.Unix(100, 0))
	if _, err := c.Submit("a", shot("b"), 1); !errors.Is(err, impl.ErrTargetDead) {
		t.Fatalf("dead target: want ErrTargetDead, got %v", err)
	}
}

func TestSubmitRejectsOutOfRange(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 10, 0)
	mustClock(t, c, time.Unix(100, 0))
	cmd := shot("b")
	cmd.Range = 3
	if _, err := c.Submit("a", cmd, 1); !errors.Is(err, impl.ErrOutOfRange) {
		t.Fatalf("out of range: want ErrOutOfRange, got %v", err)
	}
}

func TestSubmitRejectsOutOfFacing(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 0, 5)
	mustClock(t, c, time.Unix(100, 0))
	if _, err := c.Submit("a", shot("b"), 1); !errors.Is(err, impl.ErrOutOfFacing) {
		t.Fatalf("out of facing: want ErrOutOfFacing, got %v", err)
	}
}

func TestSubmitRejectsInsufficientResource(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 50, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	mustClock(t, c, time.Unix(100, 0))
	cmd := shot("b")
	cmd.Cost = 120
	if _, err := c.Submit("a", cmd, 1); !errors.Is(err, impl.ErrInsufficientResource) {
		t.Fatalf("insufficient resource: want ErrInsufficientResource, got %v", err)
	}
}

func TestSubmitRejectsEmptySkill(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	mustClock(t, c, time.Unix(100, 0))
	cmd := shot("b")
	cmd.Skill = ""
	if _, err := c.Submit("a", cmd, 1); !errors.Is(err, impl.ErrBadCommand) {
		t.Fatalf("empty skill: want ErrBadCommand, got %v", err)
	}
}

func TestApplyDeductsResourceAndStartsCooldown(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	base := time.Date(2026, 4, 1, 21, 0, 0, 0, time.UTC)
	mustClock(t, c, base)
	v := mustSubmit(t, c, "a", shot("b"), 1)
	if err := c.Apply(v.ID, base); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, ok := c.Resource("a"); !ok || got != 90 {
		t.Fatalf("resource = %d ok=%v, want 90", got, ok)
	}
	until, ok := c.CooldownUntil("a", "shot")
	if !ok || !until.Equal(base.Add(5*time.Second)) {
		t.Fatalf("cooldown = %v ok=%v, want %v", until, ok, base.Add(5*time.Second))
	}
}

func TestApplyTwiceRejected(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	base := time.Date(2026, 4, 1, 21, 0, 0, 0, time.UTC)
	mustClock(t, c, base)
	v := mustSubmit(t, c, "a", shot("b"), 1)
	if err := c.Apply(v.ID, base); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if err := c.Apply(v.ID, base); !errors.Is(err, impl.ErrVerdictClosed) {
		t.Fatalf("second apply: want ErrVerdictClosed, got %v", err)
	}
}

func TestRejectClosesVerdict(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	mustClock(t, c, time.Unix(100, 0))
	v := mustSubmit(t, c, "a", shot("b"), 1)
	if err := c.Reject(v.ID, "server veto"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if err := c.Apply(v.ID, time.Unix(100, 0)); !errors.Is(err, impl.ErrVerdictClosed) {
		t.Fatalf("apply after reject: want ErrVerdictClosed, got %v", err)
	}
}

func TestCheckDoesNotConsume(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	mustClock(t, c, time.Unix(100, 0))
	v, err := c.Check("a", shot("b"))
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if !v.OK || v.Code != impl.CodeOK {
		t.Fatalf("check verdict = %+v, want ok", v)
	}
	if got, ok := c.Resource("a"); !ok || got != 100 {
		t.Fatalf("resource = %d ok=%v, want 100 after check", got, ok)
	}
	st, err := c.Stats("a")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if st.Passed != 0 || st.Rejected != 0 {
		t.Fatalf("stats = %+v, want no counters after check", st)
	}
	bad := shot("b")
	bad.Range = 1
	if _, err := c.Check("a", bad); !errors.Is(err, impl.ErrOutOfRange) {
		t.Fatalf("check out of range: want ErrOutOfRange, got %v", err)
	}
}

func TestReplayMatchesDryRun(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	mustClock(t, c, time.Unix(100, 0))
	first := shot("b")
	first.Cooldown = 0
	second := shot("b")
	second.Cooldown = 0
	second.Range = 1
	third := shot("b")
	third.Skill = "dash"
	third.Cooldown = 0

	got, err := c.Replay("a", []impl.CombatCommand{first, second, third})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("replay verdicts = %d, want 3", len(got))
	}
	if !got[0].OK || got[0].Code != impl.CodeOK {
		t.Fatalf("replay[0] = %+v, want ok", got[0])
	}
	if got[1].OK || got[1].Code != impl.CodeOutOfRange {
		t.Fatalf("replay[1] = %+v, want out of range", got[1])
	}
	if !got[2].OK || got[2].Code != impl.CodeOK {
		t.Fatalf("replay[2] = %+v, want ok", got[2])
	}
	st, err := c.Stats("a")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if st.Replayed != 3 || st.Passed != 0 {
		t.Fatalf("stats = %+v, want replayed 3 passed 0", st)
	}
}

func TestCooldownBlocksSecondCast(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	base := time.Date(2026, 4, 1, 21, 0, 0, 0, time.UTC)
	mustClock(t, c, base)
	v := mustSubmit(t, c, "a", shot("b"), 1)
	if err := c.Apply(v.ID, base); err != nil {
		t.Fatalf("apply: %v", err)
	}
	mustClock(t, c, base.Add(3*time.Second))
	if _, err := c.Submit("a", shot("b"), 2); !errors.Is(err, impl.ErrOnCooldown) {
		t.Fatalf("second cast: want ErrOnCooldown, got %v", err)
	}
}

func TestVerdictLookupAndStats(t *testing.T) {
	c := newValidator()
	mustActor(t, c, "a", 100, 100, 0, 0)
	mustActor(t, c, "b", 100, 0, 2, 0)
	mustClock(t, c, time.Unix(100, 0))
	one := mustSubmit(t, c, "a", shot("b"), 1)
	two := shot("b")
	two.Skill = "dash"
	two.Cost = 5
	second := mustSubmit(t, c, "a", two, 2)
	if one.ID == second.ID {
		t.Fatalf("two verdicts share the same id %q", one.ID)
	}
	if got, ok := c.VerdictOf(second.ID); !ok || got.Seq != 2 || got.Skill != "dash" {
		t.Fatalf("verdict = %+v ok=%v, want seq 2 skill dash", got, ok)
	}
	if _, ok := c.VerdictOf("missing"); ok {
		t.Fatalf("lookup of a missing verdict reported ok")
	}
	st, err := c.Stats("a")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if st.Passed != 2 || st.Rejected != 0 {
		t.Fatalf("stats = %+v, want passed 2", st)
	}
}
