package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-17"
)

var flapBase = time.Date(2026, 7, 5, 6, 20, 0, 0, time.UTC)

func newDamper() *impl.Damper {
	return impl.NewDamper(impl.DamperConfig{
		HalfLife:          300 * time.Second,
		PenaltyPerFlap:    1000,
		SuppressThreshold: 2500,
		ReuseThreshold:    1000,
		MaxSuppress:       600 * time.Second,
		MaxEntries:        64,
	})
}

func TestPenalizeAccumulates(t *testing.T) {
	d := impl.NewDamper(impl.DamperConfig{HalfLife: 300 * time.Second, PenaltyPerFlap: 400, SuppressThreshold: 2500, ReuseThreshold: 1000, MaxSuppress: 600 * time.Second, MaxEntries: 64})
	first, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase)
	if err != nil {
		t.Fatalf("first Penalize: %v", err)
	}
	if first != 400 {
		t.Fatalf("first penalty = %v, want 400", first)
	}
	second, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase)
	if err != nil {
		t.Fatalf("second Penalize: %v", err)
	}
	if second != 800 {
		t.Fatalf("second penalty = %v, want 800", second)
	}
}

func TestPenalizeRejectsEmptyPrefix(t *testing.T) {
	d := newDamper()
	if _, err := d.Penalize("", "192.0.2.1", flapBase); !errors.Is(err, impl.ErrBadKey) {
		t.Fatalf("Penalize error = %v, want ErrBadKey", err)
	}
}

func TestPenalizeRejectsEmptyNeighbor(t *testing.T) {
	d := newDamper()
	if _, err := d.Penalize("10.0.0.0/24", "", flapBase); !errors.Is(err, impl.ErrBadKey) {
		t.Fatalf("Penalize error = %v, want ErrBadKey", err)
	}
}

func TestStateReturnsPenalty(t *testing.T) {
	d := newDamper()
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("Penalize: %v", err)
	}
	st, err := d.State("10.0.0.0/24", "192.0.2.1", flapBase)
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if st.Penalty != 1000 {
		t.Fatalf("Penalty = %v, want 1000", st.Penalty)
	}
	if st.Prefix != "10.0.0.0/24" || st.Neighbor != "192.0.2.1" {
		t.Fatalf("State = %+v, want prefix and neighbor preserved", st)
	}
	if st.Suppressed {
		t.Fatalf("Suppressed = true, want false below threshold")
	}
}

func TestStateUnknownEntryZero(t *testing.T) {
	d := newDamper()
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("Penalize: %v", err)
	}
	known, err := d.State("10.0.0.0/24", "192.0.2.1", flapBase)
	if err != nil {
		t.Fatalf("State known: %v", err)
	}
	if known.Penalty != 1000 {
		t.Fatalf("known Penalty = %v, want 1000", known.Penalty)
	}
	other, err := d.State("10.9.0.0/24", "192.0.2.9", flapBase)
	if err != nil {
		t.Fatalf("State unknown: %v", err)
	}
	if other.Penalty != 0 || other.Suppressed {
		t.Fatalf("unknown State = %+v, want zero and not suppressed", other)
	}
}

func TestSuppressWhenThresholdReached(t *testing.T) {
	d := newDamper()
	var last float64
	for i := 0; i < 3; i++ {
		p, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase)
		if err != nil {
			t.Fatalf("Penalize #%d: %v", i+1, err)
		}
		last = p
	}
	if last != 3000 {
		t.Fatalf("penalty = %v, want 3000", last)
	}
	st, err := d.State("10.0.0.0/24", "192.0.2.1", flapBase)
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if !st.Suppressed {
		t.Fatalf("Suppressed = false, want true above threshold")
	}
	if n := d.Stats().Suppressed; n != 1 {
		t.Fatalf("Stats.Suppressed = %d, want 1", n)
	}
}

func TestSetThresholdsRejectsInverted(t *testing.T) {
	d := newDamper()
	if err := d.SetThresholds(1000, 2000); !errors.Is(err, impl.ErrBadThreshold) {
		t.Fatalf("SetThresholds(1000,2000) error = %v, want ErrBadThreshold", err)
	}
	if err := d.SetThresholds(0, 100); !errors.Is(err, impl.ErrBadThreshold) {
		t.Fatalf("SetThresholds(0,100) error = %v, want ErrBadThreshold", err)
	}
	if err := d.SetThresholds(1500, 500); err != nil {
		t.Fatalf("SetThresholds(1500,500): %v", err)
	}
}

func TestSetThresholdsChangesSuppression(t *testing.T) {
	d := newDamper()
	if err := d.SetThresholds(1500, 500); err != nil {
		t.Fatalf("SetThresholds: %v", err)
	}
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("first Penalize: %v", err)
	}
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("second Penalize: %v", err)
	}
	st, err := d.State("10.0.0.0/24", "192.0.2.1", flapBase)
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if !st.Suppressed {
		t.Fatalf("Suppressed = false, want true with lowered threshold")
	}
}

func TestDecayAfterManyHalfLives(t *testing.T) {
	d := impl.NewDamper(impl.DamperConfig{HalfLife: 10 * time.Second, PenaltyPerFlap: 800, SuppressThreshold: 2500, ReuseThreshold: 1000, MaxSuppress: 600 * time.Second, MaxEntries: 64})
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("Penalize: %v", err)
	}
	if got := d.Decay("10.0.0.0/24", "192.0.2.1", flapBase); got != 800 {
		t.Fatalf("Decay at penalty time = %v, want 800", got)
	}
	if got := d.Decay("10.0.0.0/24", "192.0.2.1", flapBase.Add(time.Hour)); got >= 1 {
		t.Fatalf("Decay after many half lives = %v, want near zero", got)
	}
}

func TestDecayClampsNegativeElapsed(t *testing.T) {
	d := impl.NewDamper(impl.DamperConfig{HalfLife: 10 * time.Second, PenaltyPerFlap: 800, SuppressThreshold: 2500, ReuseThreshold: 1000, MaxSuppress: 600 * time.Second, MaxEntries: 64})
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("Penalize: %v", err)
	}
	if got := d.Decay("10.0.0.0/24", "192.0.2.1", flapBase.Add(-5*time.Second)); got != 800 {
		t.Fatalf("Decay with older time = %v, want 800", got)
	}
}

func TestReusableAfterDecay(t *testing.T) {
	d := impl.NewDamper(impl.DamperConfig{HalfLife: 10 * time.Second, PenaltyPerFlap: 600, SuppressThreshold: 2500, ReuseThreshold: 500, MaxSuppress: 600 * time.Second, MaxEntries: 64})
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("Penalize: %v", err)
	}
	if d.Reusable("10.0.0.0/24", "192.0.2.1", flapBase) {
		t.Fatalf("Reusable right after penalty = true, want false")
	}
	later := flapBase.Add(time.Hour)
	if got := d.Decay("10.0.0.0/24", "192.0.2.1", later); got >= 500 {
		t.Fatalf("Decay after an hour = %v, want below reuse threshold", got)
	}
	if !d.Reusable("10.0.0.0/24", "192.0.2.1", later) {
		t.Fatalf("Reusable after full decay = false, want true")
	}
}

func TestMaxSuppressUntilTracksCap(t *testing.T) {
	d := newDamper()
	for i := 0; i < 3; i++ {
		if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
			t.Fatalf("Penalize #%d: %v", i+1, err)
		}
	}
	until := d.MaxSuppressUntil("10.0.0.0/24", flapBase.Add(time.Second))
	if want := flapBase.Add(600 * time.Second); !until.Equal(want) {
		t.Fatalf("MaxSuppressUntil = %v, want %v", until, want)
	}
	if other := d.MaxSuppressUntil("10.9.0.0/24", flapBase); !other.IsZero() {
		t.Fatalf("MaxSuppressUntil unknown prefix = %v, want zero", other)
	}
}

func TestResetClearsEntry(t *testing.T) {
	d := newDamper()
	if _, err := d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase); err != nil {
		t.Fatalf("Penalize: %v", err)
	}
	if !d.Reset("10.0.0.0/24", "192.0.2.1") {
		t.Fatalf("Reset = false, want true")
	}
	if n := d.Stats().Entries; n != 0 {
		t.Fatalf("Entries = %d, want 0", n)
	}
	st, err := d.State("10.0.0.0/24", "192.0.2.1", flapBase)
	if err != nil {
		t.Fatalf("State after reset: %v", err)
	}
	if st.Penalty != 0 {
		t.Fatalf("Penalty after reset = %v, want 0", st.Penalty)
	}
	if d.Reset("10.0.0.0/24", "192.0.2.1") {
		t.Fatalf("second Reset = true, want false")
	}
}

func TestConcurrentPenalizeDistinctNeighbors(t *testing.T) {
	d := impl.NewDamper(impl.DamperConfig{HalfLife: time.Minute, PenaltyPerFlap: 1, SuppressThreshold: 1000, ReuseThreshold: 500, MaxSuppress: time.Minute, MaxEntries: 100})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = d.Penalize("10.0.0.0/24", fmt.Sprintf("192.0.2.%d", i+1), flapBase)
		}(i)
	}
	wg.Wait()
	st := d.Stats()
	if st.Entries != 20 {
		t.Fatalf("Entries = %d, want 20", st.Entries)
	}
	if st.Penalties != 20 {
		t.Fatalf("Penalties = %d, want 20", st.Penalties)
	}
}

func TestConcurrentPenalizeSameKey(t *testing.T) {
	d := impl.NewDamper(impl.DamperConfig{HalfLife: time.Minute, PenaltyPerFlap: 1, SuppressThreshold: 1000, ReuseThreshold: 500, MaxSuppress: time.Minute, MaxEntries: 100})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = d.Penalize("10.0.0.0/24", "192.0.2.1", flapBase)
		}()
	}
	wg.Wait()
	if got := d.Decay("10.0.0.0/24", "192.0.2.1", flapBase); got != 20 {
		t.Fatalf("Decay = %v, want 20 after concurrent penalties", got)
	}
	if st := d.Stats(); st.Penalties != 20 {
		t.Fatalf("Penalties = %d, want 20", st.Penalties)
	}
}
