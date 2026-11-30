package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-17"
)

func shakeConfig(seed uint64) impl.ShakeConfig {
	return impl.ShakeConfig{DecayPerSecond: 2, NoiseFrequency: 8, Seed: seed}
}

func offsetMagnitude(o impl.ShakeOffset) float64 {
	return math.Hypot(o.Translation.X, o.Translation.Y)
}

func TestInitialStateFromConfig(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(99))
	if got := c.Trauma(); got != 0 {
		t.Fatalf("initial trauma = %v, want 0", got)
	}
	if got := c.Elapsed(); got != 0 {
		t.Fatalf("initial elapsed = %v, want 0", got)
	}
	s := c.Snapshot()
	if s.Seed != 99 {
		t.Fatalf("snapshot seed = %d, want 99", s.Seed)
	}
	if s.Trauma != 0 {
		t.Fatalf("snapshot trauma = %v, want 0", s.Trauma)
	}
}

func TestAddAccumulatesTrauma(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(1))
	c.Add(0.4)
	c.Add(0.3)
	if got := c.Trauma(); math.Abs(got-0.7) > 1e-9 {
		t.Fatalf("trauma after adds = %v, want 0.7", got)
	}
	c.Add(0)
	if got := c.Trauma(); math.Abs(got-0.7) > 1e-9 {
		t.Fatalf("zero add changed trauma to %v", got)
	}
}

func TestAddIgnoresNegativeAndNaN(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(2))
	c.Add(0.25)
	c.Add(-0.5)
	c.Add(math.NaN())
	if got := c.Trauma(); math.Abs(got-0.25) > 1e-9 {
		t.Fatalf("trauma = %v, want 0.25 after invalid adds", got)
	}
}

func TestDecayUsesExponentialRate(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(3))
	c.Add(1)
	got := c.Decay(0.5)
	want := math.Exp(-1)
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("decayed trauma = %v, want %v", got, want)
	}
	if math.Abs(c.Trauma()-want) > 1e-9 {
		t.Fatalf("trauma() = %v, want %v", c.Trauma(), want)
	}
}

func TestDecaySnapsBelowFloorToZero(t *testing.T) {
	c := impl.NewCameraTrauma(impl.ShakeConfig{DecayPerSecond: 20, NoiseFrequency: 8, Seed: 4})
	c.Add(1)
	if got := c.Decay(10); got != 0 {
		t.Fatalf("decay below floor = %v, want exactly 0", got)
	}
	if got := c.Trauma(); got != 0 {
		t.Fatalf("trauma below floor = %v, want exactly 0", got)
	}
	c.Add(0.5)
	if got := c.Trauma(); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("trauma after refill = %v, want 0.5", got)
	}
}

func TestDecayNonPositiveDeltaKeepsTrauma(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(5))
	c.Add(0.5)
	if got := c.Decay(0); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("decay(0) = %v, want 0.5", got)
	}
	if got := c.Decay(-2); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("decay(-2) = %v, want 0.5", got)
	}
	if got := c.Trauma(); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("trauma after non-positive decay = %v, want 0.5", got)
	}
}

func TestResetClearsTraumaAndClock(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(6))
	c.Add(1)
	if err := c.Advance(0.5, 1); err != nil {
		t.Fatalf("advance: %v", err)
	}
	c.Reset()
	if got := c.Trauma(); got != 0 {
		t.Fatalf("trauma after reset = %v, want 0", got)
	}
	if got := c.Elapsed(); got != 0 {
		t.Fatalf("elapsed after reset = %v, want 0", got)
	}
	if off := c.Offset(0.5); off != (impl.ShakeOffset{}) {
		t.Fatalf("offset after reset = %+v, want zero", off)
	}
}

func TestOffsetRespectsCaps(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(7))
	c.Add(1)
	nonzero := false
	for _, at := range []float64{0.07, 0.31, 0.52, 1.13, 2.47, 3.91} {
		off := c.Offset(at)
		if m := offsetMagnitude(off); m > impl.MaxShakeTranslation+1e-9 {
			t.Fatalf("t=%v translation magnitude %v exceeds cap %v", at, m, impl.MaxShakeTranslation)
		}
		if math.Abs(off.Rotation) > impl.MaxShakeRotationDeg+1e-9 {
			t.Fatalf("t=%v rotation %v exceeds cap %v", at, off.Rotation, impl.MaxShakeRotationDeg)
		}
		if off != (impl.ShakeOffset{}) {
			nonzero = true
		}
	}
	if !nonzero {
		t.Fatalf("every sampled offset is zero at full trauma")
	}
}

func TestOffsetAmplitudeScalesWithTrauma(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(8))
	c.Add(0.5)
	nonzero := false
	for _, at := range []float64{0.11, 0.44, 0.83, 1.62} {
		off := c.Offset(at)
		if m := offsetMagnitude(off); m > impl.MaxShakeTranslation*0.5+1e-9 {
			t.Fatalf("t=%v translation magnitude %v exceeds half-trauma cap %v", at, m, impl.MaxShakeTranslation*0.5)
		}
		if math.Abs(off.Rotation) > impl.MaxShakeRotationDeg*0.5+1e-9 {
			t.Fatalf("t=%v rotation %v exceeds half-trauma cap %v", at, off.Rotation, impl.MaxShakeRotationDeg*0.5)
		}
		if off != (impl.ShakeOffset{}) {
			nonzero = true
		}
	}
	if !nonzero {
		t.Fatalf("every sampled offset is zero at half trauma")
	}
}

func TestOffsetVariesWithAccumulatedTime(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(9))
	c.Add(1)
	a := c.Offset(0.13)
	b := c.Offset(0.87)
	if a == b {
		t.Fatalf("offset at t=0.13 equals offset at t=0.87: %+v", a)
	}
}

func TestScaleAppliesAndValidates(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(10))
	c.Add(1)
	if err := c.Scale(0.5, 0.5); err != nil {
		t.Fatalf("scale(0.5,0.5): %v", err)
	}
	off := c.Offset(0.41)
	if m := offsetMagnitude(off); m > impl.MaxShakeTranslation*0.5+1e-9 {
		t.Fatalf("scaled translation magnitude %v exceeds %v", m, impl.MaxShakeTranslation*0.5)
	}
	if math.Abs(off.Rotation) > impl.MaxShakeRotationDeg*0.5+1e-9 {
		t.Fatalf("scaled rotation %v exceeds %v", off.Rotation, impl.MaxShakeRotationDeg*0.5)
	}
	if err := c.Scale(-0.1, 0.5); !errors.Is(err, impl.ErrInvalidScale) {
		t.Fatalf("scale(-0.1,0.5) err = %v, want ErrInvalidScale", err)
	}
	if err := c.Scale(0.5, 1.2); !errors.Is(err, impl.ErrInvalidScale) {
		t.Fatalf("scale(0.5,1.2) err = %v, want ErrInvalidScale", err)
	}
	if err := c.Scale(math.NaN(), 0.5); !errors.Is(err, impl.ErrInvalidScale) {
		t.Fatalf("scale(NaN,0.5) err = %v, want ErrInvalidScale", err)
	}
	after := c.Offset(0.41)
	if m := offsetMagnitude(after); m > impl.MaxShakeTranslation*0.5+1e-9 {
		t.Fatalf("rejected scale changed amplitudes, magnitude %v", m)
	}
}

func TestSetSeedChangesNoiseSequence(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(0))
	c.Add(1)
	c.SetSeed(11)
	a := c.Offset(0.6)
	c.SetSeed(12)
	b := c.Offset(0.6)
	if a == b {
		t.Fatalf("seed change did not alter the offset: %+v", a)
	}
	if got := c.Snapshot().Seed; got != 12 {
		t.Fatalf("snapshot seed = %d, want 12", got)
	}
}

func TestApplyToComposesOffset(t *testing.T) {
	view := impl.Matrix{1, 0, 0, 1, 10, 20}
	c := impl.NewCameraTrauma(shakeConfig(13))
	if got := c.ApplyTo(view); got != view {
		t.Fatalf("zero-trauma apply = %v, want view %v", got, view)
	}
	c.Add(1)
	off := c.Offset(0.5)
	rad := off.Rotation * math.Pi / 180
	co, si := math.Cos(rad), math.Sin(rad)
	want := impl.Matrix{
		co, si, -si, co,
		co*view[4] - si*view[5] + off.Translation.X,
		si*view[4] + co*view[5] + off.Translation.Y,
	}
	got := c.ApplyTo(view)
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("component %d = %v, want %v (matrix %v)", i, got[i], want[i], got)
		}
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(14))
	c.Add(0.6)
	if err := c.Advance(0.25, 1); err != nil {
		t.Fatalf("advance: %v", err)
	}
	if err := c.Scale(0.5, 0.75); err != nil {
		t.Fatalf("scale: %v", err)
	}
	snap := c.Snapshot()
	c.Add(0.3)
	if err := c.Advance(0.5, 1); err != nil {
		t.Fatalf("advance: %v", err)
	}
	if err := c.Scale(1, 1); err != nil {
		t.Fatalf("scale: %v", err)
	}
	if err := c.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := c.Trauma(); math.Abs(got-0.6) > 1e-9 {
		t.Fatalf("trauma after restore = %v, want 0.6", got)
	}
	if got := c.Elapsed(); math.Abs(got-0.25) > 1e-9 {
		t.Fatalf("elapsed after restore = %v, want 0.25", got)
	}
	now := c.Snapshot()
	if now.TranslationScale != 0.5 || now.RotationScale != 0.75 || now.Seed != snap.Seed {
		t.Fatalf("restored snapshot = %+v, want scales 0.5/0.75 seed %d", now, snap.Seed)
	}
	bad := snap
	bad.Trauma = math.NaN()
	if err := c.Restore(bad); !errors.Is(err, impl.ErrInvalidState) {
		t.Fatalf("restore(NaN trauma) err = %v, want ErrInvalidState", err)
	}
	bad = snap
	bad.Elapsed = -1
	if err := c.Restore(bad); !errors.Is(err, impl.ErrInvalidState) {
		t.Fatalf("restore(negative elapsed) err = %v, want ErrInvalidState", err)
	}
	if err := c.Advance(-1, 1); !errors.Is(err, impl.ErrInvalidAdvance) {
		t.Fatalf("advance(-1) err = %v, want ErrInvalidAdvance", err)
	}
}

func TestConcurrentAddAccumulates(t *testing.T) {
	c := impl.NewCameraTrauma(shakeConfig(15))
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Add(0.002)
		}()
	}
	wg.Wait()
	if got := c.Trauma(); math.Abs(got-0.4) > 1e-9 {
		t.Fatalf("trauma after concurrent adds = %v, want 0.4", got)
	}
}
