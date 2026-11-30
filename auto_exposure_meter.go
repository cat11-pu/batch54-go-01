package task

import (
	"errors"
	"math"
	"sync"
)

const (
	// HistogramBins is the number of log2 luminance bins kept per frame.
	HistogramBins = 64
	// BinBias maps luminance 1.0 to bin BinBias.
	BinBias = 32
	// MinExposureEV and MaxExposureEV bound the exposure output.
	MinExposureEV = -8.0
	MaxExposureEV = 8.0
	// MaxAdaptSpeed is the hard cap of the adaptation speed in EV per second.
	MaxAdaptSpeed = 4.0
	// DefaultKey is the middle grey key value used when the config leaves it unset.
	DefaultKey = 0.18

	defaultAdaptSpeed  = 1.0
	meteringPercentile = 0.5
)

var (
	ErrEmptyFrame   = errors.New("empty luminance frame")
	ErrInvalidSpeed = errors.New("adapt speed out of range")
	ErrInvalidClamp = errors.New("exposure clamp out of range")
)

// ExposureConfig carries the adaptation and metering parameters.
type ExposureConfig struct {
	UpSpeed   float64
	DownSpeed float64
	Key       float64
	MinEV     float64
	MaxEV     float64
}

// LuminanceHistogram meters per-frame luminance and drives auto exposure.
type LuminanceHistogram struct {
	mu      sync.Mutex
	cfg     ExposureConfig
	hist    [HistogramBins]uint32
	target  float64
	current float64
}

// NewLuminanceHistogram builds a meter from cfg, filling unset fields with defaults.
func NewLuminanceHistogram(cfg ExposureConfig) *LuminanceHistogram {
	if !validSpeed(cfg.UpSpeed) {
		cfg.UpSpeed = defaultAdaptSpeed
	}
	if !validSpeed(cfg.DownSpeed) {
		cfg.DownSpeed = defaultAdaptSpeed
	}
	if !validKey(cfg.Key) {
		cfg.Key = DefaultKey
	}
	if cfg.MinEV == 0 && cfg.MaxEV == 0 {
		cfg.MinEV = MinExposureEV
		cfg.MaxEV = MaxExposureEV
	} else if !validClamp(cfg.MinEV, cfg.MaxEV) {
		cfg.MinEV = MinExposureEV
		cfg.MaxEV = MaxExposureEV
	}
	return &LuminanceHistogram{cfg: cfg}
}

// Meter rebuilds the per-frame histogram from lum.
func (h *LuminanceHistogram) Meter(lum []float32) error {
	if len(lum) == 0 {
		return ErrEmptyFrame
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	var hist [HistogramBins]uint32
	for _, sample := range lum {
		hist[h.BinOf(sample)]++
	}

	h.hist = hist
	h.recomputeTargetLocked()
	return nil
}

// Histogram returns a copy of the current 64-bin histogram.
func (h *LuminanceHistogram) Histogram() []uint32 {
	h.mu.Lock()
	defer h.mu.Unlock()

	out := make([]uint32, HistogramBins)
	copy(out, h.hist[:])
	return out
}

// BinOf maps one luminance sample to its histogram bin.
func (h *LuminanceHistogram) BinOf(lum float32) int {
	if lum <= 0 || math.IsNaN(float64(lum)) {
		return 0
	}
	if math.IsInf(float64(lum), 1) {
		return HistogramBins - 1
	}

	bin := int(math.Floor(math.Log2(float64(lum)))) + BinBias
	if bin < 0 {
		return 0
	}
	if bin >= HistogramBins {
		return HistogramBins - 1
	}
	return bin
}

// BinValue returns the representative luminance of bin.
func (h *LuminanceHistogram) BinValue(bin int) float64 {
	if bin < 0 {
		bin = 0
	} else if bin >= HistogramBins {
		bin = HistogramBins - 1
	}
	return math.Ldexp(1, bin-BinBias)
}

// Percentile returns the luminance at percentile p of the current frame.
func (h *LuminanceHistogram) Percentile(p float64) float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.percentileLocked(p)
}

// TargetExposure returns the exposure target implied by the current frame.
func (h *LuminanceHistogram) TargetExposure() float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.target
}

// CurrentExposure returns the adapted exposure of the previous frame.
func (h *LuminanceHistogram) CurrentExposure() float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.current
}

// Adapt advances the current exposure towards the target by dt seconds.
func (h *LuminanceHistogram) Adapt(dt float64) float64 {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !(dt > 0) {
		return h.current
	}

	diff := h.target - h.current
	if diff == 0 {
		return h.current
	}

	speed := h.cfg.DownSpeed
	if diff > 0 {
		speed = h.cfg.UpSpeed
	}
	step := speed * dt
	if step >= math.Abs(diff) {
		h.current = h.target
	} else if diff > 0 {
		h.current += step
	} else {
		h.current -= step
	}
	return h.current
}

// SetSpeed sets the up and down adaptation speeds in EV per second.
func (h *LuminanceHistogram) SetSpeed(up, down float64) error {
	if !validSpeed(up) || !validSpeed(down) {
		return ErrInvalidSpeed
	}

	h.mu.Lock()
	h.cfg.UpSpeed = up
	h.cfg.DownSpeed = down
	h.mu.Unlock()
	return nil
}

// SetKey sets the middle grey key luminance.
func (h *LuminanceHistogram) SetKey(k float64) {
	if !validKey(k) {
		return
	}

	h.mu.Lock()
	h.cfg.Key = k
	h.recomputeTargetLocked()
	h.mu.Unlock()
}

// Key returns the active middle grey key luminance.
func (h *LuminanceHistogram) Key() float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cfg.Key
}

// SetClamp sets the exposure clamp range.
func (h *LuminanceHistogram) SetClamp(minEV, maxEV float64) error {
	if !validClamp(minEV, maxEV) {
		return ErrInvalidClamp
	}

	h.mu.Lock()
	h.cfg.MinEV = minEV
	h.cfg.MaxEV = maxEV
	h.recomputeTargetLocked()
	h.mu.Unlock()
	return nil
}

// Reset clears the frame state while keeping the configured speeds, key and clamp.
func (h *LuminanceHistogram) Reset() {
	h.mu.Lock()
	h.hist = [HistogramBins]uint32{}
	h.target = 0
	h.current = 0
	h.mu.Unlock()
}

func (h *LuminanceHistogram) recomputeTargetLocked() {
	total := h.totalLocked()
	if total == 0 {
		h.target = 0
		return
	}

	metered := h.percentileLocked(meteringPercentile)
	target := math.Log2(h.cfg.Key / metered)
	if math.IsNaN(target) {
		target = 0
	}
	if target < h.cfg.MinEV {
		target = h.cfg.MinEV
	} else if target > h.cfg.MaxEV {
		target = h.cfg.MaxEV
	}
	h.target = target
}

func (h *LuminanceHistogram) percentileLocked(p float64) float64 {
	total := h.totalLocked()
	if total == 0 {
		return 0
	}
	if math.IsNaN(p) || p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}

	rank := uint64(math.Ceil(p * float64(total)))
	if rank == 0 {
		rank = 1
	}

	var cumulative uint64
	for i, count := range h.hist {
		cumulative += uint64(count)
		if cumulative >= rank {
			return h.BinValue(i)
		}
	}

	for i := HistogramBins - 1; i >= 0; i-- {
		if h.hist[i] != 0 {
			return h.BinValue(i)
		}
	}
	return 0
}

func (h *LuminanceHistogram) totalLocked() uint64 {
	var total uint64
	for _, count := range h.hist {
		total += uint64(count)
	}
	return total
}

func validSpeed(speed float64) bool {
	return speed > 0 && speed <= MaxAdaptSpeed && !math.IsNaN(speed)
}

func validKey(key float64) bool {
	return key > 0 && key <= 1 && !math.IsNaN(key)
}

func validClamp(minEV, maxEV float64) bool {
	if math.IsNaN(minEV) || math.IsNaN(maxEV) || math.IsInf(minEV, 0) || math.IsInf(maxEV, 0) {
		return false
	}
	return minEV <= maxEV && minEV >= MinExposureEV && maxEV <= MaxExposureEV
}
