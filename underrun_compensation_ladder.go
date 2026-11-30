package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidBlock     = errors.New("invalid block size")
	ErrBlockOpen        = errors.New("block already open")
	ErrNoBlock          = errors.New("no open block")
	ErrInvalidShortfall = errors.New("invalid shortfall")
	ErrInvalidLadder    = errors.New("invalid conceal ladder")
	ErrInvalidRecovery  = errors.New("invalid recovery block count")
	ErrSnapshotInvalid  = errors.New("snapshot invalid")
)

// ConcealKind 表示一级补偿手段。
type ConcealKind int

// 补偿阶梯的档位取值。
const (
	ConcealSilence ConcealKind = iota
	ConcealRepeatLast
	ConcealFadeOut
)

// ConcealPlan 表示一次欠载的补偿方案。
type ConcealPlan struct {
	Kind    ConcealKind
	Samples int
	Clipped bool
}

// UnderrunSpan 表示一段连续欠载的样本区间。
type UnderrunSpan struct {
	StartBlock int
	EndBlock   int
	Samples    int64
}

// LadderConfig 描述补偿阶梯与阈值。
type LadderConfig struct {
	Ladder         []ConcealKind
	RecoveryBlocks int
	MaxConceal     int
}

// LadderSnapshot 是补偿器某一时刻的完整状态。
type LadderSnapshot struct {
	Ladder         []ConcealKind
	RecoveryBlocks int
	MaxConceal     int
	BlockIndex     int
	Consecutive    int
	RecoveryRun    int
	Degraded       bool
	Spans          []UnderrunSpan
	OpenBlock      bool
	OpenShortfall  int
	Epoch          int64
}

// UnderrunCompensationLadder 在播放欠载时按阶梯选择补偿手段。
type UnderrunCompensationLadder struct {
	cfg LadderConfig
}

// NewUnderrunCompensationLadder 创建补偿器。
func NewUnderrunCompensationLadder(cfg LadderConfig) *UnderrunCompensationLadder {
	return &UnderrunCompensationLadder{cfg: cfg}
}

// BeginBlock 开始一个播放块并登记填充量。
func (l *UnderrunCompensationLadder) BeginBlock(fill, need int) error {
	return errNotImplemented
}

// EndBlock 结束当前播放块。
func (l *UnderrunCompensationLadder) EndBlock(ok bool) error {
	return errNotImplemented
}

// Plan 返回给定缺口应采用的补偿方案。
func (l *UnderrunCompensationLadder) Plan(shortfall int) (ConcealPlan, error) {
	return ConcealPlan{}, errNotImplemented
}

// SetLadder 设置补偿阶梯。
func (l *UnderrunCompensationLadder) SetLadder(kinds []ConcealKind) error {
	return errNotImplemented
}

// SetRecoveryBlocks 设置恢复所需的连续健康块数。
func (l *UnderrunCompensationLadder) SetRecoveryBlocks(n int) error {
	return errNotImplemented
}

// Spans 返回已记录的欠载区间。
func (l *UnderrunCompensationLadder) Spans() []UnderrunSpan {
	return nil
}

// Consecutive 返回当前连续欠载块数。
func (l *UnderrunCompensationLadder) Consecutive() int {
	return 0
}

// Degraded 返回当前是否处于补偿状态。
func (l *UnderrunCompensationLadder) Degraded() bool {
	return false
}

// ResetStream 重置流状态并清空区间。
func (l *UnderrunCompensationLadder) ResetStream() error {
	return errNotImplemented
}

// Snapshot 导出当前状态。
func (l *UnderrunCompensationLadder) Snapshot() LadderSnapshot {
	return LadderSnapshot{}
}

// Restore 从快照恢复状态。
func (l *UnderrunCompensationLadder) Restore(s LadderSnapshot) error {
	return errNotImplemented
}
