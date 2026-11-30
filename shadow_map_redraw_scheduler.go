package task

import "errors"

const (
	// DefaultBudget is the default number of shadow maps redrawn per frame.
	DefaultBudget = 4
	// DefaultStaleFrames is the age at which a light is promoted.
	DefaultStaleFrames = 3
	// MaxBudget is the largest accepted per-frame redraw budget.
	MaxBudget = 32
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidCaster = errors.New("invalid caster bounds")
	ErrInvalidLight  = errors.New("invalid light id")
	ErrInvalidBudget = errors.New("invalid redraw budget")
)

// LightID identifies one shadow casting light.
type LightID int

// Reason explains why a caster was requested.
type Reason int

const (
	// ReasonCasterMoved marks a caster transform change.
	ReasonCasterMoved Reason = iota
	// ReasonLightMoved marks a light transform change.
	ReasonLightMoved
	// ReasonExplicit marks a forced redraw request.
	ReasonExplicit
)

// AABB is a screen space caster bounds rectangle.
type AABB struct {
	MinX, MinY, MaxX, MaxY float64
}

// Rect is a screen space scissor rectangle.
type Rect struct {
	MinX, MinY, MaxX, MaxY float64
}

// Batch is one merged shadow map redraw batch.
type Batch struct {
	Light   LightID
	Casters []AABB
	Reason  Reason
}

// SchedulerConfig configures the redraw scheduler.
type SchedulerConfig struct {
	Viewport    Rect
	Budget      int
	StaleFrames int
}

// ShadowRequest collects shadow map redraw requests for the current frame.
type ShadowRequest struct {
	cfg SchedulerConfig
}

// NewShadowRequest builds a scheduler with defaults for unset fields.
func NewShadowRequest(cfg SchedulerConfig) *ShadowRequest { return &ShadowRequest{cfg: cfg} }

// Request registers one caster under one light for the current frame.
func (s *ShadowRequest) Request(light LightID, caster AABB, reason Reason) error {
	return errNotImplemented
}

// Merge merges the pending requests into per-light batches.
func (s *ShadowRequest) Merge() []Batch { return nil }

// Scissor returns the viewport clipped union rectangle of b.
func (s *ShadowRequest) Scissor(b Batch) Rect { return Rect{} }

// Budget sets the maximum number of shadow maps redrawn per frame.
func (s *ShadowRequest) Budget(n int) error { return errNotImplemented }

// Next returns the batches scheduled for frame.
func (s *ShadowRequest) Next(frame uint64) []Batch { return nil }

// Commit applies the schedule of frame and clears the request table.
func (s *ShadowRequest) Commit(frame uint64) {}

// StaleAge returns how many committed frames light has waited.
func (s *ShadowRequest) StaleAge(light LightID) uint64 { return 0 }

// Pending returns the number of distinct pending requests.
func (s *ShadowRequest) Pending() int { return 0 }

// LastFrame returns the last committed frame number.
func (s *ShadowRequest) LastFrame() uint64 { return 0 }

// Reset clears all requests, batches and staleness counters.
func (s *ShadowRequest) Reset() {}
