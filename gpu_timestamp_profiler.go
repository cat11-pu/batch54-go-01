package task

import (
	"errors"
	"math"
	"sort"
	"sync"
)

// Fixed query pool geometry of the GPU capture backend.
const (
	QueryPoolSlots    = 1024
	MaxPairsPerFrame  = 64
	ReadbackLagFrames = 3
)

var (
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
	cfg     TimerConfig
	mu      sync.Mutex
	period  float64
	current uint64
	frames  map[uint64]*frameRecord
	free    []int
	history map[PassID][]float64
	stats   TimerStats
}

// queryRecord stores one timestamp pair (one pool slot) for a pass.
type queryRecord struct {
	pass   PassID
	start  uint64
	end    uint64
	active bool
	slot   int
}

// frameRecord holds every query pair allocated inside one frame.
type frameRecord struct {
	id        uint64
	pairs     map[PassID]*queryRecord
	order     []*queryRecord
	disjoint  bool
	resolved  bool
	reclaimed bool
	cached    []PassTime
}

func newFrameRecord(id uint64) *frameRecord {
	return &frameRecord{
		id:    id,
		pairs: make(map[PassID]*queryRecord),
	}
}

// NewPassTimer builds a timer around the supplied tick source.
func NewPassTimer(cfg TimerConfig) *PassTimer {
	period := cfg.PeriodNs
	if !(period > 0) {
		period = 1
	}
	timer := &PassTimer{
		cfg:     cfg,
		period:  period,
		frames:  make(map[uint64]*frameRecord),
		history: make(map[PassID][]float64),
		free:    make([]int, QueryPoolSlots),
	}
	for index := range timer.free {
		timer.free[index] = QueryPoolSlots - 1 - index
	}
	timer.frames[0] = newFrameRecord(0)
	return timer
}

// BeginFrame closes the current frame and opens the next one.
func (t *PassTimer) BeginFrame() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.current++
	t.frames[t.current] = newFrameRecord(t.current)
	t.stats.Frames++
	return t.current
}

// Begin allocates a query pair for the pass in the active frame.
func (t *PassTimer) Begin(pass PassID) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	frame := t.frames[t.current]
	if _, exists := frame.pairs[pass]; exists {
		return ErrPassDuplicate
	}
	if len(frame.order) >= MaxPairsPerFrame {
		return ErrFrameCapacity
	}
	if len(t.free) == 0 {
		return ErrPoolExhausted
	}
	slot := t.free[len(t.free)-1]
	t.free = t.free[:len(t.free)-1]
	record := &queryRecord{
		pass:   pass,
		start:  t.tick(),
		active: true,
		slot:   slot,
	}
	frame.pairs[pass] = record
	frame.order = append(frame.order, record)
	return nil
}

// End closes the query pair opened for the pass.
func (t *PassTimer) End(pass PassID) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	frame := t.frames[t.current]
	record, ok := frame.pairs[pass]
	if !ok || !record.active {
		return ErrPassNotActive
	}
	record.end = t.tick()
	record.active = false
	return nil
}

// MarkDisjoint flags a frame whose query results cannot be compared.
func (t *PassTimer) MarkDisjoint(frame uint64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	record, ok := t.frames[frame]
	if !ok {
		return ErrFrameNotStarted
	}
	record.disjoint = true
	return nil
}

// Resolve returns the samples of a completed frame.
func (t *PassTimer) Resolve(frame uint64) ([]PassTime, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	record, ok := t.frames[frame]
	if !ok || t.current-frame < ReadbackLagFrames {
		return nil, false
	}
	if record.resolved {
		return append([]PassTime(nil), record.cached...), true
	}
	record.resolved = true
	if record.disjoint {
		t.stats.Rejected++
		record.cached = []PassTime{}
		return []PassTime{}, true
	}
	ordered := make([]*queryRecord, len(record.order))
	copy(ordered, record.order)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].start < ordered[j].start
	})
	samples := make([]PassTime, 0, len(ordered))
	for _, query := range ordered {
		sample := PassTime{
			Pass:  query.pass,
			Frame: record.id,
			Start: query.start,
		}
		if query.active {
			sample.Truncated = true
			t.stats.Truncated++
		} else {
			sample.End = query.end
			sample.DurationNs = float64(query.end-query.start) * t.period
			t.history[query.pass] = append(t.history[query.pass], sample.DurationNs)
		}
		samples = append(samples, sample)
	}
	record.cached = samples
	t.stats.Resolved++
	return append([]PassTime(nil), samples...), true
}

// Reclaim releases the query slots held by one frame.
func (t *PassTimer) Reclaim(frame uint64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	record, ok := t.frames[frame]
	if !ok || record.reclaimed {
		return
	}
	record.reclaimed = true
	for _, query := range record.order {
		t.free = append(t.free, query.slot)
	}
	t.stats.Reclaimed++
}

// PoolSize reports how many query slots are currently allocated.
func (t *PassTimer) PoolSize() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return QueryPoolSlots - len(t.free)
}

// Calibrate sets the nanoseconds represented by one GPU tick.
func (t *PassTimer) Calibrate(periodNs float64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if periodNs <= 0 || math.IsNaN(periodNs) {
		return ErrBadPeriod
	}
	t.period = periodNs
	return nil
}

// History returns the newest resolved durations for one pass.
func (t *PassTimer) History(pass PassID, n int) []float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	values := t.history[pass]
	if n > 0 && n < len(values) {
		values = values[len(values)-n:]
	}
	return append([]float64(nil), values...)
}

// Stats returns cumulative counters.
func (t *PassTimer) Stats() TimerStats {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stats
}

// Reset clears all frames, slots and counters.
func (t *PassTimer) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.current = 0
	t.frames = make(map[uint64]*frameRecord)
	t.frames[0] = newFrameRecord(0)
	t.free = make([]int, QueryPoolSlots)
	for index := range t.free {
		t.free[index] = QueryPoolSlots - 1 - index
	}
	t.history = make(map[PassID][]float64)
	t.stats = TimerStats{}
}

func (t *PassTimer) tick() uint64 {
	if t.cfg.TickSource == nil {
		return 0
	}
	return t.cfg.TickSource()
}
