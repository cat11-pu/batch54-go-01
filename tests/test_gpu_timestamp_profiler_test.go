package task

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	impl "gsb/batch54-go-game-b-12"
)

type listClock struct {
	values []uint64
	index  int
}

func newListClock(values ...uint64) *listClock {
	return &listClock{values: values}
}

func (c *listClock) Now() uint64 {
	if c.index >= len(c.values) {
		return c.values[len(c.values)-1]
	}
	v := c.values[c.index]
	c.index++
	return v
}

func advanceFrames(timer *impl.PassTimer, n int) {
	for i := 0; i < n; i++ {
		timer.BeginFrame()
	}
}

func TestCalibrateRejectsInvalidPeriod(t *testing.T) {
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: func() uint64 { return 0 }})
	if err := timer.Calibrate(0); !errors.Is(err, impl.ErrBadPeriod) {
		t.Fatalf("Calibrate(0): want ErrBadPeriod, got %v", err)
	}
	if err := timer.Calibrate(-1.5); !errors.Is(err, impl.ErrBadPeriod) {
		t.Fatalf("Calibrate(-1.5): want ErrBadPeriod, got %v", err)
	}
	if err := timer.Calibrate(1.0); err != nil {
		t.Fatalf("Calibrate(1.0): unexpected error %v", err)
	}
}

func TestCalibrateScalesDuration(t *testing.T) {
	ticks := newListClock(100, 300)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now, PeriodNs: 1})
	if err := timer.Calibrate(2.0); err != nil {
		t.Fatalf("Calibrate(2.0): %v", err)
	}
	if err := timer.Begin(3); err != nil {
		t.Fatalf("Begin(3): %v", err)
	}
	if err := timer.End(3); err != nil {
		t.Fatalf("End(3): %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	samples, ok := timer.Resolve(0)
	if !ok || len(samples) != 1 {
		t.Fatalf("Resolve(0) = %d samples, ok=%v; want 1 sample", len(samples), ok)
	}
	if got := samples[0].DurationNs; got != 400 {
		t.Fatalf("DurationNs = %v, want 400", got)
	}
}

func TestPoolStartsEmptyAndTracks(t *testing.T) {
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: func() uint64 { return 1 }})
	if got := timer.PoolSize(); got != 0 {
		t.Fatalf("initial PoolSize = %d, want 0", got)
	}
	if err := timer.Begin(1); err != nil {
		t.Fatalf("Begin(1): %v", err)
	}
	if err := timer.Begin(2); err != nil {
		t.Fatalf("Begin(2): %v", err)
	}
	if got := timer.PoolSize(); got != 2 {
		t.Fatalf("PoolSize after two begins = %d, want 2", got)
	}
}

func TestBeginFrameAdvancesSequence(t *testing.T) {
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: func() uint64 { return 1 }})
	if got := timer.BeginFrame(); got != 1 {
		t.Fatalf("first BeginFrame = %d, want 1", got)
	}
	if got := timer.BeginFrame(); got != 2 {
		t.Fatalf("second BeginFrame = %d, want 2", got)
	}
}

func TestBeginEndCapturesSample(t *testing.T) {
	ticks := newListClock(100, 300)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now, PeriodNs: 1})
	if err := timer.Begin(11); err != nil {
		t.Fatalf("Begin(11): %v", err)
	}
	if err := timer.End(11); err != nil {
		t.Fatalf("End(11): %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	samples, ok := timer.Resolve(0)
	if !ok || len(samples) != 1 {
		t.Fatalf("Resolve(0) = %d samples, ok=%v; want 1 sample", len(samples), ok)
	}
	got := samples[0]
	if got.Pass != 11 || got.Frame != 0 || got.Start != 100 || got.End != 300 {
		t.Fatalf("sample = %+v, want pass=11 frame=0 start=100 end=300", got)
	}
	if got.DurationNs != 200 {
		t.Fatalf("DurationNs = %v, want 200", got.DurationNs)
	}
	if got.Truncated {
		t.Fatalf("sample unexpectedly truncated: %+v", got)
	}
}

func TestResolveBeforeLagNotReady(t *testing.T) {
	ticks := newListClock(10, 20)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now})
	if err := timer.Begin(1); err != nil {
		t.Fatalf("Begin(1): %v", err)
	}
	if err := timer.End(1); err != nil {
		t.Fatalf("End(1): %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames-1)
	samples, ok := timer.Resolve(0)
	if ok {
		t.Fatalf("Resolve(0) reported ready before readback lag: %+v", samples)
	}
	if len(samples) != 0 {
		t.Fatalf("Resolve(0) returned %d samples before readback lag, want 0", len(samples))
	}
}

func TestResolveAtLagBoundaryReady(t *testing.T) {
	ticks := newListClock(10, 20)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now})
	if err := timer.Begin(2); err != nil {
		t.Fatalf("Begin(2): %v", err)
	}
	if err := timer.End(2); err != nil {
		t.Fatalf("End(2): %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	samples, ok := timer.Resolve(0)
	if !ok {
		t.Fatalf("Resolve(0) not ready at lag boundary")
	}
	if len(samples) != 1 {
		t.Fatalf("Resolve(0) returned %d samples, want 1", len(samples))
	}
}

func TestResolveIdempotentBeforeReclaim(t *testing.T) {
	ticks := newListClock(5, 25)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now})
	if err := timer.Begin(5); err != nil {
		t.Fatalf("Begin(5): %v", err)
	}
	if err := timer.End(5); err != nil {
		t.Fatalf("End(5): %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	first, ok := timer.Resolve(0)
	if !ok || len(first) != 1 {
		t.Fatalf("first Resolve(0) = %d samples, ok=%v", len(first), ok)
	}
	second, ok := timer.Resolve(0)
	if !ok || len(second) != 1 {
		t.Fatalf("second Resolve(0) = %d samples, ok=%v", len(second), ok)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated Resolve differs: %+v vs %+v", first, second)
	}
	if got := timer.History(5, 0); len(got) != 1 {
		t.Fatalf("History length = %d after two resolves, want 1", len(got))
	}
}

func TestEndWithoutBeginRejected(t *testing.T) {
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: func() uint64 { return 1 }})
	if err := timer.End(9); !errors.Is(err, impl.ErrPassNotActive) {
		t.Fatalf("End(9): want ErrPassNotActive, got %v", err)
	}
}

func TestEndTwiceRejected(t *testing.T) {
	ticks := newListClock(1, 2, 3)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now})
	if err := timer.Begin(4); err != nil {
		t.Fatalf("Begin(4): %v", err)
	}
	if err := timer.End(4); err != nil {
		t.Fatalf("first End(4): %v", err)
	}
	if err := timer.End(4); !errors.Is(err, impl.ErrPassNotActive) {
		t.Fatalf("second End(4): want ErrPassNotActive, got %v", err)
	}
}

func TestNestedPassesReportSeparateDurations(t *testing.T) {
	ticks := newListClock(0, 10, 20, 30)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now})
	if err := timer.Begin(1); err != nil {
		t.Fatalf("Begin(1): %v", err)
	}
	if err := timer.Begin(2); err != nil {
		t.Fatalf("Begin(2): %v", err)
	}
	if err := timer.End(2); err != nil {
		t.Fatalf("End(2): %v", err)
	}
	if err := timer.End(1); err != nil {
		t.Fatalf("End(1): %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	samples, ok := timer.Resolve(0)
	if !ok || len(samples) != 2 {
		t.Fatalf("Resolve(0) = %d samples, ok=%v; want 2", len(samples), ok)
	}
	if samples[0].Pass != 1 || samples[0].DurationNs != 30 {
		t.Fatalf("outer pass = %+v, want pass 1 duration 30", samples[0])
	}
	if samples[1].Pass != 2 || samples[1].DurationNs != 10 {
		t.Fatalf("inner pass = %+v, want pass 2 duration 10", samples[1])
	}
}

func TestUnclosedPassTruncated(t *testing.T) {
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: newListClock(50).Now})
	if err := timer.Begin(6); err != nil {
		t.Fatalf("Begin(6): %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	samples, ok := timer.Resolve(0)
	if !ok || len(samples) != 1 {
		t.Fatalf("Resolve(0) = %d samples, ok=%v; want 1", len(samples), ok)
	}
	if !samples[0].Truncated {
		t.Fatalf("unclosed pass not marked truncated: %+v", samples[0])
	}
	if samples[0].DurationNs != 0 {
		t.Fatalf("truncated pass duration = %v, want 0", samples[0].DurationNs)
	}
	if hist := timer.History(6, 0); len(hist) != 0 {
		t.Fatalf("truncated pass entered history: %v", hist)
	}
}

func TestFrameCapacityLimit(t *testing.T) {
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: func() uint64 { return 1 }})
	for i := 0; i < impl.MaxPairsPerFrame; i++ {
		if err := timer.Begin(impl.PassID(i)); err != nil {
			t.Fatalf("Begin(%d) within capacity: %v", i, err)
		}
	}
	if err := timer.Begin(impl.PassID(999)); !errors.Is(err, impl.ErrFrameCapacity) {
		t.Fatalf("Begin past frame capacity: want ErrFrameCapacity, got %v", err)
	}
}

func TestHistoryChronologicalLimit(t *testing.T) {
	ticks := newListClock(0, 10, 20, 50, 60, 100, 110, 160)
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: ticks.Now})
	if err := timer.Begin(21); err != nil {
		t.Fatalf("frame 0 Begin: %v", err)
	}
	if err := timer.End(21); err != nil {
		t.Fatalf("frame 0 End: %v", err)
	}
	advanceFrames(timer, 1)
	if err := timer.Begin(21); err != nil {
		t.Fatalf("frame 1 Begin: %v", err)
	}
	if err := timer.End(21); err != nil {
		t.Fatalf("frame 1 End: %v", err)
	}
	advanceFrames(timer, 1)
	if err := timer.Begin(21); err != nil {
		t.Fatalf("frame 2 Begin: %v", err)
	}
	if err := timer.End(21); err != nil {
		t.Fatalf("frame 2 End: %v", err)
	}
	advanceFrames(timer, 1)
	if err := timer.Begin(21); err != nil {
		t.Fatalf("frame 3 Begin: %v", err)
	}
	if err := timer.End(21); err != nil {
		t.Fatalf("frame 3 End: %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	for frame := uint64(0); frame < 4; frame++ {
		if _, ok := timer.Resolve(frame); !ok {
			t.Fatalf("Resolve(%d) not ready", frame)
		}
	}
	if got, want := timer.History(21, 0), []float64{10, 30, 40, 50}; !reflect.DeepEqual(got, want) {
		t.Fatalf("History(21, 0) = %v, want %v", got, want)
	}
	if got, want := timer.History(21, 2), []float64{40, 50}; !reflect.DeepEqual(got, want) {
		t.Fatalf("History(21, 2) = %v, want %v", got, want)
	}
	if got := timer.History(21, 99); len(got) != 4 {
		t.Fatalf("History(21, 99) returned %d samples, want 4", len(got))
	}
}

func TestConcurrentDistinctPasses(t *testing.T) {
	var tick atomic.Uint64
	timer := impl.NewPassTimer(impl.TimerConfig{TickSource: func() uint64 { return tick.Add(10) }})
	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			pass := impl.PassID(id + 1)
			if err := timer.Begin(pass); err != nil {
				errs <- err
				return
			}
			if err := timer.End(pass); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent begin/end: %v", err)
	}
	advanceFrames(timer, impl.ReadbackLagFrames)
	samples, ok := timer.Resolve(0)
	if !ok || len(samples) != workers {
		t.Fatalf("Resolve(0) = %d samples, ok=%v; want %d", len(samples), ok, workers)
	}
	for _, s := range samples {
		if s.Truncated || s.DurationNs <= 0 {
			t.Fatalf("pass %d: truncated=%v duration=%v", s.Pass, s.Truncated, s.DurationNs)
		}
	}
}
