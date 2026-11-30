package task

import (
	"math"
	"sync"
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
	mu      sync.Mutex
	cfg     TaaConfig
	frame   uint64
	cut     bool
	history [2]Color
	cursor  int
}

// NewHistorySample builds a temporal resolver from cfg.
func NewHistorySample(cfg TaaConfig) *HistorySample {
	return &HistorySample{cfg: cfg}
}

// radicalInverse mirrors the bits of i in the given base.
func radicalInverse(i, base uint64) float64 {
	f := 1.0 / float64(base)
	r := 0.0
	for i > 0 {
		r += f * float64(i%base)
		i /= base
		f /= float64(base)
	}
	return r
}

// Jitter returns the sub pixel jitter of frame.
func (h *HistorySample) Jitter(frame uint64) Vec2 {
	idx := frame % JitterCycle
	return Vec2{
		X: radicalInverse(idx, 2) - 0.5,
		Y: radicalInverse(idx, 3) - 0.5,
	}
}

// Reproject maps the current uv back through velocity.
func (h *HistorySample) Reproject(uv, velocity Vec2) Vec2 {
	return Vec2{X: uv.X - velocity.X, Y: uv.Y - velocity.Y}
}

// Clip clamps history into the neighbourhood variance box.
func (h *HistorySample) Clip(history Color, neighborhood [9]Color, sigma float64) Color {
	if sigma < 0 {
		sigma = -sigma
	}
	var mean Color
	for _, c := range neighborhood {
		mean.R += c.R
		mean.G += c.G
		mean.B += c.B
		mean.A += c.A
	}
	mean.R /= 9
	mean.G /= 9
	mean.B /= 9
	mean.A /= 9
	var std Color
	for _, c := range neighborhood {
		dR := c.R - mean.R
		dG := c.G - mean.G
		dB := c.B - mean.B
		dA := c.A - mean.A
		std.R += dR * dR
		std.G += dG * dG
		std.B += dB * dB
		std.A += dA * dA
	}
	std.R = math.Sqrt(std.R / 9)
	std.G = math.Sqrt(std.G / 9)
	std.B = math.Sqrt(std.B / 9)
	std.A = math.Sqrt(std.A / 9)
	clamp := func(v, m, s float64) float64 {
		lo := m - sigma*s
		hi := m + sigma*s
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	return Color{
		R: clamp(history.R, mean.R, std.R),
		G: clamp(history.G, mean.G, std.G),
		B: clamp(history.B, mean.B, std.B),
		A: clamp(history.A, mean.A, std.A),
	}
}

// Blend mixes current and history by the current frame weight.
func (h *HistorySample) Blend(current, history Color, alpha float64) Color {
	if alpha < 0.05 {
		alpha = 0.05
	}
	if alpha > 1 {
		alpha = 1
	}
	return Color{
		R: alpha*current.R + (1-alpha)*history.R,
		G: alpha*current.G + (1-alpha)*history.G,
		B: alpha*current.B + (1-alpha)*history.B,
		A: alpha*current.A + (1-alpha)*history.A,
	}
}

// Validate reports whether the history depth may be reused.
func (h *HistorySample) Validate(histDepth, curDepth float64) bool {
	if histDepth <= 0 || curDepth <= 0 {
		return false
	}
	if math.IsNaN(histDepth) || math.IsNaN(curDepth) {
		return false
	}
	if math.IsInf(histDepth, 0) || math.IsInf(curDepth, 0) {
		return false
	}
	return math.Abs(histDepth-curDepth)/histDepth <= DepthTolerance
}

// Reset restarts the resolver at frame zero.
func (h *HistorySample) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.frame = 0
	h.cut = false
	h.history = [2]Color{}
	h.cursor = 0
}

// FrameIndex returns the current frame counter.
func (h *HistorySample) FrameIndex() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.frame
}

// Advance moves to the next frame and returns the new frame index.
func (h *HistorySample) Advance() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.frame++
	h.cursor ^= 1
	h.history[h.cursor] = Color{}
	h.cut = false
	return h.frame
}

// CameraCut marks the history as invalid for the next frame.
func (h *HistorySample) CameraCut() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cut = true
}

// Alpha returns the current frame weight for the given depths.
func (h *HistorySample) Alpha(histDepth, curDepth float64) float64 {
	h.mu.Lock()
	fresh := h.frame == 0 || h.cut
	h.mu.Unlock()
	if fresh || !h.Validate(histDepth, curDepth) {
		return 1
	}
	w := h.cfg.BaseWeight
	if w > MaxHistoryWeight {
		w = MaxHistoryWeight
	}
	if w < 0 {
		w = 0
	}
	return 1 - w
}

// JitterPeriod returns the length of the jitter cycle.
func (h *HistorySample) JitterPeriod() uint64 { return JitterCycle }
