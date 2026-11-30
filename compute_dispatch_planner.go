package task

import (
	"errors"
	"sync"
	"sync/atomic"
)

// Hardware dispatch limits shared by the compute backends.
const (
	WaveSize           = 32
	MaxThreadsPerGroup = 1024
	MaxSharedBytes     = 32768
	MaxGroupsPerDim    = 65535
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrGroupSize      = errors.New("invalid workgroup size")
	ErrWaveAlign      = errors.New("workgroup size not wave aligned")
	ErrSharedLimit    = errors.New("shared memory limit exceeded")
	ErrGroupsExceeded = errors.New("group count limit exceeded")
	ErrNoElements     = errors.New("no elements to dispatch")
)

// Limits describes the device limits relevant to a dispatch.
type Limits struct {
	MaxThreads int
	MaxShared  int
}

// Job is one compute job to be planned.
type Job struct {
	Name        string
	Threads     int
	SharedBytes int
	Elements    int
	Limits      Limits
}

// GroupRange is one contiguous group range inside a dispatch.
type GroupRange struct {
	GroupsX int
	GroupsY int
	GroupsZ int
}

// Dispatch is an immutable multi-part dispatch plan.
type Dispatch struct {
	ThreadsX    int
	ThreadsY    int
	ThreadsZ    int
	SharedBytes int
	Parts       []GroupRange
}

// TotalGroups returns the number of workgroups covered by all parts.
func (d Dispatch) TotalGroups() int { return 0 }

// TotalThreads returns the number of threads covered by all parts.
func (d Dispatch) TotalThreads() int { return 0 }

// PlanStats reports cumulative planner counters.
type PlanStats struct {
	Plans    int
	Adjusted int
	Splits   int
	Rejected int
}

// DispatchConfig sets the default workgroup used by Split.
type DispatchConfig struct {
	WorkgroupX  int
	WorkgroupY  int
	WorkgroupZ  int
	SharedBytes int
}

// DispatchJob plans compute dispatches for the configured device.
type DispatchJob struct {
	cfg      DispatchConfig
	mu       sync.Mutex
	plans    atomic.Int64
	adjusted atomic.Int64
	splits   atomic.Int64
	rejected atomic.Int64
}

// NewDispatchJob builds a planner with the supplied default workgroup.
func NewDispatchJob(cfg DispatchConfig) *DispatchJob {
	return &DispatchJob{cfg: cfg}
}

// Plan validates the job and builds a dispatch covering all elements.
func (j *DispatchJob) Plan(job Job) (Dispatch, error) { return Dispatch{}, errNotImplemented }

// WorkgroupSize picks a workgroup size for the supplied device limits.
func (j *DispatchJob) WorkgroupSize(limits Limits) (x, y, z int) { return 0, 0, 0 }

// SharedBytes returns the configured default shared memory request.
func (j *DispatchJob) SharedBytes() int { return 0 }

// Split divides a group count into dispatches that respect the per-dimension cap.
func (j *DispatchJob) Split(count int) []Dispatch { return nil }

// WaveAligned rounds a thread count down to a whole number of waves.
func (j *DispatchJob) WaveAligned(n int) int { return 0 }

// Validate checks a dispatch against the hardware limits.
func (j *DispatchJob) Validate(d Dispatch) error { return errNotImplemented }

// Stats returns cumulative planner counters.
func (j *DispatchJob) Stats() PlanStats { return PlanStats{} }

// ResetStats clears the cumulative counters.
func (j *DispatchJob) ResetStats() {}
