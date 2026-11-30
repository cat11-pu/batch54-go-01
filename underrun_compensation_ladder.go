package task

import (
	"errors"
	"sync"
)

var (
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
	mu sync.Mutex

	cfg LadderConfig

	blockIndex        int
	inBlock           bool
	openShortfall     int
	currentUnderrun   bool
	lastBlockUnderrun bool
	consecutive       int
	recoveryRun       int
	degraded          bool
	spans             []UnderrunSpan
	epoch             int64
}

// NewUnderrunCompensationLadder 创建补偿器。
func NewUnderrunCompensationLadder(cfg LadderConfig) *UnderrunCompensationLadder {
	cfg.Ladder = copyKinds(cfg.Ladder)
	return &UnderrunCompensationLadder{cfg: cfg}
}

// BeginBlock 开始一个播放块并登记填充量。
func (l *UnderrunCompensationLadder) BeginBlock(fill, need int) error {
	if need <= 0 || fill < 0 {
		return ErrInvalidBlock
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.inBlock {
		return ErrBlockOpen
	}

	l.blockIndex++
	l.inBlock = true
	l.openShortfall = need - fill
	l.currentUnderrun = l.openShortfall > 0
	if l.currentUnderrun {
		l.recordUnderrunLocked(l.blockIndex, int64(l.openShortfall))
	}
	return nil
}

// EndBlock 结束当前播放块。
func (l *UnderrunCompensationLadder) EndBlock(ok bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.inBlock {
		return ErrNoBlock
	}

	if !l.currentUnderrun && !ok {
		l.currentUnderrun = true
		l.recordUnderrunLocked(l.blockIndex, 0)
	}

	if !l.currentUnderrun && ok {
		l.advanceRecoveryLocked()
		l.lastBlockUnderrun = false
	} else {
		l.recoveryRun = 0
		l.lastBlockUnderrun = true
	}

	l.inBlock = false
	l.openShortfall = 0
	l.currentUnderrun = false
	return nil
}

// Plan 返回给定缺口应采用的补偿方案。
func (l *UnderrunCompensationLadder) Plan(shortfall int) (ConcealPlan, error) {
	if shortfall <= 0 {
		return ConcealPlan{}, ErrInvalidShortfall
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.cfg.Ladder) == 0 {
		return ConcealPlan{}, ErrInvalidLadder
	}

	kind := l.cfg.Ladder[0]
	if l.consecutive > 0 {
		index := l.consecutive - 1
		if index >= len(l.cfg.Ladder) {
			index = len(l.cfg.Ladder) - 1
		}
		kind = l.cfg.Ladder[index]
	}

	samples := shortfall
	clipped := false
	if l.cfg.MaxConceal >= 0 && samples > l.cfg.MaxConceal {
		samples = l.cfg.MaxConceal
		clipped = true
	}
	return ConcealPlan{Kind: kind, Samples: samples, Clipped: clipped}, nil
}

// SetLadder 设置补偿阶梯。
func (l *UnderrunCompensationLadder) SetLadder(kinds []ConcealKind) error {
	if len(kinds) == 0 || !validLadder(kinds) {
		return ErrInvalidLadder
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg.Ladder = copyKinds(kinds)
	return nil
}

// SetRecoveryBlocks 设置恢复所需的连续健康块数。
func (l *UnderrunCompensationLadder) SetRecoveryBlocks(n int) error {
	if n <= 0 {
		return ErrInvalidRecovery
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg.RecoveryBlocks = n
	return nil
}

// Spans 返回已记录的欠载区间。
func (l *UnderrunCompensationLadder) Spans() []UnderrunSpan {
	l.mu.Lock()
	defer l.mu.Unlock()
	return copySpans(l.spans)
}

// Consecutive 返回当前连续欠载块数。
func (l *UnderrunCompensationLadder) Consecutive() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.consecutive
}

// Degraded 返回当前是否处于补偿状态。
func (l *UnderrunCompensationLadder) Degraded() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.degraded
}

// ResetStream 重置流状态并清空区间。
func (l *UnderrunCompensationLadder) ResetStream() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.blockIndex = 0
	l.inBlock = false
	l.openShortfall = 0
	l.currentUnderrun = false
	l.lastBlockUnderrun = false
	l.consecutive = 0
	l.recoveryRun = 0
	l.degraded = false
	l.spans = nil
	l.epoch++
	return nil
}

// Snapshot 导出当前状态。
func (l *UnderrunCompensationLadder) Snapshot() LadderSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()

	return LadderSnapshot{
		Ladder:         copyKinds(l.cfg.Ladder),
		RecoveryBlocks: l.cfg.RecoveryBlocks,
		MaxConceal:     l.cfg.MaxConceal,
		BlockIndex:     l.blockIndex,
		Consecutive:    l.consecutive,
		RecoveryRun:    l.recoveryRun,
		Degraded:       l.degraded,
		Spans:          copySpans(l.spans),
		OpenBlock:      l.inBlock,
		OpenShortfall:  l.openShortfall,
		Epoch:          l.epoch,
	}
}

// Restore 从快照恢复状态。
func (l *UnderrunCompensationLadder) Restore(s LadderSnapshot) error {
	s.Ladder = copyKinds(s.Ladder)
	s.Spans = copySpans(s.Spans)
	if err := validateSnapshot(s); err != nil {
		return err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.cfg = LadderConfig{
		Ladder:         s.Ladder,
		RecoveryBlocks: s.RecoveryBlocks,
		MaxConceal:     s.MaxConceal,
	}
	l.blockIndex = s.BlockIndex
	l.inBlock = s.OpenBlock
	l.openShortfall = s.OpenShortfall
	l.currentUnderrun = s.OpenBlock && s.OpenShortfall > 0
	l.consecutive = s.Consecutive
	l.recoveryRun = s.RecoveryRun
	l.degraded = s.Degraded
	l.spans = s.Spans
	l.epoch = s.Epoch
	l.lastBlockUnderrun = restoredLastUnderrun(s)
	return nil
}

func (l *UnderrunCompensationLadder) recordUnderrunLocked(block int, samples int64) {
	if l.lastBlockUnderrun && len(l.spans) > 0 && l.spans[len(l.spans)-1].EndBlock == block-1 {
		span := &l.spans[len(l.spans)-1]
		span.EndBlock = block
		span.Samples += samples
	} else {
		l.spans = append(l.spans, UnderrunSpan{
			StartBlock: block,
			EndBlock:   block,
			Samples:    samples,
		})
	}

	l.consecutive++
	l.recoveryRun = 0
	l.degraded = true
}

func (l *UnderrunCompensationLadder) advanceRecoveryLocked() {
	if l.consecutive == 0 {
		l.recoveryRun = 0
		return
	}

	l.recoveryRun++
	if l.recoveryRun >= l.cfg.RecoveryBlocks {
		l.consecutive = 0
		l.recoveryRun = 0
		l.degraded = false
	}
}

func restoredLastUnderrun(s LadderSnapshot) bool {
	if s.OpenBlock {
		if s.OpenShortfall > 0 {
			return true
		}
		return len(s.Spans) > 0 && s.Spans[len(s.Spans)-1].EndBlock == s.BlockIndex-1
	}
	return len(s.Spans) > 0 && s.Spans[len(s.Spans)-1].EndBlock == s.BlockIndex
}

func validateSnapshot(s LadderSnapshot) error {
	if len(s.Ladder) == 0 || !validLadder(s.Ladder) {
		return ErrSnapshotInvalid
	}
	if s.RecoveryBlocks <= 0 || s.MaxConceal < 0 {
		return ErrSnapshotInvalid
	}
	if s.BlockIndex < 0 || s.Consecutive < 0 || s.RecoveryRun < 0 || s.Epoch < 0 {
		return ErrSnapshotInvalid
	}
	if s.OpenBlock && s.BlockIndex == 0 {
		return ErrSnapshotInvalid
	}
	if !s.OpenBlock && s.OpenShortfall != 0 {
		return ErrSnapshotInvalid
	}
	if s.Degraded != (s.Consecutive > 0) {
		return ErrSnapshotInvalid
	}

	previousEnd := 0
	for _, span := range s.Spans {
		if span.StartBlock <= previousEnd ||
			span.EndBlock < span.StartBlock ||
			span.EndBlock > s.BlockIndex ||
			span.Samples < 0 {
			return ErrSnapshotInvalid
		}
		previousEnd = span.EndBlock
	}

	if s.OpenBlock && s.OpenShortfall > 0 &&
		(len(s.Spans) == 0 || s.Spans[len(s.Spans)-1].EndBlock != s.BlockIndex) {
		return ErrSnapshotInvalid
	}
	return nil
}

func validLadder(kinds []ConcealKind) bool {
	for _, kind := range kinds {
		switch kind {
		case ConcealSilence, ConcealRepeatLast, ConcealFadeOut:
		default:
			return false
		}
	}
	return true
}

func copyKinds(kinds []ConcealKind) []ConcealKind {
	if kinds == nil {
		return nil
	}
	out := make([]ConcealKind, len(kinds))
	copy(out, kinds)
	return out
}

func copySpans(spans []UnderrunSpan) []UnderrunSpan {
	if spans == nil {
		return nil
	}
	out := make([]UnderrunSpan, len(spans))
	copy(out, spans)
	return out
}
