package task

import (
	"errors"
	"math"
	"sync/atomic"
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
	calls    atomic.Int64
	taps     atomic.Int64
}

// NewSampleFootprint builds a planner with the supplied anisotropy limit.
func NewSampleFootprint(maxAniso int) *SampleFootprint {
	return &SampleFootprint{maxAniso: maxAniso}
}

// Footprint builds the sampling ellipse from the UV derivative matrix.
func (s *SampleFootprint) Footprint(dudx, dudy, dvdx, dvdy float64) Ellipse {
	s.calls.Add(1)
	if dudx == 0 && dudy == 0 && dvdx == 0 && dvdy == 0 {
		return Ellipse{Degenerate: true}
	}
	// Singular values of the 2x2 derivative matrix come from the
	// eigenvalues of M^T*M.
	trace := dudx*dudx + dudy*dudy + dvdx*dvdx + dvdy*dvdy
	det := dudx*dvdy - dudy*dvdx
	disc := math.Sqrt(math.Max(0, trace*trace-4*det*det))
	major := math.Sqrt(math.Max(0, (trace+disc)/2))
	minor := math.Sqrt(math.Max(0, (trace-disc)/2))
	if minor < MinAxis {
		minor = MinAxis
	}
	return Ellipse{Major: major, Minor: minor}
}

// Lod returns the mip level selected from the ellipse.
func (s *SampleFootprint) Lod(e Ellipse) float64 {
	if e.Degenerate || e.Major <= 1 {
		return 0
	}
	return math.Log2(e.Major)
 }

// AnisoRatio returns the major to minor axis ratio.
func (s *SampleFootprint) AnisoRatio(e Ellipse) float64 {
	if e.Degenerate {
		return 1
	}
	minor := e.Minor
	if minor < MinAxis {
		minor = MinAxis
	}
	ratio := e.Major / minor
	if ratio < 1 {
		return 1
	}
	return ratio
}

// Taps returns the anisotropic sample positions for the ellipse.
func (s *SampleFootprint) Taps(e Ellipse, maxAniso int) []Tap {
	if e.Degenerate {
		s.taps.Add(1)
		return []Tap{{UV: Vec2{}, Weight: 1}}
	}
	ratio := s.ClampRatio(s.AnisoRatio(e), float64(maxAniso))
	count := s.TapBudget(ratio)
	taps := make([]Tap, count)
	weight := 1 / float64(count)
	if count == 1 {
		taps[0] = Tap{UV: Vec2{}, Weight: 1}
	} else {
		spacing := 2 * e.Major / float64(count-1)
		for i := range taps {
			taps[i] = Tap{
				UV:     Vec2{X: -e.Major + float64(i)*spacing},
				Weight: weight,
			}
		}
	}
	s.taps.Add(int64(count))
	return taps
}

// ClampRatio clamps an anisotropy ratio into the supported range.
func (s *SampleFootprint) ClampRatio(r float64, max float64) float64 {
	if max < 1 {
		max = 1
	}
	if max > MaxAniso {
		max = MaxAniso
	}
	if r < 1 {
		return 1
	}
	if r > max {
		return max
	}
	return r
}

// WrapUV maps a UV coordinate into the unit square for the wrap mode.
func (s *SampleFootprint) WrapUV(uv Vec2, mode WrapMode) Vec2 {
	return Vec2{X: wrapCoord(uv.X, mode), Y: wrapCoord(uv.Y, mode)}
}

func wrapCoord(v float64, mode WrapMode) float64 {
	switch mode {
	case WrapClamp:
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	case WrapMirror:
		t := v - 2*math.Floor(v/2)
		if t > 1 {
			t = 2 - t
		}
		return t
	default: // WrapRepeat
		return v - math.Floor(v)
	}
}

// TapBudget returns the number of taps spent on a ratio.
func (s *SampleFootprint) TapBudget(ratio float64) int {
	n := 2 * int(math.Ceil(ratio))
	if n < 2 {
		n = 2
	}
	if n > MaxTaps {
		n = MaxTaps
	}
	return n
}

// Cost returns the number of taps issued so far.
func (s *SampleFootprint) Cost() int { return int(s.taps.Load()) }

// Stats returns cumulative counters.
func (s *SampleFootprint) Stats() FootprintStats {
	return FootprintStats{Calls: int(s.calls.Load()), Taps: int(s.taps.Load())}
}

// Reset clears the cumulative counters.
func (s *SampleFootprint) Reset() {
	s.calls.Store(0)
	s.taps.Store(0)
}
