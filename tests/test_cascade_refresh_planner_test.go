package task

import (
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-11"
)

func newPlanner() *impl.CascadeTick {
	return impl.NewCascadeTick(impl.CascadeConfig{})
}

func hasLevel(levels []int, want int) bool {
	for _, l := range levels {
		if l == want {
			return true
		}
	}
	return false
}

func TestNewDefaults(t *testing.T) {
	c := newPlanner()
	if got := c.Levels(); got != 4 {
		t.Fatalf("levels: want 4, got %d", got)
	}
	for level, want := range []uint64{1, 2, 3, 4} {
		if got := c.Interval(level); got != want {
			t.Fatalf("interval %d: want %d, got %d", level, want, got)
		}
	}
	if got := c.Interval(4); got != 0 {
		t.Fatalf("interval 4: want 0, got %d", got)
	}
	for level, want := range []float64{1, 2, 4, 8} {
		if got := c.TexelSize(level); got != want {
			t.Fatalf("texel size %d: want %v, got %v", level, want, got)
		}
	}
}

func TestSplitBuildsCascades(t *testing.T) {
	c := newPlanner()
	got := c.Split([]float64{0.25, 0.5, 0.75, 1.0})
	if len(got) != 4 {
		t.Fatalf("cascade count: want 4, got %d", len(got))
	}
	want := []impl.Cascade{
		{Level: 0, Near: 0, Far: 0.25, Split: 0.25},
		{Level: 1, Near: 0.25, Far: 0.5, Split: 0.5},
		{Level: 2, Near: 0.5, Far: 0.75, Split: 0.75},
		{Level: 3, Near: 0.75, Far: 1, Split: 1},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("cascade %d: want %+v, got %+v", i, want[i], got[i])
		}
	}
	if got := c.Levels(); got != 4 {
		t.Fatalf("levels after split: want 4, got %d", got)
	}
}

func TestSplitRejectsNonMonotonic(t *testing.T) {
	c := newPlanner()
	if got := c.Split([]float64{0.5, 0.4, 1.0}); got != nil {
		t.Fatalf("non monotonic split must return nil, got %+v", got)
	}
	if got := c.Levels(); got != 4 {
		t.Fatalf("levels must stay 4, got %d", got)
	}
}

func TestSplitRequiresFullRange(t *testing.T) {
	c := newPlanner()
	if got := c.Split([]float64{0.5, 0.8}); got != nil {
		t.Fatalf("split not ending at 1 must return nil, got %+v", got)
	}
	if got := c.Split([]float64{0.5, 1.0}); len(got) != 2 {
		t.Fatalf("valid two level split: want 2 cascades, got %d", len(got))
	}
}

func TestSplitRejectsTooManyLevels(t *testing.T) {
	c := newPlanner()
	if got := c.Split([]float64{0.1, 0.2, 0.3, 0.4, 1.0}); got != nil {
		t.Fatalf("five splits must return nil, got %+v", got)
	}
	if got := c.Split([]float64{0.25, 0.5, 0.75, 1.0}); len(got) != 4 {
		t.Fatalf("valid four level split: want 4 cascades, got %d", len(got))
	}
}

func TestSnapShiftIdentity(t *testing.T) {
	c := newPlanner()
	if got := c.SnapShift(0, impl.MakeTranslation(0, 0, 0)); got != (impl.Vec2{}) {
		t.Fatalf("identity shift: want (0,0), got %+v", got)
	}
	if got := c.SnapShift(0, impl.MakeTranslation(1.5, 2, 0)); math.Abs(got.X-0.5) > 1e-9 || got.Y != 0 {
		t.Fatalf("integer grid shift: want (0.5,0), got %+v", got)
	}
}

func TestSnapShiftFractional(t *testing.T) {
	c := newPlanner()
	got := c.SnapShift(0, impl.MakeTranslation(0.3, -0.7, 0))
	if math.Abs(got.X-0.3) > 1e-9 || math.Abs(got.Y-0.3) > 1e-9 {
		t.Fatalf("fractional shift: want (0.3,0.3), got %+v", got)
	}
}

func TestSnapShiftScalesWithLevel(t *testing.T) {
	c := newPlanner()
	got := c.SnapShift(1, impl.MakeTranslation(0.6, 1.4, 0))
	if math.Abs(got.X-0.3) > 1e-9 || math.Abs(got.Y-0.7) > 1e-9 {
		t.Fatalf("level 1 shift: want (0.3,0.7), got %+v", got)
	}
}

func TestNeedsRedrawThreshold(t *testing.T) {
	c := newPlanner()
	if c.NeedsRedraw(0, impl.Vec2{X: 0.2, Y: 0.1}) {
		t.Fatalf("sub half texel shift must not request redraw")
	}
	if !c.NeedsRedraw(1, impl.Vec2{X: 0.6}) {
		t.Fatalf("shift beyond half texel must request redraw")
	}
}

func TestNeedsRedrawConsumesShift(t *testing.T) {
	c := newPlanner()
	if !c.NeedsRedraw(0, impl.Vec2{X: 0.6}) {
		t.Fatalf("large shift must request redraw")
	}
	if c.NeedsRedraw(0, impl.Vec2{}) {
		t.Fatalf("zero shift after redraw must not request redraw")
	}
}

func TestMarkDirtySchedulesOnce(t *testing.T) {
	c := newPlanner()
	c.MarkDirty(0, impl.ReasonExplicit)
	first := c.Schedule(1)
	if len(first) != 1 || first[0] != 0 {
		t.Fatalf("frame 1: want [0], got %v", first)
	}
	second := c.Schedule(1)
	if len(second) != 1 || second[0] != 0 {
		t.Fatalf("same frame must return the same schedule, got %v", second)
	}
	if got := c.Schedule(2); len(got) != 0 {
		t.Fatalf("frame 2 must be empty, got %v", got)
	}
}

func TestPendingLevelWaitsForInterval(t *testing.T) {
	c := newPlanner()
	if !c.NeedsRedraw(3, impl.Vec2{X: 0.6}) {
		t.Fatalf("large shift must request redraw")
	}
	if got := c.Schedule(1); hasLevel(got, 3) {
		t.Fatalf("level 3 must wait at frame 1, got %v", got)
	}
	if got := c.Schedule(3); hasLevel(got, 3) {
		t.Fatalf("level 3 must wait at frame 3, got %v", got)
	}
	if got := c.Schedule(4); !hasLevel(got, 3) {
		t.Fatalf("level 3 must be scheduled at frame 4, got %v", got)
	}
}

func TestScheduleSortsAndCounts(t *testing.T) {
	c := newPlanner()
	c.MarkDirty(2, impl.ReasonExplicit)
	c.MarkDirty(0, impl.ReasonExplicit)
	got := c.Schedule(1)
	if len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Fatalf("schedule order: want [0 2], got %v", got)
	}
	st := c.Stats()
	if st.Scheduled != 2 || st.Redraws[0] != 1 || st.Redraws[2] != 1 || st.DirtyMarks != 2 {
		t.Fatalf("stats mismatch: %+v", st)
	}
	c.Reset()
	st = c.Stats()
	if st.Scheduled != 0 || st.DirtyMarks != 0 || st.Redraws[0] != 0 {
		t.Fatalf("stats after reset: %+v", st)
	}
	if got := c.Schedule(1); len(got) != 0 {
		t.Fatalf("schedule after reset: want empty, got %v", got)
	}
}

func TestInvalidLevelsAreIgnored(t *testing.T) {
	c := newPlanner()
	if c.NeedsRedraw(5, impl.Vec2{X: 0.6}) {
		t.Fatalf("invalid level must not request redraw")
	}
	c.MarkDirty(5, impl.ReasonExplicit)
	if got := c.Schedule(1); len(got) != 0 {
		t.Fatalf("invalid level must not be scheduled, got %v", got)
	}
	if got := c.Interval(5); got != 0 {
		t.Fatalf("invalid interval: want 0, got %d", got)
	}
	if got := c.TexelSize(5); got != 0 {
		t.Fatalf("invalid texel size: want 0, got %v", got)
	}
	if got := c.SnapShift(5, impl.MakeTranslation(0.3, 0, 0)); got != (impl.Vec2{}) {
		t.Fatalf("invalid level shift: want (0,0), got %+v", got)
	}
	if !c.NeedsRedraw(0, impl.Vec2{X: 0.6}) {
		t.Fatalf("valid level must request redraw")
	}
	if got := c.Schedule(2); !hasLevel(got, 0) {
		t.Fatalf("valid level must be scheduled, got %v", got)
	}
	if got := c.Interval(0); got != 1 {
		t.Fatalf("valid interval: want 1, got %d", got)
	}
}

func TestConcurrentMarkDirty(t *testing.T) {
	c := newPlanner()
	var wg sync.WaitGroup
	for level := 0; level < 4; level++ {
		wg.Add(1)
		go func(l int) {
			defer wg.Done()
			c.MarkDirty(l, impl.ReasonExplicit)
		}(level)
	}
	wg.Wait()
	got := c.Schedule(1)
	if len(got) != 4 {
		t.Fatalf("want all four levels, got %v", got)
	}
	for i := range got {
		if got[i] != i {
			t.Fatalf("sorted schedule expected, got %v", got)
		}
	}
}
