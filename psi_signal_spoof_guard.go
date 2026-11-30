package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrSourceRejected 表示压力样本来源不在策略白名单内，样本必须整条丢弃。
	ErrSourceRejected = errors.New("sample source rejected")
	// ErrNotEligible 表示当前状态不满足进入回收动作的条件。
	ErrNotEligible = errors.New("reclaim not eligible")
	// ErrNotActive 表示当前没有处于回收动作中。
	ErrNotActive = errors.New("reclaim not active")
	// ErrInvalidThreshold 表示阈值名称或取值非法。
	ErrInvalidThreshold = errors.New("invalid threshold")
	// ErrCorruptSnapshot 表示快照数据无法解析或缺少必需字段。
	ErrCorruptSnapshot = errors.New("corrupt snapshot")
)

// ReclaimAction 是 Decide 给出的回收动作建议。
type ReclaimAction string

const (
	ActionNone ReclaimAction = "none"
	ActionSoft ReclaimAction = "soft"
	ActionHard ReclaimAction = "hard"
)

// PressureSample 是一次 PSI 压力读数，两个字段都是 0 到 100 的百分比。
type PressureSample struct {
	Some float64
	Full float64
}

// PressurePolicy 是回收器的静态策略。
type PressurePolicy struct {
	SomeHigh float64
	SomeLow  float64
	FullHigh float64
	FullLow  float64
	Cooldown time.Duration
	Sources  []string
}

// PressureStats 是回收器的累计统计。
type PressureStats struct {
	Accepted    int
	Rejected    int
	Transitions int
	Actions     int
	Active      bool
}

// PressureGuard 负责压力信号的来源校验、双线滞回判定与回收动作冷却。
type PressureGuard struct {
	cfg PressurePolicy
}

// NewPressureGuard 创建压力信号回收器。
func NewPressureGuard(cfg PressurePolicy) *PressureGuard {
	return &PressureGuard{cfg: cfg}
}

// Observe 接收来源为 source 的一条压力样本。
func (g *PressureGuard) Observe(source string, sample PressureSample) error {
	return errNotImplemented
}

// Decide 根据 now 时刻的状态给出回收动作建议。
func (g *PressureGuard) Decide(now time.Time) ReclaimAction {
	return ""
}

// Enter 在 now 时刻进入回收动作。
func (g *PressureGuard) Enter(now time.Time) error {
	return errNotImplemented
}

// Exit 在 now 时刻结束回收动作并开始冷却计时。
func (g *PressureGuard) Exit(now time.Time) error {
	return errNotImplemented
}

// SetThreshold 修改指定名称的阈值。
func (g *PressureGuard) SetThreshold(level string, value float64) error {
	return errNotImplemented
}

// Threshold 查询指定名称阈值的当前取值。
func (g *PressureGuard) Threshold(level string) (float64, bool) {
	return 0, false
}

// Active 报告当前是否处于回收动作中。
func (g *PressureGuard) Active() bool {
	return false
}

// CooldownRemaining 返回 now 时刻剩余的冷却时间。
func (g *PressureGuard) CooldownRemaining(now time.Time) time.Duration {
	return 0
}

// Snapshot 导出可恢复的状态快照。
func (g *PressureGuard) Snapshot() ([]byte, error) {
	return nil, errNotImplemented
}

// Restore 从快照恢复状态。
func (g *PressureGuard) Restore(data []byte) error {
	return errNotImplemented
}

// Stats 返回累计统计。
func (g *PressureGuard) Stats() PressureStats {
	return PressureStats{}
}
