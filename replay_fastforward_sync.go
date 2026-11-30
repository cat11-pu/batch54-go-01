// Package task implements the replay fast-forward controller: rate presets,
// keyframe based seeking, per-frame event merging and drift resynchronisation.
package task

import (
	"errors"
	"sync"
	"time"
)

// errNotImplemented marks behaviour that is still missing.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the replay controller.
var (
	ErrUnknownReplay = errors.New("unknown replay")
	ErrReplayExists  = errors.New("replay is already open")
	ErrBadReplay     = errors.New("replay definition is invalid")
	ErrBadRate       = errors.New("rate is not a preset")
	ErrSeekRange     = errors.New("seek position is out of range")
	ErrBadStep       = errors.New("step delta must be positive")
)

// ReplayID identifies one opened replay.
type ReplayID string

// FrameEvent is one recorded event of a replay.
type FrameEvent struct {
	At   time.Duration
	Kind string
	Data string
}

// SeekResult reports where a seek landed and which keyframe was used.
type SeekResult struct {
	ReplayID ReplayID
	Cursor   time.Duration
	Keyframe time.Duration
}

// PlaybackState is the read-only view of one replay cursor.
type PlaybackState struct {
	ReplayID ReplayID
	Cursor   time.Duration
	Duration time.Duration
	Rate     float64
	Playing  bool
	Drift    time.Duration
	Resyncs  int
}

// ReplayConfig configures the fast-forward controller.
type ReplayConfig struct {
	FrameDuration time.Duration
	AllowedRates  []float64
	KeyframeKind  string
}

// PlaybackRate controls the speed and the cursor of every opened replay.
type PlaybackRate struct {
	mu      sync.Mutex
	cfg     ReplayConfig
	replays map[ReplayID]*replayState
}

type replayState struct {
	events   []FrameEvent
	duration time.Duration
	cursor   time.Duration
	rate     float64
	playing  bool
	drift    time.Duration
	resyncs  int
}

// NewPlaybackRate builds an empty controller.
func NewPlaybackRate(cfg ReplayConfig) *PlaybackRate {
	return &PlaybackRate{cfg: cfg, replays: make(map[ReplayID]*replayState)}
}

// Open registers one replay with its duration and ordered event list.
func (p *PlaybackRate) Open(replayID string, duration time.Duration, events []FrameEvent) error {
	return errNotImplemented
}

// Close removes one opened replay.
func (p *PlaybackRate) Close(replayID string) error {
	return errNotImplemented
}

// Seek moves the cursor of one replay.
func (p *PlaybackRate) Seek(replayID string, to time.Duration) (SeekResult, error) {
	return SeekResult{}, errNotImplemented
}

// SetRate selects one preset playback rate.
func (p *PlaybackRate) SetRate(replayID string, rate float64) error {
	return errNotImplemented
}

// Rate reports the current playback rate of one replay.
func (p *PlaybackRate) Rate(replayID string) float64 {
	return 0
}

// Step advances the cursor and returns the events of this output frame.
func (p *PlaybackRate) Step(replayID string, dt time.Duration) ([]FrameEvent, error) {
	return nil, errNotImplemented
}

// Pause stops the cursor of one replay.
func (p *PlaybackRate) Pause(replayID string) error {
	return errNotImplemented
}

// Resume restarts a paused replay.
func (p *PlaybackRate) Resume(replayID string, at time.Time) error {
	return errNotImplemented
}

// Drift reports the accumulated drift of one replay.
func (p *PlaybackRate) Drift(replayID string) time.Duration {
	return 0
}

// Cursor reports the current cursor of one replay.
func (p *PlaybackRate) Cursor(replayID string) time.Duration {
	return 0
}

// Resyncs reports how many resynchronisations one replay needed.
func (p *PlaybackRate) Resyncs(replayID string) int {
	return 0
}

// State returns a snapshot of one replay.
func (p *PlaybackRate) State(replayID string) (PlaybackState, error) {
	return PlaybackState{}, errNotImplemented
}
