package task

import (
	"errors"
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
func (d Dispatch) TotalGroups() int {
	total := 0
	for _, part := range d.Parts {
		total += part.GroupsX * part.GroupsY * part.GroupsZ
	}
	return total
}

// TotalThreads returns the number of threads covered by all parts.
func (d Dispatch) TotalThreads() int {
	return d.TotalGroups() * d.ThreadsX * d.ThreadsY * d.ThreadsZ
}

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
func (j *DispatchJob) Plan(job Job) (Dispatch, error) {
	if job.Threads <= 0 {
		j.rejected.Add(1)
		return Dispatch{}, ErrGroupSize
	}

	aligned := j.WaveAligned(job.Threads)
	if aligned == 0 || aligned > MaxThreadsPerGroup {
		j.rejected.Add(1)
		return Dispatch{}, ErrGroupSize
	}

	sharedLimit := MaxSharedBytes
	if job.Limits.MaxShared > 0 && job.Limits.MaxShared < sharedLimit {
		sharedLimit = job.Limits.MaxShared
	}
	if job.SharedBytes > sharedLimit {
		j.rejected.Add(1)
		return Dispatch{}, ErrSharedLimit
	}

	if job.Elements <= 0 {
		j.rejected.Add(1)
		return Dispatch{}, ErrNoElements
	}

	if aligned != job.Threads {
		j.adjusted.Add(1)
	}

	groups := (job.Elements + aligned - 1) / aligned
	parts := groupRanges(groups)
	dispatch := Dispatch{
		ThreadsX:    aligned,
		ThreadsY:    1,
		ThreadsZ:    1,
		SharedBytes: job.SharedBytes,
		Parts:       parts,
	}

	if len(parts) > 1 {
		j.splits.Add(1)
	}
	j.plans.Add(1)
	return dispatch, nil
}

// WorkgroupSize picks a workgroup size for the supplied device limits.
func (j *DispatchJob) WorkgroupSize(limits Limits) (x, y, z int) {
	x = limits.MaxThreads
	if x < WaveSize {
		x = WaveSize
	}
	if x > MaxThreadsPerGroup {
		x = MaxThreadsPerGroup
	}
	return x, 1, 1
}

// SharedBytes returns the configured default shared memory request.
func (j *DispatchJob) SharedBytes() int { return j.cfg.SharedBytes }

// Split divides a group count into dispatches that respect the per-dimension cap.
func (j *DispatchJob) Split(count int) []Dispatch {
	if count <= 0 {
		return nil
	}

	parts := groupRanges(count)
	dispatches := make([]Dispatch, len(parts))
	for i, part := range parts {
		dispatches[i] = Dispatch{
			ThreadsX:    j.cfg.WorkgroupX,
			ThreadsY:    j.cfg.WorkgroupY,
			ThreadsZ:    j.cfg.WorkgroupZ,
			SharedBytes: j.cfg.SharedBytes,
			Parts:       []GroupRange{part},
		}
	}

	if len(dispatches) > 1 {
		j.splits.Add(1)
	}
	return dispatches
}

// WaveAligned rounds a thread count down to a whole number of waves.
func (j *DispatchJob) WaveAligned(n int) int {
	if n <= 0 {
		return 0
	}
	return n / WaveSize * WaveSize
}

// Validate checks a dispatch against the hardware limits.
func (j *DispatchJob) Validate(d Dispatch) error {
	threadsPerGroup := d.ThreadsX * d.ThreadsY * d.ThreadsZ
	if threadsPerGroup < 1 || threadsPerGroup > MaxThreadsPerGroup {
		return ErrGroupSize
	}
	if threadsPerGroup%WaveSize != 0 {
		return ErrWaveAlign
	}

	if len(d.Parts) == 0 {
		return ErrGroupsExceeded
	}
	for _, part := range d.Parts {
		if part.GroupsX < 1 || part.GroupsX > MaxGroupsPerDim ||
			part.GroupsY < 1 || part.GroupsY > MaxGroupsPerDim ||
			part.GroupsZ < 1 || part.GroupsZ > MaxGroupsPerDim {
			return ErrGroupsExceeded
		}
	}

	if d.SharedBytes > MaxSharedBytes {
		return ErrSharedLimit
	}
	return nil
}

// Stats returns cumulative planner counters.
func (j *DispatchJob) Stats() PlanStats {
	return PlanStats{
		Plans:    int(j.plans.Load()),
		Adjusted: int(j.adjusted.Load()),
		Splits:   int(j.splits.Load()),
		Rejected: int(j.rejected.Load()),
	}
}

// ResetStats clears the cumulative counters.
func (j *DispatchJob) ResetStats() {
	j.plans.Store(0)
	j.adjusted.Store(0)
	j.splits.Store(0)
	j.rejected.Store(0)
}

// groupRanges splits a contiguous group count into per-dimension capped ranges.
func groupRanges(total int) []GroupRange {
	parts := make([]GroupRange, 0, (total+MaxGroupsPerDim-1)/MaxGroupsPerDim)
	for remaining := total; remaining > 0; {
		size := remaining
		if size > MaxGroupsPerDim {
			size = MaxGroupsPerDim
		}
		parts = append(parts, GroupRange{GroupsX: size, GroupsY: 1, GroupsZ: 1})
		remaining -= size
	}
	return parts
}
