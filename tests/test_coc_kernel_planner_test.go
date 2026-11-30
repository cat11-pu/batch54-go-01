package task

import (
	"errors"
	"math"
	"sync/atomic"
	"testing"

	impl "gsb/batch54-go-game-b-19"
)

func dofConfig() impl.DofConfig {
	return impl.DofConfig{
		FocusDistance: 2,
		Aperture:      0.8,
		Width:         400,
		Height:        300,
		Sampler: func(impl.Vec2) impl.Color {
			return impl.Color{R: 0.25, G: 0.5, B: 0.75, A: 1}
		},
	}
}

func nearColor(a, b impl.Color) bool {
	return math.Abs(a.R-b.R) <= 1e-12 &&
		math.Abs(a.G-b.G) <= 1e-12 &&
		math.Abs(a.B-b.B) <= 1e-12 &&
		math.Abs(a.A-b.A) <= 1e-12
}

func TestNewDofParameters(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if got := d.FocusDistance(); got != 2 {
		t.Fatalf("focus distance = %v, want 2", got)
	}
	if got := d.Aperture(); got != 0.8 {
		t.Fatalf("aperture = %v, want 0.8", got)
	}
	if got := d.HalfResScale(); got != 1 {
		t.Fatalf("half res scale = %d, want 1", got)
	}
}

func TestFocusRejectsNonPositiveDistance(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if err := d.Focus(0, 0.8); !errors.Is(err, impl.ErrInvalidFocus) {
		t.Fatalf("focus(0) err = %v, want ErrInvalidFocus", err)
	}
	if err := d.Focus(-2, 0.8); !errors.Is(err, impl.ErrInvalidFocus) {
		t.Fatalf("focus(-2) err = %v, want ErrInvalidFocus", err)
	}
	if err := d.Focus(math.NaN(), 0.8); !errors.Is(err, impl.ErrInvalidFocus) {
		t.Fatalf("focus(NaN) err = %v, want ErrInvalidFocus", err)
	}
}

func TestFocusRejectsInvalidAperture(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if err := d.Focus(2, 0); !errors.Is(err, impl.ErrInvalidAperture) {
		t.Fatalf("aperture 0 err = %v, want ErrInvalidAperture", err)
	}
	if err := d.Focus(2, -1); !errors.Is(err, impl.ErrInvalidAperture) {
		t.Fatalf("aperture -1 err = %v, want ErrInvalidAperture", err)
	}
	if err := d.Focus(2, math.NaN()); !errors.Is(err, impl.ErrInvalidAperture) {
		t.Fatalf("aperture NaN err = %v, want ErrInvalidAperture", err)
	}
	if err := d.Focus(2, 17); !errors.Is(err, impl.ErrInvalidAperture) {
		t.Fatalf("aperture 17 err = %v, want ErrInvalidAperture", err)
	}
}

func TestFocusUpdatesParameters(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if err := d.Focus(3, 1); err != nil {
		t.Fatalf("focus(3,1): %v", err)
	}
	if got := d.FocusDistance(); got != 3 {
		t.Fatalf("focus distance = %v, want 3", got)
	}
	if got := d.Aperture(); got != 1 {
		t.Fatalf("aperture = %v, want 1", got)
	}
	if got := d.CoC(6); math.Abs(got-12) > 1e-9 {
		t.Fatalf("coc(6) = %v, want 12", got)
	}
}

func TestCoCFarFieldUsesDepthRatio(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if got := d.CoC(4); math.Abs(got-9.6) > 1e-9 {
		t.Fatalf("coc(4) = %v, want 9.6", got)
	}
	if got := d.CoC(8); math.Abs(got-14.4) > 1e-9 {
		t.Fatalf("coc(8) = %v, want 14.4", got)
	}
}

func TestCoCNearFieldAndInvalidDepth(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if got := d.CoC(1); math.Abs(got+19.2) > 1e-9 {
		t.Fatalf("coc(1) = %v, want -19.2", got)
	}
	if got := d.CoC(1.5); math.Abs(got+6.4) > 1e-9 {
		t.Fatalf("coc(1.5) = %v, want -6.4", got)
	}
	if got := d.CoC(0); got != 0 {
		t.Fatalf("coc(0) = %v, want 0", got)
	}
	if got := d.CoC(-2); got != 0 {
		t.Fatalf("coc(-2) = %v, want 0", got)
	}
}

func TestClampCoCWithinRange(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if got := d.ClampCoC(10); got != 10 {
		t.Fatalf("clamp(10) = %v, want 10", got)
	}
	if got := d.ClampCoC(-8); got != -8 {
		t.Fatalf("clamp(-8) = %v, want -8", got)
	}
}

func TestKernelTapCountGrowsWithSqrt(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if got := d.TapCount(4); got != 8 {
		t.Fatalf("tap count(4) = %d, want 8", got)
	}
	if got := d.TapCount(9); got != 12 {
		t.Fatalf("tap count(9) = %d, want 12", got)
	}
	if got := len(d.Kernel(4, impl.MaxTaps)); got != 8 {
		t.Fatalf("kernel(4) length = %d, want 8", got)
	}
}

func TestKernelRespectsMaxTaps(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	if got := len(d.Kernel(9, 5)); got != 5 {
		t.Fatalf("kernel(9,5) length = %d, want 5", got)
	}
	if got := len(d.Kernel(9, impl.MaxTaps)); got != 12 {
		t.Fatalf("kernel(9,32) length = %d, want 12", got)
	}
}

func TestKernelWeightsSumToOne(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	taps := d.Kernel(12, impl.MaxTaps)
	if len(taps) != 14 {
		t.Fatalf("kernel(12) length = %d, want 14", len(taps))
	}
	sum := 0.0
	for _, tap := range taps {
		sum += tap.Weight
		if math.Abs(tap.Weight-1.0/14.0) > 1e-12 {
			t.Fatalf("tap weight = %v, want %v", tap.Weight, 1.0/14.0)
		}
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Fatalf("weight sum = %v, want 1", sum)
	}
}

func TestKernelOffsetsBoundedByHalfCoC(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	taps := d.Kernel(12, impl.MaxTaps)
	if len(taps) == 0 {
		t.Fatalf("kernel is empty")
	}
	maxOffset := 0.0
	for _, tap := range taps {
		if m := math.Hypot(tap.Offset.X, tap.Offset.Y); m > maxOffset {
			maxOffset = m
		}
	}
	if maxOffset == 0 {
		t.Fatalf("every kernel offset is zero")
	}
	if maxOffset > 6+1e-9 {
		t.Fatalf("max kernel offset = %v, want <= 6", maxOffset)
	}
}

func TestKernelNegativeCoCMirrored(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	pos := d.Kernel(9, impl.MaxTaps)
	neg := d.Kernel(-9, impl.MaxTaps)
	if len(pos) != 12 || len(neg) != 12 {
		t.Fatalf("kernel lengths = %d/%d, want 12/12", len(pos), len(neg))
	}
	for i := range pos {
		mp := math.Hypot(pos[i].Offset.X, pos[i].Offset.Y)
		mn := math.Hypot(neg[i].Offset.X, neg[i].Offset.Y)
		if math.Abs(mp-mn) > 1e-9 {
			t.Fatalf("tap %d magnitude %v != %v", i, mp, mn)
		}
		if math.Abs(pos[i].Weight-neg[i].Weight) > 1e-12 {
			t.Fatalf("tap %d weight %v != %v", i, pos[i].Weight, neg[i].Weight)
		}
	}
}

func TestGatherAveragesSampler(t *testing.T) {
	var calls int32
	cfg := dofConfig()
	cfg.Sampler = func(impl.Vec2) impl.Color {
		atomic.AddInt32(&calls, 1)
		return impl.Color{R: 0.25, G: 0.5, B: 0.75, A: 1}
	}
	d := impl.NewDofSample(cfg)
	got := d.Gather(impl.Vec2{X: 0.3, Y: 0.4}, 12)
	want := impl.Color{R: 0.25, G: 0.5, B: 0.75, A: 1}
	if !nearColor(got, want) {
		t.Fatalf("gathered color = %+v, want %+v", got, want)
	}
	if got := atomic.LoadInt32(&calls); got != 14 {
		t.Fatalf("sampler calls = %d, want 14", got)
	}
}

func TestCompositeLerpsByCoC(t *testing.T) {
	d := impl.NewDofSample(dofConfig())
	sharp := impl.Color{R: 1, G: 0, B: 0, A: 1}
	blurred := impl.Color{R: 0, G: 0, B: 1, A: 1}
	if got := d.Composite(sharp, blurred, 12); !nearColor(got, impl.Color{R: 0.5, G: 0, B: 0.5, A: 1}) {
		t.Fatalf("composite(12) = %+v, want 0.5/0/0.5/1", got)
	}
	if got := d.Composite(sharp, blurred, -6); !nearColor(got, impl.Color{R: 0.75, G: 0, B: 0.25, A: 1}) {
		t.Fatalf("composite(-6) = %+v, want 0.75/0/0.25/1", got)
	}
}

func TestHalfResScaleFromConfig(t *testing.T) {
	if got := impl.NewDofSample(dofConfig()).HalfResScale(); got != 1 {
		t.Fatalf("full res scale = %d, want 1", got)
	}
	cfg := dofConfig()
	cfg.HalfRes = true
	if got := impl.NewDofSample(cfg).HalfResScale(); got != 2 {
		t.Fatalf("half res scale = %d, want 2", got)
	}
}
