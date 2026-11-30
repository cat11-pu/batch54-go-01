package task

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync"
)

var (
	ErrBadAmount       = errors.New("bad amount")
	ErrQuotaExceeded   = errors.New("quota exceeded")
	ErrAmountOverflow  = errors.New("amount overflow")
	ErrTooManyHolds    = errors.New("too many open holds")
	ErrUnknownHold     = errors.New("unknown hold")
	ErrHoldState       = errors.New("hold state conflict")
	ErrRefundExceeded  = errors.New("refund exceeds committed")
	ErrDuplicateRefund = errors.New("duplicate refund")
	ErrCorruptSnapshot = errors.New("corrupt snapshot")
)

// AmountPolicy 是账户额度的默认策略。
type AmountPolicy struct {
	DefaultQuota int64
	MaxOpenHolds int
}

// HoldState 是预占凭据的生命周期状态。
type HoldState int

const (
	HoldOpen HoldState = iota
	HoldCommitted
	HoldRefunded
	HoldCancelled
)

func (s HoldState) String() string {
	switch s {
	case HoldOpen:
		return "open"
	case HoldCommitted:
		return "committed"
	case HoldRefunded:
		return "refunded"
	case HoldCancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

// AmountHold 是一笔预占凭据。
type AmountHold struct {
	ID        string
	Account   string
	Amount    int64
	Committed int64
	Refunded  int64
	State     HoldState
}

// AmountStats 是账户账本的累计统计。
type AmountStats struct {
	Accounts  int
	OpenHolds int
	Reserved  int64
	Committed int64
	Refunded  int64
	Rejected  int64
}

type accountLedger struct {
	quota     int64
	used      int64
	openHolds int
}

// AmountGuard 持有账户额度、预占凭据与统计计数。
type AmountGuard struct {
	mu       sync.Mutex
	cfg      AmountPolicy
	accounts map[string]*accountLedger
	holds    map[string]AmountHold
	unbacked map[string]bool
	stats    AmountStats
	nextID   uint64
}

func NewAmountGuard(cfg AmountPolicy) *AmountGuard {
	return &AmountGuard{
		cfg:      cfg,
		accounts: make(map[string]*accountLedger),
		holds:    make(map[string]AmountHold),
		unbacked: make(map[string]bool),
	}
}

func (g *AmountGuard) Reserve(account string, amount int64, quota int64) (AmountHold, error) {
	if amount < 0 {
		return AmountHold{}, ErrBadAmount
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	g.ensureStateLocked()

	ledger, ok := g.accounts[account]
	if !ok {
		effectiveQuota := quota
		if effectiveQuota <= 0 {
			effectiveQuota = g.cfg.DefaultQuota
		}
		if effectiveQuota < 0 {
			effectiveQuota = 0
		}
		ledger = &accountLedger{quota: effectiveQuota}
		g.accounts[account] = ledger
		g.stats.Accounts++
	}

	if ledger.used > math.MaxInt64-amount {
		g.rejectReserveLocked()
		return AmountHold{}, ErrAmountOverflow
	}
	if g.cfg.MaxOpenHolds > 0 && ledger.openHolds >= g.cfg.MaxOpenHolds {
		g.rejectReserveLocked()
		return AmountHold{}, ErrTooManyHolds
	}
	if amount > ledger.quota-ledger.used {
		g.rejectReserveLocked()
		return AmountHold{}, ErrQuotaExceeded
	}

	hold := AmountHold{
		ID:      g.newHoldIDLocked(),
		Account: account,
		Amount:  amount,
		State:   HoldOpen,
	}

	ledger.used += amount
	ledger.openHolds++
	g.holds[hold.ID] = hold
	g.stats.OpenHolds++
	g.stats.Reserved = saturatingAdd(g.stats.Reserved, amount)
	return hold, nil
}

func (g *AmountGuard) Commit(hold AmountHold, actual int64) error {
	if actual < 0 {
		return ErrBadAmount
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	stored, ok := g.holds[hold.ID]
	if !ok {
		return ErrUnknownHold
	}
	if stored.State != HoldOpen {
		return ErrHoldState
	}
	if actual > stored.Amount {
		return ErrBadAmount
	}

	ledger, ok := g.accounts[stored.Account]
	if !ok {
		return ErrUnknownHold
	}
	unused := stored.Amount - actual
	if g.unbacked[stored.ID] {
		if ledger.used > math.MaxInt64-actual {
			return ErrAmountOverflow
		}
		ledger.used += actual
	} else {
		if ledger.used < unused {
			return ErrAmountOverflow
		}
		ledger.used -= unused
	}

	delete(g.unbacked, stored.ID)
	ledger.openHolds--
	stored.Committed = actual
	stored.State = HoldCommitted
	g.holds[stored.ID] = stored
	g.stats.OpenHolds--
	g.stats.Committed = saturatingAdd(g.stats.Committed, actual)
	return nil
}

func (g *AmountGuard) Refund(hold AmountHold, amount int64) error {
	if amount < 0 {
		return ErrBadAmount
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	stored, ok := g.holds[hold.ID]
	if !ok {
		return ErrUnknownHold
	}
	if stored.State == HoldRefunded {
		return ErrDuplicateRefund
	}
	if stored.State != HoldCommitted {
		return ErrHoldState
	}
	remaining := stored.Committed - stored.Refunded
	if amount > remaining {
		return ErrRefundExceeded
	}

	ledger, ok := g.accounts[stored.Account]
	if !ok {
		return ErrUnknownHold
	}
	if ledger.used < amount {
		return ErrAmountOverflow
	}

	ledger.used -= amount
	stored.Refunded += amount
	if stored.Refunded == stored.Committed {
		stored.State = HoldRefunded
	}
	g.holds[stored.ID] = stored
	g.stats.Refunded = saturatingAdd(g.stats.Refunded, amount)
	return nil
}

func (g *AmountGuard) Cancel(hold AmountHold) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	stored, ok := g.holds[hold.ID]
	if !ok {
		return ErrUnknownHold
	}
	if stored.State != HoldOpen {
		return ErrHoldState
	}

	ledger, ok := g.accounts[stored.Account]
	if !ok {
		return ErrUnknownHold
	}
	if _, unbacked := g.unbacked[stored.ID]; !unbacked {
		if ledger.used < stored.Amount {
			return ErrAmountOverflow
		}
		ledger.used -= stored.Amount
	}

	delete(g.unbacked, stored.ID)
	ledger.openHolds--
	stored.State = HoldCancelled
	g.holds[stored.ID] = stored
	g.stats.OpenHolds--
	return nil
}

func (g *AmountGuard) Available(account string) int64 {
	g.mu.Lock()
	defer g.mu.Unlock()

	ledger, ok := g.accounts[account]
	if !ok || ledger.used < 0 || ledger.used > ledger.quota {
		return 0
	}
	return ledger.quota - ledger.used
}

func (g *AmountGuard) Inspect(holdID string) (AmountHold, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	hold, ok := g.holds[holdID]
	return hold, ok
}

func (g *AmountGuard) Stats() AmountStats {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stats
}

type accountSnapshot struct {
	Quota int64 `json:"quota"`
	Used  int64 `json:"used"`
}

type guardSnapshot struct {
	Version  int                        `json:"version"`
	NextID   *uint64                    `json:"next_id"`
	Accounts map[string]accountSnapshot `json:"accounts"`
	Holds    map[string]AmountHold      `json:"holds"`
	Stats    *AmountStats               `json:"stats"`
	Config   *AmountPolicy              `json:"config"`
}

func (g *AmountGuard) Snapshot() ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	accounts := make(map[string]accountSnapshot, len(g.accounts))
	settledUsed := make(map[string]int64, len(g.accounts))
	for _, hold := range g.holds {
		if hold.State != HoldCommitted && hold.State != HoldRefunded {
			continue
		}
		used, ok := checkedAdd(settledUsed[hold.Account], hold.Committed-hold.Refunded)
		if !ok {
			return nil, ErrAmountOverflow
		}
		settledUsed[hold.Account] = used
	}
	for name, ledger := range g.accounts {
		accounts[name] = accountSnapshot{Quota: ledger.quota, Used: settledUsed[name]}
	}
	holds := make(map[string]AmountHold, len(g.holds))
	for id, hold := range g.holds {
		holds[id] = hold
	}
	nextID := g.nextID
	stats := g.stats
	cfg := g.cfg

	return json.Marshal(guardSnapshot{
		Version:  1,
		NextID:   &nextID,
		Accounts: accounts,
		Holds:    holds,
		Stats:    &stats,
		Config:   &cfg,
	})
}

func (g *AmountGuard) Restore(data []byte) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return ErrCorruptSnapshot
	}

	var snap guardSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return ErrCorruptSnapshot
	}
	if snap.Version != 1 || snap.NextID == nil || snap.Stats == nil || snap.Config == nil ||
		snap.Accounts == nil || snap.Holds == nil {
		return ErrCorruptSnapshot
	}
	if snap.Stats.Accounts < 0 || snap.Stats.OpenHolds < 0 || snap.Stats.Reserved < 0 ||
		snap.Stats.Committed < 0 || snap.Stats.Refunded < 0 || snap.Stats.Rejected < 0 {
		return ErrCorruptSnapshot
	}

	accounts := make(map[string]*accountLedger, len(snap.Accounts))
	for name, ac := range snap.Accounts {
		if ac.Quota < 0 || ac.Used < 0 || ac.Used > ac.Quota {
			return ErrCorruptSnapshot
		}
		accounts[name] = &accountLedger{quota: ac.Quota, used: ac.Used}
	}

	holds := make(map[string]AmountHold, len(snap.Holds))
	expectedUsed := make(map[string]int64, len(accounts))
	openByAccount := make(map[string]int, len(accounts))
	unbacked := make(map[string]bool)
	openHolds := 0
	var totalReserved, totalCommitted, totalRefunded int64

	for id, hold := range snap.Holds {
		if id == "" || hold.ID != id {
			return ErrCorruptSnapshot
		}
		if _, ok := accounts[hold.Account]; !ok {
			return ErrCorruptSnapshot
		}
		if hold.Amount < 0 || hold.Committed < 0 || hold.Refunded < 0 {
			return ErrCorruptSnapshot
		}

		var used int64
		switch hold.State {
		case HoldOpen:
			if hold.Committed != 0 || hold.Refunded != 0 {
				return ErrCorruptSnapshot
			}
			openByAccount[hold.Account]++
			unbacked[id] = true
			openHolds++
		case HoldCommitted:
			if hold.Committed > hold.Amount || hold.Refunded > hold.Committed {
				return ErrCorruptSnapshot
			}
			used = hold.Committed - hold.Refunded
		case HoldRefunded:
			if hold.Committed > hold.Amount || hold.Refunded != hold.Committed {
				return ErrCorruptSnapshot
			}
		case HoldCancelled:
			if hold.Committed != 0 || hold.Refunded != 0 {
				return ErrCorruptSnapshot
			}
		default:
			return ErrCorruptSnapshot
		}

		var ok bool
		expectedUsed[hold.Account], ok = checkedAdd(expectedUsed[hold.Account], used)
		if !ok {
			return ErrCorruptSnapshot
		}
		holds[id] = hold
		totalReserved = saturatingAdd(totalReserved, hold.Amount)
		totalCommitted = saturatingAdd(totalCommitted, hold.Committed)
		totalRefunded = saturatingAdd(totalRefunded, hold.Refunded)
	}

	for name, ledger := range accounts {
		if expectedUsed[name] != ledger.used {
			return ErrCorruptSnapshot
		}
		ledger.openHolds = openByAccount[name]
	}
	if snap.Stats.Accounts != len(accounts) ||
		snap.Stats.OpenHolds != openHolds ||
		snap.Stats.Reserved != totalReserved ||
		snap.Stats.Committed != totalCommitted ||
		snap.Stats.Refunded != totalRefunded {
		return ErrCorruptSnapshot
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	g.cfg = *snap.Config
	g.accounts = accounts
	g.holds = holds
	g.unbacked = unbacked
	g.stats = *snap.Stats
	g.nextID = *snap.NextID
	return nil
}

func (g *AmountGuard) ensureStateLocked() {
	if g.accounts == nil {
		g.accounts = make(map[string]*accountLedger)
	}
	if g.holds == nil {
		g.holds = make(map[string]AmountHold)
	}
	if g.unbacked == nil {
		g.unbacked = make(map[string]bool)
	}
}

func (g *AmountGuard) rejectReserveLocked() {
	if g.stats.Rejected < math.MaxInt64 {
		g.stats.Rejected++
	}
}

func (g *AmountGuard) newHoldIDLocked() string {
	for {
		g.nextID++
		id := fmt.Sprintf("hold-%d", g.nextID)
		if _, exists := g.holds[id]; !exists {
			return id
		}
	}
}

func checkedAdd(left, right int64) (int64, bool) {
	if right < 0 || left > math.MaxInt64-right {
		return 0, false
	}
	return left + right, true
}

func saturatingAdd(total, amount int64) int64 {
	if amount <= 0 {
		return total
	}
	if total > math.MaxInt64-amount {
		return math.MaxInt64
	}
	return total + amount
}
