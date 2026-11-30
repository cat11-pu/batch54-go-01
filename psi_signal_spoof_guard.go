package task

import (
	"encoding/json"
	"errors"
	"math"
	"sync"
	"time"
)

var (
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
	mu sync.Mutex

	cfg PressurePolicy

	// 来源白名单的集合视图，key 为合法来源标识。
	sources map[string]struct{}

	// 两条压力线的滞回状态：true 表示当前处于越线态。
	someElevated bool
	fullElevated bool

	// 回收动作状态与冷却计时。
	active     bool
	lastEnter  *time.Time
	lastExit   *time.Time
	cooldownTo time.Time

	// 累计统计。
	accepted    int
	rejected    int
	transitions int
	actions     int
}

// NewPressureGuard 创建压力信号回收器。
func NewPressureGuard(cfg PressurePolicy) *PressureGuard {
	g := &PressureGuard{cfg: cfg}
	g.sources = make(map[string]struct{}, len(cfg.Sources))
	for _, source := range cfg.Sources {
		g.sources[source] = struct{}{}
	}
	return g
}

// Observe 接收来源为 source 的一条压力样本。
func (g *PressureGuard) Observe(source string, sample PressureSample) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	// 白名单之外的样本整条丢弃，不得推进任何状态或其它统计。
	if _, ok := g.sources[source]; !ok {
		g.rejected++
		return ErrSourceRejected
	}

	g.accepted++

	if next := g.applyHysteresis(g.someElevated, sample.Some, g.cfg.SomeHigh, g.cfg.SomeLow); next != g.someElevated {
		g.someElevated = next
		g.transitions++
	}
	if next := g.applyHysteresis(g.fullElevated, sample.Full, g.cfg.FullHigh, g.cfg.FullLow); next != g.fullElevated {
		g.fullElevated = next
		g.transitions++
	}

	return nil
}

// applyHysteresis 依据高低阈值推进单条压力线的滞回状态。
// 读数 >= high 进入越线态，<= low 回到正常态，区间内保持原状态。
func (g *PressureGuard) applyHysteresis(elevated bool, value, high, low float64) bool {
	switch {
	case value >= high:
		return true
	case value <= low:
		return false
	default:
		return elevated
	}
}

// Decide 根据 now 时刻的状态给出回收动作建议。
func (g *PressureGuard) Decide(now time.Time) ReclaimAction {
	g.mu.Lock()
	defer g.mu.Unlock()

	// 回收动作进行中，或仍处于冷却窗口内时，不再给出新的动作建议。
	if g.active {
		return ActionNone
	}
	if !g.cooldownTo.IsZero() && now.Before(g.cooldownTo) {
		return ActionNone
	}

	// full 线优先级高于 some 线。
	if g.fullElevated {
		return ActionHard
	}
	if g.someElevated {
		return ActionSoft
	}
	return ActionNone
}

// Enter 在 now 时刻进入回收动作。
func (g *PressureGuard) Enter(now time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.decideLocked(now) == ActionNone {
		return ErrNotEligible
	}

	enterAt := now
	g.lastEnter = &enterAt
	g.active = true
	g.actions++
	return nil
}

// Exit 在 now 时刻结束回收动作并开始冷却计时。
func (g *PressureGuard) Exit(now time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.active {
		return ErrNotActive
	}

	exitAt := now
	g.lastExit = &exitAt
	g.active = false
	g.cooldownTo = now.Add(g.cfg.Cooldown)
	return nil
}

// SetThreshold 修改指定名称的阈值。
func (g *PressureGuard) SetThreshold(level string, value float64) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if math.IsNaN(value) || value <= 0 || value > 100 {
		return ErrInvalidThreshold
	}

	next := g.cfg
	switch level {
	case "some":
		next.SomeHigh = value
	case "some_low":
		next.SomeLow = value
	case "full":
		next.FullHigh = value
	case "full_low":
		next.FullLow = value
	default:
		return ErrInvalidThreshold
	}

	// 修改后必须保持 low 严格小于 high，否则整体放弃修改。
	if !(next.SomeLow < next.SomeHigh) || !(next.FullLow < next.FullHigh) {
		return ErrInvalidThreshold
	}

	g.cfg = next
	return nil
}

// Threshold 查询指定名称阈值的当前取值。
func (g *PressureGuard) Threshold(level string) (float64, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	switch level {
	case "some":
		return g.cfg.SomeHigh, true
	case "some_low":
		return g.cfg.SomeLow, true
	case "full":
		return g.cfg.FullHigh, true
	case "full_low":
		return g.cfg.FullLow, true
	default:
		return 0, false
	}
}

// Active 报告当前是否处于回收动作中。
func (g *PressureGuard) Active() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.active
}

// CooldownRemaining 返回 now 时刻剩余的冷却时间。
func (g *PressureGuard) CooldownRemaining(now time.Time) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()

	// 回收动作进行中冷却尚未起算，剩余恒为零。
	if g.active || g.cooldownTo.IsZero() {
		return 0
	}
	if remaining := g.cooldownTo.Sub(now); remaining > 0 {
		return remaining
	}
	return 0
}

// Snapshot 导出可恢复的状态快照。
func (g *PressureGuard) Snapshot() ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	cooldownTo := g.cooldownTo
	lastEnter := time.Time{}
	if g.lastEnter != nil {
		lastEnter = *g.lastEnter
	}
	lastExit := time.Time{}
	if g.lastExit != nil {
		lastExit = *g.lastExit
	}

	snap := pressureSnapshot{
		Config: &snapshotConfig{
			SomeHigh: g.cfg.SomeHigh,
			SomeLow:  g.cfg.SomeLow,
			FullHigh: g.cfg.FullHigh,
			FullLow:  g.cfg.FullLow,
			Cooldown: g.cfg.Cooldown,
			Sources:  append([]string(nil), g.cfg.Sources...),
		},
		SomeElevated: g.someElevated,
		FullElevated: g.fullElevated,
		Active:       g.active,
		CooldownTo:   &cooldownTo,
		LastEnter:    &lastEnter,
		LastExit:     &lastExit,
		Stats: &snapshotStats{
			Accepted:    g.accepted,
			Rejected:    g.rejected,
			Transitions: g.transitions,
			Actions:     g.actions,
			Active:      g.active,
		},
	}

	data, err := json.Marshal(&snap)
	if err != nil {
		return nil, ErrCorruptSnapshot
	}
	return data, nil
}

// Restore 从快照恢复状态。
func (g *PressureGuard) Restore(data []byte) error {
	var snap pressureSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return ErrCorruptSnapshot
	}

	// 必需字段缺失（指针为 nil）即视为损坏快照。
	if snap.Config == nil || snap.Stats == nil || snap.CooldownTo == nil || snap.LastEnter == nil || snap.LastExit == nil {
		return ErrCorruptSnapshot
	}

	cfg := PressurePolicy{
		SomeHigh: snap.Config.SomeHigh,
		SomeLow:  snap.Config.SomeLow,
		FullHigh: snap.Config.FullHigh,
		FullLow:  snap.Config.FullLow,
		Cooldown: snap.Config.Cooldown,
		Sources:  append([]string(nil), snap.Config.Sources...),
	}
	if !validConfig(cfg) {
		return ErrCorruptSnapshot
	}

	stats := snap.Stats
	if stats.Accepted < 0 || stats.Rejected < 0 || stats.Transitions < 0 || stats.Actions < 0 {
		return ErrCorruptSnapshot
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	g.cfg = cfg
	g.sources = make(map[string]struct{}, len(cfg.Sources))
	for _, source := range cfg.Sources {
		g.sources[source] = struct{}{}
	}

	g.someElevated = snap.SomeElevated
	g.fullElevated = snap.FullElevated
	g.active = snap.Active
	g.cooldownTo = *snap.CooldownTo

	lastEnter := *snap.LastEnter
	lastExit := *snap.LastExit
	g.lastEnter = &lastEnter
	g.lastExit = &lastExit

	g.accepted = stats.Accepted
	g.rejected = stats.Rejected
	g.transitions = stats.Transitions
	g.actions = stats.Actions

	return nil
}

// Stats 返回累计统计。
func (g *PressureGuard) Stats() PressureStats {
	g.mu.Lock()
	defer g.mu.Unlock()
	return PressureStats{
		Accepted:    g.accepted,
		Rejected:    g.rejected,
		Transitions: g.transitions,
		Actions:     g.actions,
		Active:      g.active,
	}
}

// decideLocked 是 Decide 的无锁实现，供已持锁的内部路径复用。
func (g *PressureGuard) decideLocked(now time.Time) ReclaimAction {
	if g.active {
		return ActionNone
	}
	if !g.cooldownTo.IsZero() && now.Before(g.cooldownTo) {
		return ActionNone
	}
	if g.fullElevated {
		return ActionHard
	}
	if g.someElevated {
		return ActionSoft
	}
	return ActionNone
}

// validConfig 校验恢复出的策略仍然满足取值范围与滞回阈值关系。
func validConfig(cfg PressurePolicy) bool {
	validThreshold := func(v float64) bool {
		return !math.IsNaN(v) && v > 0 && v <= 100
	}
	if !validThreshold(cfg.SomeHigh) || !validThreshold(cfg.SomeLow) ||
		!validThreshold(cfg.FullHigh) || !validThreshold(cfg.FullLow) {
		return false
	}
	if cfg.Cooldown < 0 {
		return false
	}
	return cfg.SomeLow < cfg.SomeHigh && cfg.FullLow < cfg.FullHigh
}

// snapshotConfig 是快照中的策略部分，使用指针以便检测缺失字段。
type snapshotConfig struct {
	SomeHigh float64       `json:"some_high"`
	SomeLow  float64       `json:"some_low"`
	FullHigh float64       `json:"full_high"`
	FullLow  float64       `json:"full_low"`
	Cooldown time.Duration `json:"cooldown"`
	Sources  []string      `json:"sources"`
}

// snapshotStats 是快照中的统计部分。
type snapshotStats struct {
	Accepted    int  `json:"accepted"`
	Rejected    int  `json:"rejected"`
	Transitions int  `json:"transitions"`
	Actions     int  `json:"actions"`
	Active      bool `json:"active"`
}

// pressureSnapshot 是完整的可恢复状态快照，复合字段使用指针检测缺失。
type pressureSnapshot struct {
	Config       *snapshotConfig `json:"config"`
	SomeElevated bool            `json:"some_elevated"`
	FullElevated bool            `json:"full_elevated"`
	Active       bool            `json:"active"`
	CooldownTo   *time.Time      `json:"cooldown_to"`
	LastEnter    *time.Time      `json:"last_enter"`
	LastExit     *time.Time      `json:"last_exit"`
	Stats        *snapshotStats  `json:"stats"`
}
