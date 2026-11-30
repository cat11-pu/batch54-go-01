package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-10"
)

func newScheduler() *impl.ShadowRequest {
	return impl.NewShadowRequest(impl.SchedulerConfig{
		Viewport: impl.Rect{MinX: 0, MinY: 0, MaxX: 1920, MaxY: 1080},
	})
}

func casterAt(i float64) impl.AABB {
	return impl.AABB{MinX: i * 10, MinY: 0, MaxX: i*10 + 5, MaxY: 5}
}

func TestNewDefaults(t *testing.T) {
	s := impl.NewShadowRequest(impl.SchedulerConfig{})
	for i := 1; i <= 6; i++ {
		if err := s.Request(impl.LightID(i), casterAt(float64(i)), impl.ReasonCasterMoved); err != nil {
			t.Fatalf("request light %d: %v", i, err)
		}
	}
	if got := s.LastFrame(); got != 0 {
		t.Fatalf("last frame before commit: want 0, got %d", got)
	}
	if got := len(s.Next(1)); got != 4 {
		t.Fatalf("default budget: want 4 batches, got %d", got)
	}
	if got := s.Pending(); got != 6 {
		t.Fatalf("pending after Next must stay: want 6, got %d", got)
	}
}

func TestRequestValidatesInput(t *testing.T) {
	s := newScheduler()
	if err := s.Request(-1, casterAt(1), impl.ReasonCasterMoved); !errors.Is(err, impl.ErrInvalidLight) {
		t.Fatalf("negative light: want ErrInvalidLight, got %v", err)
	}
	bad := impl.AABB{MinX: 10, MinY: 0, MaxX: 5, MaxY: 5}
	if err := s.Request(1, bad, impl.ReasonCasterMoved); !errors.Is(err, impl.ErrInvalidCaster) {
		t.Fatalf("invalid caster: want ErrInvalidCaster, got %v", err)
	}
	if got := s.Pending(); got != 0 {
		t.Fatalf("rejected requests must not be pending, got %d", got)
	}
}

func TestRequestIsIdempotent(t *testing.T) {
	s := newScheduler()
	c := casterAt(1)
	if err := s.Request(1, c, impl.ReasonCasterMoved); err != nil {
		t.Fatalf("first request: %v", err)
	}
	if err := s.Request(1, c, impl.ReasonExplicit); err != nil {
		t.Fatalf("duplicate request: %v", err)
	}
	if got := s.Pending(); got != 1 {
		t.Fatalf("pending: want 1, got %d", got)
	}
	batches := s.Merge()
	if len(batches) != 1 || len(batches[0].Casters) != 1 {
		t.Fatalf("duplicate caster must merge: %+v", batches)
	}
	if batches[0].Reason != impl.ReasonExplicit {
		t.Fatalf("strongest reason must win, got %v", batches[0].Reason)
	}
}

func TestMergeGroupsByLight(t *testing.T) {
	s := newScheduler()
	a := casterAt(1)
	b := casterAt(2)
	c := casterAt(3)
	_ = s.Request(2, a, impl.ReasonCasterMoved)
	_ = s.Request(1, c, impl.ReasonLightMoved)
	_ = s.Request(2, b, impl.ReasonCasterMoved)
	batches := s.Merge()
	if len(batches) != 2 {
		t.Fatalf("batch count: want 2, got %d", len(batches))
	}
	if batches[0].Light != 1 || batches[1].Light != 2 {
		t.Fatalf("batches must be sorted by light: %+v", batches)
	}
	if len(batches[1].Casters) != 2 || batches[1].Casters[0] != a || batches[1].Casters[1] != b {
		t.Fatalf("casters must keep request order: %+v", batches[1].Casters)
	}
	if got := s.Pending(); got != 3 {
		t.Fatalf("pending: want 3, got %d", got)
	}
}

func TestMergeKeepsStrongestReason(t *testing.T) {
	s := newScheduler()
	_ = s.Request(1, casterAt(1), impl.ReasonCasterMoved)
	_ = s.Request(1, casterAt(2), impl.ReasonExplicit)
	batches := s.Merge()
	if len(batches) != 1 || batches[0].Reason != impl.ReasonExplicit {
		t.Fatalf("reason merge mismatch: %+v", batches)
	}
}

func TestScissorReturnsUnion(t *testing.T) {
	s := newScheduler()
	_ = s.Request(1, impl.AABB{MinX: 0, MinY: 0, MaxX: 100, MaxY: 100}, impl.ReasonCasterMoved)
	_ = s.Request(1, impl.AABB{MinX: 50, MinY: 50, MaxX: 150, MaxY: 150}, impl.ReasonCasterMoved)
	batches := s.Merge()
	if len(batches) != 1 {
		t.Fatalf("want one batch, got %d", len(batches))
	}
	got := s.Scissor(batches[0])
	want := impl.Rect{MinX: 0, MinY: 0, MaxX: 150, MaxY: 150}
	if got != want {
		t.Fatalf("scissor union: want %+v, got %+v", want, got)
	}
}

func TestScissorClipsViewport(t *testing.T) {
	left := newScheduler()
	_ = left.Request(1, impl.AABB{MinX: -50, MinY: -50, MaxX: 100, MaxY: 100}, impl.ReasonCasterMoved)
	lb := left.Merge()
	if len(lb) != 1 {
		t.Fatalf("left merge: want one batch, got %d", len(lb))
	}
	if got, want := left.Scissor(lb[0]), (impl.Rect{MinX: 0, MinY: 0, MaxX: 100, MaxY: 100}); got != want {
		t.Fatalf("left clip: want %+v, got %+v", want, got)
	}
	right := newScheduler()
	_ = right.Request(2, impl.AABB{MinX: 1900, MinY: 1000, MaxX: 2000, MaxY: 1200}, impl.ReasonCasterMoved)
	rb := right.Merge()
	if len(rb) != 1 {
		t.Fatalf("right merge: want one batch, got %d", len(rb))
	}
	if got, want := right.Scissor(rb[0]), (impl.Rect{MinX: 1900, MinY: 1000, MaxX: 1920, MaxY: 1080}); got != want {
		t.Fatalf("right clip: want %+v, got %+v", want, got)
	}
}

func TestBudgetValidates(t *testing.T) {
	s := newScheduler()
	if err := s.Budget(0); !errors.Is(err, impl.ErrInvalidBudget) {
		t.Fatalf("budget 0: want ErrInvalidBudget, got %v", err)
	}
	if err := s.Budget(33); !errors.Is(err, impl.ErrInvalidBudget) {
		t.Fatalf("budget 33: want ErrInvalidBudget, got %v", err)
	}
	if err := s.Budget(6); err != nil {
		t.Fatalf("budget 6: %v", err)
	}
	for i := 1; i <= 7; i++ {
		_ = s.Request(impl.LightID(i), casterAt(float64(i)), impl.ReasonCasterMoved)
	}
	if got := len(s.Next(1)); got != 6 {
		t.Fatalf("budget 6 must schedule 6 batches, got %d", got)
	}
}

func TestNextLimitsToBudget(t *testing.T) {
	s := newScheduler()
	if err := s.Budget(2); err != nil {
		t.Fatalf("Budget(2): %v", err)
	}
	for i := 5; i >= 1; i-- {
		_ = s.Request(impl.LightID(i), casterAt(float64(i)), impl.ReasonCasterMoved)
	}
	got := s.Next(1)
	if len(got) != 2 {
		t.Fatalf("want 2 batches, got %d", len(got))
	}
	if got[0].Light != 1 || got[1].Light != 2 {
		t.Fatalf("expected lights 1 and 2, got %d and %d", got[0].Light, got[1].Light)
	}
}

func TestNextSameFrameIsStable(t *testing.T) {
	s := newScheduler()
	for i := 1; i <= 3; i++ {
		_ = s.Request(impl.LightID(i), casterAt(float64(i)), impl.ReasonCasterMoved)
	}
	first := s.Next(1)
	second := s.Next(1)
	if len(first) != 3 || len(second) != 3 {
		t.Fatalf("schedule lengths: %d and %d", len(first), len(second))
	}
	for i := range first {
		if first[i].Light != second[i].Light {
			t.Fatalf("schedule changed inside the same frame: %+v vs %+v", first, second)
		}
	}
	if got := s.Pending(); got != 3 {
		t.Fatalf("Next must not consume requests: want 3 pending, got %d", got)
	}
}

func TestCommitClearsRequests(t *testing.T) {
	s := newScheduler()
	for i := 1; i <= 3; i++ {
		_ = s.Request(impl.LightID(i), casterAt(float64(i)), impl.ReasonCasterMoved)
	}
	s.Next(1)
	s.Commit(1)
	if got := s.Pending(); got != 0 {
		t.Fatalf("pending after commit: want 0, got %d", got)
	}
	if got := len(s.Merge()); got != 0 {
		t.Fatalf("merge after commit: want empty, got %d", got)
	}
	if got := s.LastFrame(); got != 1 {
		t.Fatalf("last frame: want 1, got %d", got)
	}
	_ = s.Request(5, casterAt(5), impl.ReasonExplicit)
	s.Reset()
	if got := s.Pending(); got != 0 {
		t.Fatalf("pending after reset: want 0, got %d", got)
	}
	if got := len(s.Merge()); got != 0 {
		t.Fatalf("merge after reset: want empty, got %d", got)
	}
	if got := s.LastFrame(); got != 0 {
		t.Fatalf("last frame after reset: want 0, got %d", got)
	}
	if got := s.StaleAge(5); got != 0 {
		t.Fatalf("stale age after reset: want 0, got %d", got)
	}
}

func TestStaleAgeIncrementsForDeferredLight(t *testing.T) {
	s := newScheduler()
	if err := s.Budget(1); err != nil {
		t.Fatalf("Budget(1): %v", err)
	}
	_ = s.Request(10, casterAt(1), impl.ReasonCasterMoved)
	_ = s.Request(20, casterAt(2), impl.ReasonCasterMoved)
	got := s.Next(1)
	if len(got) != 1 || got[0].Light != 10 {
		t.Fatalf("frame 1 schedule: %+v", got)
	}
	s.Commit(1)
	if age := s.StaleAge(10); age != 0 {
		t.Fatalf("selected light stale age: want 0, got %d", age)
	}
	if age := s.StaleAge(20); age != 1 {
		t.Fatalf("deferred light stale age: want 1, got %d", age)
	}
}

func TestRequestAfterCommitStartsNextFrame(t *testing.T) {
	s := newScheduler()
	_ = s.Request(1, casterAt(1), impl.ReasonCasterMoved)
	s.Next(1)
	s.Commit(1)
	if err := s.Request(30, casterAt(3), impl.ReasonLightMoved); err != nil {
		t.Fatalf("request after commit: %v", err)
	}
	batches := s.Merge()
	if len(batches) != 1 || batches[0].Light != 30 {
		t.Fatalf("next frame request mismatch: %+v", batches)
	}
}

func TestNextSortsByLightID(t *testing.T) {
	s := newScheduler()
	if err := s.Budget(5); err != nil {
		t.Fatalf("Budget(5): %v", err)
	}
	for i := 5; i >= 1; i-- {
		_ = s.Request(impl.LightID(i), casterAt(float64(i)), impl.ReasonCasterMoved)
	}
	got := s.Next(1)
	if len(got) != 5 {
		t.Fatalf("want 5 batches, got %d", len(got))
	}
	for i := range got {
		if got[i].Light != impl.LightID(i+1) {
			t.Fatalf("index %d: want light %d, got %d", i, i+1, got[i].Light)
		}
	}
}

func TestConcurrentRequestIsAtomic(t *testing.T) {
	s := newScheduler()
	c := casterAt(1)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.Request(7, c, impl.ReasonExplicit)
		}()
	}
	wg.Wait()
	if got := s.Pending(); got != 1 {
		t.Fatalf("concurrent duplicate requests: want 1 pending, got %d", got)
	}
	batches := s.Merge()
	if len(batches) != 1 || len(batches[0].Casters) != 1 {
		t.Fatalf("concurrent duplicate merge mismatch: %+v", batches)
	}
}
