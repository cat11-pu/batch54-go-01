package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidPTS      = errors.New("field pts invalid")
	ErrPTSOrder        = errors.New("field pts out of order")
	ErrToleranceRange  = errors.New("pair tolerance out of range")
	ErrOrphanPolicy    = errors.New("unknown orphan policy")
	ErrSnapshotVersion = errors.New("snapshot version mismatch")
)

// Field is one interlaced field with a 90 kHz presentation timestamp.
type Field struct {
	PTS    int64
	Bottom bool
	Data   []byte
}

// Frame is a progressive frame assembled from a top and a bottom field.
type Frame struct {
	PTS         int64
	Top         Field
	Bottom      Field
	Synthesized bool
}

// OrphanPolicy decides what happens to a field that cannot be paired.
type OrphanPolicy int

const (
	OrphanRepeat OrphanPolicy = iota
	OrphanDrop
)

// AssemblerConfig carries the construction parameters of a FieldPair.
type AssemblerConfig struct {
	Tolerance time.Duration
	Policy    OrphanPolicy
}

// AssemblerSnapshot is the portable state of a FieldPair.
type AssemblerSnapshot struct {
	Version      int
	Pending      int
	QueuedFrames int
	LastPTS      int64
	Frames       int64
}

// FieldPair assembles interlaced fields into progressive frames and rewrites
// the frame time base to the midpoint of the pair.
type FieldPair struct {
	cfg AssemblerConfig
}

// NewFieldPair creates an assembler with the given configuration.
func NewFieldPair(cfg AssemblerConfig) *FieldPair {
	return &FieldPair{cfg: cfg}
}

// PushField feeds one field into the assembler.
func (a *FieldPair) PushField(f Field) error { return errNotImplemented }

// NextFrame pops the oldest assembled frame.
func (a *FieldPair) NextFrame() (Frame, bool) { return Frame{}, false }

// SetPairTolerance changes the pairing tolerance.
func (a *FieldPair) SetPairTolerance(d time.Duration) error { return errNotImplemented }

// SetOrphanPolicy changes how unpaired fields are settled.
func (a *FieldPair) SetOrphanPolicy(p OrphanPolicy) error { return errNotImplemented }

// Flush settles every pending field and reports how many were dropped.
func (a *FieldPair) Flush() int { return 0 }

// PendingFields reports how many fields wait for a partner.
func (a *FieldPair) PendingFields() int { return 0 }

// LastFramePTS reports the PTS of the most recently emitted frame.
func (a *FieldPair) LastFramePTS() int64 { return 0 }

// FrameCount reports how many frames have been emitted.
func (a *FieldPair) FrameCount() int64 { return 0 }

// Reset clears the assembler state.
func (a *FieldPair) Reset() error { return errNotImplemented }

// Snapshot captures the assembler state.
func (a *FieldPair) Snapshot() AssemblerSnapshot { return AssemblerSnapshot{} }

// Restore reinstates a previously captured state.
func (a *FieldPair) Restore(s AssemblerSnapshot) error { return errNotImplemented }
