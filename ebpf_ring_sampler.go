package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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
}

// NewSampler builds a Sampler with the supplied configuration.
func NewSampler(cfg SamplerConfig) *Sampler {
	return &Sampler{cfg: cfg}
}

// Digest parses a raw record and derives its fingerprint.
func (s *Sampler) Digest(raw []byte) (EventDigest, error) {
	return EventDigest{}, errNotImplemented
}

// Submit attempts to admit one record from the given CPU.
func (s *Sampler) Submit(cpu int, raw []byte, now time.Time) (Verdict, error) {
	return Verdict{}, errNotImplemented
}

// SetBudget replaces the per-second admission budget.
func (s *Sampler) SetBudget(perSec int) error {
	return errNotImplemented
}

// NoteLost accounts for events reported lost by one CPU.
func (s *Sampler) NoteLost(cpu int, n uint64) error {
	return errNotImplemented
}

// SetPriority assigns a priority to a key.
func (s *Sampler) SetPriority(key string, p int) error {
	return errNotImplemented
}

// Drain returns all queued samples in deterministic order.
func (s *Sampler) Drain(now time.Time) []PerfSample {
	return nil
}

// Stats returns a snapshot of the sampler counters.
func (s *Sampler) Stats() SamplerStats {
	return SamplerStats{}
}

// QueueLen reports the total number of queued samples.
func (s *Sampler) QueueLen() int {
	return 0
}

// CPUQueueLen reports the number of queued samples for one CPU.
func (s *Sampler) CPUQueueLen(cpu int) int {
	return 0
}

// SetDedupWindow replaces the duplicate-suppression window.
func (s *Sampler) SetDedupWindow(d time.Duration) error {
	return errNotImplemented
}

// Reset clears queues, counters and the dedup window.
func (s *Sampler) Reset() error {
	return errNotImplemented
}
