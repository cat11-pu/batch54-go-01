package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-07"
)

func TestNewAppliesDefaults(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{})
	if got := h.Key(); math.Abs(got-0.18) > 1e-9 {
		t.Fatalf("default key: want 0.18, got %v", got)
	}
	if got := h.CurrentExposure(); got != 0 {
		t.Fatalf("initial exposure: want 0, got %v", got)
	}
	hist := h.Histogram()
	if len(hist) != impl.HistogramBins {
		t.Fatalf("histogram length: want %d, got %d", impl.HistogramBins, len(hist))
	}
	for i, v := range hist {
		if v != 0 {
			t.Fatalf("bin %d: want 0, got %d", i, v)
		}
	}
}

func TestMeterRejectsEmptyFrame(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	if err := h.Meter([]float32{0.25, 0.25, 0.25}); err != nil {
		t.Fatalf("meter frame: %v", err)
	}
	if err := h.Meter(nil); !errors.Is(err, impl.ErrEmptyFrame) {
		t.Fatalf("want ErrEmptyFrame, got %v", err)
	}
	var sum uint32
	for _, v := range h.Histogram() {
		sum += v
	}
	if sum != 3 {
		t.Fatalf("histogram must survive rejected frame: want 3 samples, got %d", sum)
	}
}

func TestMeterCountsBins(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	if err := h.Meter([]float32{0.25, 0.5, 1.0, 0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.BinOf(0.25); got != 30 {
		t.Fatalf("BinOf(0.25): want 30, got %d", got)
	}
	if got := h.BinOf(0.5); got != 31 {
		t.Fatalf("BinOf(0.5): want 31, got %d", got)
	}
	if got := h.BinOf(1.0); got != 32 {
		t.Fatalf("BinOf(1.0): want 32, got %d", got)
	}
	hist := h.Histogram()
	if hist[30] != 2 || hist[31] != 1 || hist[32] != 1 {
		t.Fatalf("bin counts: want 2/1/1 at 30/31/32, got %d/%d/%d", hist[30], hist[31], hist[32])
	}
}

func TestMeterClampsInvalidSamples(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	nan := float32(math.NaN())
	if err := h.Meter([]float32{-1, 0, nan, 0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	hist := h.Histogram()
	if hist[0] != 3 {
		t.Fatalf("bin 0: want 3 invalid samples, got %d", hist[0])
	}
	if hist[30] != 1 {
		t.Fatalf("bin 30: want 1 valid sample, got %d", hist[30])
	}
}

func TestMeterClampsSaturatedSamples(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	if got := h.BinOf(1e12); got != 63 {
		t.Fatalf("BinOf(1e12): want 63, got %d", got)
	}
	if err := h.Meter([]float32{1e12, 1e12}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Histogram()[63]; got != 2 {
		t.Fatalf("bin 63: want 2, got %d", got)
	}
}

func TestPercentileSelectsBinValue(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	if err := h.Meter([]float32{0.25, 0.25, 0.25, 1.0}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Percentile(0); got != 0.25 {
		t.Fatalf("p0: want 0.25, got %v", got)
	}
	if got := h.Percentile(0.5); got != 0.25 {
		t.Fatalf("p0.5: want 0.25, got %v", got)
	}
	if got := h.Percentile(0.99); got != 1.0 {
		t.Fatalf("p0.99: want 1, got %v", got)
	}
	if got := h.BinValue(30); got != 0.25 {
		t.Fatalf("BinValue(30): want 0.25, got %v", got)
	}
}

func TestTargetExposureTracksKey(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	if err := h.Meter([]float32{0.25, 0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.TargetExposure(); math.Abs(got) > 1e-9 {
		t.Fatalf("target with key 0.25: want 0, got %v", got)
	}
	h.SetKey(0.125)
	if got := h.TargetExposure(); math.Abs(got-(-1)) > 1e-9 {
		t.Fatalf("target after key 0.125: want -1, got %v", got)
	}
	h.SetKey(0)
	if got := h.Key(); math.Abs(got-0.125) > 1e-9 {
		t.Fatalf("invalid key must be ignored: want 0.125, got %v", got)
	}
	if got := h.TargetExposure(); math.Abs(got-(-1)) > 1e-9 {
		t.Fatalf("target after invalid key: want -1, got %v", got)
	}
}

func TestTargetExposureClamped(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	if err := h.Meter([]float32{1e-6}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.TargetExposure(); math.Abs(got-8) > 1e-9 {
		t.Fatalf("target: want +8, got %v", got)
	}
	if err := h.SetClamp(-3, 2); err != nil {
		t.Fatalf("SetClamp(-3,2): %v", err)
	}
	if got := h.TargetExposure(); math.Abs(got-2) > 1e-9 {
		t.Fatalf("target after clamp: want +2, got %v", got)
	}
	if err := h.SetClamp(2, -3); !errors.Is(err, impl.ErrInvalidClamp) {
		t.Fatalf("inverted clamp: want ErrInvalidClamp, got %v", err)
	}
	if err := h.SetClamp(-9, 2); !errors.Is(err, impl.ErrInvalidClamp) {
		t.Fatalf("clamp below -8: want ErrInvalidClamp, got %v", err)
	}
	if got := h.TargetExposure(); math.Abs(got-2) > 1e-9 {
		t.Fatalf("target after rejected clamps: want +2, got %v", got)
	}
}

func TestAdaptDescendsAtDownSpeed(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.125, DownSpeed: 1.0})
	if err := h.Meter([]float32{0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Adapt(0.5); math.Abs(got-(-0.5)) > 1e-9 {
		t.Fatalf("adapt 0.5s: want -0.5, got %v", got)
	}
	if got := h.Adapt(0.25); math.Abs(got-(-0.75)) > 1e-9 {
		t.Fatalf("adapt 0.25s: want -0.75, got %v", got)
	}
	if got := h.CurrentExposure(); math.Abs(got-(-0.75)) > 1e-9 {
		t.Fatalf("current exposure: want -0.75, got %v", got)
	}
}

func TestAdaptAscendsAtUpSpeed(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.5, UpSpeed: 0.5})
	if err := h.Meter([]float32{0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Adapt(0.5); math.Abs(got-0.25) > 1e-9 {
		t.Fatalf("adapt 0.5s: want 0.25, got %v", got)
	}
	if got := h.Adapt(1.0); math.Abs(got-0.75) > 1e-9 {
		t.Fatalf("adapt 1.0s: want 0.75, got %v", got)
	}
}

func TestAdaptUsesSeparateSpeeds(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.125, UpSpeed: 0.5, DownSpeed: 2.0})
	if err := h.Meter([]float32{0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Adapt(0.25); math.Abs(got-(-0.5)) > 1e-9 {
		t.Fatalf("down adaptation: want -0.5, got %v", got)
	}
	h.SetKey(0.5)
	if got := h.Adapt(0.5); math.Abs(got-(-0.25)) > 1e-9 {
		t.Fatalf("up adaptation: want -0.25, got %v", got)
	}
}

func TestAdaptIgnoresNonPositiveDT(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.125, DownSpeed: 1.0})
	if err := h.Meter([]float32{0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Adapt(0.5); math.Abs(got-(-0.5)) > 1e-9 {
		t.Fatalf("adapt 0.5s: want -0.5, got %v", got)
	}
	if got := h.Adapt(0); math.Abs(got-(-0.5)) > 1e-9 {
		t.Fatalf("adapt dt=0: want -0.5, got %v", got)
	}
	if got := h.Adapt(-2); math.Abs(got-(-0.5)) > 1e-9 {
		t.Fatalf("adapt dt<0: want -0.5, got %v", got)
	}
}

func TestSetSpeedValidatesRange(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.5})
	if err := h.SetSpeed(4.5, 1); !errors.Is(err, impl.ErrInvalidSpeed) {
		t.Fatalf("up 4.5: want ErrInvalidSpeed, got %v", err)
	}
	if err := h.SetSpeed(0, 1); !errors.Is(err, impl.ErrInvalidSpeed) {
		t.Fatalf("up 0: want ErrInvalidSpeed, got %v", err)
	}
	if err := h.SetSpeed(1, -1); !errors.Is(err, impl.ErrInvalidSpeed) {
		t.Fatalf("down -1: want ErrInvalidSpeed, got %v", err)
	}
	if err := h.SetSpeed(4, 2); err != nil {
		t.Fatalf("SetSpeed(4,2): %v", err)
	}
	if err := h.Meter([]float32{0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Adapt(0.25); math.Abs(got-1.0) > 1e-9 {
		t.Fatalf("adapt with speed 4: want 1.0, got %v", got)
	}
}

func TestResetClearsFrameStateAndKeepsConfig(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.5, UpSpeed: 2.0})
	if err := h.Meter([]float32{0.25}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if got := h.Adapt(0.25); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("adapt: want 0.5, got %v", got)
	}
	h.Reset()
	if got := h.CurrentExposure(); got != 0 {
		t.Fatalf("exposure after reset: want 0, got %v", got)
	}
	if got := h.TargetExposure(); got != 0 {
		t.Fatalf("target after reset: want 0, got %v", got)
	}
	var sum uint32
	for _, v := range h.Histogram() {
		sum += v
	}
	if sum != 0 {
		t.Fatalf("histogram after reset: want empty, got %d samples", sum)
	}
	if got := h.Key(); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("key after reset: want 0.5, got %v", got)
	}
	if err := h.Meter([]float32{0.25}); err != nil {
		t.Fatalf("meter after reset: %v", err)
	}
	if got := h.Adapt(0.25); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("adapt after reset keeps speed: want 0.5, got %v", got)
	}
}

func TestConcurrentMeterAndAdapt(t *testing.T) {
	h := impl.NewLuminanceHistogram(impl.ExposureConfig{Key: 0.25})
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = h.Meter([]float32{0.25})
		}()
		go func() {
			defer wg.Done()
			h.Adapt(0)
		}()
	}
	wg.Wait()
	var sum uint32
	for _, v := range h.Histogram() {
		sum += v
	}
	if sum != 1 {
		t.Fatalf("histogram after concurrent metering: want 1 sample, got %d", sum)
	}
	if got := h.CurrentExposure(); got != 0 {
		t.Fatalf("exposure after dt=0 adaptations: want 0, got %v", got)
	}
}
