package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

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

func (s HoldState) String() string { return "unknown" }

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

// AmountGuard 持有账户额度、预占凭据与统计计数。
type AmountGuard struct {
	cfg AmountPolicy
}

func NewAmountGuard(cfg AmountPolicy) *AmountGuard { return &AmountGuard{cfg: cfg} }

func (g *AmountGuard) Reserve(account string, amount int64, quota int64) (AmountHold, error) {
	return AmountHold{}, errNotImplemented
}

func (g *AmountGuard) Commit(hold AmountHold, actual int64) error { return errNotImplemented }

func (g *AmountGuard) Refund(hold AmountHold, amount int64) error { return errNotImplemented }

func (g *AmountGuard) Cancel(hold AmountHold) error { return errNotImplemented }

func (g *AmountGuard) Available(account string) int64 { return 0 }

func (g *AmountGuard) Inspect(holdID string) (AmountHold, bool) { return AmountHold{}, false }

func (g *AmountGuard) Snapshot() ([]byte, error) { return nil, errNotImplemented }

func (g *AmountGuard) Restore(data []byte) error { return errNotImplemented }

func (g *AmountGuard) Stats() AmountStats { return AmountStats{} }
