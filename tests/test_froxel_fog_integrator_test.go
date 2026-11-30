package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-04"
)

func newVol() *impl.FroxelVolume {
	return impl.NewFroxelVolume(impl.FroxelConfig{Width: 4, Height: 2, Depth: 8, Near: 1, Far: 256})
}

func identityView() impl.Matrix {
	return impl.Matrix{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
}

func testLight() impl.Light {
	return impl.Light{
		Position:  impl.Vec3{X: 0.5, Y: 0.5, Z: 0.5},
		Color:     impl.Color{R: 1, G: 0.5, B: 0, A: 1},
		Radius:    0.25,
		Intensity: 2,
		Density:   0.5,
	}
}

func unitLight() impl.Light {
	return impl.Light{
		Position:  impl.Vec3{X: 0.5, Y: 0.5, Z: 0.5},
		Color:     impl.Color{R: 1, G: 0, B: 0, A: 1},
		Radius:    0.25,
		Intensity: 1,
		Density:   0.5,
	}
}

func TestNewFroxelVolumeDimsAndResize(t *testing.T) {
	v := newVol()
	if v == nil {
		t.Fatal("want volume, got nil")
	}
	w, h, d := v.Dims()
	if w != 4 || h != 2 || d != 8 {
		t.Fatalf("dims = %d,%d,%d, want 4,2,8", w, h, d)
	}
	if err := v.Resize(8, 4, 16); err != nil {
		t.Fatalf("resize: %v", err)
	}
	w, h, d = v.Dims()
	if w != 8 || h != 4 || d != 16 {
		t.Fatalf("dims after resize = %d,%d,%d, want 8,4,16", w, h, d)
	}
}

func TestResizeRejectsOutOfRange(t *testing.T) {
	v := newVol()
	if err := v.Resize(impl.MaxFroxelWidth+1, 2, 8); !errors.Is(err, impl.ErrVolumeSize) {
		t.Fatalf("want ErrVolumeSize for width overflow, got %v", err)
	}
	if err := v.Resize(4, impl.MaxFroxelHeight+1, 8); !errors.Is(err, impl.ErrVolumeSize) {
		t.Fatalf("want ErrVolumeSize for height overflow, got %v", err)
	}
	if err := v.Resize(4, 2, impl.MaxFroxelDepth+1); !errors.Is(err, impl.ErrVolumeSize) {
		t.Fatalf("want ErrVolumeSize for depth overflow, got %v", err)
	}
	if err := v.Resize(0, 2, 8); !errors.Is(err, impl.ErrVolumeSize) {
		t.Fatalf("want ErrVolumeSize for zero width, got %v", err)
	}
}

func TestSliceOfUsesExponentialDistribution(t *testing.T) {
	v := newVol()
	if got := v.SliceOf(1.5); got != 0 {
		t.Fatalf("slice of 1.5 = %d, want 0", got)
	}
	if got := v.SliceOf(3); got != 1 {
		t.Fatalf("slice of 3 = %d, want 1", got)
	}
	if got := v.SliceOf(100); got != 6 {
		t.Fatalf("slice of 100 = %d, want 6", got)
	}
}

func TestSliceOfClampsToVolume(t *testing.T) {
	v := newVol()
	if got := v.SliceOf(0.5); got != 0 {
		t.Fatalf("slice of 0.5 = %d, want 0", got)
	}
	if got := v.SliceOf(300); got != 7 {
		t.Fatalf("slice of 300 = %d, want 7", got)
	}
}

func TestSliceBoundaryEndpoints(t *testing.T) {
	v := newVol()
	if got := v.SliceBoundary(0); math.Abs(got-1) > 1e-9 {
		t.Fatalf("boundary 0 = %v, want 1", got)
	}
	if got := v.SliceBoundary(1); math.Abs(got-2) > 1e-9 {
		t.Fatalf("boundary 1 = %v, want 2", got)
	}
	if got := v.SliceBoundary(8); math.Abs(got-256) > 1e-9 {
		t.Fatalf("boundary 8 = %v, want 256", got)
	}
	prev := 0.0
	for i := 0; i <= 8; i++ {
		cur := v.SliceBoundary(i)
		if cur <= prev {
			t.Fatalf("boundary %d = %v not increasing after %v", i, cur, prev)
		}
		prev = cur
	}
}

func TestInjectAccumulatesScatterAndDensity(t *testing.T) {
	v := newVol()
	if err := v.Inject(testLight(), 16); err != nil {
		t.Fatalf("inject: %v", err)
	}
	c := v.Scatter(16)
	if math.Abs(c.R-2) > 1e-9 || math.Abs(c.G-1) > 1e-9 {
		t.Fatalf("scatter = %+v, want (2,1)", c)
	}
	if got := v.Density(16); math.Abs(got-0.5) > 1e-12 {
		t.Fatalf("density = %v, want 0.5", got)
	}
	if got := v.InjectCount(); got != 1 {
		t.Fatalf("inject count = %d, want 1", got)
	}
}

func TestInjectRejectsFroxelOutOfRange(t *testing.T) {
	v := newVol()
	if err := v.Inject(testLight(), -1); !errors.Is(err, impl.ErrFroxelRange) {
		t.Fatalf("want ErrFroxelRange for -1, got %v", err)
	}
	if err := v.Inject(testLight(), 4*2*8); !errors.Is(err, impl.ErrFroxelRange) {
		t.Fatalf("want ErrFroxelRange for 64, got %v", err)
	}
}

func TestInjectEnforcesLightBudget(t *testing.T) {
	v := newVol()
	l := testLight()
	for i := 0; i < impl.MaxInjections; i++ {
		if err := v.Inject(l, 0); err != nil {
			t.Fatalf("inject %d: %v", i, err)
		}
	}
	if err := v.Inject(l, 0); !errors.Is(err, impl.ErrLightBudget) {
		t.Fatalf("want ErrLightBudget on 257th inject, got %v", err)
	}
	st := v.Integrate(1)
	if st.Lights != impl.MaxInjections {
		t.Fatalf("stats lights = %d, want %d", st.Lights, impl.MaxInjections)
	}
	if st.Clipped != 1 {
		t.Fatalf("stats clipped = %d, want 1", st.Clipped)
	}
}

func TestIntegrateReportsStats(t *testing.T) {
	v := newVol()
	l := testLight()
	for i := 0; i < 3; i++ {
		if err := v.Inject(l, i); err != nil {
			t.Fatalf("inject %d: %v", i, err)
		}
	}
	st := v.Integrate(1)
	if st.Lights != 3 {
		t.Fatalf("stats lights = %d, want 3", st.Lights)
	}
	if st.Slices != 8 {
		t.Fatalf("stats slices = %d, want 8", st.Slices)
	}
	if st.Froxels != 4*2*8 {
		t.Fatalf("stats froxels = %d, want %d", st.Froxels, 4*2*8)
	}
}

func TestSampleReturnsSliceInscattering(t *testing.T) {
	v := newVol()
	if err := v.Inject(unitLight(), 16); err != nil {
		t.Fatalf("inject: %v", err)
	}
	v.Integrate(1)
	got := v.Sample(impl.Vec3{X: 0, Y: 0, Z: 5})
	if math.Abs(got.R-0.7869386805747332) > 1e-6 {
		t.Fatalf("sample R = %v, want 0.786939", got.R)
	}
	if math.Abs(got.A-0.3934693402873666) > 1e-6 {
		t.Fatalf("sample A = %v, want 0.393469", got.A)
	}
}

func TestSampleAccumulatesAcrossSlices(t *testing.T) {
	v := newVol()
	if err := v.Inject(unitLight(), 16); err != nil {
		t.Fatalf("inject slice 2: %v", err)
	}
	if err := v.Inject(unitLight(), 32); err != nil {
		t.Fatalf("inject slice 4: %v", err)
	}
	v.Integrate(1)
	got := v.Sample(impl.Vec3{X: 0, Y: 0, Z: 40})
	if math.Abs(got.R-1.2642411176571153) > 1e-6 {
		t.Fatalf("sample R = %v, want 1.264241", got.R)
	}
	if math.Abs(got.A-0.6321205588285577) > 1e-6 {
		t.Fatalf("sample A = %v, want 0.632121", got.A)
	}
}

func TestCommitAdvancesFrame(t *testing.T) {
	v := newVol()
	v.Commit(7)
	if got := v.Frame(); got != 7 {
		t.Fatalf("frame = %d, want 7", got)
	}
	v.Commit(9)
	if got := v.Frame(); got != 9 {
		t.Fatalf("frame = %d, want 9", got)
	}
}

func TestCommitKeepsIntegratedResult(t *testing.T) {
	v := newVol()
	if err := v.Inject(unitLight(), 16); err != nil {
		t.Fatalf("inject: %v", err)
	}
	v.Integrate(1)
	before := v.Sample(impl.Vec3{X: 0, Y: 0, Z: 5})
	v.Commit(1)
	after := v.Sample(impl.Vec3{X: 0, Y: 0, Z: 5})
	if math.Abs(before.R-after.R) > 1e-12 || math.Abs(after.R-0.7869386805747332) > 1e-6 {
		t.Fatalf("sample before=%v after=%v, want stable slab value", before.R, after.R)
	}
}

func TestReprojectAcceptsMatchingView(t *testing.T) {
	v := newVol()
	v.Commit(3)
	if !v.Reproject(identityView(), identityView()) {
		t.Fatal("matching views must reproject")
	}
	if got := v.HistoryWeight(); math.Abs(got-impl.MaxHistory) > 1e-12 {
		t.Fatalf("history weight = %v, want %v", got, impl.MaxHistory)
	}
}

func TestConcurrentInjectAndIntegrate(t *testing.T) {
	v := newVol()
	l := testLight()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := v.Inject(l, i); err != nil {
				t.Errorf("inject %d: %v", i, err)
			}
			_ = v.Sample(impl.Vec3{X: 0, Y: 0, Z: 5})
		}(i)
	}
	wg.Wait()
	if got := v.InjectCount(); got != 4 {
		t.Fatalf("inject count = %d, want 4", got)
	}
	st := v.Integrate(1)
	if st.Lights != 4 {
		t.Fatalf("stats lights = %d, want 4", st.Lights)
	}
}
