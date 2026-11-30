package task

import (
	"errors"
	"sort"
	"sync"
)

var (
	ErrInvalidRate     = errors.New("invalid frame rate")
	ErrConfigLocked    = errors.New("configure locked after source submit")
	ErrNotConfigured   = errors.New("frame rate not configured")
	ErrInvalidSource   = errors.New("invalid source frame")
	ErrOutOfOrder      = errors.New("source timestamp out of order")
	ErrDuplicatePTS    = errors.New("duplicate source timestamp")
	ErrUnknownJob      = errors.New("unknown job")
	ErrJobMismatch     = errors.New("job does not match completed frame")
	ErrInvalidInFlight = errors.New("invalid in-flight limit")
	ErrInvalidTimeout  = errors.New("invalid timeout")
	ErrSnapshotInvalid = errors.New("snapshot invalid")
)

// Rational 表示约分后的有理数，分母恒为正。
type Rational struct {
	Num int64
	Den int64
}

// SlotKind 表示时隙的出帧方式。
type SlotKind int

// 时隙的出帧方式取值。
const (
	SlotDirect SlotKind = iota
	SlotSynth
)

// SourceFrame 描述一路源帧及其呈现时间。
type SourceFrame struct {
	ID  uint64
	PTS Rational
}

// SynthFrame 描述合成任务产出的插帧。
type SynthFrame struct {
	JobID     uint64
	SlotIndex int64
}

// Slot 描述一个目标时隙。
type Slot struct {
	Index   int64
	PTS     Rational
	Kind    SlotKind
	LeftID  uint64
	RightID uint64
	Blend   Rational
	JobID   uint64
}

// Job 描述一个在飞合成任务。
type Job struct {
	ID        uint64
	SlotIndex int64
	PTS       Rational
	LeftID    uint64
	RightID   uint64
	Blend     Rational
	Deadline  Rational
}

// PlannerConfig 描述编排器的在飞上限与超时。
type PlannerConfig struct {
	MaxInFlight int
	Timeout     Rational
}

// PlanSnapshot 是编排器某一时刻的完整状态。
type PlanSnapshot struct {
	Src         Rational
	Dst         Rational
	HasRates    bool
	Sources     []SourceFrame
	NextIndex   int64
	NextJobID   uint64
	MaxInFlight int
	Timeout     Rational
	Jobs        []Job
	Published   []Slot
}

// SynthJob 负责插帧任务的编排与发布。
type SynthJob struct {
	mu sync.Mutex

	cfg PlannerConfig

	src      Rational
	dst      Rational
	hasRates bool

	sources   []SourceFrame
	nextIndex int64
	nextJobID uint64

	jobs      map[uint64]Job
	published map[int64]Slot
}

// NewSynthJob 创建编排器。
func NewSynthJob(cfg PlannerConfig) *SynthJob {
	if cfg.Timeout.Den > 0 {
		cfg.Timeout = normalizeRational(cfg.Timeout)
	}
	return &SynthJob{
		cfg:       cfg,
		nextJobID: 1,
		jobs:      make(map[uint64]Job),
		published: make(map[int64]Slot),
	}
}

// Configure 设置源与目标帧率。
func (p *SynthJob) Configure(src, dst Rational) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.sources) > 0 {
		return ErrConfigLocked
	}
	if src.Num <= 0 || src.Den <= 0 || dst.Num <= 0 || dst.Den <= 0 {
		return ErrInvalidRate
	}

	src = normalizeRational(src)
	dst = normalizeRational(dst)
	if compareRational(src, dst) >= 0 {
		return ErrInvalidRate
	}

	p.src = src
	p.dst = dst
	p.hasRates = true
	return nil
}

// SubmitSource 提交一路源帧。
func (p *SynthJob) SubmitSource(f SourceFrame) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.hasRates {
		return ErrNotConfigured
	}
	if f.PTS.Den <= 0 || f.PTS.Num < 0 {
		return ErrInvalidSource
	}
	f.PTS = normalizeRational(f.PTS)

	if n := len(p.sources); n > 0 {
		switch compareRational(f.PTS, p.sources[n-1].PTS) {
		case 0:
			return ErrDuplicatePTS
		case -1:
			return ErrOutOfOrder
		}
	}

	p.sources = append(p.sources, f)
	return nil
}

// NextSlot 返回下一个待处理时隙。
func (p *SynthJob) NextSlot() (Slot, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.hasRates || p.nextIndex < 0 {
		return Slot{}, false
	}

	pts := p.slotPTS(p.nextIndex)
	lo := p.lowerBoundSource(pts)

	if lo < len(p.sources) && compareRational(p.sources[lo].PTS, pts) == 0 {
		src := p.sources[lo]
		slot := Slot{
			Index:   p.nextIndex,
			PTS:     pts,
			Kind:    SlotDirect,
			LeftID:  src.ID,
			RightID: src.ID,
			Blend:   Rational{Num: 0, Den: 1},
		}
		p.publishLocked(slot)
		p.nextIndex++
		return slot, true
	}

	if lo == 0 || lo == len(p.sources) {
		return Slot{}, false
	}
	if len(p.jobs) >= p.cfg.MaxInFlight {
		return Slot{}, false
	}

	left := p.sources[lo-1]
	right := p.sources[lo]
	blend := divideRational(
		subtractRational(pts, left.PTS),
		subtractRational(right.PTS, left.PTS),
	)

	job := Job{
		ID:        p.nextJobID,
		SlotIndex: p.nextIndex,
		PTS:       pts,
		LeftID:    left.ID,
		RightID:   right.ID,
		Blend:     blend,
		Deadline:  addRational(pts, p.cfg.Timeout),
	}
	slot := Slot{
		Index:   job.SlotIndex,
		PTS:     job.PTS,
		Kind:    SlotSynth,
		LeftID:  job.LeftID,
		RightID: job.RightID,
		Blend:   job.Blend,
		JobID:   job.ID,
	}

	p.jobs[job.ID] = job
	p.nextJobID++
	p.nextIndex++
	return slot, true
}

// Complete 提交合成结果并发布时隙。
func (p *SynthJob) Complete(jobID uint64, f SynthFrame) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	job, ok := p.jobs[jobID]
	if !ok {
		return ErrUnknownJob
	}
	if f.JobID != jobID || f.SlotIndex != job.SlotIndex {
		return ErrJobMismatch
	}
	if _, alreadyPublished := p.published[job.SlotIndex]; alreadyPublished {
		return ErrJobMismatch
	}

	delete(p.jobs, jobID)
	p.publishLocked(Slot{
		Index:   job.SlotIndex,
		PTS:     job.PTS,
		Kind:    SlotSynth,
		LeftID:  job.LeftID,
		RightID: job.RightID,
		Blend:   job.Blend,
		JobID:   job.ID,
	})
	return nil
}

// Fail 让指定任务失败并回退发布。
func (p *SynthJob) Fail(jobID uint64, reason string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	job, ok := p.jobs[jobID]
	if !ok {
		return ErrUnknownJob
	}
	if _, alreadyPublished := p.published[job.SlotIndex]; alreadyPublished {
		return ErrJobMismatch
	}

	delete(p.jobs, jobID)
	p.publishLocked(p.fallbackSlotLocked(job.SlotIndex, job.PTS))
	return nil
}

// SetInFlight 设置同时在飞的合成任务上限。
func (p *SynthJob) SetInFlight(n int) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if n <= 0 {
		return ErrInvalidInFlight
	}
	p.cfg.MaxInFlight = n
	return nil
}

// SetTimeout 设置单个合成任务的超时。
func (p *SynthJob) SetTimeout(d Rational) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if d.Num <= 0 || d.Den <= 0 {
		return ErrInvalidTimeout
	}
	d = normalizeRational(d)
	p.cfg.Timeout = d
	for id, job := range p.jobs {
		job.Deadline = addRational(job.PTS, d)
		p.jobs[id] = job
	}
	return nil
}

// Tick 推进时钟并使超时任务回退，返回过期任务数。
func (p *SynthJob) Tick(now Rational) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	if now.Den <= 0 {
		return 0
	}
	now = normalizeRational(now)

	expired := 0
	for id, job := range p.jobs {
		if compareRational(now, job.Deadline) < 0 {
			continue
		}
		if _, alreadyPublished := p.published[job.SlotIndex]; alreadyPublished {
			delete(p.jobs, id)
			continue
		}
		delete(p.jobs, id)
		p.publishLocked(p.fallbackSlotLocked(job.SlotIndex, job.PTS))
		expired++
	}
	return expired
}

// Published 返回已发布时隙。
func (p *SynthJob) Published(index int64) (Slot, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	slot, ok := p.published[index]
	return slot, ok
}

// InFlight 返回当前在飞任务数。
func (p *SynthJob) InFlight() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return len(p.jobs)
}

// Snapshot 导出当前状态。
func (p *SynthJob) Snapshot() PlanSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	s := PlanSnapshot{
		Src:         p.src,
		Dst:         p.dst,
		HasRates:    p.hasRates,
		NextIndex:   p.nextIndex,
		NextJobID:   p.nextJobID,
		MaxInFlight: p.cfg.MaxInFlight,
		Timeout:     p.cfg.Timeout,
	}
	s.Sources = append([]SourceFrame(nil), p.sources...)

	s.Jobs = make([]Job, 0, len(p.jobs))
	for _, job := range p.jobs {
		s.Jobs = append(s.Jobs, job)
	}
	sort.Slice(s.Jobs, func(i, j int) bool {
		return s.Jobs[i].ID < s.Jobs[j].ID
	})

	s.Published = make([]Slot, 0, len(p.published))
	for _, slot := range p.published {
		s.Published = append(s.Published, slot)
	}
	sort.Slice(s.Published, func(i, j int) bool {
		return s.Published[i].Index < s.Published[j].Index
	})
	return s
}

// Restore 从快照恢复状态。
func (p *SynthJob) Restore(s PlanSnapshot) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	restored, err := restoreSnapshot(s)
	if err != nil {
		return err
	}

	p.cfg.MaxInFlight = restored.cfg.MaxInFlight
	p.cfg.Timeout = restored.cfg.Timeout
	p.src = restored.src
	p.dst = restored.dst
	p.hasRates = restored.hasRates
	p.sources = restored.sources
	p.nextIndex = restored.nextIndex
	p.nextJobID = restored.nextJobID
	p.jobs = restored.jobs
	p.published = restored.published
	return nil
}

func (p *SynthJob) slotPTS(index int64) Rational {
	if index == 0 {
		return Rational{Num: 0, Den: 1}
	}
	return normalizeRational(Rational{Num: index * p.dst.Den, Den: p.dst.Num})
}

func (p *SynthJob) lowerBoundSource(pts Rational) int {
	return sort.Search(len(p.sources), func(i int) bool {
		return compareRational(p.sources[i].PTS, pts) >= 0
	})
}

func (p *SynthJob) publishLocked(slot Slot) {
	slot.PTS = normalizeRational(slot.PTS)
	slot.Blend = normalizeRational(slot.Blend)
	p.published[slot.Index] = slot
}

func (p *SynthJob) fallbackSlotLocked(index int64, pts Rational) Slot {
	slot := Slot{
		Index: index,
		PTS:   pts,
		Kind:  SlotDirect,
		Blend: Rational{Num: 0, Den: 1},
	}
	if len(p.sources) == 0 {
		return slot
	}

	lo := p.lowerBoundSource(pts)
	chosen := 0
	switch {
	case lo == 0:
		chosen = 0
	case lo == len(p.sources):
		chosen = len(p.sources) - 1
	default:
		left := p.sources[lo-1]
		right := p.sources[lo]
		if compareRational(right.PTS, pts) == 0 {
			chosen = lo
			break
		}
		leftDist := subtractRational(pts, left.PTS)
		rightDist := subtractRational(right.PTS, pts)
		if compareRational(rightDist, leftDist) < 0 {
			chosen = lo
		} else {
			chosen = lo - 1
		}
	}

	chosenID := p.sources[chosen].ID
	slot.LeftID = chosenID
	slot.RightID = chosenID
	return slot
}

type restoredState struct {
	cfg       PlannerConfig
	src       Rational
	dst       Rational
	hasRates  bool
	sources   []SourceFrame
	nextIndex int64
	nextJobID uint64
	jobs      map[uint64]Job
	published map[int64]Slot
}

func restoreSnapshot(s PlanSnapshot) (restoredState, error) {
	var out restoredState

	out.cfg.MaxInFlight = s.MaxInFlight
	out.cfg.Timeout = s.Timeout
	out.nextIndex = s.NextIndex
	out.nextJobID = s.NextJobID
	out.hasRates = s.HasRates
	out.src = s.Src
	out.dst = s.Dst

	if out.cfg.MaxInFlight <= 0 || out.cfg.Timeout.Num <= 0 || out.cfg.Timeout.Den <= 0 {
		return restoredState{}, ErrSnapshotInvalid
	}
	out.cfg.Timeout = normalizeRational(out.cfg.Timeout)

	if out.nextIndex < 0 || out.nextJobID == 0 {
		return restoredState{}, ErrSnapshotInvalid
	}
	if out.hasRates {
		if out.src.Num <= 0 || out.src.Den <= 0 || out.dst.Num <= 0 || out.dst.Den <= 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
		out.src = normalizeRational(out.src)
		out.dst = normalizeRational(out.dst)
		if compareRational(out.src, out.dst) >= 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
	}

	out.sources = append([]SourceFrame(nil), s.Sources...)
	for i, src := range out.sources {
		if src.PTS.Den <= 0 || src.PTS.Num < 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
		out.sources[i].PTS = normalizeRational(src.PTS)
		if i > 0 && compareRational(out.sources[i-1].PTS, out.sources[i].PTS) >= 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
	}
	if len(out.sources) > 0 && !out.hasRates {
		return restoredState{}, ErrSnapshotInvalid
	}

	out.jobs = make(map[uint64]Job, len(s.Jobs))
	for _, job := range s.Jobs {
		if job.ID == 0 || job.ID >= out.nextJobID || job.SlotIndex < 0 || job.SlotIndex >= out.nextIndex {
			return restoredState{}, ErrSnapshotInvalid
		}
		if job.PTS.Den <= 0 || job.PTS.Num < 0 || job.Blend.Den <= 0 || job.Blend.Num < 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
		job.PTS = normalizeRational(job.PTS)
		job.Blend = normalizeRational(job.Blend)
		job.Deadline = normalizeRational(job.Deadline)
		if compareRational(job.Blend, Rational{Num: 1, Den: 1}) > 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
		if _, exists := out.jobs[job.ID]; exists {
			return restoredState{}, ErrSnapshotInvalid
		}
		out.jobs[job.ID] = job
	}

	out.published = make(map[int64]Slot, len(s.Published))
	for _, slot := range s.Published {
		if slot.Index < 0 || slot.Index >= out.nextIndex {
			return restoredState{}, ErrSnapshotInvalid
		}
		if slot.PTS.Den <= 0 || slot.PTS.Num < 0 || slot.Blend.Den <= 0 || slot.Blend.Num < 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
		slot.PTS = normalizeRational(slot.PTS)
		slot.Blend = normalizeRational(slot.Blend)
		if compareRational(slot.Blend, Rational{Num: 1, Den: 1}) > 0 {
			return restoredState{}, ErrSnapshotInvalid
		}
		if slot.Kind != SlotDirect && slot.Kind != SlotSynth {
			return restoredState{}, ErrSnapshotInvalid
		}
		if _, exists := out.published[slot.Index]; exists {
			return restoredState{}, ErrSnapshotInvalid
		}
		if _, inFlight := out.jobs[slot.JobID]; slot.Kind == SlotSynth && inFlight {
			return restoredState{}, ErrSnapshotInvalid
		}
		out.published[slot.Index] = slot
	}

	return out, nil
}

func normalizeRational(r Rational) Rational {
	if r.Num == 0 {
		return Rational{Num: 0, Den: 1}
	}
	if r.Den < 0 {
		r.Num = -r.Num
		r.Den = -r.Den
	}
	g := greatestCommonDivisor(absInt64(r.Num), r.Den)
	if g > 1 {
		r.Num /= g
		r.Den /= g
	}
	return r
}

func compareRational(a, b Rational) int {
	left := a.Num * b.Den
	right := b.Num * a.Den
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}

func addRational(a, b Rational) Rational {
	return normalizeRational(Rational{
		Num: a.Num*b.Den + b.Num*a.Den,
		Den: a.Den * b.Den,
	})
}

func subtractRational(a, b Rational) Rational {
	return normalizeRational(Rational{
		Num: a.Num*b.Den - b.Num*a.Den,
		Den: a.Den * b.Den,
	})
}

func divideRational(a, b Rational) Rational {
	if b.Num == 0 {
		return Rational{Num: 0, Den: 1}
	}
	return normalizeRational(Rational{
		Num: a.Num * b.Den,
		Den: a.Den * b.Num,
	})
}

func greatestCommonDivisor(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
