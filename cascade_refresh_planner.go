package task

import "errors"

const (
	// MaxCascadeLevels is the hard cap of cascade levels.
	MaxCascadeLevels = 4
	// DefaultLevels is the cascade count used when the config leaves it unset.
	DefaultLevels = 4
	// HalfTexel is the snap threshold expressed in texels.
	HalfTexel = 0.5
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidSplit = errors.New("invalid cascade split")
	ErrInvalidLevel = errors.New("invalid cascade level")
)

// Vec2 is a two component vector in texel units.
type Vec2 struct {
	X, Y float64
}

// Matrix is a row major 4x4 transform.
type Matrix [16]float64

// Reason explains why a cascade was marked dirty.
type Reason int

const (
	// ReasonExplicit marks a forced redraw.
	ReasonExplicit Reason = iota
	// ReasonCameraShift marks a camera translation.
	ReasonCameraShift
	// ReasonLightDirection marks a light direction change.
	ReasonLightDirection
)

// Cascade describes one cascade slice of the view frustum.
type Cascade struct {
	Level int
	Near  float64
	Far   float64
	Split float64
}

// CascadeStats summarizes scheduling activity.
type CascadeStats struct {
	Frames     uint64
	Scheduled  int
	Deferred   int
	DirtyMarks uint64
	Redraws    [MaxCascadeLevels]uint64
}

// CascadeConfig configures cascade levels and refresh intervals.
type CascadeConfig struct {
	Levels    int
	Intervals [MaxCascadeLevels]uint64
}

// CascadeTick schedules cascade shadow refreshes across frames.
type CascadeTick struct {
	cfg CascadeConfig
}

// NewCascadeTick builds a planner with defaults for unset fields.
func NewCascadeTick(cfg CascadeConfig) *CascadeTick { return &CascadeTick{cfg: cfg} }

// MakeTranslation builds a row major translation matrix.
func MakeTranslation(x, y, z float64) Matrix { return Matrix{} }

// Split divides the view depth into cascades from increasing ratios.
func (c *CascadeTick) Split(ratios []float64) []Cascade { return nil }

// Levels returns the active cascade level count.
func (c *CascadeTick) Levels() int { return 0 }

// TexelSize returns the light space texel size of level.
func (c *CascadeTick) TexelSize(level int) float64 { return 0 }

// SnapShift returns the fractional grid shift of the view origin for level.
func (c *CascadeTick) SnapShift(level int, view Matrix) Vec2 { return Vec2{} }

// NeedsRedraw accumulates shift and reports whether level crossed half a texel.
func (c *CascadeTick) NeedsRedraw(level int, shift Vec2) bool { return false }

// MarkDirty marks level dirty for reason.
func (c *CascadeTick) MarkDirty(level int, reason Reason) {}

// Schedule returns the levels to redraw for frame.
func (c *CascadeTick) Schedule(frame uint64) []int { return nil }

// Interval returns the refresh interval of level in frames.
func (c *CascadeTick) Interval(level int) uint64 { return 0 }

// Stats returns a copy of the scheduling counters.
func (c *CascadeTick) Stats() CascadeStats { return CascadeStats{} }

// Reset clears all shifts, dirty marks, schedule cache and counters.
func (c *CascadeTick) Reset() {}
