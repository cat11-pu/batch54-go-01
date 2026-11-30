package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-05"
)

func newKernel() *impl.AoKernel {
	return impl.NewAoKernel(impl.AoConfig{Width: 8, Height: 8, FovY: 60, Near: 0.1, Far: 100, Radius: 1})
}

func flatBuffers(w, h int, depth float32) ([]float32, []impl.Vec3) {
	dep := make([]float32, w*h)
	nrm := make([]impl.Vec3, w*h)
	for i := range dep {
		dep[i] = depth
		nrm[i] = impl.Vec3{X: 0, Y: 0, Z: 1}
	}
	return dep, nrm
}

func TestNewAoKernelInitialState(t *testing.T) {
	k := impl.NewAoKernel(impl.AoConfig{Width: 16, Height: 16, FovY: 60, Near: 0.1, Far: 100, Radius: 0.5})
	if k == nil {
		t.Fatal("want kernel, got nil")
	}
	w, h := k.Dims()
	if w != 16 || h != 16 {
		t.Fatalf("dims = %d,%d, want 16,16", w, h)
	}
	if got := k.KernelSize(); got != 0 {
		t.Fatalf("kernel size = %d, want 0", got)
	}
	if got := k.BlurRadius(); got != 0 {
		t.Fatalf("blur radius = %d, want 0", got)
	}
}

func TestSetSizeRejectsInvalid(t *testing.T) {
	k := newKernel()
	if err := k.SetSize(0, 8); !errors.Is(err, impl.ErrSize) {
		t.Fatalf("want ErrSize for zero width, got %v", err)
	}
	if err := k.SetSize(4096, 4096); !errors.Is(err, impl.ErrSize) {
		t.Fatalf("want ErrSize for oversized surface, got %v", err)
	}
	if err := k.SetSize(32, 16); err != nil {
		t.Fatalf("valid size: %v", err)
	}
	w, h := k.Dims()
	if w != 32 || h != 16 {
		t.Fatalf("dims = %d,%d, want 32,16", w, h)
	}
}

func TestBuildKernelSizeRange(t *testing.T) {
	k := newKernel()
	if err := k.BuildKernel(0, 7); !errors.Is(err, impl.ErrKernelSize) {
		t.Fatalf("want ErrKernelSize for 0, got %v", err)
	}
	if err := k.BuildKernel(impl.MaxKernelSamples+1, 7); !errors.Is(err, impl.ErrKernelSize) {
		t.Fatalf("want ErrKernelSize for 65, got %v", err)
	}
	if err := k.BuildKernel(impl.MaxKernelSamples, 7); err != nil {
		t.Fatalf("kernel 64: %v", err)
	}
	if got := k.KernelSize(); got != impl.MaxKernelSamples {
		t.Fatalf("kernel size = %d, want %d", got, impl.MaxKernelSamples)
	}
}

func TestBuildKernelLengthRamp(t *testing.T) {
	k := newKernel()
	if err := k.BuildKernel(8, 42); err != nil {
		t.Fatalf("build: %v", err)
	}
	for i := 0; i < 8; i++ {
		v := k.KernelAt(i)
		want := float64(i+1) / 8
		got := math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
		if math.Abs(got-want) > 1e-9 {
			t.Fatalf("kernel[%d] length = %v, want %v", i, got, want)
		}
		if v.Z < 0 {
			t.Fatalf("kernel[%d].Z = %v, want non-negative", i, v.Z)
		}
	}
}

func TestBuildKernelIsDeterministic(t *testing.T) {
	a := newKernel()
	b := newKernel()
	if err := a.BuildKernel(8, 42); err != nil {
		t.Fatalf("build a: %v", err)
	}
	if err := b.BuildKernel(8, 42); err != nil {
		t.Fatalf("build b: %v", err)
	}
	if a.KernelSize() != 8 {
		t.Fatalf("kernel size = %d, want 8", a.KernelSize())
	}
	for i := 0; i < 8; i++ {
		va := a.KernelAt(i)
		vb := b.KernelAt(i)
		if va.X != vb.X || va.Y != vb.Y || va.Z != vb.Z {
			t.Fatalf("kernel[%d] differs: %+v vs %+v", i, va, vb)
		}
	}
}

func TestBuildKernelRespondsToSeed(t *testing.T) {
	a := newKernel()
	b := newKernel()
	if err := a.BuildKernel(8, 1); err != nil {
		t.Fatalf("build a: %v", err)
	}
	if err := b.BuildKernel(8, 2); err != nil {
		t.Fatalf("build b: %v", err)
	}
	diff := false
	for i := 0; i < 8; i++ {
		if a.KernelAt(i) != b.KernelAt(i) {
			diff = true
		}
	}
	if !diff {
		t.Fatal("kernels with different seeds are identical")
	}
}

func TestSampleFlatPlaneIsUnoccluded(t *testing.T) {
	k := newKernel()
	if err := k.SetSize(8, 8); err != nil {
		t.Fatalf("size: %v", err)
	}
	if err := k.BuildKernel(8, 42); err != nil {
		t.Fatalf("build: %v", err)
	}
	dep, nrm := flatBuffers(8, 8, 0.5)
	ao := k.Sample(dep, nrm, impl.Vec2{X: 0.5, Y: 0.5})
	if math.Abs(ao-1) > 1e-12 {
		t.Fatalf("flat plane ao = %v, want 1", ao)
	}
	if got := k.Stats().Samples; got != 8 {
		t.Fatalf("samples = %d, want 8", got)
	}
}

func TestSampleWithOccluderIsPartial(t *testing.T) {
	k := newKernel()
	if err := k.SetSize(8, 8); err != nil {
		t.Fatalf("size: %v", err)
	}
	if err := k.BuildKernel(8, 42); err != nil {
		t.Fatalf("build: %v", err)
	}
	dep, nrm := flatBuffers(8, 8, 0.2)
	dep[4*8+4] = 0.5
	ao := k.Sample(dep, nrm, impl.Vec2{X: 0.5, Y: 0.5})
	if !(ao > 0 && ao < 1) {
		t.Fatalf("ao = %v, want strictly between 0 and 1", ao)
	}
}

func TestSampleCoverageOrdering(t *testing.T) {
	k := newKernel()
	if err := k.SetSize(8, 8); err != nil {
		t.Fatalf("size: %v", err)
	}
	if err := k.BuildKernel(8, 42); err != nil {
		t.Fatalf("build: %v", err)
	}
	allButCenter, nrm := flatBuffers(8, 8, 0.2)
	allButCenter[4*8+4] = 0.5
	half, _ := flatBuffers(8, 8, 0.5)
	for y := 0; y < 8; y++ {
		for x := 4; x < 8; x++ {
			if x == 4 && y == 4 {
				continue
			}
			half[y*8+x] = 0.2
		}
	}
	aoAll := k.Sample(allButCenter, nrm, impl.Vec2{X: 0.5, Y: 0.5})
	aoHalf := k.Sample(half, nrm, impl.Vec2{X: 0.5, Y: 0.5})
	if !(aoAll < aoHalf && aoHalf < 1) {
		t.Fatalf("ao all-but-center = %v, half = %v, want increasing and below 1", aoAll, aoHalf)
	}
}

func TestOcclusionScalesAndClamps(t *testing.T) {
	k := newKernel()
	if err := k.SetSize(8, 8); err != nil {
		t.Fatalf("size: %v", err)
	}
	if err := k.BuildKernel(8, 42); err != nil {
		t.Fatalf("build: %v", err)
	}
	dep, nrm := flatBuffers(8, 8, 0.5)
	if ao := k.Sample(dep, nrm, impl.Vec2{X: 0.5, Y: 0.5}); math.Abs(ao-1) > 1e-12 {
		t.Fatalf("flat plane ao = %v, want 1", ao)
	}
	if got := k.Occlusion(0); math.Abs(got) > 1e-12 {
		t.Fatalf("occlusion at radius 0 = %v, want 0", got)
	}
	if got := k.Occlusion(1e6); math.Abs(got-1) > 1e-12 {
		t.Fatalf("occlusion at huge radius = %v, want 1", got)
	}
	if s := k.RadiusScale(); !(s > 0 && s <= 1) {
		t.Fatalf("radius scale = %v, want in (0,1]", s)
	}
}

func TestBlurClampsKernelRadius(t *testing.T) {
	k := newKernel()
	k.Blur(4, 0.5, 0.02)
	if got := k.BlurRadius(); got != 5 {
		t.Fatalf("blur radius for even 4 = %d, want 5", got)
	}
	k.Blur(impl.MaxBlurRadius+2, 0.5, 0.02)
	if got := k.BlurRadius(); got != impl.MaxBlurRadius {
		t.Fatalf("blur radius for 11 = %d, want %d", got, impl.MaxBlurRadius)
	}
	k.Blur(-2, 0.5, 0.02)
	if got := k.BlurRadius(); got != 1 {
		t.Fatalf("blur radius for -2 = %d, want 1", got)
	}
}

func TestBlurFillsDefaultSigmas(t *testing.T) {
	k := newKernel()
	k.Blur(5, 0, -1)
	if got := k.BlurRadius(); got != 5 {
		t.Fatalf("blur radius = %d, want 5", got)
	}
	if got := k.Stats().BlurRadius; got != 5 {
		t.Fatalf("stats blur radius = %d, want 5", got)
	}
	if k.Stats().KernelSize != 0 {
		t.Fatalf("stats kernel size = %d, want 0 before build", k.Stats().KernelSize)
	}
}

func TestSetProjectionKeepsRadiusScale(t *testing.T) {
	k := newKernel()
	k.SetProjection(0.1, 10)
	before := k.RadiusScale()
	if !(before > 0 && before <= 1) {
		t.Fatalf("radius scale = %v, want in (0,1]", before)
	}
	k.SetProjection(10, 1)
	if after := k.RadiusScale(); after != before {
		t.Fatalf("invalid projection changed radius scale: %v -> %v", before, after)
	}
}

func TestResetClearsKernelAndBlur(t *testing.T) {
	k := newKernel()
	if err := k.SetSize(8, 8); err != nil {
		t.Fatalf("size: %v", err)
	}
	if err := k.BuildKernel(8, 42); err != nil {
		t.Fatalf("build: %v", err)
	}
	dep, nrm := flatBuffers(8, 8, 0.5)
	k.Sample(dep, nrm, impl.Vec2{X: 0.5, Y: 0.5})
	k.Blur(5, 0.5, 0.02)
	k.Reset()
	if got := k.KernelSize(); got != 0 {
		t.Fatalf("kernel size after reset = %d, want 0", got)
	}
	if got := k.BlurRadius(); got != 0 {
		t.Fatalf("blur radius after reset = %d, want 0", got)
	}
	if got := k.Stats().Samples; got != 0 {
		t.Fatalf("samples after reset = %d, want 0", got)
	}
}

func TestConcurrentSampleIsReadOnly(t *testing.T) {
	k := newKernel()
	if err := k.SetSize(8, 8); err != nil {
		t.Fatalf("size: %v", err)
	}
	if err := k.BuildKernel(8, 42); err != nil {
		t.Fatalf("build: %v", err)
	}
	dep, nrm := flatBuffers(8, 8, 0.5)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = k.Sample(dep, nrm, impl.Vec2{X: 0.5, Y: 0.5})
		}()
	}
	wg.Wait()
	if got := k.Stats().Samples; got != 8 {
		t.Fatalf("samples = %d, want 8", got)
	}
	if ao := k.Sample(dep, nrm, impl.Vec2{X: 0.5, Y: 0.5}); math.Abs(ao-1) > 1e-12 {
		t.Fatalf("ao = %v, want 1", ao)
	}
}
