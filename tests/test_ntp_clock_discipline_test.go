package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-16"
)

var clockBase = time.Date(2026, 6, 4, 11, 45, 0, 0, time.UTC)

func newDiscipline() *impl.ClockStep {
	return impl.NewDiscipline(impl.DisciplineConfig{
		PanicThreshold:   2 * time.Second,
		StepThreshold:    100 * time.Millisecond,
		MaxSlewPPM:       500,
		HoldoverDriftPPM: 100,
		SlewWindow:       10 * time.Second,
	})
}

func TestStepSetsClock(t *testing.T) {
	c := newDiscipline()
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if now := c.Now(); !now.Equal(clockBase) {
		t.Fatalf("Now = %v, want %v", now, clockBase)
	}
}

func TestSampleStepsBelowThreshold(t *testing.T) {
	c := newDiscipline()
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	action, err := c.Sample(50*time.Millisecond, 10*time.Millisecond, clockBase)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if action != impl.ActionStep {
		t.Fatalf("Action = %v, want ActionStep", action)
	}
	if now := c.Now(); !now.Equal(clockBase.Add(50 * time.Millisecond)) {
		t.Fatalf("Now = %v, want %v", now, clockBase.Add(50*time.Millisecond))
	}
}

func TestSampleRejectsOffsetBeyondPanic(t *testing.T) {
	c := newDiscipline()
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	action, err := c.Sample(2*time.Second+time.Nanosecond, 10*time.Millisecond, clockBase)
	if !errors.Is(err, impl.ErrPanic) {
		t.Fatalf("Sample error = %v, want ErrPanic", err)
	}
	if action == impl.ActionStep {
		t.Fatalf("Action = ActionStep, want no step on panic")
	}
	if now := c.Now(); !now.Equal(clockBase) {
		t.Fatalf("Now = %v, want unchanged %v", now, clockBase)
	}
}

func TestSampleRejectsNegativeDelay(t *testing.T) {
	c := newDiscipline()
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if _, err := c.Sample(50*time.Millisecond, -time.Millisecond, clockBase); !errors.Is(err, impl.ErrBadSample) {
		t.Fatalf("Sample error = %v, want ErrBadSample", err)
	}
	if now := c.Now(); !now.Equal(clockBase) {
		t.Fatalf("Now = %v, want unchanged %v", now, clockBase)
	}
}

func TestSampleAppliesSlewRate(t *testing.T) {
	c := impl.NewDiscipline(impl.DisciplineConfig{
		PanicThreshold:   time.Second,
		StepThreshold:    0,
		MaxSlewPPM:       500,
		HoldoverDriftPPM: 100,
		SlewWindow:       10 * time.Second,
	})
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	action, err := c.Sample(250*time.Microsecond, 0, clockBase)
	if err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if action != impl.ActionSlew {
		t.Fatalf("Action = %v, want ActionSlew", action)
	}
	if rate := c.SlewRate(); rate != 25 {
		t.Fatalf("SlewRate = %v, want 25 ppm", rate)
	}
}

func TestSampleSlewRateClamped(t *testing.T) {
	c := impl.NewDiscipline(impl.DisciplineConfig{
		PanicThreshold:   time.Second,
		StepThreshold:    0,
		MaxSlewPPM:       500,
		HoldoverDriftPPM: 100,
		SlewWindow:       10 * time.Second,
	})
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if _, err := c.Sample(500*time.Millisecond, 0, clockBase); err != nil {
		t.Fatalf("Sample: %v", err)
	}
	if rate := c.SlewRate(); rate != 500 {
		t.Fatalf("SlewRate = %v, want clamped 500 ppm", rate)
	}
}

func TestSlewClampsPositiveRate(t *testing.T) {
	c := newDiscipline()
	if err := c.Slew(5000, clockBase.Add(time.Minute)); err != nil {
		t.Fatalf("Slew: %v", err)
	}
	if rate := c.SlewRate(); rate != 500 {
		t.Fatalf("SlewRate = %v, want clamped 500 ppm", rate)
	}
}

func TestSlewClampsNegativeRate(t *testing.T) {
	c := newDiscipline()
	if err := c.Slew(-5000, clockBase.Add(time.Minute)); err != nil {
		t.Fatalf("Slew: %v", err)
	}
	if rate := c.SlewRate(); rate != -500 {
		t.Fatalf("SlewRate = %v, want clamped -500 ppm", rate)
	}
}

func TestValidateConfig(t *testing.T) {
	bad := []impl.DisciplineConfig{
		{PanicThreshold: 0, StepThreshold: 0, MaxSlewPPM: 500, SlewWindow: time.Second},
		{PanicThreshold: time.Second, StepThreshold: 2 * time.Second, MaxSlewPPM: 500, SlewWindow: time.Second},
		{PanicThreshold: time.Second, StepThreshold: 0, MaxSlewPPM: 600, SlewWindow: time.Second},
	}
	for i, cfg := range bad {
		if err := impl.NewDiscipline(cfg).Validate(); !errors.Is(err, impl.ErrBadConfig) {
			t.Fatalf("Validate bad config #%d error = %v, want ErrBadConfig", i+1, err)
		}
	}
	if err := newDiscipline().Validate(); err != nil {
		t.Fatalf("Validate good config: %v", err)
	}
}

func TestEnterHoldoverSetsDrift(t *testing.T) {
	c := newDiscipline()
	if drift := c.Drift(); drift != 0 {
		t.Fatalf("Drift before holdover = %v, want 0", drift)
	}
	if err := c.EnterHoldover(clockBase); err != nil {
		t.Fatalf("EnterHoldover: %v", err)
	}
	if !c.InHoldover() {
		t.Fatalf("InHoldover = false, want true")
	}
	if drift := c.Drift(); drift != 100 {
		t.Fatalf("Drift = %v, want 100 ppm", drift)
	}
}

func TestEnterHoldoverTwiceRejected(t *testing.T) {
	c := newDiscipline()
	if err := c.EnterHoldover(clockBase); err != nil {
		t.Fatalf("first EnterHoldover: %v", err)
	}
	if err := c.EnterHoldover(clockBase.Add(time.Second)); !errors.Is(err, impl.ErrHoldover) {
		t.Fatalf("second EnterHoldover error = %v, want ErrHoldover", err)
	}
}

func TestExitHoldoverWithoutHoldover(t *testing.T) {
	c := newDiscipline()
	if err := c.ExitHoldover(0); !errors.Is(err, impl.ErrNotHoldover) {
		t.Fatalf("ExitHoldover error = %v, want ErrNotHoldover", err)
	}
}

func TestExitHoldoverAppliesOffset(t *testing.T) {
	c := newDiscipline()
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	if err := c.EnterHoldover(clockBase); err != nil {
		t.Fatalf("EnterHoldover: %v", err)
	}
	if err := c.ExitHoldover(20 * time.Millisecond); err != nil {
		t.Fatalf("ExitHoldover: %v", err)
	}
	if c.InHoldover() {
		t.Fatalf("InHoldover = true, want false")
	}
	if now := c.Now(); !now.Equal(clockBase.Add(20 * time.Millisecond)) {
		t.Fatalf("Now = %v, want %v", now, clockBase.Add(20*time.Millisecond))
	}
}

func TestSampleDuringHoldoverRejected(t *testing.T) {
	c := newDiscipline()
	if err := c.EnterHoldover(clockBase); err != nil {
		t.Fatalf("EnterHoldover: %v", err)
	}
	if _, err := c.Sample(10*time.Millisecond, 0, clockBase); !errors.Is(err, impl.ErrHoldover) {
		t.Fatalf("Sample error = %v, want ErrHoldover", err)
	}
}

func TestConcurrentNowReads(t *testing.T) {
	c := newDiscipline()
	if err := c.Step(clockBase); err != nil {
		t.Fatalf("Step: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan time.Time, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- c.Now()
		}()
	}
	wg.Wait()
	close(results)
	for got := range results {
		if !got.Equal(clockBase) {
			t.Fatalf("concurrent Now = %v, want %v", got, clockBase)
		}
	}
}
