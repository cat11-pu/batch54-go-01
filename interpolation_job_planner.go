package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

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
	cfg PlannerConfig
}

// NewSynthJob 创建编排器。
func NewSynthJob(cfg PlannerConfig) *SynthJob {
	return &SynthJob{cfg: cfg}
}

// Configure 设置源与目标帧率。
func (p *SynthJob) Configure(src, dst Rational) error {
	return errNotImplemented
}

// SubmitSource 提交一路源帧。
func (p *SynthJob) SubmitSource(f SourceFrame) error {
	return errNotImplemented
}

// NextSlot 返回下一个待处理时隙。
func (p *SynthJob) NextSlot() (Slot, bool) {
	return Slot{}, false
}

// Complete 提交合成结果并发布时隙。
func (p *SynthJob) Complete(jobID uint64, f SynthFrame) error {
	return errNotImplemented
}

// Fail 让指定任务失败并回退发布。
func (p *SynthJob) Fail(jobID uint64, reason string) error {
	return errNotImplemented
}

// SetInFlight 设置同时在飞的合成任务上限。
func (p *SynthJob) SetInFlight(n int) error {
	return errNotImplemented
}

// SetTimeout 设置单个合成任务的超时。
func (p *SynthJob) SetTimeout(d Rational) error {
	return errNotImplemented
}

// Tick 推进时钟并使超时任务回退，返回过期任务数。
func (p *SynthJob) Tick(now Rational) int {
	return 0
}

// Published 返回已发布时隙。
func (p *SynthJob) Published(index int64) (Slot, bool) {
	return Slot{}, false
}

// InFlight 返回当前在飞任务数。
func (p *SynthJob) InFlight() int {
	return 0
}

// Snapshot 导出当前状态。
func (p *SynthJob) Snapshot() PlanSnapshot {
	return PlanSnapshot{}
}

// Restore 从快照恢复状态。
func (p *SynthJob) Restore(s PlanSnapshot) error {
	return errNotImplemented
}
