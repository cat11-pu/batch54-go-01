package task

import (
	"errors"
	"math"
	"sync/atomic"
)

var (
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

const goldenAngle = 2.399963229728653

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

type dofParameters struct {
	focus    float64
	aperture float64
}

// DofSample plans circles of confusion, bokeh kernels and composites.
type DofSample struct {
	cfg    DofConfig
	scale  int
	params atomic.Pointer[dofParameters]
}

// NewDofSample builds a depth of field planner from cfg.
func NewDofSample(cfg DofConfig) *DofSample {
	scale := 1
	if cfg.HalfRes {
		scale = 2
	}
	d := &DofSample{cfg: cfg, scale: scale}
	d.params.Store(&dofParameters{
		focus:    cfg.FocusDistance,
		aperture: cfg.Aperture,
	})
	return d
}

func (d *DofSample) parameters() *dofParameters {
	if p := d.params.Load(); p != nil {
		return p
	}
	return &dofParameters{
		focus:    d.cfg.FocusDistance,
		aperture: d.cfg.Aperture,
	}
}

// CoC returns the signed circle of confusion for depth.
func (d *DofSample) CoC(depth float64) float64 {
	if math.IsNaN(depth) || depth <= 0 {
		return 0
	}

	p := d.parameters()
	if math.IsInf(depth, 1) {
		if math.IsInf(p.focus, 1) {
			return 0
		}
		return d.ClampCoC(p.aperture * MaxCoCPx)
	}

	coc := p.aperture * (depth - p.focus) / depth * MaxCoCPx
	return d.ClampCoC(coc)
}

// Focus updates the focus distance and the aperture.
func (d *DofSample) Focus(distance, aperture float64) error {
	if math.IsNaN(distance) || distance <= 0 {
		return ErrInvalidFocus
	}
	if math.IsNaN(aperture) || aperture <= 0 || aperture > 16 {
		return ErrInvalidAperture
	}

	d.params.Store(&dofParameters{
		focus:    distance,
		aperture: aperture,
	})
	return nil
}

// Kernel returns the bokeh sampling kernel for coc.
func (d *DofSample) Kernel(coc float64, maxTaps int) []Tap {
	if maxTaps <= 0 {
		return nil
	}

	count := d.TapCount(coc)
	if count > maxTaps {
		count = maxTaps
	}
	taps := make([]Tap, count)
	if count == 1 {
		taps[0].Weight = 1
		return taps
	}

	radius := math.Abs(d.ClampCoC(coc)) / 2
	radius /= float64(d.scale)
	weight := 1 / float64(count)
	sign := 1.0
	if coc < 0 {
		sign = -1
	}

	for i := range taps {
		fraction := (float64(i) + 0.5) / float64(count)
		r := radius * math.Sqrt(fraction)
		angle := float64(i) * goldenAngle
		x := r * math.Cos(angle)
		y := r * math.Sin(angle)
		taps[i] = Tap{
			Offset: Vec2{X: sign * x, Y: sign * y},
			Weight: weight,
		}
	}
	return taps
}

// Gather averages the sampler over the kernel around uv.
func (d *DofSample) Gather(uv Vec2, coc float64) Color {
	taps := d.Kernel(coc, MaxTaps)
	if len(taps) == 0 || d.cfg.Sampler == nil {
		return Color{}
	}

	var sum Color
	for _, tap := range taps {
		c := d.cfg.Sampler(Vec2{
			X: uv.X + tap.Offset.X,
			Y: uv.Y + tap.Offset.Y,
		})
		sum.R += c.R * tap.Weight
		sum.G += c.G * tap.Weight
		sum.B += c.B * tap.Weight
		sum.A += c.A * tap.Weight
	}
	return sum
}

// Composite blends the sharp and the blurred color by coc.
func (d *DofSample) Composite(sharp, blurred Color, coc float64) Color {
	if math.IsNaN(coc) {
		return sharp
	}

	blur := math.Abs(coc)
	if blur < 1 {
		return sharp
	}

	weight := blur / MaxCoCPx
	if weight > 1 {
		weight = 1
	}
	return Color{
		R: sharp.R + (blurred.R-sharp.R)*weight,
		G: sharp.G + (blurred.G-sharp.G)*weight,
		B: sharp.B + (blurred.B-sharp.B)*weight,
		A: sharp.A + (blurred.A-sharp.A)*weight,
	}
}

// HalfResScale returns the channel resolution scale.
func (d *DofSample) HalfResScale() int {
	return d.scale
}

// ClampCoC clamps px to the signed circle of confusion limit.
func (d *DofSample) ClampCoC(px float64) float64 {
	if math.IsNaN(px) {
		return 0
	}
	if px > MaxCoCPx {
		return MaxCoCPx
	}
	if px < -MaxCoCPx {
		return -MaxCoCPx
	}
	return px
}

// TapCount returns the number of taps for coc.
func (d *DofSample) TapCount(coc float64) int {
	magnitude := math.Abs(coc)
	if math.IsNaN(magnitude) || magnitude == 0 {
		return 1
	}

	estimated := 4 * math.Sqrt(magnitude)
	if estimated >= MaxTaps {
		return MaxTaps
	}
	count := int(math.Ceil(estimated))
	if count < 1 {
		return 1
	}
	return count
}

// FocusDistance returns the active focus distance.
func (d *DofSample) FocusDistance() float64 {
	return d.parameters().focus
}

// Aperture returns the active aperture.
func (d *DofSample) Aperture() float64 {
	return d.parameters().aperture
}
