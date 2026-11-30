package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-04"
)

var comboBase = time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC)

func newChainLink() *impl.ChainLink {
	return impl.NewChainLink(impl.ChainConfig{
		Window:       800 * time.Millisecond,
		RepeatLimits: map[string]int{"slash": 5},
	})
}

func seedChain(t *testing.T, c *impl.ChainLink) {
	t.Helper()
	for _, skill := range []string{"slash", "kick", "beam"} {
		if err := c.RegisterSkill(skill); err != nil {
			t.Fatalf("register skill %s: %v", skill, err)
		}
	}
	for _, edge := range [][2]string{{"slash", "kick"}, {"kick", "beam"}, {"slash", "slash"}} {
		if err := c.AddEdge(edge[0], edge[1]); err != nil {
			t.Fatalf("add edge %v: %v", edge, err)
		}
	}
	if err := c.RegisterActor("hero"); err != nil {
		t.Fatalf("register actor: %v", err)
	}
}

func TestRegisterActorDuplicate(t *testing.T) {
	c := newChainLink()
	if err := c.RegisterActor("hero"); err != nil {
		t.Fatalf("first register: %v", err)
	}
	if err := c.RegisterActor("hero"); !errors.Is(err, impl.ErrActorExists) {
		t.Fatalf("want ErrActorExists, got %v", err)
	}
}

func TestRegisterSkillDuplicate(t *testing.T) {
	c := newChainLink()
	if err := c.RegisterSkill("slash"); err != nil {
		t.Fatalf("first register: %v", err)
	}
	if err := c.RegisterSkill("slash"); !errors.Is(err, impl.ErrSkillExists) {
		t.Fatalf("want ErrSkillExists, got %v", err)
	}
}

func TestAddEdgeRejectsUnknownSkill(t *testing.T) {
	c := newChainLink()
	if err := c.RegisterSkill("slash"); err != nil {
		t.Fatalf("register skill: %v", err)
	}
	if err := c.AddEdge("slash", "ghost"); !errors.Is(err, impl.ErrUnknownSkill) {
		t.Fatalf("want ErrUnknownSkill, got %v", err)
	}
}

func TestPressUnknownActor(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("ghost", "slash", comboBase); !errors.Is(err, impl.ErrActorNotFound) {
		t.Fatalf("want ErrActorNotFound, got %v", err)
	}
}

func TestPressUnknownSkill(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("hero", "ghost", comboBase); !errors.Is(err, impl.ErrUnknownSkill) {
		t.Fatalf("want ErrUnknownSkill, got %v", err)
	}
}

func TestPressStartsChain(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	step, err := c.Press("hero", "slash", comboBase)
	if err != nil {
		t.Fatalf("press: %v", err)
	}
	if step.Depth != 1 || step.Score != 10 || step.SkillID != "slash" || step.ActorID != "hero" {
		t.Fatalf("unexpected first step: %+v", step)
	}
}

func TestPressFollowsDeclaredEdge(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("hero", "slash", comboBase); err != nil {
		t.Fatalf("first press: %v", err)
	}
	step, err := c.Press("hero", "kick", comboBase.Add(400*time.Millisecond))
	if err != nil {
		t.Fatalf("second press: %v", err)
	}
	if step.Depth != 2 || step.Score != 20 {
		t.Fatalf("unexpected second step: %+v", step)
	}
	if got := c.Depth("hero"); got != 2 {
		t.Fatalf("want depth 2, got %d", got)
	}
}

func TestPressRejectsUndeclaredEdge(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("hero", "slash", comboBase); err != nil {
		t.Fatalf("first press: %v", err)
	}
	if _, err := c.Press("hero", "beam", comboBase.Add(400*time.Millisecond)); !errors.Is(err, impl.ErrIllegalChain) {
		t.Fatalf("want ErrIllegalChain, got %v", err)
	}
	if got := c.Depth("hero"); got != 0 {
		t.Fatalf("want depth 0 after break, got %d", got)
	}
	if got := c.PeakDepth("hero"); got != 1 {
		t.Fatalf("want peak 1, got %d", got)
	}
}

func TestWindowExpiryResetsChain(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("hero", "slash", comboBase); err != nil {
		t.Fatalf("first press: %v", err)
	}
	if _, err := c.Press("hero", "kick", comboBase.Add(2*time.Second)); !errors.Is(err, impl.ErrWindowExpired) {
		t.Fatalf("want ErrWindowExpired, got %v", err)
	}
	if got := c.Depth("hero"); got != 0 {
		t.Fatalf("want depth 0, got %d", got)
	}
}

func TestAllowedReflectsEdges(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("hero", "slash", comboBase); err != nil {
		t.Fatalf("press: %v", err)
	}
	if !c.Allowed("hero", "kick") {
		t.Fatal("want kick allowed after slash")
	}
	if c.Allowed("hero", "beam") {
		t.Fatal("want beam not allowed after slash")
	}
	if !c.Allowed("hero", "slash") {
		t.Fatal("want slash allowed via self edge")
	}
	if c.Allowed("ghost", "slash") {
		t.Fatal("want unknown actor not allowed")
	}
}

func TestBreakResetsDepthKeepsPeak(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("hero", "slash", comboBase); err != nil {
		t.Fatalf("first press: %v", err)
	}
	if _, err := c.Press("hero", "kick", comboBase.Add(400*time.Millisecond)); err != nil {
		t.Fatalf("second press: %v", err)
	}
	res := c.Break("hero", "stun")
	if res.Depth != 2 || res.PeakDepth != 2 || res.Reason != "stun" {
		t.Fatalf("unexpected break result: %+v", res)
	}
	if got := c.Depth("hero"); got != 0 {
		t.Fatalf("want depth 0, got %d", got)
	}
	if got := c.PeakDepth("hero"); got != 2 {
		t.Fatalf("want peak 2, got %d", got)
	}
}

func TestSettleComputesScoreAndResets(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	presses := []struct {
		skill string
		at    time.Time
	}{{"slash", comboBase}, {"kick", comboBase.Add(400 * time.Millisecond)}, {"beam", comboBase.Add(800 * time.Millisecond)}}
	for _, p := range presses {
		if _, err := c.Press("hero", p.skill, p.at); err != nil {
			t.Fatalf("press %s: %v", p.skill, err)
		}
	}
	reward, err := c.Settle("hero")
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if reward.Steps != 3 || reward.PeakDepth != 3 || reward.Score != 60 {
		t.Fatalf("unexpected reward: %+v", reward)
	}
	if got := c.Depth("hero"); got != 0 {
		t.Fatalf("want depth 0 after settle, got %d", got)
	}
}

func TestSettleEmptyChain(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Settle("hero"); !errors.Is(err, impl.ErrEmptyChain) {
		t.Fatalf("want ErrEmptyChain, got %v", err)
	}
}

func TestReplayUnknownActor(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	events := []impl.InputEvent{{SkillID: "slash", At: comboBase}}
	if _, err := c.Replay("ghost", events); !errors.Is(err, impl.ErrActorNotFound) {
		t.Fatalf("want ErrActorNotFound, got %v", err)
	}
}

func TestRepeatedSkillWithinLimitDeepens(t *testing.T) {
	c := newChainLink()
	seedChain(t, c)
	if _, err := c.Press("hero", "slash", comboBase); err != nil {
		t.Fatalf("press 1: %v", err)
	}
	if _, err := c.Press("hero", "slash", comboBase.Add(300*time.Millisecond)); err != nil {
		t.Fatalf("press 2: %v", err)
	}
	step, err := c.Press("hero", "slash", comboBase.Add(600*time.Millisecond))
	if err != nil {
		t.Fatalf("press 3: %v", err)
	}
	if step.Depth != 3 {
		t.Fatalf("want depth 3, got %d", step.Depth)
	}
}
