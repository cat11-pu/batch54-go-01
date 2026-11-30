// Package task implements the replay fast-forward controller: rate presets,
// keyframe based seeking, per-frame event merging and drift resynchronisation.
package task

import (
	"errors"
	"sync"
	"time"
)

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
	// drift accumulates the fractional (sub-nanosecond) remainder of every
	// rate conversion, kept in nanoseconds so the reported cursor never drifts
	// away from the virtual playback position.
	drift   float64
	resyncs int
	// nextIdx is the first event that may still be delivered; every event
	// before it has already been emitted or skipped by a forward seek.
	nextIdx int
	// baseline is the nearest keyframe at or before the cursor, recomputed
	// whenever the rate changes.
	baseline time.Duration
}

// NewPlaybackRate builds an empty controller.
func NewPlaybackRate(cfg ReplayConfig) *PlaybackRate {
	return &PlaybackRate{cfg: cfg, replays: make(map[ReplayID]*replayState)}
}

// Open registers one replay with its duration and ordered event list.
func (p *PlaybackRate) Open(replayID string, duration time.Duration, events []FrameEvent) error {
	if replayID == "" || duration <= 0 {
		return ErrBadReplay
	}
	for i, ev := range events {
		if ev.At < 0 || ev.At > duration {
			return ErrBadReplay
		}
		if i > 0 && ev.At < events[i-1].At {
			return ErrBadReplay
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	id := ReplayID(replayID)
	if _, ok := p.replays[id]; ok {
		return ErrReplayExists
	}

	stored := make([]FrameEvent, len(events))
	copy(stored, events)

	p.replays[id] = &replayState{
		events:   stored,
		duration: duration,
		cursor:   0,
		rate:     1,
		playing:  true,
		nextIdx:  0,
		baseline: p.nearestKeyframeLocked(stored, 0),
	}
	return nil
}

// Close removes one opened replay.
func (p *PlaybackRate) Close(replayID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	id := ReplayID(replayID)
	if _, ok := p.replays[id]; !ok {
		return ErrUnknownReplay
	}
	delete(p.replays, id)
	return nil
}

// Seek moves the cursor of one replay.
func (p *PlaybackRate) Seek(replayID string, to time.Duration) (SeekResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.replays[ReplayID(replayID)]
	if !ok {
		return SeekResult{}, ErrUnknownReplay
	}
	if to < 0 || to > st.duration {
		return SeekResult{}, ErrSeekRange
	}

	st.cursor = to
	// A forward seek consumes every event up to the new cursor so it can
	// never be delivered later; a backward seek keeps nextIdx so events that
	// have not been emitted yet remain available.
	for st.nextIdx < len(st.events) && st.events[st.nextIdx].At <= to {
		st.nextIdx++
	}
	st.baseline = p.nearestKeyframeLocked(st.events, to)

	return SeekResult{
		ReplayID: ReplayID(replayID),
		Cursor:   to,
		Keyframe: st.baseline,
	}, nil
}

// SetRate selects one preset playback rate.
func (p *PlaybackRate) SetRate(replayID string, rate float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.replays[ReplayID(replayID)]
	if !ok {
		return ErrUnknownReplay
	}
	preset := false
	for _, allowed := range p.cfg.AllowedRates {
		if allowed == rate {
			preset = true
			break
		}
	}
	if !preset {
		return ErrBadRate
	}

	st.rate = rate
	// Recompute the timing baseline from the nearest keyframe at or before
	// the current cursor. Already delivered events are untouched, and the
	// conversion remainder from the previous rate is discarded.
	st.baseline = p.nearestKeyframeLocked(st.events, st.cursor)
	st.drift = 0
	return nil
}

// Rate reports the current playback rate of one replay.
func (p *PlaybackRate) Rate(replayID string) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if st, ok := p.replays[ReplayID(replayID)]; ok {
		return st.rate
	}
	return 0
}

// Step advances the cursor and returns the events of this output frame.
func (p *PlaybackRate) Step(replayID string, dt time.Duration) ([]FrameEvent, error) {
	if dt <= 0 {
		return nil, ErrBadStep
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.replays[ReplayID(replayID)]
	if !ok {
		return nil, ErrUnknownReplay
	}
	if !st.playing || st.cursor >= st.duration {
		// At the end the cursor stays pinned to the duration and further
		// steps keep returning an empty frame without error.
		return []FrameEvent{}, nil
	}

	oldCursor := st.cursor

	// Virtual advance is wall-clock dt multiplied by the current rate.
	// Converting it to integer nanoseconds truncates the fractional part;
	// that truncation remainder is the per-frame drift.
	idealAdvance := float64(dt.Nanoseconds()) * st.rate
	stepAdvance := time.Duration(idealAdvance)
	st.drift += idealAdvance - float64(stepAdvance.Nanoseconds())

	newCursor := oldCursor + stepAdvance

	// Once the accumulated conversion error exceeds one output frame the
	// virtual timeline has to be resynchronised: fold the drift into the
	// cursor so it catches up with the ideal position, then reset it.
	frameNs := float64(p.cfg.FrameDuration.Nanoseconds())
	if p.cfg.FrameDuration > 0 && st.drift > frameNs {
		newCursor += time.Duration(st.drift)
		st.drift = 0
		st.resyncs++
	}

	if newCursor > st.duration {
		newCursor = st.duration
	}

	// Collect every not-yet-delivered event whose timestamp falls into
	// (oldCursor, newCursor]. Events stay in their recorded order, so events
	// sharing a timestamp keep their original relative order.
	var out []FrameEvent
	for st.nextIdx < len(st.events) {
		ev := st.events[st.nextIdx]
		if ev.At > newCursor {
			break
		}
		if ev.At > oldCursor {
			out = append(out, ev)
		}
		st.nextIdx++
	}

	st.cursor = newCursor

	if out == nil {
		return []FrameEvent{}, nil
	}
	delivered := make([]FrameEvent, len(out))
	copy(delivered, out)
	return delivered, nil
}

// Pause stops the cursor of one replay.
func (p *PlaybackRate) Pause(replayID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.replays[ReplayID(replayID)]
	if !ok {
		return ErrUnknownReplay
	}
	st.playing = false
	return nil
}

// Resume restarts a paused replay.
func (p *PlaybackRate) Resume(replayID string, at time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.replays[ReplayID(replayID)]
	if !ok {
		return ErrUnknownReplay
	}
	// Idempotent: resuming an already playing replay changes nothing, and the
	// delivery marker keeps the replay from replaying emitted events.
	st.playing = true
	return nil
}

// Drift reports the accumulated drift of one replay.
func (p *PlaybackRate) Drift(replayID string) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if st, ok := p.replays[ReplayID(replayID)]; ok {
		return time.Duration(st.drift)
	}
	return 0
}

// Cursor reports the current cursor of one replay.
func (p *PlaybackRate) Cursor(replayID string) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if st, ok := p.replays[ReplayID(replayID)]; ok {
		return st.cursor
	}
	return 0
}

// Resyncs reports how many resynchronisations one replay needed.
func (p *PlaybackRate) Resyncs(replayID string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if st, ok := p.replays[ReplayID(replayID)]; ok {
		return st.resyncs
	}
	return 0
}

// State returns a snapshot of one replay.
func (p *PlaybackRate) State(replayID string) (PlaybackState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.replays[ReplayID(replayID)]
	if !ok {
		return PlaybackState{}, ErrUnknownReplay
	}
	return PlaybackState{
		ReplayID: ReplayID(replayID),
		Cursor:   st.cursor,
		Duration: st.duration,
		Rate:     st.rate,
		Playing:  st.playing,
		Drift:    time.Duration(st.drift),
		Resyncs:  st.resyncs,
	}, nil
}

// nearestKeyframeLocked returns the timestamp of the keyframe closest to at
// without being later than it. When there is no such keyframe it returns 0.
// The caller must hold p.mu.
func (p *PlaybackRate) nearestKeyframeLocked(events []FrameEvent, at time.Duration) time.Duration {
	keyframe := time.Duration(0)
	for _, ev := range events {
		if ev.At > at {
			break
		}
		if ev.Kind == p.cfg.KeyframeKind {
			keyframe = ev.At
		}
	}
	return keyframe
}
