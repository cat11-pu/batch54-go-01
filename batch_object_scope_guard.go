package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidEntry   = errors.New("invalid index entry")
	ErrDuplicateEntry = errors.New("duplicate index entry")
	ErrEmptyBatch     = errors.New("empty batch")
	ErrBatchTooLarge  = errors.New("batch too large")
	ErrInvalidID      = errors.New("invalid object id")
)

const (
	BatchCapacity  = 200
	SweepThreshold = 20
	EnumWindowSpan = 10 * time.Minute
)

// Subject 是一次批量读取的调用主体。
type Subject struct {
	ID     string
	Tenant string
}

func (s Subject) Key() string { return "" }

// Entry 是归属索引里的一条对象记录。
type Entry struct {
	Tenant string
	ID     string
	Owner  string
}

// ObjectGrant 是单个对象的裁决结果。
type ObjectGrant struct {
	ID      string
	Tenant  string
	Allowed bool
	Reason  string
}

func (g ObjectGrant) Visible() bool { return false }

// Response 是对外返回的一条批量响应。
type Response struct {
	ID     string
	Status int
	Error  string
}

func (r Response) Equal(other Response) bool { return false }

// Signal 是枚举探测信号。
type Signal int

const (
	SignalNormal Signal = iota
	SignalSequentialSweep
)

func (s Signal) String() string { return "normal" }

// EnumWindow 是单个主体的枚举窗口视图。
type EnumWindow struct {
	Subject string
	Count   int
}

// Stats 是计数器快照。
type Stats struct {
	Batches int
	Allowed int
	Denied  int
	Uniform int
}

// Guard 持有归属索引快照与各主体的枚举窗口。
type Guard struct{}

func NewGuard() *Guard { return &Guard{} }

func (g *Guard) LoadIndex(entries []Entry) error { return errNotImplemented }

func (g *Guard) Authorize(subject Subject, ids []string) ([]ObjectGrant, error) {
	return nil, errNotImplemented
}

func (g *Guard) DecideOne(subject Subject, id string) (ObjectGrant, error) {
	return ObjectGrant{}, errNotImplemented
}

func (g *Guard) Uniformize(grants []ObjectGrant) []Response { return nil }

func (g *Guard) Observe(subject Subject, ids []string) (Signal, error) {
	return SignalNormal, errNotImplemented
}

func (g *Guard) Window(subject Subject) EnumWindow { return EnumWindow{} }

func (g *Guard) Snapshot() Stats { return Stats{} }

func (g *Guard) ResetWindows() {}

func (g *Guard) BatchLimit() int { return 0 }
