package task

import (
	"errors"
	"sync"
)

// Fixed query pool geometry of the GPU capture backend.
const (
	QueryPoolSlots    = 1024
	MaxPairsPerFrame  = 64
	ReadbackLagFrames = 3
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrBadPeriod       = errors.New("invalid timestamp period")
	ErrFrameCapacity   = errors.New("frame query pair capacity exceeded")
	ErrPoolExhausted   = errors.New("timestamp query pool exhausted")
	ErrPassDuplicate   = errors.New("pass already active")
	ErrPassNotActive   = errors.New("pass not active")
	ErrFrameNotReady   = errors.New("frame readback pending")
	ErrFrameNotStarted = errors.New("frame not started")
	ErrFrameDisjoint   = errors.New("frame marked disjoint")
)

// PassID identifies one render pass inside a frame.
type PassID uint32

// PassTime is one resolved timestamp pair for a render pass.
type PassTime struct {
	Pass       PassID
	Frame      uint64
	Start      uint64
	End        uint64
	DurationNs float64
	Truncated  bool
}

// TimerConfig wires the profiler to the backend tick source.
type TimerConfig struct {
	TickSource func() uint64
	PeriodNs   float64
}

// TimerStats reports cumulative profiler counters.
type TimerStats struct {
	Frames    int
	Resolved  int
	Truncated int
	Rejected  int
	Reclaimed int
}

// PassTimer allocates timestamp query pairs per frame and resolves them
// after the readback lag has elapsed.
type PassTimer struct {
	cfg TimerConfig
	mu  sync.Mutex
}

// NewPassTimer builds a timer around the supplied tick source.
func NewPassTimer(cfg TimerConfig) *PassTimer {
	return &PassTimer{cfg: cfg}
}

// BeginFrame closes the current frame and opens the next one.
func (t *PassTimer) BeginFrame() uint64 { return 0 }

// Begin allocates a query pair for the pass in the active frame.
func (t *PassTimer) Begin(pass PassID) error { return errNotImplemented }

// End closes the query pair opened for the pass.
func (t *PassTimer) End(pass PassID) error { return errNotImplemented }

// MarkDisjoint flags a frame whose query results cannot be compared.
func (t *PassTimer) MarkDisjoint(frame uint64) error { return errNotImplemented }

// Resolve returns the samples of a completed frame.
func (t *PassTimer) Resolve(frame uint64) ([]PassTime, bool) { return nil, false }

// Reclaim releases the query slots held by one frame.
func (t *PassTimer) Reclaim(frame uint64) {}

// PoolSize reports how many query slots are currently allocated.
func (t *PassTimer) PoolSize() int { return 0 }

// Calibrate sets the nanoseconds represented by one GPU tick.
func (t *PassTimer) Calibrate(periodNs float64) error { return errNotImplemented }

// History returns the newest resolved durations for one pass.
func (t *PassTimer) History(pass PassID, n int) []float64 { return nil }

// Stats returns cumulative counters.
func (t *PassTimer) Stats() TimerStats { return TimerStats{} }

// Reset clears all frames, slots and counters.
func (t *PassTimer) Reset() {}
