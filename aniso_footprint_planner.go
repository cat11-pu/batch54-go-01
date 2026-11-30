package task

import (
	"errors"
	"sync"
)

// Filtering limits used by the footprint planner.
const (
	MaxAniso = 16
	MinAxis  = 0.5
	MaxTaps  = 32
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidDerivative = errors.New("invalid uv derivative")
	ErrInvalidAniso      = errors.New("invalid anisotropy limit")
)

// Vec2 is a two component UV or derivative vector.
type Vec2 struct {
	X float64
	Y float64
}

// WrapMode selects texture addressing behaviour.
type WrapMode int

const (
	WrapRepeat WrapMode = iota
	WrapClamp
	WrapMirror
)

// Ellipse is the sampling footprint in texture space.
type Ellipse struct {
	Major      float64
	Minor      float64
	Degenerate bool
}

// Tap is one anisotropic sample position and weight.
type Tap struct {
	UV     Vec2
	Weight float64
}

// FootprintStats reports cumulative planner counters.
type FootprintStats struct {
	Calls int
	Taps  int
}

// SampleFootprint derives sampling footprints from screen space UV
// derivatives and produces anisotropic sample taps.
type SampleFootprint struct {
	maxAniso int
	mu       sync.Mutex
	calls    int
	taps     int
}

// NewSampleFootprint builds a planner with the supplied anisotropy limit.
func NewSampleFootprint(maxAniso int) *SampleFootprint {
	return &SampleFootprint{maxAniso: maxAniso}
}

// Footprint builds the sampling ellipse from the UV derivative matrix.
func (s *SampleFootprint) Footprint(dudx, dudy, dvdx, dvdy float64) Ellipse {
	return Ellipse{}
}

// Lod returns the mip level selected from the ellipse.
func (s *SampleFootprint) Lod(e Ellipse) float64 { return 0 }

// AnisoRatio returns the major to minor axis ratio.
func (s *SampleFootprint) AnisoRatio(e Ellipse) float64 { return 0 }

// Taps returns the anisotropic sample positions for the ellipse.
func (s *SampleFootprint) Taps(e Ellipse, maxAniso int) []Tap { return nil }

// ClampRatio clamps an anisotropy ratio into the supported range.
func (s *SampleFootprint) ClampRatio(r float64, max float64) float64 { return 0 }

// WrapUV maps a UV coordinate into the unit square for the wrap mode.
func (s *SampleFootprint) WrapUV(uv Vec2, mode WrapMode) Vec2 { return Vec2{} }

// TapBudget returns the number of taps spent on a ratio.
func (s *SampleFootprint) TapBudget(ratio float64) int { return 0 }

// Cost returns the number of taps issued so far.
func (s *SampleFootprint) Cost() int { return 0 }

// Stats returns cumulative counters.
func (s *SampleFootprint) Stats() FootprintStats { return FootprintStats{} }

// Reset clears the cumulative counters.
func (s *SampleFootprint) Reset() {}
