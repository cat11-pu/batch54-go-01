package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrNotConfigured   = errors.New("scheduler not configured")
	ErrInvalidConfig   = errors.New("invalid shift config")
	ErrRatioOutOfRange = errors.New("ratio out of range")
	ErrBufferFull      = errors.New("pending buffer full")
	ErrInvalidSnapshot = errors.New("invalid snapshot")
)

const (
	// MinWindowSize is the smallest allowed analysis window.
	MinWindowSize = 64
	// MaxWindowSize is the largest allowed analysis window.
	MaxWindowSize = 4096
	// MaxSemitones is the upper end of the pitch ratio range.
	MaxSemitones = 12.0
	// MinSemitones is the lower end of the pitch ratio range.
	MinSemitones = -12.0
)

// ShiftConfig configures the analysis window and the pending buffer.
type ShiftConfig struct {
	WindowSize   int
	SearchRadius int
	MaxPending   int
}

// ShiftSnapshot is the restorable state of a ShiftFrame.
type ShiftSnapshot struct {
	WindowSize   int
	SearchRadius int
	MaxPending   int
	Ratio        float64
	Pending      int
	Frames       uint64
	JoinOffset   int
}

// ShiftFrame schedules pitch aligned analysis and synthesis frames.
type ShiftFrame struct {
	mu         sync.Mutex
	configured bool
	cfg        ShiftConfig
	ratio      float64
	pending    int
	frames     uint64
	joinOffset int
}

// NewShiftFrame builds an unconfigured frame scheduler.
func NewShiftFrame() *ShiftFrame {
	return &ShiftFrame{}
}

// Configure validates cfg and applies it.
func (s *ShiftFrame) Configure(cfg ShiftConfig) error { return errNotImplemented }

// Write appends pcm samples to the pending buffer.
func (s *ShiftFrame) Write(pcm []int16) error { return errNotImplemented }

// Read copies ready output samples into dst.
func (s *ShiftFrame) Read(dst []int16) (int, error) { return 0, errNotImplemented }

// SetRatio sets the pitch ratio in semitones.
func (s *ShiftFrame) SetRatio(semitones float64) error { return errNotImplemented }

// Flush completes the trailing analysis window.
func (s *ShiftFrame) Flush() error { return errNotImplemented }

// PendingSamples returns the number of unconsumed input samples.
func (s *ShiftFrame) PendingSamples() int { return 0 }

// Snapshot returns the restorable scheduler state.
func (s *ShiftFrame) Snapshot() ShiftSnapshot { return ShiftSnapshot{} }

// Restore replaces the scheduler state with snap.
func (s *ShiftFrame) Restore(snap ShiftSnapshot) error { return errNotImplemented }

// Ratio returns the active pitch ratio in semitones.
func (s *ShiftFrame) Ratio() float64 { return 0 }

// WindowSize returns the active analysis window length.
func (s *ShiftFrame) WindowSize() int { return 0 }

// PitchFactor converts semitones to a frequency factor.
func PitchFactor(semitones float64) float64 { return 0 }
