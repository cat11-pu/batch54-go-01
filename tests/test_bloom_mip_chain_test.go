package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-06"
)

func uniformImage(w, h int, v float32) impl.HDRImage {
	px := make([]float32, w*h*3)
	for i := range px {
		px[i] = v
	}
	return impl.HDRImage{Width: w, Height: h, Pixels: px}
}

func TestExtractBuildsMipChain(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(64, 32, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if got := b.LevelCount(); got != 6 {
		t.Fatalf("level count = %d, want 6", got)
	}
	dims := [][2]int{{64, 32}, {32, 16}, {16, 8}, {8, 4}, {4, 2}, {2, 1}}
	for i := range dims {
		lv := b.Level(i)
		if lv.Width != dims[i][0] || lv.Height != dims[i][1] {
			t.Fatalf("level %d dims = %dx%d, want %dx%d", i, lv.Width, lv.Height, dims[i][0], dims[i][1])
		}
	}
}

func TestExtractRejectsBadImageSize(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	bad := impl.HDRImage{Width: 4, Height: 4, Pixels: make([]float32, 10)}
	if err := b.Extract(bad, 1, 0); !errors.Is(err, impl.ErrImageSize) {
		t.Fatalf("want ErrImageSize for short buffer, got %v", err)
	}
	empty := impl.HDRImage{Width: 0, Height: 4}
	if err := b.Extract(empty, 1, 0); !errors.Is(err, impl.ErrImageSize) {
		t.Fatalf("want ErrImageSize for zero width, got %v", err)
	}
}

func TestExtractRejectsBadThreshold(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	src := uniformImage(8, 8, 3)
	if err := b.Extract(src, -1, 0); !errors.Is(err, impl.ErrThreshold) {
		t.Fatalf("want ErrThreshold for -1, got %v", err)
	}
	if err := b.Extract(src, 1, -0.1); !errors.Is(err, impl.ErrKnee) {
		t.Fatalf("want ErrKnee for -0.1, got %v", err)
	}
	if err := b.Extract(src, 1, 1.5); !errors.Is(err, impl.ErrKnee) {
		t.Fatalf("want ErrKnee for 1.5, got %v", err)
	}
}

func TestExtractBelowThresholdIsZero(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(8, 8, 0.4), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	lv := b.Level(0)
	if len(lv.Pixels) != 8*8*3 {
		t.Fatalf("level 0 pixels len = %d, want %d", len(lv.Pixels), 8*8*3)
	}
	for i := range lv.Pixels {
		if lv.Pixels[i] != 0 {
			t.Fatalf("pixel %d = %v, want 0", i, lv.Pixels[i])
		}
	}
}

func TestExtractAboveThresholdScalesPixels(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(8, 8, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	lv := b.Level(0)
	if len(lv.Pixels) != 8*8*3 {
		t.Fatalf("level 0 pixels len = %d, want %d", len(lv.Pixels), 8*8*3)
	}
	for i := range lv.Pixels {
		if math.Abs(float64(lv.Pixels[i])-2) > 1e-6 {
			t.Fatalf("pixel %d = %v, want 2", i, lv.Pixels[i])
		}
	}
}

func TestExtractClampsOverbrightPixels(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	src := uniformImage(8, 8, 1)
	src.Pixels[0] = 1e6
	if err := b.Extract(src, 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	lv := b.Level(0)
	if len(lv.Pixels) != 8*8*3 {
		t.Fatalf("level 0 pixels len = %d, want %d", len(lv.Pixels), 8*8*3)
	}
	if lv.Pixels[0] != impl.MaxHalfFloat {
		t.Fatalf("clamped pixel = %v, want %v", lv.Pixels[0], float32(impl.MaxHalfFloat))
	}
	if got := b.Stats().Clamped; got < 1 {
		t.Fatalf("stats clamped = %d, want at least 1", got)
	}
}

func TestDownsampleUniformPreservesValue(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(64, 32, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if err := b.Downsample(1); err != nil {
		t.Fatalf("downsample: %v", err)
	}
	lv := b.Level(1)
	if lv.Width != 32 || lv.Height != 16 {
		t.Fatalf("level 1 dims = %dx%d, want 32x16", lv.Width, lv.Height)
	}
	if len(lv.Pixels) != 32*16*3 {
		t.Fatalf("level 1 pixels len = %d, want %d", len(lv.Pixels), 32*16*3)
	}
	for i := range lv.Pixels {
		if math.Abs(float64(lv.Pixels[i])-2) > 1e-6 {
			t.Fatalf("level 1 pixel %d = %v, want 2", i, lv.Pixels[i])
		}
	}
}

func TestDownsampleRejectsOutOfRange(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(16, 16, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if err := b.Downsample(-1); !errors.Is(err, impl.ErrLevelRange) {
		t.Fatalf("want ErrLevelRange for -1, got %v", err)
	}
	if err := b.Downsample(99); !errors.Is(err, impl.ErrLevelRange) {
		t.Fatalf("want ErrLevelRange for 99, got %v", err)
	}
}

func TestUpsampleAccumulatesIntoFinestLevel(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(64, 32, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	b.Upsample(1, 0.5)
	c := b.Composite()
	if c.Width != 64 || c.Height != 32 {
		t.Fatalf("composite dims = %dx%d, want 64x32", c.Width, c.Height)
	}
	if len(c.Pixels) != 64*32*3 {
		t.Fatalf("composite pixels len = %d, want %d", len(c.Pixels), 64*32*3)
	}
	for i := 0; i < 32; i++ {
		if math.Abs(float64(c.Pixels[i])-3) > 1e-6 {
			t.Fatalf("composite pixel %d = %v, want 3", i, c.Pixels[i])
		}
	}
}

func TestCompositeAppliesDirtMask(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(64, 32, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	b.Upsample(1, 0.5)
	mask := make([]float32, 64*32)
	for i := range mask {
		mask[i] = 1
	}
	b.SetDirt(mask)
	c := b.Composite()
	if len(c.Pixels) != 64*32*3 {
		t.Fatalf("composite pixels len = %d, want %d", len(c.Pixels), 64*32*3)
	}
	if math.Abs(float64(c.Pixels[5])-6) > 1e-6 {
		t.Fatalf("composite pixel = %v, want 6 with dirt mask", c.Pixels[5])
	}
}

func TestEnergyIsAreaWeightedAverage(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(64, 32, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if got := b.Energy(); math.Abs(got-2) > 1e-6 {
		t.Fatalf("energy = %v, want 2", got)
	}
}

func TestCompositePersistsUntilReset(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(32, 16, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	first := b.Composite()
	second := b.Composite()
	if len(first.Pixels) != len(second.Pixels) || len(first.Pixels) == 0 {
		t.Fatalf("composite lengths %d/%d, want equal and positive", len(first.Pixels), len(second.Pixels))
	}
	if got := b.Energy(); math.Abs(got-2) > 1e-6 {
		t.Fatalf("energy after composite = %v, want 2 (chain must not be cleared)", got)
	}
	if got := b.LevelCount(); got != 6 {
		t.Fatalf("level count after composite = %d, want 6", got)
	}
}

func TestExtractTruncatesLevelCap(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: impl.MaxMipLevels + 2})
	if err := b.Extract(uniformImage(256, 256, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if got := b.LevelCount(); got != impl.MaxMipLevels {
		t.Fatalf("level count = %d, want %d", got, impl.MaxMipLevels)
	}
	st := b.Stats()
	if !st.Truncated {
		t.Fatal("stats must record truncation")
	}
	if st.Levels != impl.MaxMipLevels {
		t.Fatalf("stats levels = %d, want %d", st.Levels, impl.MaxMipLevels)
	}
}

func TestResetClearsChain(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(16, 16, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	b.Reset()
	if got := b.LevelCount(); got != 0 {
		t.Fatalf("level count after reset = %d, want 0", got)
	}
	if got := b.Energy(); math.Abs(got) > 1e-12 {
		t.Fatalf("energy after reset = %v, want 0", got)
	}
	if got := b.Stats().Levels; got != 0 {
		t.Fatalf("stats levels after reset = %d, want 0", got)
	}
}

func TestConcurrentCompositeAndEnergy(t *testing.T) {
	b := impl.NewBloomLevel(impl.BloomConfig{MaxLevels: 6})
	if err := b.Extract(uniformImage(64, 32, 3), 1, 0.5); err != nil {
		t.Fatalf("extract: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = b.Composite()
			_ = b.Energy()
		}()
	}
	wg.Wait()
	if got := b.Energy(); math.Abs(got-2) > 1e-6 {
		t.Fatalf("energy = %v, want 2", got)
	}
	if got := b.LevelCount(); got != 6 {
		t.Fatalf("level count = %d, want 6", got)
	}
}
