package task

import (
	"math"
	"testing"

	impl "gsb/batch54-go-game-b-16"
)

const eps = 1e-9

func TestFootprintAxisLengths(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	e := fp.Footprint(2, 0, 0, 1)
	if e.Degenerate {
		t.Fatalf("Footprint unexpectedly degenerate: %+v", e)
	}
	if math.Abs(e.Major-2) > eps {
		t.Fatalf("Major = %v, want 2", e.Major)
	}
	if math.Abs(e.Minor-1) > eps {
		t.Fatalf("Minor = %v, want 1", e.Minor)
	}
}

func TestFootprintClampsMinorFloor(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	e := fp.Footprint(2, 0, 0, 0)
	if math.Abs(e.Major-2) > eps {
		t.Fatalf("Major = %v, want 2", e.Major)
	}
	if math.Abs(e.Minor-impl.MinAxis) > eps {
		t.Fatalf("Minor = %v, want %v", e.Minor, impl.MinAxis)
	}
}

func TestLodScalesLogarithmically(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	if got := fp.Lod(impl.Ellipse{Major: 2, Minor: 1}); math.Abs(got-1) > eps {
		t.Fatalf("Lod(major=2) = %v, want 1", got)
	}
	if got := fp.Lod(impl.Ellipse{Major: 32, Minor: 4}); math.Abs(got-5) > eps {
		t.Fatalf("Lod(major=32) = %v, want 5", got)
	}
}

func TestAnisoRatioForElongated(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	if got := fp.AnisoRatio(impl.Ellipse{Major: 4, Minor: 1}); math.Abs(got-4) > eps {
		t.Fatalf("AnisoRatio(4,1) = %v, want 4", got)
	}
}

func TestAnisoRatioFloorsMinor(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	if got := fp.AnisoRatio(impl.Ellipse{Major: 4, Minor: 0}); math.Abs(got-8) > eps {
		t.Fatalf("AnisoRatio(4,0) = %v, want 8", got)
	}
}

func TestTapBudgetEvenCount(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	if got := fp.TapBudget(2.5); got != 6 {
		t.Fatalf("TapBudget(2.5) = %d, want 6", got)
	}
	if got := fp.TapBudget(4); got != 8 {
		t.Fatalf("TapBudget(4) = %d, want 8", got)
	}
}

func TestTapsCountFromRatio(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	taps := fp.Taps(impl.Ellipse{Major: 4, Minor: 1}, 16)
	if len(taps) != 8 {
		t.Fatalf("Taps count = %d, want 8", len(taps))
	}
}

func TestTapsWeightsSumToOne(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	taps := fp.Taps(impl.Ellipse{Major: 4, Minor: 1}, 16)
	if len(taps) != 8 {
		t.Fatalf("Taps count = %d, want 8", len(taps))
	}
	sum := 0.0
	for _, tap := range taps {
		if tap.Weight <= 0 {
			t.Fatalf("tap weight = %v, want positive", tap.Weight)
		}
		sum += tap.Weight
	}
	if math.Abs(sum-1) > eps {
		t.Fatalf("tap weights sum = %v, want 1", sum)
	}
}

func TestTapsPositionsSpread(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	taps := fp.Taps(impl.Ellipse{Major: 4, Minor: 1}, 16)
	if len(taps) != 8 {
		t.Fatalf("Taps count = %d, want 8", len(taps))
	}
	if taps[0].UV.X >= 0 {
		t.Fatalf("first tap X = %v, want negative", taps[0].UV.X)
	}
	if taps[len(taps)-1].UV.X <= 0 {
		t.Fatalf("last tap X = %v, want positive", taps[len(taps)-1].UV.X)
	}
	for i := 1; i < len(taps); i++ {
		if taps[i].UV.X <= taps[i-1].UV.X {
			t.Fatalf("taps not strictly increasing at %d: %v then %v", i, taps[i-1].UV.X, taps[i].UV.X)
		}
	}
}

func TestClampRatioBounds(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	if got := fp.ClampRatio(0.25, 8); math.Abs(got-1) > eps {
		t.Fatalf("ClampRatio(0.25,8) = %v, want 1", got)
	}
	if got := fp.ClampRatio(4, 8); math.Abs(got-4) > eps {
		t.Fatalf("ClampRatio(4,8) = %v, want 4", got)
	}
}

func TestWrapRepeatFraction(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	got := fp.WrapUV(impl.Vec2{X: 1.25, Y: -0.5}, impl.WrapRepeat)
	if math.Abs(got.X-0.25) > eps || math.Abs(got.Y-0.5) > eps {
		t.Fatalf("WrapUV repeat = %+v, want {0.25 0.5}", got)
	}
}

func TestWrapClampRange(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	got := fp.WrapUV(impl.Vec2{X: -0.5, Y: 1.5}, impl.WrapClamp)
	if math.Abs(got.X) > eps || math.Abs(got.Y-1) > eps {
		t.Fatalf("WrapUV clamp = %+v, want {0 1}", got)
	}
}

func TestWrapMirrorTriangle(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	got := fp.WrapUV(impl.Vec2{X: 1.25, Y: -0.25}, impl.WrapMirror)
	if math.Abs(got.X-0.75) > eps || math.Abs(got.Y-0.25) > eps {
		t.Fatalf("WrapUV mirror = %+v, want {0.75 0.25}", got)
	}
}

func TestCostAccumulates(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	e := impl.Ellipse{Major: 2, Minor: 1}
	for i := 0; i < 2; i++ {
		taps := fp.Taps(e, 16)
		if len(taps) != 4 {
			t.Fatalf("Taps count = %d, want 4", len(taps))
		}
	}
	if got := fp.Cost(); got != 8 {
		t.Fatalf("Cost = %d, want 8", got)
	}
	fp.Reset()
	if got := fp.Cost(); got != 0 {
		t.Fatalf("Cost after Reset = %d, want 0", got)
	}
}

func TestStatsTrackCalls(t *testing.T) {
	fp := impl.NewSampleFootprint(16)
	fp.Footprint(2, 0, 0, 1)
	fp.Footprint(4, 0, 0, 2)
	if got := fp.Stats().Calls; got != 2 {
		t.Fatalf("Stats().Calls = %d, want 2", got)
	}
	if taps := fp.Taps(impl.Ellipse{Major: 4, Minor: 1}, 16); len(taps) != 8 {
		t.Fatalf("Taps count = %d, want 8", len(taps))
	}
	if got := fp.Stats().Taps; got != 8 {
		t.Fatalf("Stats().Taps = %d, want 8", got)
	}
}
