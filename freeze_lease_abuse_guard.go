package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrInvalidLease 表示租约请求参数非法。
	ErrInvalidLease = errors.New("invalid lease request")
	// ErrFrozen 表示文件系统已被其他持有者冻结。
	ErrFrozen = errors.New("filesystem already frozen")
	// ErrLeaseNotFound 表示租约不存在或与持有中的租约不匹配。
	ErrLeaseNotFound = errors.New("lease not found")
	// ErrLeaseLimit 表示续租次数或持有时间已经超过策略上限。
	ErrLeaseLimit = errors.New("lease limit exceeded")
	// ErrCorruptSnapshot 表示快照数据无法解析或缺少必需字段。
	ErrCorruptSnapshot = errors.New("corrupt snapshot")
)

// FreezePolicy 是冻结租约服务的静态策略。
type FreezePolicy struct {
	MaxRenewals int
	MaxHold     time.Duration
}

// FreezeLease 是一次文件系统冻结租约。
type FreezeLease struct {
	ID        string
	Owner     string
	TTL       time.Duration
	IssuedAt  time.Time
	ExpiresAt time.Time
	Renewals  int
}

// Ticket 是写者排队等待放行的凭据。
type Ticket struct {
	ID    string
	Owner string
}

// FreezeStats 是冻结租约服务的累计统计。
type FreezeStats struct {
	Acquired  int
	Released  int
	Renewed   int
	Reclaimed int
	Queued    int
}

// FreezeLeaseGuard 负责冻结租约的互斥、续租上限与写者排队放行。
type FreezeLeaseGuard struct {
	cfg FreezePolicy
}

// NewFreezeLeaseGuard 创建冻结租约服务。
func NewFreezeLeaseGuard(cfg FreezePolicy) *FreezeLeaseGuard {
	return &FreezeLeaseGuard{cfg: cfg}
}

// Acquire 为 owner 申请一个时长为 ttl 的冻结租约。
func (g *FreezeLeaseGuard) Acquire(owner string, ttl time.Duration) (FreezeLease, error) {
	return FreezeLease{}, errNotImplemented
}

// Renew 续租一个仍然持有中的租约。
func (g *FreezeLeaseGuard) Renew(lease FreezeLease) (FreezeLease, error) {
	return FreezeLease{}, errNotImplemented
}

// Release 释放一个仍然持有中的租约。
func (g *FreezeLeaseGuard) Release(lease FreezeLease) error {
	return errNotImplemented
}

// WriterTicket 让写者进入等待队列并取得凭据。
func (g *FreezeLeaseGuard) WriterTicket(owner string) (Ticket, error) {
	return Ticket{}, errNotImplemented
}

// Granted 报告凭据对应的写者是否已经获得放行。
func (g *FreezeLeaseGuard) Granted(t Ticket) bool {
	return false
}

// Pending 返回仍在等待放行的写者数量。
func (g *FreezeLeaseGuard) Pending() int {
	return 0
}

// Holder 返回当前冻结租约的持有者。
func (g *FreezeLeaseGuard) Holder() (string, bool) {
	return "", false
}

// Sweep 回收 now 时刻已经超时或超过持有上限的租约，返回被回收的持有者。
func (g *FreezeLeaseGuard) Sweep(now time.Time) []string {
	return nil
}

// Snapshot 导出可恢复的状态快照。
func (g *FreezeLeaseGuard) Snapshot() ([]byte, error) {
	return nil, errNotImplemented
}

// Restore 从快照恢复状态。
func (g *FreezeLeaseGuard) Restore(data []byte) error {
	return errNotImplemented
}

// Stats 返回累计统计。
func (g *FreezeLeaseGuard) Stats() FreezeStats {
	return FreezeStats{}
}
