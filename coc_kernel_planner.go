package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidFocus    = errors.New("invalid focus distance")
	ErrInvalidAperture = errors.New("invalid aperture")
)

const (
	// MaxCoCPx caps the circle of confusion in pixels.
	MaxCoCPx = 24.0
	// MaxTaps caps the number of taps of one bokeh kernel.
	MaxTaps = 32
	// MaxSamplesPerPixel caps the samples taken for one pixel.
	MaxSamplesPerPixel = 64
)

// Vec2 is a two component vector.
type Vec2 struct {
	X float64
	Y float64
}

// Color is a linear RGBA color.
type Color struct {
	R float64
	G float64
	B float64
	A float64
}

// Tap is one bokeh kernel sample.
type Tap struct {
	Offset Vec2
	Weight float64
}

// DofConfig configures the depth of field planner.
type DofConfig struct {
	FocusDistance float64
	Aperture      float64
	HalfRes       bool
	Width         int
	Height        int
	Sampler       func(Vec2) Color
}

// DofSample plans circles of confusion, bokeh kernels and composites.
type DofSample struct {
	mu       sync.Mutex
	cfg      DofConfig
	focus    float64
	aperture float64
}

// NewDofSample builds a depth of field planner from cfg.
func NewDofSample(cfg DofConfig) *DofSample {
	return &DofSample{cfg: cfg, focus: cfg.FocusDistance, aperture: cfg.Aperture}
}

// CoC returns the signed circle of confusion for depth.
func (d *DofSample) CoC(depth float64) float64 { return 0 }

// Focus updates the focus distance and the aperture.
func (d *DofSample) Focus(distance, aperture float64) error { return errNotImplemented }

// Kernel returns the bokeh sampling kernel for coc.
func (d *DofSample) Kernel(coc float64, maxTaps int) []Tap { return nil }

// Gather averages the sampler over the kernel around uv.
func (d *DofSample) Gather(uv Vec2, coc float64) Color { return Color{} }

// Composite blends the sharp and the blurred color by coc.
func (d *DofSample) Composite(sharp, blurred Color, coc float64) Color { return Color{} }

// HalfResScale returns the channel resolution scale.
func (d *DofSample) HalfResScale() int { return 0 }

// ClampCoC clamps px to the signed circle of confusion limit.
func (d *DofSample) ClampCoC(px float64) float64 { return 0 }

// TapCount returns the number of taps for coc.
func (d *DofSample) TapCount(coc float64) int { return 0 }

// FocusDistance returns the active focus distance.
func (d *DofSample) FocusDistance() float64 { return 0 }

// Aperture returns the active aperture.
func (d *DofSample) Aperture() float64 { return 0 }
