package task

import (
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-20"
)

func nearColor(a, b impl.Color) bool {
	return math.Abs(a.R-b.R) <= 1e-12 &&
		math.Abs(a.G-b.G) <= 1e-12 &&
		math.Abs(a.B-b.B) <= 1e-12 &&
		math.Abs(a.A-b.A) <= 1e-12
}

func rampNeighborhood() [9]impl.Color {
	var nb [9]impl.Color
	for i := 0; i < 9; i++ {
		nb[i] = impl.Color{R: 0.10 + 0.02*float64(i), G: 0.5, B: 0.5, A: 1}
	}
	return nb
}

func rampMeanStd() (float64, float64) {
	nb := rampNeighborhood()
	var sum float64
	for _, c := range nb {
		sum += c.R
	}
	mean := sum / 9
	var sq float64
	for _, c := range nb {
		d := c.R - mean
		sq += d * d
	}
	return mean, math.Sqrt(sq / 9)
}

func TestNewFrameIndexAndJitterPeriod(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	if got := h.FrameIndex(); got != 0 {
		t.Fatalf("frame index = %d, want 0", got)
	}
	if got := h.JitterPeriod(); got != 16 {
		t.Fatalf("jitter period = %d, want 16", got)
	}
}

func TestJitterWithinHalfPixel(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	nonzero := false
	for frame := uint64(1); frame <= 8; frame++ {
		j := h.Jitter(frame)
		if math.Abs(j.X) > 0.5+1e-12 || math.Abs(j.Y) > 0.5+1e-12 {
			t.Fatalf("frame %d jitter = %+v, want within [-0.5,0.5]", frame, j)
		}
		if j != (impl.Vec2{}) {
			nonzero = true
		}
	}
	if !nonzero {
		t.Fatalf("every jitter sample is zero")
	}
}

func TestJitterVariesAcrossFrames(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	j1 := h.Jitter(1)
	j2 := h.Jitter(2)
	j3 := h.Jitter(3)
	if j1 == j2 {
		t.Fatalf("frame 1 and 2 share jitter %+v", j1)
	}
	if j2 == j3 {
		t.Fatalf("frame 2 and 3 share jitter %+v", j2)
	}
}

func TestJitterAxesDiffer(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	j := h.Jitter(3)
	if j.X == j.Y {
		t.Fatalf("jitter axes are equal: %+v", j)
	}
}

func TestAdvanceIncrementsFrameIndex(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	if got := h.Advance(); got != 1 {
		t.Fatalf("first advance = %d, want 1", got)
	}
	if got := h.Advance(); got != 2 {
		t.Fatalf("second advance = %d, want 2", got)
	}
	if got := h.FrameIndex(); got != 2 {
		t.Fatalf("frame index = %d, want 2", got)
	}
}

func TestResetRestartsAtFrameZero(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	h.Advance()
	h.Advance()
	h.Advance()
	if got := h.FrameIndex(); got != 3 {
		t.Fatalf("frame index before reset = %d, want 3", got)
	}
	h.Reset()
	if got := h.FrameIndex(); got != 0 {
		t.Fatalf("frame index after reset = %d, want 0", got)
	}
}

func TestReprojectSubtractsVelocity(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	got := h.Reproject(impl.Vec2{X: 0.5, Y: 0.5}, impl.Vec2{X: 0.1, Y: 0.05})
	want := impl.Vec2{X: 0.4, Y: 0.45}
	if math.Abs(got.X-want.X) > 1e-12 || math.Abs(got.Y-want.Y) > 1e-12 {
		t.Fatalf("reproject = %+v, want %+v", got, want)
	}
}

func TestValidateDepthChangeAndInvalidHistory(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	if !h.Validate(0.20, 0.21) {
		t.Fatalf("5%% depth change was invalidated")
	}
	if !h.Validate(0.21, 0.20) {
		t.Fatalf("5%% depth change (reverse) was invalidated")
	}
	if h.Validate(0, 0.2) {
		t.Fatalf("zero history depth was accepted")
	}
	if h.Validate(0.2, 0) {
		t.Fatalf("zero current depth was accepted")
	}
	if h.Validate(math.NaN(), 0.2) {
		t.Fatalf("NaN history depth was accepted")
	}
}

func TestClipKeepsHistoryInsideNeighborhood(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	hist := impl.Color{R: 0.20, G: 0.5, B: 0.5, A: 1}
	got := h.Clip(hist, rampNeighborhood(), 1)
	if !nearColor(got, hist) {
		t.Fatalf("clip inside = %+v, want %+v", got, hist)
	}
}

func TestClipClampsHistoryOutsideNeighborhood(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	mean, std := rampMeanStd()
	hist := impl.Color{R: 0.9, G: 0.5, B: 0.5, A: 1}
	got := h.Clip(hist, rampNeighborhood(), 1)
	want := impl.Color{R: mean + std, G: 0.5, B: 0.5, A: 1}
	if math.Abs(got.R-want.R) > 1e-9 {
		t.Fatalf("clamped R = %v, want %v", got.R, want.R)
	}
	if math.Abs(got.G-want.G) > 1e-12 || math.Abs(got.B-want.B) > 1e-12 || math.Abs(got.A-want.A) > 1e-12 {
		t.Fatalf("clamped color = %+v, want %+v", got, want)
	}
	wider := impl.Color{R: 0.25, G: 0.5, B: 0.5, A: 1}
	if got := h.Clip(wider, rampNeighborhood(), 2); math.Abs(got.R-0.25) > 1e-9 {
		t.Fatalf("sigma 2 clamped R to %v, want 0.25", got.R)
	}
}

func TestBlendWeightsCurrentAndHistory(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	current := impl.Color{R: 1, G: 0, B: 0, A: 1}
	history := impl.Color{R: 0, G: 0, B: 1, A: 1}
	got := h.Blend(current, history, 0.25)
	want := impl.Color{R: 0.25, G: 0, B: 0.75, A: 1}
	if !nearColor(got, want) {
		t.Fatalf("blend(0.25) = %+v, want %+v", got, want)
	}
}

func TestBlendCapsHistoryWeight(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	current := impl.Color{R: 1, G: 0, B: 0, A: 1}
	history := impl.Color{R: 0, G: 0, B: 1, A: 1}
	want := impl.Color{R: 0.05, G: 0, B: 0.95, A: 1}
	if got := h.Blend(current, history, 0); !nearColor(got, want) {
		t.Fatalf("blend(0) = %+v, want %+v", got, want)
	}
	if got := h.Blend(current, history, -1); !nearColor(got, want) {
		t.Fatalf("blend(-1) = %+v, want %+v", got, want)
	}
}

func TestAlphaForcesOneOnCameraCut(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	h.Advance()
	h.Advance()
	h.CameraCut()
	if got := h.Alpha(0.2, 0.21); got != 1 {
		t.Fatalf("alpha after camera cut = %v, want 1", got)
	}
	if got := h.FrameIndex(); got != 2 {
		t.Fatalf("camera cut changed frame index to %d", got)
	}
}

func TestAlphaUsesConfiguredBaseWeight(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	h.Advance()
	if got := h.Alpha(0.2, 0.21); math.Abs(got-0.2) > 1e-12 {
		t.Fatalf("alpha = %v, want 0.2", got)
	}
	capped := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.99})
	capped.Advance()
	if got := capped.Alpha(0.2, 0.21); math.Abs(got-0.05) > 1e-12 {
		t.Fatalf("capped alpha = %v, want 0.05", got)
	}
}

func TestConcurrentAdvanceProducesUniqueFrames(t *testing.T) {
	h := impl.NewHistorySample(impl.TaaConfig{BaseWeight: 0.8})
	const n = 100
	seen := make([]uint64, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			seen[slot] = h.Advance()
		}(i)
	}
	wg.Wait()
	if got := h.FrameIndex(); got != n {
		t.Fatalf("frame index = %d, want %d", got, n)
	}
	counts := make(map[uint64]int, n)
	for _, v := range seen {
		counts[v]++
	}
	for f := uint64(1); f <= n; f++ {
		if counts[f] != 1 {
			t.Fatalf("frame %d was returned %d times", f, counts[f])
		}
	}
}
