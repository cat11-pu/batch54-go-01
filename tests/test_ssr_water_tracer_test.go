package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-03"
)

func blocks(w, h int) int {
	return ((w + 1) / 2) * ((h + 1) / 2)
}

func flatLevels(w, h int, depth float32) []impl.PyramidLevel {
	fill := func(n int) []float32 {
		s := make([]float32, n)
		for i := range s {
			s[i] = depth
		}
		return s
	}
	return []impl.PyramidLevel{{
		Width:    w,
		Height:   h,
		MinDepth: fill(blocks(w, h)),
		MaxDepth: fill(blocks(w, h)),
	}}
}

func twoLevels() []impl.PyramidLevel {
	return []impl.PyramidLevel{
		{Width: 4, Height: 4, MinDepth: make([]float32, blocks(4, 4)), MaxDepth: make([]float32, blocks(4, 4))},
		{Width: 2, Height: 2, MinDepth: make([]float32, blocks(2, 2)), MaxDepth: make([]float32, blocks(2, 2))},
	}
}

func TestNewReflectionRayInitialState(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, MaxTaps: 16, Thickness: 0.3, Near: 0.1, Far: 100})
	if r == nil {
		t.Fatal("want tracer, got nil")
	}
	if got := r.Generation(); got != 0 {
		t.Fatalf("generation = %d, want 0", got)
	}
	if got := r.CacheSize(); got != 0 {
		t.Fatalf("cache size = %d, want 0", got)
	}
	if got := r.Taps(); got != 0 {
		t.Fatalf("taps = %d, want 0", got)
	}
	if got := r.Thickness(); math.Abs(got-0.3) > 1e-12 {
		t.Fatalf("thickness = %v, want 0.3", got)
	}
}

func TestNewReflectionRayClampsThickness(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Thickness: -2, Near: 0.1, Far: 100})
	if got := r.Thickness(); math.Abs(got-impl.DefaultThickness) > 1e-12 {
		t.Fatalf("thickness = %v, want default %v", got, impl.DefaultThickness)
	}
}

func TestBudgetRejectsOverflow(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Near: 0.1, Far: 100})
	if err := r.Budget(impl.MaxTaps); err != nil {
		t.Fatalf("budget 48: %v", err)
	}
	if err := r.Budget(impl.MaxTaps + 1); !errors.Is(err, impl.ErrTapBudget) {
		t.Fatalf("want ErrTapBudget, got %v", err)
	}
}

func TestBudgetRejectsNonPositive(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Near: 0.1, Far: 100})
	if err := r.Budget(0); !errors.Is(err, impl.ErrInvalidBudget) {
		t.Fatalf("want ErrInvalidBudget for 0, got %v", err)
	}
	if err := r.Budget(-4); !errors.Is(err, impl.ErrInvalidBudget) {
		t.Fatalf("want ErrInvalidBudget for -4, got %v", err)
	}
}

func TestPyramidRebuildIncrementsGeneration(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Near: 0.1, Far: 100})
	r.SetDepthPyramid(flatLevels(4, 4, 0.5))
	if got := r.Generation(); got != 1 {
		t.Fatalf("generation = %d, want 1", got)
	}
	r.SetDepthPyramid(flatLevels(4, 4, 0.5))
	if got := r.Generation(); got != 2 {
		t.Fatalf("generation = %d, want 2", got)
	}
}

func TestPyramidRejectsNonDescendingLevels(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Near: 0.1, Far: 100})
	r.SetDepthPyramid(twoLevels())
	if got := r.Generation(); got != 1 {
		t.Fatalf("generation after valid set = %d, want 1", got)
	}
	bad := []impl.PyramidLevel{
		{Width: 4, Height: 4, MinDepth: make([]float32, blocks(4, 4)), MaxDepth: make([]float32, blocks(4, 4))},
		{Width: 4, Height: 4, MinDepth: make([]float32, blocks(4, 4)), MaxDepth: make([]float32, blocks(4, 4))},
	}
	r.SetDepthPyramid(bad)
	if got := r.Generation(); got != 1 {
		t.Fatalf("generation after invalid set = %d, want 1", got)
	}
}

func TestTraceHitsSurfaceWithinThickness(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, MaxTaps: 4, Thickness: 0.25, Near: 0.1, Far: 100})
	r.SetDepthPyramid(flatLevels(4, 4, 0.5))
	h := r.Trace(impl.Vec3{X: 0.5, Y: 0.5, Z: 0.1}, impl.Vec3{X: 0, Y: 0, Z: 1}, 0.6)
	if !h.Hit {
		t.Fatal("want hit, got miss")
	}
	if math.Abs(h.Depth-0.55) > 1e-9 {
		t.Fatalf("hit depth = %v, want 0.55", h.Depth)
	}
	if math.Abs(h.BackDepth-0.5) > 1e-9 {
		t.Fatalf("hit back depth = %v, want 0.5", h.BackDepth)
	}
	if math.Abs(h.UV.X-0.5) > 1e-9 || math.Abs(h.UV.Y-0.5) > 1e-9 {
		t.Fatalf("hit uv = %+v, want (0.5,0.5)", h.UV)
	}
	if got := r.Taps(); got != 3 {
		t.Fatalf("taps = %d, want 3", got)
	}
}

func TestTraceExhaustsBudgetOnMiss(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, MaxTaps: 8, Thickness: 0.1, Near: 0.1, Far: 100})
	r.SetDepthPyramid(flatLevels(4, 4, 1.0))
	h := r.Trace(impl.Vec3{X: 0.5, Y: 0.5, Z: 0.1}, impl.Vec3{X: 0, Y: 0, Z: 1}, 0.8)
	if h.Hit {
		t.Fatal("want miss, got hit")
	}
	if got := r.Taps(); got != 8 {
		t.Fatalf("taps = %d, want 8", got)
	}
}

func TestTraceReturnsNearestHit(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, MaxTaps: 4, Thickness: 0.3, Near: 0.1, Far: 100})
	r.SetDepthPyramid(flatLevels(4, 4, 0.3))
	h := r.Trace(impl.Vec3{X: 0.5, Y: 0.5, Z: 0.1}, impl.Vec3{X: 0, Y: 0, Z: 1}, 0.6)
	if !h.Hit {
		t.Fatal("want hit, got miss")
	}
	if math.Abs(h.Depth-0.4) > 1e-9 {
		t.Fatalf("hit depth = %v, want nearest 0.4", h.Depth)
	}
	if got := r.Taps(); got != 2 {
		t.Fatalf("taps = %d, want 2", got)
	}
}

func TestValidateAcceptsThinHit(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Thickness: 0.25, Near: 0.1, Far: 100})
	ok := impl.Hit{Hit: true, UV: impl.Vec2{X: 0.5, Y: 0.5}, Depth: 0.5, BackDepth: 0.6}
	if !r.Validate(ok) {
		t.Fatal("thin hit must be valid")
	}
	miss := impl.Hit{Hit: false, Depth: 0.5, BackDepth: 0.5}
	if r.Validate(miss) {
		t.Fatal("miss must not be valid")
	}
}

func TestFallbackUsesCubemapSample(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Near: 0.1, Far: 100})
	want := impl.Color{R: 0.2, G: 0.4, B: 0.6, A: 1}
	got := r.Fallback(impl.Hit{Hit: false}, impl.CubemapSample{Color: want, Valid: true})
	if math.Abs(got.R-0.2) > 1e-12 || math.Abs(got.G-0.4) > 1e-12 || math.Abs(got.B-0.6) > 1e-12 {
		t.Fatalf("fallback color = %+v, want %+v", got, want)
	}
}

func TestFallbackDefaultsToOpaqueBlack(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Near: 0.1, Far: 100})
	got := r.Fallback(impl.Hit{Hit: false}, impl.CubemapSample{Valid: false})
	if math.Abs(got.R) > 1e-12 || math.Abs(got.G) > 1e-12 || math.Abs(got.B) > 1e-12 || math.Abs(got.A-1) > 1e-12 {
		t.Fatalf("fallback color = %+v, want opaque black", got)
	}
	solid := r.Fallback(impl.Hit{Hit: true}, impl.CubemapSample{Color: impl.Color{R: 1, G: 1, B: 1, A: 1}, Valid: true})
	if math.Abs(solid.R) > 1e-12 || math.Abs(solid.A) > 1e-12 {
		t.Fatalf("fallback for valid hit = %+v, want zero color", solid)
	}
}

func TestSetProjectionInvalidatesCache(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, MaxTaps: 4, Thickness: 0.25, Near: 0.1, Far: 100})
	r.SetDepthPyramid(flatLevels(4, 4, 0.5))
	r.Trace(impl.Vec3{X: 0.5, Y: 0.5, Z: 0.1}, impl.Vec3{X: 0, Y: 0, Z: 1}, 0.6)
	if got := r.CacheSize(); got <= 0 {
		t.Fatalf("cache size after trace = %d, want positive", got)
	}
	gen := r.Generation()
	if err := r.SetProjection(0.1, 100); err != nil {
		t.Fatalf("set projection: %v", err)
	}
	if got := r.CacheSize(); got != 0 {
		t.Fatalf("cache size after projection = %d, want 0", got)
	}
	if got := r.Generation(); got != gen+1 {
		t.Fatalf("generation after projection = %d, want %d", got, gen+1)
	}
}

func TestSetProjectionRejectsInvalid(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 4, Height: 4, Near: 0.1, Far: 100})
	if err := r.SetProjection(0, 10); !errors.Is(err, impl.ErrInvalidProjection) {
		t.Fatalf("want ErrInvalidProjection for near 0, got %v", err)
	}
	if err := r.SetProjection(10, 5); !errors.Is(err, impl.ErrInvalidProjection) {
		t.Fatalf("want ErrInvalidProjection for near>=far, got %v", err)
	}
	if err := r.SetProjection(0.1, 10); err != nil {
		t.Fatalf("valid projection: %v", err)
	}
}

func TestConcurrentTraceKeepsCacheBounded(t *testing.T) {
	r := impl.NewReflectionRay(impl.TracerConfig{Width: 8, Height: 8, MaxTaps: 8, Thickness: 0.25, Near: 0.1, Far: 100})
	r.SetDepthPyramid(flatLevels(8, 8, 0.5))
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = r.Trace(impl.Vec3{X: 0.2 + 0.2*float64(i), Y: 0.5, Z: 0.1}, impl.Vec3{X: 0, Y: 0, Z: 1}, 0.6)
		}(i)
	}
	wg.Wait()
	if got := r.CacheSize(); got <= 0 || got > 8*8 {
		t.Fatalf("cache size = %d, want in (0,64]", got)
	}
	if got := r.Taps(); got <= 0 {
		t.Fatalf("taps = %d, want positive", got)
	}
}
