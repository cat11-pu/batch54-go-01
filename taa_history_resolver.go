package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")
)

const (
	// JitterCycle is the length of the sub pixel jitter sequence.
	JitterCycle = 16
	// MaxHistoryWeight caps the blend weight of the history sample.
	MaxHistoryWeight = 0.95
	// DepthTolerance is the relative depth change that invalidates history.
	DepthTolerance = 0.10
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

// TaaConfig configures the temporal resolver.
type TaaConfig struct {
	BaseWeight float64
}

// HistorySample resolves the previous frame history of one pixel.
type HistorySample struct {
	mu    sync.Mutex
	cfg   TaaConfig
	frame uint64
	cut   bool
}

// NewHistorySample builds a temporal resolver from cfg.
func NewHistorySample(cfg TaaConfig) *HistorySample {
	return &HistorySample{cfg: cfg}
}

// Jitter returns the sub pixel jitter of frame.
func (h *HistorySample) Jitter(frame uint64) Vec2 { return Vec2{} }

// Reproject maps the current uv back through velocity.
func (h *HistorySample) Reproject(uv, velocity Vec2) Vec2 { return Vec2{} }

// Clip clamps history into the neighbourhood variance box.
func (h *HistorySample) Clip(history Color, neighborhood [9]Color, sigma float64) Color {
	return Color{}
}

// Blend mixes current and history by the current frame weight.
func (h *HistorySample) Blend(current, history Color, alpha float64) Color { return Color{} }

// Validate reports whether the history depth may be reused.
func (h *HistorySample) Validate(histDepth, curDepth float64) bool { return false }

// Reset restarts the resolver at frame zero.
func (h *HistorySample) Reset() {}

// FrameIndex returns the current frame counter.
func (h *HistorySample) FrameIndex() uint64 { return 0 }

// Advance moves to the next frame and returns the new frame index.
func (h *HistorySample) Advance() uint64 { return 0 }

// CameraCut marks the history as invalid for the next frame.
func (h *HistorySample) CameraCut() {}

// Alpha returns the current frame weight for the given depths.
func (h *HistorySample) Alpha(histDepth, curDepth float64) float64 { return 0 }

// JitterPeriod returns the length of the jitter cycle.
func (h *HistorySample) JitterPeriod() uint64 { return 0 }
