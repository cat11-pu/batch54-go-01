package task

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-21"
)

func switcherCfg() impl.SwitcherConfig {
	return impl.SwitcherConfig{Cooldown: 2 * time.Second, MaxSwitches: 3}
}

func mustRegister(t *testing.T, f *impl.FollowTarget, id, match string) {
	t.Helper()
	if err := f.RegisterTarget(impl.Target{ID: impl.TargetID(id), Match: impl.MatchID(match)}); err != nil {
		t.Fatalf("register %s/%s: %v", id, match, err)
	}
}

func mustAttach(t *testing.T, f *impl.FollowTarget, spectator, match, target string) {
	t.Helper()
	if err := f.Attach(spectator, match, target); err != nil {
		t.Fatalf("attach %s -> %s: %v", spectator, target, err)
	}
}

func TestRegisterTargetRejectsInvalidAndDuplicate(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	if err := f.RegisterTarget(impl.Target{ID: "", Match: "m1"}); !errors.Is(err, impl.ErrInvalidTarget) {
		t.Fatalf("empty target: want ErrInvalidTarget, got %v", err)
	}
	mustRegister(t, f, "t1", "m1")
	if err := f.RegisterTarget(impl.Target{ID: "t1", Match: "m1"}); !errors.Is(err, impl.ErrTargetExists) {
		t.Fatalf("duplicate target: want ErrTargetExists, got %v", err)
	}
	if got := f.TargetCount(); got != 1 {
		t.Fatalf("target count = %d, want 1", got)
	}
}

func TestTargetsFiltersByMatchSorted(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t2", "m1")
	mustRegister(t, f, "t1", "m1")
	mustRegister(t, f, "t3", "m1")
	mustRegister(t, f, "t9", "m2")

	got := f.Targets("m1")
	want := []impl.TargetID{"t1", "t2", "t3"}
	if len(got) != len(want) {
		t.Fatalf("targets m1 = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("targets m1 = %v, want %v", got, want)
		}
	}
	if other := f.Targets("m2"); len(other) != 1 || other[0] != "t9" {
		t.Fatalf("targets m2 = %v, want [t9]", other)
	}
	if none := f.Targets("m0"); len(none) != 0 {
		t.Fatalf("targets m0 = %v, want empty", none)
	}
	if got := f.TargetCount(); got != 4 {
		t.Fatalf("target count = %d, want 4", got)
	}
}

func TestAttachSetsCurrentTarget(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	mustRegister(t, f, "t2", "m1")
	mustAttach(t, f, "s1", "m1", "t1")

	cur, ok := f.Current("s1")
	if !ok || cur != "t1" {
		t.Fatalf("current = %q ok=%v, want t1", cur, ok)
	}
	if !f.Visible("s1", "t1") {
		t.Fatalf("target t1 is not visible from s1")
	}
	if f.Visible("s1", "t2") {
		t.Fatalf("target t2 is visible although nobody follows it")
	}
	fol := f.Followers("t1")
	if len(fol) != 1 || fol[0] != "s1" {
		t.Fatalf("followers of t1 = %v, want [s1]", fol)
	}
	st, ok := f.State("s1")
	if !ok || st.Match != "m1" || st.Current != "t1" || st.Switches != 0 {
		t.Fatalf("state = %+v ok=%v, want match m1 current t1 switches 0", st, ok)
	}
	if len(st.History) != 1 || st.History[0] != "t1" {
		t.Fatalf("history = %v, want [t1]", st.History)
	}
	if got := f.Remaining("s1"); got != 3 {
		t.Fatalf("remaining = %d, want 3", got)
	}
}

func TestAttachRejectsCrossMatchTarget(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	mustRegister(t, f, "t2", "m2")
	if err := f.Attach("s1", "m1", "t2"); !errors.Is(err, impl.ErrCrossMatch) {
		t.Fatalf("cross match: want ErrCrossMatch, got %v", err)
	}
	if _, ok := f.Current("s1"); ok {
		t.Fatalf("spectator was attached by a rejected call")
	}
}

func TestAttachRejectsHiddenTarget(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	if err := f.RegisterTarget(impl.Target{ID: "t1", Match: "m1", Hidden: true}); err != nil {
		t.Fatalf("register hidden target: %v", err)
	}
	if err := f.Attach("s1", "m1", "t1"); !errors.Is(err, impl.ErrTargetHidden) {
		t.Fatalf("hidden target: want ErrTargetHidden, got %v", err)
	}
	if _, ok := f.Current("s1"); ok {
		t.Fatalf("spectator was attached to a hidden target")
	}
}

func TestAttachRejectsSelfFollow(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "s1", "m1")
	if err := f.Attach("s1", "m1", "s1"); !errors.Is(err, impl.ErrSelfFollow) {
		t.Fatalf("self follow: want ErrSelfFollow, got %v", err)
	}
	if _, ok := f.Current("s1"); ok {
		t.Fatalf("spectator was attached by a self follow")
	}
}

func TestSwitchMovesTargetAndConsumesQuota(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	mustRegister(t, f, "t2", "m1")
	mustAttach(t, f, "s1", "m1", "t1")

	base := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	res, err := f.Switch("s1", "t2", base)
	if err != nil {
		t.Fatalf("switch: %v", err)
	}
	if res.From != "t1" || res.To != "t2" || res.Remaining != 2 || !res.At.Equal(base) {
		t.Fatalf("result = %+v, want t1->t2 remaining 2 at %v", res, base)
	}
	if cur, _ := f.Current("s1"); cur != "t2" {
		t.Fatalf("current = %q, want t2", cur)
	}
	until, active := f.Cooldown("s1")
	if !active || !until.Equal(base.Add(2*time.Second)) {
		t.Fatalf("cooldown = %v active=%v, want %v", until, active, base.Add(2*time.Second))
	}
	st, _ := f.State("s1")
	if st.Switches != 1 || len(st.History) != 2 || st.History[0] != "t1" || st.History[1] != "t2" {
		t.Fatalf("state = %+v, want one switch and history [t1 t2]", st)
	}
	if f.Visible("s1", "t1") {
		t.Fatalf("previous target is still visible after the switch")
	}
}

func TestSwitchToCurrentTargetIsIdempotent(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	mustAttach(t, f, "s1", "m1", "t1")

	base := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	res, err := f.Switch("s1", "t1", base)
	if err != nil {
		t.Fatalf("switch to current: %v", err)
	}
	if res.From != "t1" || res.To != "t1" || res.Remaining != 3 {
		t.Fatalf("result = %+v, want t1->t1 remaining 3", res)
	}
	if _, active := f.Cooldown("s1"); active {
		t.Fatalf("an idempotent switch started a cooldown")
	}
	st, _ := f.State("s1")
	if st.Switches != 0 || len(st.History) != 1 {
		t.Fatalf("state = %+v, want no switch and a single history entry", st)
	}
}

func TestSwitchRejectsUnknownSpectator(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	base := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	if _, err := f.Switch("ghost", "t1", base); !errors.Is(err, impl.ErrUnknownSpectator) {
		t.Fatalf("unknown spectator: want ErrUnknownSpectator, got %v", err)
	}
	if got := f.TargetCount(); got != 1 {
		t.Fatalf("target count = %d, want 1", got)
	}
}

func TestSwitchRejectsUnknownTarget(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	mustAttach(t, f, "s1", "m1", "t1")
	base := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	if _, err := f.Switch("s1", "t9", base); !errors.Is(err, impl.ErrUnknownTarget) {
		t.Fatalf("unknown target: want ErrUnknownTarget, got %v", err)
	}
	if cur, _ := f.Current("s1"); cur != "t1" {
		t.Fatalf("current = %q, want t1 to stay selected", cur)
	}
	if _, active := f.Cooldown("s1"); active {
		t.Fatalf("a rejected switch started a cooldown")
	}
}

func TestSwitchRejectsHiddenAndOfflineTargets(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	if err := f.RegisterTarget(impl.Target{ID: "t2", Match: "m1", Hidden: true}); err != nil {
		t.Fatalf("register hidden target: %v", err)
	}
	if err := f.RegisterTarget(impl.Target{ID: "t3", Match: "m1", Offline: true}); err != nil {
		t.Fatalf("register offline target: %v", err)
	}
	mustAttach(t, f, "s1", "m1", "t1")
	base := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	if _, err := f.Switch("s1", "t2", base); !errors.Is(err, impl.ErrTargetHidden) {
		t.Fatalf("hidden target: want ErrTargetHidden, got %v", err)
	}
	if _, err := f.Switch("s1", "t3", base); !errors.Is(err, impl.ErrTargetOffline) {
		t.Fatalf("offline target: want ErrTargetOffline, got %v", err)
	}
	if cur, _ := f.Current("s1"); cur != "t1" {
		t.Fatalf("current = %q, want t1 to stay selected", cur)
	}
}

func TestFollowBuildsVisibilityChain(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	for _, id := range []string{"t1", "t2", "t3", "t4"} {
		mustRegister(t, f, id, "m1")
	}
	mustAttach(t, f, "s1", "m1", "t1")
	if err := f.Follow("t1", "t2"); err != nil {
		t.Fatalf("follow t1->t2: %v", err)
	}
	if err := f.Follow("t2", "t3"); err != nil {
		t.Fatalf("follow t2->t3: %v", err)
	}
	if err := f.Follow("t1", "t2"); err != nil {
		t.Fatalf("repeat follow t1->t2: %v", err)
	}
	if !f.Visible("s1", "t2") {
		t.Fatalf("t2 is not visible through the follow chain")
	}
	if !f.Visible("s1", "t3") {
		t.Fatalf("t3 is not visible through the follow chain")
	}
	if f.Visible("s1", "t4") {
		t.Fatalf("t4 is visible although it is not part of the chain")
	}
	fol := f.Followers("t2")
	if len(fol) != 1 || fol[0] != "t1" {
		t.Fatalf("followers of t2 = %v, want [t1]", fol)
	}
}

func TestDetachRemovesSpectator(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	mustRegister(t, f, "t2", "m1")
	mustAttach(t, f, "s1", "m1", "t1")
	if err := f.Follow("t1", "t2"); err != nil {
		t.Fatalf("follow t1->t2: %v", err)
	}
	if err := f.Detach("s1"); err != nil {
		t.Fatalf("detach: %v", err)
	}
	if _, ok := f.Current("s1"); ok {
		t.Fatalf("detached spectator still has a current target")
	}
	if got := f.Followers("t1"); len(got) != 0 {
		t.Fatalf("followers of t1 = %v, want empty", got)
	}
	if f.Visible("s1", "t2") {
		t.Fatalf("detached spectator still sees chain targets")
	}
	if err := f.Detach("s1"); !errors.Is(err, impl.ErrUnknownSpectator) {
		t.Fatalf("second detach: want ErrUnknownSpectator, got %v", err)
	}
}

func TestRemainingDecrementsPerSwitch(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	mustRegister(t, f, "t2", "m1")
	mustRegister(t, f, "t3", "m1")
	mustAttach(t, f, "s1", "m1", "t1")
	base := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	if _, err := f.Switch("s1", "t2", base); err != nil {
		t.Fatalf("first switch: %v", err)
	}
	if got := f.Remaining("s1"); got != 2 {
		t.Fatalf("remaining after one switch = %d, want 2", got)
	}
	if _, err := f.Switch("s1", "t3", base.Add(3*time.Second)); err != nil {
		t.Fatalf("second switch: %v", err)
	}
	if got := f.Remaining("s1"); got != 1 {
		t.Fatalf("remaining after two switches = %d, want 1", got)
	}
	st, _ := f.State("s1")
	if st.Switches != 2 || len(st.History) != 3 || st.History[2] != "t3" {
		t.Fatalf("state = %+v, want two switches and history ending with t3", st)
	}
}

func TestConcurrentAttachAllSucceed(t *testing.T) {
	f := impl.NewFollowTarget(switcherCfg())
	mustRegister(t, f, "t1", "m1")
	const workers = 16
	var wg sync.WaitGroup
	var mu sync.Mutex
	failures := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := f.Attach("s"+strconv.Itoa(i), "m1", "t1"); err != nil {
				mu.Lock()
				failures++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if failures != 0 {
		t.Fatalf("failed attaches = %d, want 0", failures)
	}
	if got := f.Followers("t1"); len(got) != workers {
		t.Fatalf("followers of t1 = %d, want %d", len(got), workers)
	}
	if got := f.TargetCount(); got != 1 {
		t.Fatalf("target count = %d, want 1", got)
	}
}
