package task

import (
	"errors"
	"math"
	"sync"
)

var (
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

	maxSavedStates = 16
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

type savedShiftState struct {
	snap        ShiftSnapshot
	buf         []int16
	output      []int16
	frameRatio  float64
	targetRatio float64
	hasTarget   bool
	prevPitch   int
}

// ShiftFrame schedules pitch aligned analysis and synthesis frames.
type ShiftFrame struct {
	mu         sync.Mutex
	configured bool
	cfg        ShiftConfig
	hop        int

	ratio       float64
	targetRatio float64
	hasTarget   bool
	frameRatio  float64

	buf    []int16
	output []int16

	frames     uint64
	joinOffset int
	prevPitch  int

	saved []savedShiftState
}

// NewShiftFrame builds an unconfigured frame scheduler.
func NewShiftFrame() *ShiftFrame {
	return &ShiftFrame{}
}

// Configure validates cfg and applies it.
func (s *ShiftFrame) Configure(cfg ShiftConfig) error {
	if !validConfig(cfg) {
		return ErrInvalidConfig
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.hasTarget {
		s.ratio = s.targetRatio
		s.hasTarget = false
	}
	s.configured = true
	s.cfg = cfg
	s.hop = cfg.WindowSize / 2
	s.frameRatio = s.ratio
	s.buf = nil
	s.output = nil
	s.frames = 0
	s.joinOffset = 0
	s.prevPitch = 0
	return nil
}

// Write appends pcm samples to the pending buffer.
func (s *ShiftFrame) Write(pcm []int16) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.configured {
		return ErrNotConfigured
	}
	if len(pcm) == 0 {
		return nil
	}
	if len(pcm) > s.cfg.MaxPending-len(s.buf) {
		return ErrBufferFull
	}

	if len(s.buf) == 0 {
		s.frameRatio = s.ratio
	}
	s.buf = append(s.buf, pcm...)
	s.processReadyLocked()
	return nil
}

// Read copies ready output samples into dst.
func (s *ShiftFrame) Read(dst []int16) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.configured {
		return 0, ErrNotConfigured
	}
	if len(dst) == 0 {
		return 0, nil
	}
	if len(s.output) == 0 {
		s.processReadyLocked()
	}
	if len(s.output) == 0 {
		return 0, nil
	}

	n := copy(dst, s.output)
	s.output = s.output[n:]
	if len(s.output) == 0 {
		s.output = nil
	}
	return n, nil
}

// SetRatio sets the pitch ratio in semitones.
func (s *ShiftFrame) SetRatio(semitones float64) error {
	if !validRatio(semitones) {
		return ErrRatioOutOfRange
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.configured && len(s.buf) > 0 {
		s.targetRatio = semitones
		s.hasTarget = true
		return nil
	}

	s.ratio = semitones
	s.frameRatio = semitones
	s.targetRatio = semitones
	s.hasTarget = false
	return nil
}

// Flush completes the trailing analysis window.
func (s *ShiftFrame) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.configured {
		return ErrNotConfigured
	}

	s.processReadyLocked()
	if len(s.buf) > 0 {
		// The residual is shorter than a complete analysis frame. Emit only
		// the samples that were actually written instead of padding a whole
		// extra window into the output.
		s.output = append(s.output, s.buf...)
		s.buf = nil
		s.frames++
	}
	if s.hasTarget {
		s.ratio = s.targetRatio
		s.frameRatio = s.ratio
		s.hasTarget = false
	}
	return nil
}

// PendingSamples returns the number of unconsumed input samples.
func (s *ShiftFrame) PendingSamples() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.configured {
		return 0
	}
	return len(s.buf)
}

// Snapshot returns the restorable scheduler state.
func (s *ShiftFrame) Snapshot() ShiftSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.configured {
		return ShiftSnapshot{}
	}

	snap := ShiftSnapshot{
		WindowSize:   s.cfg.WindowSize,
		SearchRadius: s.cfg.SearchRadius,
		MaxPending:   s.cfg.MaxPending,
		Ratio:        s.ratio,
		Pending:      len(s.buf),
		Frames:       s.frames,
		JoinOffset:   s.joinOffset,
	}
	s.rememberLocked(snap)
	return snap
}

// Restore replaces the scheduler state with snap.
func (s *ShiftFrame) Restore(snap ShiftSnapshot) error {
	if !validSnapshot(snap) {
		return ErrInvalidSnapshot
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if saved, ok := s.findSavedLocked(snap); ok {
		s.configured = true
		s.cfg = ShiftConfig{
			WindowSize:   snap.WindowSize,
			SearchRadius: snap.SearchRadius,
			MaxPending:   snap.MaxPending,
		}
		s.hop = snap.WindowSize / 2
		s.ratio = snap.Ratio
		s.frameRatio = saved.frameRatio
		s.targetRatio = saved.targetRatio
		s.hasTarget = saved.hasTarget
		s.buf = append(s.buf[:0], saved.buf...)
		s.output = append(s.output[:0], saved.output...)
		s.frames = snap.Frames
		s.joinOffset = snap.JoinOffset
		s.prevPitch = saved.prevPitch
		return nil
	}

	s.configured = true
	s.cfg = ShiftConfig{
		WindowSize:   snap.WindowSize,
		SearchRadius: snap.SearchRadius,
		MaxPending:   snap.MaxPending,
	}
	s.hop = snap.WindowSize / 2
	s.ratio = snap.Ratio
	s.frameRatio = snap.Ratio
	s.targetRatio = snap.Ratio
	s.hasTarget = false
	s.buf = resizeInt16(s.buf, snap.Pending)
	s.output = nil
	s.frames = snap.Frames
	s.joinOffset = snap.JoinOffset
	s.prevPitch = snap.JoinOffset
	return nil
}

// Ratio returns the active pitch ratio in semitones.
func (s *ShiftFrame) Ratio() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ratio
}

// WindowSize returns the active analysis window length.
func (s *ShiftFrame) WindowSize() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.configured {
		return 0
	}
	return s.cfg.WindowSize
}

// PitchFactor converts semitones to a frequency factor.
func PitchFactor(semitones float64) float64 {
	return math.Pow(2, semitones/12)
}

func validConfig(cfg ShiftConfig) bool {
	if cfg.WindowSize < MinWindowSize || cfg.WindowSize > MaxWindowSize {
		return false
	}
	if cfg.WindowSize&(cfg.WindowSize-1) != 0 {
		return false
	}
	if cfg.SearchRadius <= 0 || cfg.SearchRadius > cfg.WindowSize/4 {
		return false
	}
	return cfg.MaxPending > 0
}

func validRatio(ratio float64) bool {
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return false
	}
	return ratio >= MinSemitones && ratio <= MaxSemitones
}

func validSnapshot(snap ShiftSnapshot) bool {
	cfg := ShiftConfig{
		WindowSize:   snap.WindowSize,
		SearchRadius: snap.SearchRadius,
		MaxPending:   snap.MaxPending,
	}
	if !validConfig(cfg) || !validRatio(snap.Ratio) {
		return false
	}
	if snap.Pending < 0 || snap.Pending > snap.MaxPending {
		return false
	}
	if snap.JoinOffset < 0 || snap.JoinOffset > snap.SearchRadius {
		return false
	}
	return true
}

func (s *ShiftFrame) processReadyLocked() {
	for len(s.buf) >= s.cfg.WindowSize {
		s.processFrameLocked()
	}
}

func (s *ShiftFrame) processFrameLocked() {
	window := s.cfg.WindowSize
	frame := s.buf[:window]

	s.joinOffset = s.findJoinOffsetLocked(frame)
	s.prevPitch = s.joinOffset
	s.output = append(s.output, s.synthesizeLocked(frame, s.frameRatio)...)
	s.frames++

	copy(s.buf, s.buf[s.hop:])
	s.buf = s.buf[:len(s.buf)-s.hop]

	if s.hasTarget {
		s.ratio = s.targetRatio
		s.hasTarget = false
	}
	s.frameRatio = s.ratio
}

func (s *ShiftFrame) findJoinOffsetLocked(frame []int16) int {
	radius := s.cfg.SearchRadius
	if radius <= 0 || len(frame) < 2 {
		return 0
	}
	if radius >= len(frame) {
		radius = len(frame) - 1
	}

	var sum int64
	for _, sample := range frame {
		sum += int64(sample)
	}
	mean := sum / int64(len(frame))

	bestLag := 0
	bestScore := 0.0
	for lag := 1; lag <= radius; lag++ {
		overlap := len(frame) - lag
		var correlation int64
		for i := 0; i < overlap; i++ {
			a := int64(frame[i]) - mean
			b := int64(frame[i+lag]) - mean
			correlation += a * b
		}
		score := float64(correlation) / float64(overlap)
		if score > bestScore {
			bestScore = score
			bestLag = lag
		}
	}
	return bestLag
}

func (s *ShiftFrame) synthesizeLocked(frame []int16, semitones float64) []int16 {
	out := make([]int16, s.hop)
	factor := PitchFactor(semitones)
	if factor == 1 {
		copy(out, frame[:s.hop])
		return out
	}

	span := float64(s.hop) * factor
	start := s.joinOffset
	if span >= float64(len(frame)) {
		start = 0
	} else {
		maxStart := len(frame) - int(math.Ceil(span))
		if maxStart < 0 {
			maxStart = 0
		}
		if start > maxStart {
			start = maxStart
		}
	}

	for i := 0; i < s.hop; i++ {
		position := float64(start) + float64(i)*factor
		lo := int(math.Floor(position))
		if lo >= len(frame)-1 {
			out[i] = frame[len(frame)-1]
			continue
		}
		if lo < 0 {
			lo = 0
		}
		frac := position - float64(lo)
		sample := float64(frame[lo])*(1-frac) + float64(frame[lo+1])*frac
		out[i] = clampSample(sample)
	}
	return out
}

func clampSample(sample float64) int16 {
	if sample >= 32767 {
		return 32767
	}
	if sample <= -32768 {
		return -32768
	}
	return int16(math.Round(sample))
}

func resizeInt16(samples []int16, size int) []int16 {
	if size <= 0 {
		return nil
	}
	if cap(samples) >= size {
		samples = samples[:size]
	} else {
		grown := make([]int16, size)
		copy(grown, samples)
		samples = grown
	}
	if len(samples) < size {
		for i := len(samples); i < size; i++ {
			samples[i] = 0
		}
	}
	return samples[:size]
}

func (s *ShiftFrame) rememberLocked(snap ShiftSnapshot) {
	saved := savedShiftState{
		snap:        snap,
		buf:         append([]int16(nil), s.buf...),
		output:      append([]int16(nil), s.output...),
		frameRatio:  s.frameRatio,
		targetRatio: s.targetRatio,
		hasTarget:   s.hasTarget,
		prevPitch:   s.prevPitch,
	}
	s.saved = append(s.saved, saved)
	if len(s.saved) > maxSavedStates {
		copy(s.saved, s.saved[len(s.saved)-maxSavedStates:])
		s.saved = s.saved[:maxSavedStates]
	}
}

func (s *ShiftFrame) findSavedLocked(snap ShiftSnapshot) (savedShiftState, bool) {
	for i := len(s.saved) - 1; i >= 0; i-- {
		if s.saved[i].snap == snap {
			return s.saved[i], true
		}
	}
	return savedShiftState{}, false
}
