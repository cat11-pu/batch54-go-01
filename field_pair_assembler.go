package task

import (
	"errors"
	"math"
	"sync"
	"time"
)

var (
	ErrInvalidPTS      = errors.New("field pts invalid")
	ErrPTSOrder        = errors.New("field pts out of order")
	ErrToleranceRange  = errors.New("pair tolerance out of range")
	ErrOrphanPolicy    = errors.New("unknown orphan policy")
	ErrSnapshotVersion = errors.New("snapshot version mismatch")
)

const snapshotVersion = 1

const (
	minTolerance = time.Millisecond
	maxTolerance = 100 * time.Millisecond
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

	pendingTop     Field
	hasTop         bool
	pendingBottom  Field
	hasBottom      bool
	queue          []Frame
	dropped        int64
	lastInputPTS   int64
	hasInput       bool
	lastOutputPTS  int64
	lastFramePTS   int64
	frames         int64
}

// FieldPair assembles interlaced fields into progressive frames and rewrites
// the frame time base to the midpoint of the pair.
type FieldPair struct {
	mu             sync.Mutex
	toleranceTicks int64
	policy         OrphanPolicy

	pendingTop    Field
	hasTop        bool
	pendingBottom Field
	hasBottom     bool

	queue         []Frame
	frames        int64
	dropped       int64
	lastFramePTS  int64
	lastOutputPTS int64
	lastInputPTS  int64
	hasInput      bool
}

// NewFieldPair creates an assembler with the given configuration.
func NewFieldPair(cfg AssemblerConfig) *FieldPair {
	return &FieldPair{
		toleranceTicks: durationToTicks(cfg.Tolerance),
		policy:         cfg.Policy,
	}
}

func durationToTicks(d time.Duration) int64 {
	return int64(math.Round(float64(d.Nanoseconds()) * 90.0 / float64(time.Millisecond)))
}

// PushField feeds one field into the assembler.
func (a *FieldPair) PushField(f Field) error {
	if f.PTS < 0 {
		return ErrInvalidPTS
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.hasInput && f.PTS < a.lastInputPTS {
		return ErrPTSOrder
	}
	a.lastInputPTS = f.PTS
	a.hasInput = true

	if f.Bottom {
		if a.hasBottom {
			a.settle(a.pendingBottom)
			a.pendingBottom = f
			return nil
		}
		if a.hasTop {
			if a.pairable(a.pendingTop, f) {
				a.emit(pairFrame(a.pendingTop, f))
				a.hasTop = false
			} else {
				a.settle(a.pendingTop)
				a.hasTop = false
				a.pendingBottom = f
				a.hasBottom = true
			}
			return nil
		}
		a.pendingBottom = f
		a.hasBottom = true
		return nil
	}

	if a.hasTop {
		a.settle(a.pendingTop)
		a.pendingTop = f
		return nil
	}
	if a.hasBottom {
		if a.pairable(a.pendingBottom, f) {
			a.emit(pairFrame(a.pendingBottom, f))
			a.hasBottom = false
		} else {
			a.settle(a.pendingBottom)
			a.hasBottom = false
			a.pendingTop = f
			a.hasTop = true
		}
		return nil
	}
	a.pendingTop = f
	a.hasTop = true
	return nil
}

func (a *FieldPair) pairable(x, y Field) bool {
	diff := x.PTS - y.PTS
	if diff < 0 {
		diff = -diff
	}
	return diff <= a.toleranceTicks
}

func pairFrame(x, y Field) Frame {
	frame := Frame{PTS: (x.PTS + y.PTS) / 2}
	if x.Bottom {
		frame.Bottom = x
		frame.Top = y
	} else {
		frame.Top = x
		frame.Bottom = y
	}
	return frame
}

// settle resolves one orphan field according to the configured policy.
func (a *FieldPair) settle(f Field) {
	if a.policy == OrphanDrop {
		a.dropped++
		return
	}
	a.emit(Frame{PTS: f.PTS, Top: f, Bottom: f, Synthesized: true})
}

// emit appends a frame to the output queue, keeping frame PTS monotonic.
func (a *FieldPair) emit(f Frame) {
	if f.PTS < a.lastOutputPTS {
		f.PTS = a.lastOutputPTS
	}
	a.lastOutputPTS = f.PTS
	a.queue = append(a.queue, f)
	a.frames++
}

// NextFrame pops the oldest assembled frame.
func (a *FieldPair) NextFrame() (Frame, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.queue) == 0 {
		return Frame{}, false
	}
	f := a.queue[0]
	a.queue = a.queue[1:]
	a.lastFramePTS = f.PTS
	return f, true
}

// SetPairTolerance changes the pairing tolerance.
func (a *FieldPair) SetPairTolerance(d time.Duration) error {
	if d < minTolerance || d > maxTolerance {
		return ErrToleranceRange
	}
	a.mu.Lock()
	a.toleranceTicks = durationToTicks(d)
	a.mu.Unlock()
	return nil
}

// SetOrphanPolicy changes how unpaired fields are settled.
func (a *FieldPair) SetOrphanPolicy(p OrphanPolicy) error {
	if p != OrphanRepeat && p != OrphanDrop {
		return ErrOrphanPolicy
	}
	a.mu.Lock()
	a.policy = p
	a.mu.Unlock()
	return nil
}

// Flush settles every pending field and reports how many were dropped.
func (a *FieldPair) Flush() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	before := a.dropped
	if a.hasTop && a.hasBottom {
		if a.pendingTop.PTS <= a.pendingBottom.PTS {
			a.settle(a.pendingTop)
			a.settle(a.pendingBottom)
		} else {
			a.settle(a.pendingBottom)
			a.settle(a.pendingTop)
		}
	} else if a.hasTop {
		a.settle(a.pendingTop)
	} else if a.hasBottom {
		a.settle(a.pendingBottom)
	}
	a.hasTop = false
	a.hasBottom = false
	return int(a.dropped - before)
}

// PendingFields reports how many fields wait for a partner.
func (a *FieldPair) PendingFields() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	if a.hasTop {
		n++
	}
	if a.hasBottom {
		n++
	}
	return n
}

// LastFramePTS reports the PTS of the most recently emitted frame.
func (a *FieldPair) LastFramePTS() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastFramePTS
}

// FrameCount reports how many frames have been emitted.
func (a *FieldPair) FrameCount() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.frames
}

// Reset clears the assembler state.
func (a *FieldPair) Reset() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hasTop = false
	a.hasBottom = false
	a.pendingTop = Field{}
	a.pendingBottom = Field{}
	a.queue = nil
	a.frames = 0
	a.dropped = 0
	a.lastFramePTS = 0
	a.lastOutputPTS = 0
	a.lastInputPTS = 0
	a.hasInput = false
	return nil
}

// Snapshot captures the assembler state.
func (a *FieldPair) Snapshot() AssemblerSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := AssemblerSnapshot{
		Version:       snapshotVersion,
		QueuedFrames:  len(a.queue),
		LastPTS:       a.lastFramePTS,
		Frames:        a.frames,
		pendingTop:    a.pendingTop,
		hasTop:        a.hasTop,
		pendingBottom: a.pendingBottom,
		hasBottom:     a.hasBottom,
		dropped:       a.dropped,
		lastInputPTS:  a.lastInputPTS,
		hasInput:      a.hasInput,
		lastOutputPTS: a.lastOutputPTS,
		lastFramePTS:  a.lastFramePTS,
		frames:        a.frames,
	}
	if a.hasTop {
		s.Pending++
	}
	if a.hasBottom {
		s.Pending++
	}
	if len(a.queue) > 0 {
		s.queue = make([]Frame, len(a.queue))
		copy(s.queue, a.queue)
	}
	return s
}

// Restore reinstates a previously captured state.
func (a *FieldPair) Restore(s AssemblerSnapshot) error {
	if s.Version != snapshotVersion {
		return ErrSnapshotVersion
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pendingTop = s.pendingTop
	a.hasTop = s.hasTop
	a.pendingBottom = s.pendingBottom
	a.hasBottom = s.hasBottom
	a.queue = nil
	if len(s.queue) > 0 {
		a.queue = make([]Frame, len(s.queue))
		copy(a.queue, s.queue)
	}
	a.frames = s.frames
	a.dropped = s.dropped
	a.lastFramePTS = s.lastFramePTS
	a.lastOutputPTS = s.lastOutputPTS
	a.lastInputPTS = s.lastInputPTS
	a.hasInput = s.hasInput
	return nil
}
