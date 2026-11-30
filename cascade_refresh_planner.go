package task

import (
	"errors"
	"math"
	"sort"
	"sync"
)

const (
	// MaxCascadeLevels is the hard cap of cascade levels.
	MaxCascadeLevels = 4
	// DefaultLevels is the cascade count used when the config leaves it unset.
	DefaultLevels = 4
	// HalfTexel is the snap threshold expressed in texels.
	HalfTexel = 0.5
)

var (
	ErrInvalidSplit = errors.New("invalid cascade split")
	ErrInvalidLevel = errors.New("invalid cascade level")
)

// defaultIntervals is the per level refresh interval used unless the config
// overrides an entry.
var defaultIntervals = [MaxCascadeLevels]uint64{1, 2, 3, 4}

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

// levelState carries the cross frame runtime state of one cascade level.
type levelState struct {
	accum         Vec2
	pending       bool
	dirty         bool
	lastRedraw    uint64
	redraws       uint64
	dirtyReason   Reason
	pendingReason Reason
}

// CascadeTick schedules cascade shadow refreshes across frames.
type CascadeTick struct {
	mu       sync.Mutex
	levels   int
	interval [MaxCascadeLevels]uint64
	state    [MaxCascadeLevels]levelState

	cacheFrame uint64
	cached     []int
	hasCache   bool

	frames     uint64
	scheduled  int
	deferred   int
	dirtyMarks uint64
}

// NewCascadeTick builds a planner with defaults for unset fields.
func NewCascadeTick(cfg CascadeConfig) *CascadeTick {
	c := &CascadeTick{}

	levels := cfg.Levels
	if levels <= 0 || levels > MaxCascadeLevels {
		levels = DefaultLevels
	}
	c.levels = levels

	c.interval = defaultIntervals
	for level := 0; level < MaxCascadeLevels; level++ {
		if cfg.Intervals[level] > 0 {
			c.interval[level] = cfg.Intervals[level]
		}
	}
	// The furthest cascade may never wait more than four frames and cannot
	// be scheduled later than the nearest one.
	if c.interval[MaxCascadeLevels-1] > defaultIntervals[MaxCascadeLevels-1] {
		c.interval[MaxCascadeLevels-1] = defaultIntervals[MaxCascadeLevels-1]
	}

	return c
}

// MakeTranslation builds a row major translation matrix.
func MakeTranslation(x, y, z float64) Matrix {
	return Matrix{
		0:  1,
		5:  1,
		10: 1,
		15: 1,
		12: x,
		13: y,
		14: z,
	}
}

// Split divides the view depth into cascades from increasing ratios.
func (c *CascadeTick) Split(ratios []float64) []Cascade {
	n := len(ratios)
	if n < 1 || n > MaxCascadeLevels {
		return nil
	}
	if math.IsNaN(ratios[0]) || ratios[0] <= 0 {
		return nil
	}
	for index := 1; index < n; index++ {
		if math.IsNaN(ratios[index]) || ratios[index] <= ratios[index-1] {
			return nil
		}
	}
	if ratios[n-1] != 1.0 {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	cascades := make([]Cascade, n)
	near := 0.0
	for index, ratio := range ratios {
		cascades[index] = Cascade{
			Level: index,
			Near:  near,
			Far:   ratio,
			Split: ratio,
		}
		near = ratio
	}

	c.levels = n
	c.resetRuntimeLocked()
	return cascades
}

// Levels returns the active cascade level count.
func (c *CascadeTick) Levels() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.levels
}

// TexelSize returns the light space texel size of level.
func (c *CascadeTick) TexelSize(level int) float64 {
	switch level {
	case 0:
		return 1
	case 1:
		return 2
	case 2:
		return 4
	case 3:
		return 8
	default:
		return 0
	}
}

// SnapShift returns the fractional grid shift of the view origin for level.
func (c *CascadeTick) SnapShift(level int, view Matrix) Vec2 {
	size := c.TexelSize(level)
	if size == 0 {
		return Vec2{}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return Vec2{
		X: frac(view[12] / size),
		Y: frac(view[13] / size),
	}
}

// NeedsRedraw accumulates shift and reports whether level crossed half a texel.
func (c *CascadeTick) NeedsRedraw(level int, shift Vec2) bool {
	if level < 0 || level >= MaxCascadeLevels {
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	levelState := &c.state[level]
	levelState.accum.X += shift.X
	levelState.accum.Y += shift.Y

	if math.Hypot(levelState.accum.X, levelState.accum.Y) < HalfTexel {
		return false
	}

	levelState.accum = Vec2{}
	levelState.pending = true
	levelState.pendingReason = ReasonCameraShift
	return true
}

// MarkDirty marks level dirty for reason.
func (c *CascadeTick) MarkDirty(level int, reason Reason) {
	if level < 0 || level >= MaxCascadeLevels {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.markDirtyLocked(level, reason)
}

// MarkLightDirty atomically marks every active level dirty after a parallel
// light direction change so the next Schedule call refreshes every cascade in
// the same frame instead of waiting for camera movement.
func (c *CascadeTick) MarkLightDirty() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for level := 0; level < c.levels; level++ {
		c.markDirtyLocked(level, ReasonLightDirection)
	}
}

func (c *CascadeTick) markDirtyLocked(level int, reason Reason) {
	c.state[level].dirty = true
	c.state[level].dirtyReason = reason
	c.dirtyMarks++
}

// Schedule returns the levels to redraw for frame.
func (c *CascadeTick) Schedule(frame uint64) []int {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.hasCache && c.cacheFrame == frame {
		return c.cached
	}

	c.frames++

	scheduled := make([]int, 0, c.levels)
	for level := 0; level < c.levels; level++ {
		levelState := &c.state[level]

		if levelState.dirty {
			levelState.dirty = false
			levelState.pending = false
			levelState.accum = Vec2{}
			levelState.lastRedraw = frame
			levelState.redraws++
			scheduled = append(scheduled, level)
			continue
		}

		if !levelState.pending {
			continue
		}

		interval := c.interval[level]
		if frame-levelState.lastRedraw < interval {
			c.deferred++
			continue
		}

		levelState.pending = false
		levelState.accum = Vec2{}
		levelState.lastRedraw = frame
		levelState.redraws++
		scheduled = append(scheduled, level)
	}

	sort.Ints(scheduled)

	// Each frame replaces the previous decision entirely; it never accumulates.
	c.cached = scheduled
	c.cacheFrame = frame
	c.hasCache = true
	c.scheduled = len(scheduled)

	return c.cached
}

// Interval returns the refresh interval of level in frames.
func (c *CascadeTick) Interval(level int) uint64 {
	if level < 0 || level >= MaxCascadeLevels {
		return 0
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	return c.interval[level]
}

// Stats returns a copy of the scheduling counters.
func (c *CascadeTick) Stats() CascadeStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	stats := CascadeStats{
		Frames:     c.frames,
		Scheduled:  c.scheduled,
		Deferred:   c.deferred,
		DirtyMarks: c.dirtyMarks,
	}
	for level := 0; level < MaxCascadeLevels; level++ {
		stats.Redraws[level] = c.state[level].redraws
	}
	return stats
}

// Reset clears all shifts, dirty marks, schedule cache and counters.
func (c *CascadeTick) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.resetRuntimeLocked()
	c.scheduled = 0
	c.deferred = 0
	c.dirtyMarks = 0
	c.frames = 0
}

// resetRuntimeLocked drops per level runtime state and the per frame cache.
// Configuration such as level count and intervals is preserved.
func (c *CascadeTick) resetRuntimeLocked() {
	for level := range c.state {
		c.state[level] = levelState{}
	}
	c.cached = nil
	c.hasCache = false
	c.cacheFrame = 0
}

// frac returns the fractional part of value mapped into [0, 1); integer grid
// positions collapse to zero, including negative translations.
func frac(value float64) float64 {
	return value - math.Floor(value)
}
