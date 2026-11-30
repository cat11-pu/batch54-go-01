package task

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
	// ErrTradeExists 表示交易编号已经存在。
	ErrTradeExists = errors.New("trade exists")
	// ErrUnknownTrade 表示交易编号不存在。
	ErrUnknownTrade = errors.New("unknown trade")
	// ErrSamePlayer 表示交易双方是同一名玩家或玩家编号为空。
	ErrSamePlayer = errors.New("same player")
	// ErrNotParty 表示调用者不是这笔交易的参与方。
	ErrNotParty = errors.New("not party to trade")
	// ErrTradeClosed 表示交易已经结束。
	ErrTradeClosed = errors.New("trade closed")
	// ErrEmptyDeposit 表示托管清单为空或条目不完整。
	ErrEmptyDeposit = errors.New("empty deposit")
	// ErrItemLocked 表示物品已经托管在交易里。
	ErrItemLocked = errors.New("item locked")
	// ErrNotConfirmed 表示还有一方没有确认。
	ErrNotConfirmed = errors.New("not confirmed")
	// ErrConfirmRevoked 表示托管清单变化后确认已经失效。
	ErrConfirmRevoked = errors.New("confirmation revoked")
	// ErrAlreadySwapped 表示这笔交易已经完成交换。
	ErrAlreadySwapped = errors.New("already swapped")
	// ErrInvalidDeadline 表示交易截止时间不合法。
	ErrInvalidDeadline = errors.New("invalid deadline")
)

// 交易状态取值。
const (
	StatusOpen      = "open"
	StatusSwapped   = "swapped"
	StatusCancelled = "cancelled"
	StatusExpired   = "expired"
)

// ItemRef 是托管进交易的一件物品。
type ItemRef struct {
	ItemID string
	Name   string
	Qty    int
}

// HoldConfig 是构造 EscrowHold 时携带的配置。
type HoldConfig struct {
	DefaultTTL time.Duration
}

// TradeState 是一笔交易的当前状态。
type TradeState struct {
	TradeID    string
	PlayerA    string
	PlayerB    string
	Status     string
	Deadline   time.Time
	Version    int
	AConfirmed bool
	BConfirmed bool
	ItemCount  int
}

// SwapResult 是一次原子交换的结果。
type SwapResult struct {
	TradeID string
	Swapped bool
	Version int
	ToA     []ItemRef
	ToB     []ItemRef
	Total   int
}

const confirmNone = -1

type tradeState struct {
	state     TradeState
	depositsA []ItemRef
	depositsB []ItemRef
	// confirmA / confirmB 记录该方确认时对应的清单版本，confirmNone 表示从未确认。
	confirmA int
	confirmB int
	reason   string
}

// EscrowHold 负责交易物品的托管锁、双方确认与超时释放。
type EscrowHold struct {
	cfg HoldConfig
	mu  sync.Mutex

	trades map[string]*tradeState
	// locked 记录物品编号 -> 当前持有锁的交易编号。
	locked map[string]string
}

// NewEscrowHold 构造一个 EscrowHold。
func NewEscrowHold(cfg HoldConfig) *EscrowHold {
	return &EscrowHold{
		cfg:    cfg,
		trades: make(map[string]*tradeState),
		locked: make(map[string]string),
	}
}

// party 返回玩家所在的一方：0 表示甲方，1 表示乙方，-1 表示不是参与方。
func (t *tradeState) party(playerID string) int {
	switch playerID {
	case t.state.PlayerA:
		return 0
	case t.state.PlayerB:
		return 1
	default:
		return -1
	}
}

func (t *tradeState) deposits(side int) []ItemRef {
	if side == 0 {
		return t.depositsA
	}
	return t.depositsB
}

func (t *tradeState) confirmedVersion(side int) int {
	if side == 0 {
		return t.confirmA
	}
	return t.confirmB
}

func (t *tradeState) setConfirmedVersion(side, version int) {
	if side == 0 {
		t.confirmA = version
	} else {
		t.confirmB = version
	}
}

// refreshSnapshot 把内部确认版本与物品数量同步到对外快照字段。调用方必须持有 h.mu。
func (t *tradeState) refreshSnapshot() {
	t.state.ItemCount = len(t.depositsA) + len(t.depositsB)
	t.state.AConfirmed = t.confirmA == t.state.Version
	t.state.BConfirmed = t.confirmB == t.state.Version
}

// releaseAll 释放这笔交易持有的全部物品锁。调用方必须持有 h.mu。
func (h *EscrowHold) releaseAll(t *tradeState) {
	for _, item := range t.depositsA {
		delete(h.locked, item.ItemID)
	}
	for _, item := range t.depositsB {
		delete(h.locked, item.ItemID)
	}
}

// Open 建立一笔两人交易。
func (h *EscrowHold) Open(tradeID, a, b string) error {
	if a == "" || b == "" || a == b {
		return ErrSamePlayer
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.trades[tradeID]; ok {
		return ErrTradeExists
	}
	st := &tradeState{
		state: TradeState{
			TradeID:  tradeID,
			PlayerA:  a,
			PlayerB:  b,
			Status:   StatusOpen,
			Version:  0,
			Deadline: time.Time{},
		},
		confirmA: confirmNone,
		confirmB: confirmNone,
	}
	if h.cfg.DefaultTTL > 0 {
		st.state.Deadline = time.Now().Add(h.cfg.DefaultTTL)
	}
	h.trades[tradeID] = st
	return nil
}

// SetDeadline 设置交易的超时截止时间。
func (h *EscrowHold) SetDeadline(tradeID string, at time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.trades[tradeID]
	if !ok {
		return ErrUnknownTrade
	}
	if at.IsZero() {
		return ErrInvalidDeadline
	}
	if t.state.Status != StatusOpen {
		return ErrTradeClosed
	}
	t.state.Deadline = at
	return nil
}

// Deposit 把物品托管进交易。
func (h *EscrowHold) Deposit(tradeID, playerID string, items []ItemRef) error {
	if len(items) == 0 {
		return ErrEmptyDeposit
	}
	for _, item := range items {
		if item.ItemID == "" || item.Qty <= 0 {
			return ErrEmptyDeposit
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.trades[tradeID]
	if !ok {
		return ErrUnknownTrade
	}
	side := t.party(playerID)
	if side < 0 {
		return ErrNotParty
	}
	if t.state.Status != StatusOpen {
		return ErrTradeClosed
	}

	// 原子判定：清单内重复或已被任意交易持有的物品一律拒绝；
	// 判定通过前不写入任何状态，先得到锁的交易不受失败调用影响。
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if _, dup := seen[item.ItemID]; dup {
			return ErrItemLocked
		}
		seen[item.ItemID] = struct{}{}
		if _, locked := h.locked[item.ItemID]; locked {
			return ErrItemLocked
		}
	}

	deposits := t.deposits(side)
	for _, item := range items {
		copied := item
		deposits = append(deposits, copied)
		h.locked[item.ItemID] = tradeID
	}
	if side == 0 {
		t.depositsA = deposits
	} else {
		t.depositsB = deposits
	}

	// 清单版本推进，双方基于旧版本的确认全部失效。
	t.state.Version++
	t.refreshSnapshot()
	return nil
}

// Confirm 记录一方的确认。
func (h *EscrowHold) Confirm(tradeID, playerID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.trades[tradeID]
	if !ok {
		return ErrUnknownTrade
	}
	side := t.party(playerID)
	if side < 0 {
		return ErrNotParty
	}
	if t.state.Status != StatusOpen {
		return ErrTradeClosed
	}
	// 重复确认幂等：确认版本与当前清单一致时直接返回成功。
	if t.confirmedVersion(side) != t.state.Version {
		t.setConfirmedVersion(side, t.state.Version)
		t.refreshSnapshot()
	}
	return nil
}

// Swap 在双方确认后原子交换托管物品。
func (h *EscrowHold) Swap(tradeID string) (SwapResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.trades[tradeID]
	if !ok {
		return SwapResult{}, ErrUnknownTrade
	}
	switch t.state.Status {
	case StatusSwapped:
		return SwapResult{}, ErrAlreadySwapped
	case StatusCancelled, StatusExpired:
		return SwapResult{}, ErrTradeClosed
	}

	// 存在“曾确认但对应旧清单版本”的确认时，确认已被撤销；
	// 从未确认过的一方缺失确认仍然算作未确认。
	stale := (t.confirmA != confirmNone && t.confirmA != t.state.Version) ||
		(t.confirmB != confirmNone && t.confirmB != t.state.Version)
	if stale {
		return SwapResult{}, ErrConfirmRevoked
	}
	if t.confirmA != t.state.Version || t.confirmB != t.state.Version {
		return SwapResult{}, ErrNotConfirmed
	}

	// 与 Expire / Cancel 共用同一把互斥锁：状态切换、物品锁释放与结果生成
	// 在同一个临界区内完成，一笔交易只会落到一个终态，不会既交换又释放。
	t.state.Status = StatusSwapped
	t.refreshSnapshot()
	h.releaseAll(t)

	toA := append([]ItemRef(nil), t.depositsB...)
	toB := append([]ItemRef(nil), t.depositsA...)
	return SwapResult{
		TradeID: tradeID,
		Swapped: true,
		Version: t.state.Version,
		ToA:     toA,
		ToB:     toB,
		Total:   len(toA) + len(toB),
	}, nil
}

// Cancel 取消交易并释放托管物品。
func (h *EscrowHold) Cancel(tradeID, reason string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.trades[tradeID]
	if !ok {
		return ErrUnknownTrade
	}
	if t.state.Status != StatusOpen {
		return ErrTradeClosed
	}
	h.releaseAll(t)
	t.state.Status = StatusCancelled
	t.reason = reason
	t.refreshSnapshot()
	return nil
}

// Expire 释放所有已经超时的交易并返回其编号。
func (h *EscrowHold) Expire(now time.Time) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var overdue []string
	for id, t := range h.trades {
		if t.state.Status == StatusOpen &&
			!t.state.Deadline.IsZero() &&
			!t.state.Deadline.After(now) {
			overdue = append(overdue, id)
		}
	}
	sort.Strings(overdue)

	for _, id := range overdue {
		t := h.trades[id]
		// 与 Swap / Cancel 共用同一把锁，复查状态保证终态互斥。
		if t.state.Status != StatusOpen {
			continue
		}
		h.releaseAll(t)
		t.state.Status = StatusExpired
		t.refreshSnapshot()
	}
	return overdue
}

// Items 返回一方已托管的物品副本。
func (h *EscrowHold) Items(tradeID, playerID string) ([]ItemRef, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.trades[tradeID]
	if !ok {
		return nil, ErrUnknownTrade
	}
	side := t.party(playerID)
	if side < 0 {
		return nil, ErrNotParty
	}
	return append([]ItemRef(nil), t.deposits(side)...), nil
}

// State 返回交易当前状态。
func (h *EscrowHold) State(tradeID string) (TradeState, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.trades[tradeID]
	if !ok {
		return TradeState{}, ErrUnknownTrade
	}
	t.refreshSnapshot()
	return t.state, nil
}

// OpenTrades 返回仍在进行中的交易编号。
func (h *EscrowHold) OpenTrades() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	open := make([]string, 0, len(h.trades))
	for id, t := range h.trades {
		if t.state.Status == StatusOpen {
			open = append(open, id)
		}
	}
	sort.Strings(open)
	return open
}
