package task

import "errors"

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
)

var (
	errNotImplemented = errors.New("not implemented")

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
	cfg ExposureConfig
}

// NewLuminanceHistogram builds a meter from cfg, filling unset fields with defaults.
func NewLuminanceHistogram(cfg ExposureConfig) *LuminanceHistogram {
	return &LuminanceHistogram{cfg: cfg}
}

// Meter rebuilds the per-frame histogram from lum.
func (h *LuminanceHistogram) Meter(lum []float32) error { return errNotImplemented }

// Histogram returns a copy of the current 64-bin histogram.
func (h *LuminanceHistogram) Histogram() []uint32 { return nil }

// BinOf maps one luminance sample to its histogram bin.
func (h *LuminanceHistogram) BinOf(lum float32) int { return 0 }

// BinValue returns the representative luminance of bin.
func (h *LuminanceHistogram) BinValue(bin int) float64 { return 0 }

// Percentile returns the luminance at percentile p of the current frame.
func (h *LuminanceHistogram) Percentile(p float64) float64 { return 0 }

// TargetExposure returns the exposure target implied by the current frame.
func (h *LuminanceHistogram) TargetExposure() float64 { return 0 }

// CurrentExposure returns the adapted exposure of the previous frame.
func (h *LuminanceHistogram) CurrentExposure() float64 { return 0 }

// Adapt advances the current exposure towards the target by dt seconds.
func (h *LuminanceHistogram) Adapt(dt float64) float64 { return 0 }

// SetSpeed sets the up and down adaptation speeds in EV per second.
func (h *LuminanceHistogram) SetSpeed(up, down float64) error { return errNotImplemented }

// SetKey sets the middle grey key luminance.
func (h *LuminanceHistogram) SetKey(k float64) {}

// Key returns the active middle grey key luminance.
func (h *LuminanceHistogram) Key() float64 { return 0 }

// SetClamp sets the exposure clamp range.
func (h *LuminanceHistogram) SetClamp(minEV, maxEV float64) error { return errNotImplemented }

// Reset clears the frame state while keeping the configured speeds, key and clamp.
func (h *LuminanceHistogram) Reset() {}
