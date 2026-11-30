// Package task implements the egress DRR scheduler: per class quanta, deficit
// carry over, idle quota sharing and queue byte limits.
package task

import (
	"errors"
	"time"
)

// errNotImplemented marks behaviour that is still missing.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the scheduler.
var (
	ErrBadClass       = errors.New("class name is empty")
	ErrClassExists    = errors.New("class is already registered")
	ErrTooManyClasses = errors.New("class table is full")
	ErrUnknownClass   = errors.New("unknown class")
	ErrClassQueueFull = errors.New("class queue byte limit reached")
	ErrBadPacket      = errors.New("packet is not usable")
	ErrBadQuantum     = errors.New("quantum must be positive")
	ErrBadWeight      = errors.New("weight is out of range")
	ErrNoPacket       = errors.New("no packet to dequeue")
	ErrBadBorrow      = errors.New("borrow amount is not usable")
	ErrBadState       = errors.New("scheduler state is not usable")
)

// Packet is one queued egress packet.
type Packet struct {
	ID   string
	Size int
}

// DeficitClass is the per class scheduling state of one egress class.
type DeficitClass struct {
	Name       string
	Quantum    int
	Weight     int
	Queue      []Packet
	QueueBytes int
	Deficit    int
	Debt       int
	LastActive time.Time
	EmptySince time.Time
	Deposited  bool
}

// SchedulerConfig bounds one scheduler.
type SchedulerConfig struct {
	MaxClasses    int
	MaxClassBytes int
	IdleWindow    time.Duration
	PoolLimit     int
}

// SchedState is a full snapshot of the scheduler.
type SchedState struct {
	Classes []DeficitClass
	Pool    int
	Cursor  int
}

// SchedulerStats reports the queue sizes and the scheduling counters.
type SchedulerStats struct {
	Classes     int
	Queued      int
	QueuedBytes int
	Enqueued    uint64
	Dequeued    uint64
	Dropped     uint64
	Borrowed    uint64
	Returned    uint64
	Pool        int
}

// Scheduler is the egress DRR scheduler of one port.
type Scheduler struct {
	cfg SchedulerConfig
}

// NewScheduler builds an empty scheduler with the given limits.
func NewScheduler(cfg SchedulerConfig) *Scheduler {
	return &Scheduler{cfg: cfg}
}

// Register adds one egress class with its base quantum.
func (s *Scheduler) Register(class string, quantum int) error {
	return errNotImplemented
}

// Enqueue appends one packet to a class queue.
func (s *Scheduler) Enqueue(class string, pkt Packet, now time.Time) error {
	return errNotImplemented
}

// Dequeue returns the next packet the DRR rotation is allowed to send.
func (s *Scheduler) Dequeue(now time.Time) (Packet, string, error) {
	return Packet{}, "", errNotImplemented
}

// SetQuantum changes the base quantum of one class.
func (s *Scheduler) SetQuantum(class string, q int) error {
	return errNotImplemented
}

// SetWeight changes the weight multiplier of one class.
func (s *Scheduler) SetWeight(class string, w int) error {
	return errNotImplemented
}

// Borrow takes up to n bytes from the shared pool for one class.
func (s *Scheduler) Borrow(class string, n int) int {
	return 0
}

// Return gives borrowed bytes back to the shared pool.
func (s *Scheduler) Return(class string, n int) error {
	return errNotImplemented
}

// SweepIdle moves the unused quantum of long idle classes into the shared pool.
func (s *Scheduler) SweepIdle(now time.Time) int {
	return 0
}

// Deficit returns the current deficit of one class.
func (s *Scheduler) Deficit(class string) int {
	return 0
}

// Classes lists the registered class names in registration order.
func (s *Scheduler) Classes() []string {
	return nil
}

// Snapshot copies the scheduler state for persistence.
func (s *Scheduler) Snapshot() (SchedState, error) {
	return SchedState{}, errNotImplemented
}

// Restore replaces the scheduler state with a persisted snapshot.
func (s *Scheduler) Restore(state SchedState) error {
	return errNotImplemented
}

// Stats returns the queue sizes and the scheduling counters.
func (s *Scheduler) Stats() SchedulerStats {
	return SchedulerStats{}
}
