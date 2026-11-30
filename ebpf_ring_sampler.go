package task

import (
	"container/list"
	"encoding/binary"
	"errors"
	"hash/fnv"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrMalformedRecord = errors.New("malformed record")
	ErrInvalidCPU      = errors.New("invalid cpu")
	ErrInvalidBudget   = errors.New("invalid budget")
	ErrInvalidPriority = errors.New("invalid priority")
	ErrInvalidWindow   = errors.New("invalid dedup window")
)

// SampleReason explains why an event was accepted or dropped.
type SampleReason string

const (
	ReasonNone      SampleReason = ""
	ReasonDuplicate SampleReason = "duplicate"
	ReasonBudget    SampleReason = "budget"
	ReasonQueueFull SampleReason = "queue_full"
)

// Verdict is the admission decision for one submitted event.
type Verdict struct {
	Accepted bool
	Reason   SampleReason
	Key      string
}

// EventDigest is the parsed identity of one raw event record.
type EventDigest struct {
	Key  string
	Hash uint64
	Len  int
}

// PerfSample is one sampled event waiting to be drained.
type PerfSample struct {
	Seq      uint64
	CPU      int
	Key      string
	Payload  []byte
	Priority int
	At       time.Time
}

// SamplerConfig holds per-CPU queue and budget limits.
type SamplerConfig struct {
	MaxCPUs       int
	PerCPUQueue   int
	BudgetPerSec  int
	DedupWindow   time.Duration
	DedupCapacity int
}

// SamplerStats is a point-in-time snapshot of sampler counters.
type SamplerStats struct {
	Accepted  uint64
	Dropped   uint64
	Duplicate uint64
	Lost      uint64
	Queued    int
	Budget    int
}

// Sampler consumes per-CPU ring buffer records into sampled output.
type Sampler struct {
	cfg SamplerConfig

	queues []cpuQueue

	dedupMu  sync.Mutex
	dedup    map[uint64]*list.Element
	dedupLRU *list.List
	dedupWin atomic.Int64

	prioMu sync.RWMutex
	prio   map[string]int

	budgetPerSec atomic.Int64
	tokenState   atomic.Uint64

	accepted  atomic.Uint64
	dropped   atomic.Uint64
	duplicate atomic.Uint64
	lost      atomic.Uint64

	drainMu sync.Mutex
	seq     uint64
}

type cpuQueue struct {
	mu  sync.Mutex
	buf []PerfSample
	len atomic.Int64
}

type dedupEntry struct {
	hash uint64
	seen time.Time
}

// highPriorityThreshold is the priority at and above which events are
// preserved even when the per-second budget is exhausted.
const highPriorityThreshold = 2

// NewSampler builds a Sampler with the supplied configuration.
func NewSampler(cfg SamplerConfig) *Sampler {
	if cfg.MaxCPUs < 0 {
		cfg.MaxCPUs = 0
	}
	budget := cfg.BudgetPerSec
	if budget < 0 {
		budget = 0
	}
	s := &Sampler{
		cfg:      cfg,
		queues:   make([]cpuQueue, cfg.MaxCPUs),
		dedup:    make(map[uint64]*list.Element),
		dedupLRU: list.New(),
		prio:     make(map[string]int),
	}
	s.dedupWin.Store(int64(cfg.DedupWindow))
	s.budgetPerSec.Store(int64(budget))
	return s
}

// parseRecord splits a raw record into key and payload.
func parseRecord(raw []byte) (string, []byte, error) {
	if len(raw) < 4 {
		return "", nil, ErrMalformedRecord
	}
	klen := int(binary.BigEndian.Uint32(raw[:4]))
	if klen == 0 || 4+klen > len(raw) {
		return "", nil, ErrMalformedRecord
	}
	return string(raw[4 : 4+klen]), raw[4+klen:], nil
}

func fnvHash(b []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(b)
	return h.Sum64()
}

// Digest parses a raw record and derives its fingerprint.
func (s *Sampler) Digest(raw []byte) (EventDigest, error) {
	key, _, err := parseRecord(raw)
	if err != nil {
		return EventDigest{}, err
	}
	return EventDigest{Key: key, Hash: fnvHash(raw), Len: len(raw)}, nil
}

// Submit attempts to admit one record from the given CPU.
func (s *Sampler) Submit(cpu int, raw []byte, now time.Time) (Verdict, error) {
	if cpu < 0 || cpu >= len(s.queues) {
		return Verdict{}, ErrInvalidCPU
	}
	key, payload, err := parseRecord(raw)
	if err != nil {
		s.dropped.Add(1)
		return Verdict{}, err
	}
	if s.isDuplicate(fnvHash(raw), now) {
		s.dropped.Add(1)
		s.duplicate.Add(1)
		return Verdict{Reason: ReasonDuplicate, Key: key}, nil
	}
	p := s.priorityOf(key)
	q := &s.queues[cpu]
	q.mu.Lock()
	if len(q.buf) >= s.cfg.PerCPUQueue {
		q.mu.Unlock()
		s.dropped.Add(1)
		return Verdict{Reason: ReasonQueueFull, Key: key}, nil
	}
	if !s.takeToken(now, p) {
		q.mu.Unlock()
		s.dropped.Add(1)
		return Verdict{Reason: ReasonBudget, Key: key}, nil
	}
	q.buf = append(q.buf, PerfSample{
		CPU:      cpu,
		Key:      key,
		Payload:  append([]byte(nil), payload...),
		Priority: p,
		At:       now,
	})
	q.len.Add(1)
	q.mu.Unlock()
	s.accepted.Add(1)
	return Verdict{Accepted: true, Reason: ReasonNone, Key: key}, nil
}

// isDuplicate reports whether the fingerprint was seen inside the dedup
// window; unseen or expired fingerprints are recorded and admitted.
func (s *Sampler) isDuplicate(hash uint64, now time.Time) bool {
	win := time.Duration(s.dedupWin.Load())
	s.dedupMu.Lock()
	defer s.dedupMu.Unlock()
	if el, ok := s.dedup[hash]; ok {
		ent := el.Value.(*dedupEntry)
		if win > 0 && now.Sub(ent.seen) < win {
			return true
		}
		ent.seen = now
		s.dedupLRU.MoveToFront(el)
		return false
	}
	if s.cfg.DedupCapacity > 0 && s.dedupLRU.Len() >= s.cfg.DedupCapacity {
		if back := s.dedupLRU.Back(); back != nil {
			delete(s.dedup, back.Value.(*dedupEntry).hash)
			s.dedupLRU.Remove(back)
		}
	}
	el := s.dedupLRU.PushFront(&dedupEntry{hash: hash, seen: now})
	s.dedup[hash] = el
	return false
}

func (s *Sampler) priorityOf(key string) int {
	s.prioMu.RLock()
	p := s.prio[key]
	s.prioMu.RUnlock()
	return p
}

// takeToken atomically consumes one per-second budget token. A zero budget
// means unlimited. When tokens are exhausted, high-priority events are
// still preserved.
func (s *Sampler) takeToken(now time.Time, prio int) bool {
	budget := s.budgetPerSec.Load()
	if budget == 0 {
		return true
	}
	sec := now.Unix()
	for {
		state := s.tokenState.Load()
		curSec := int64(state >> 32)
		tokens := int64(state & math.MaxUint32)
		if curSec != sec {
			next := uint64(sec)<<32 | uint64(uint32(budget))
			if s.tokenState.CompareAndSwap(state, next) {
				continue
			}
			continue
		}
		if tokens <= 0 {
			return prio >= highPriorityThreshold
		}
		if s.tokenState.CompareAndSwap(state, state-1) {
			return true
		}
	}
}

// SetBudget replaces the per-second admission budget.
func (s *Sampler) SetBudget(perSec int) error {
	if perSec < 0 {
		return ErrInvalidBudget
	}
	if int64(perSec) > math.MaxUint32 {
		perSec = math.MaxUint32
	}
	s.budgetPerSec.Store(int64(perSec))
	s.tokenState.Store(0)
	return nil
}

// NoteLost accounts for events reported lost by one CPU.
func (s *Sampler) NoteLost(cpu int, n uint64) error {
	if cpu < 0 || cpu >= len(s.queues) {
		return ErrInvalidCPU
	}
	s.lost.Add(n)
	return nil
}

// SetPriority assigns a priority to a key.
func (s *Sampler) SetPriority(key string, p int) error {
	if p < 0 || p > 3 {
		return ErrInvalidPriority
	}
	s.prioMu.Lock()
	s.prio[key] = p
	s.prioMu.Unlock()
	return nil
}

// Drain returns all queued samples in deterministic order.
func (s *Sampler) Drain(now time.Time) []PerfSample {
	s.drainMu.Lock()
	defer s.drainMu.Unlock()
	var out []PerfSample
	for cpu := range s.queues {
		q := &s.queues[cpu]
		q.mu.Lock()
		for _, sample := range q.buf {
			s.seq++
			sample.Seq = s.seq
			out = append(out, sample)
		}
		q.buf = nil
		q.len.Store(0)
		q.mu.Unlock()
	}
	return out
}

// Stats returns a snapshot of the sampler counters.
func (s *Sampler) Stats() SamplerStats {
	return SamplerStats{
		Accepted:  s.accepted.Load(),
		Dropped:   s.dropped.Load(),
		Duplicate: s.duplicate.Load(),
		Lost:      s.lost.Load(),
		Queued:    s.QueueLen(),
		Budget:    int(s.budgetPerSec.Load()),
	}
}

// QueueLen reports the total number of queued samples.
func (s *Sampler) QueueLen() int {
	total := 0
	for i := range s.queues {
		total += int(s.queues[i].len.Load())
	}
	return total
}

// CPUQueueLen reports the number of queued samples for one CPU.
func (s *Sampler) CPUQueueLen(cpu int) int {
	if cpu < 0 || cpu >= len(s.queues) {
		return 0
	}
	return int(s.queues[cpu].len.Load())
}

// SetDedupWindow replaces the duplicate-suppression window.
func (s *Sampler) SetDedupWindow(d time.Duration) error {
	if d <= 0 {
		return ErrInvalidWindow
	}
	s.dedupWin.Store(int64(d))
	return nil
}

// Reset clears queues, counters and the dedup window.
func (s *Sampler) Reset() error {
	s.drainMu.Lock()
	defer s.drainMu.Unlock()
	for i := range s.queues {
		q := &s.queues[i]
		q.mu.Lock()
		q.buf = nil
		q.len.Store(0)
		q.mu.Unlock()
	}
	s.dedupMu.Lock()
	s.dedup = make(map[uint64]*list.Element)
	s.dedupLRU.Init()
	s.dedupMu.Unlock()
	s.accepted.Store(0)
	s.dropped.Store(0)
	s.duplicate.Store(0)
	s.lost.Store(0)
	s.tokenState.Store(0)
	s.seq = 0
	return nil
}
