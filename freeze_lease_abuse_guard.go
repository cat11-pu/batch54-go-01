package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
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
	mu  sync.Mutex
	cfg FreezePolicy

	lease          *FreezeLease
	reclaimPending bool

	queue   []Ticket
	tickets map[string]Ticket
	granted map[string]bool

	leaseSeq  uint64
	ticketSeq uint64

	stats FreezeStats
}

// NewFreezeLeaseGuard 创建冻结租约服务。
func NewFreezeLeaseGuard(cfg FreezePolicy) *FreezeLeaseGuard {
	return &FreezeLeaseGuard{
		cfg:     cfg,
		tickets: make(map[string]Ticket),
		granted: make(map[string]bool),
	}
}

// Acquire 为 owner 申请一个时长为 ttl 的冻结租约。
func (g *FreezeLeaseGuard) Acquire(owner string, ttl time.Duration) (FreezeLease, error) {
	if owner == "" || ttl <= 0 {
		return FreezeLease{}, ErrInvalidLease
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lease != nil {
		return FreezeLease{}, ErrFrozen
	}
	now := time.Now()
	g.leaseSeq++
	lease := FreezeLease{
		ID:        fmt.Sprintf("lease-%d", g.leaseSeq),
		Owner:     owner,
		TTL:       ttl,
		IssuedAt:  now,
		ExpiresAt: now.Add(ttl),
		Renewals:  0,
	}
	g.lease = &lease
	g.reclaimPending = false
	g.stats.Acquired++
	return lease, nil
}

// Renew 续租一个仍然持有中的租约。
func (g *FreezeLeaseGuard) Renew(lease FreezeLease) (FreezeLease, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lease == nil || g.lease.ID != lease.ID || g.lease.Owner != lease.Owner {
		return FreezeLease{}, ErrLeaseNotFound
	}
	now := time.Now()
	if g.lease.Renewals >= g.cfg.MaxRenewals || now.Sub(g.lease.IssuedAt) > g.cfg.MaxHold {
		g.reclaimPending = true
		return FreezeLease{}, ErrLeaseLimit
	}
	g.lease.Renewals++
	expiresAt := now.Add(g.lease.TTL)
	if !expiresAt.After(g.lease.ExpiresAt) {
		expiresAt = g.lease.ExpiresAt.Add(time.Nanosecond)
	}
	g.lease.ExpiresAt = expiresAt
	g.stats.Renewed++
	return *g.lease, nil
}

// Release 释放一个仍然持有中的租约。
func (g *FreezeLeaseGuard) Release(lease FreezeLease) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lease == nil || g.lease.ID != lease.ID || g.lease.Owner != lease.Owner {
		return ErrLeaseNotFound
	}
	g.lease = nil
	g.reclaimPending = false
	g.stats.Released++
	g.grantHeadLocked()
	return nil
}

// WriterTicket 让写者进入等待队列并取得凭据。
func (g *FreezeLeaseGuard) WriterTicket(owner string) (Ticket, error) {
	if owner == "" {
		return Ticket{}, ErrInvalidLease
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if t, ok := g.tickets[owner]; ok {
		return t, nil
	}
	g.ticketSeq++
	t := Ticket{ID: fmt.Sprintf("ticket-%d", g.ticketSeq), Owner: owner}
	g.tickets[owner] = t
	if g.lease == nil {
		g.granted[t.ID] = true
		return t, nil
	}
	g.queue = append(g.queue, t)
	g.stats.Queued++
	return t, nil
}

// Granted 报告凭据对应的写者是否已经获得放行。
func (g *FreezeLeaseGuard) Granted(t Ticket) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.granted[t.ID]
}

// Pending 返回仍在等待放行的写者数量。
func (g *FreezeLeaseGuard) Pending() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.queue)
}

// Holder 返回当前冻结租约的持有者。
func (g *FreezeLeaseGuard) Holder() (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lease == nil {
		return "", false
	}
	return g.lease.Owner, true
}

// Sweep 回收 now 时刻已经超时或超过持有上限的租约，返回被回收的持有者。
func (g *FreezeLeaseGuard) Sweep(now time.Time) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.lease == nil {
		return nil
	}
	expired := !now.Before(g.lease.ExpiresAt)
	overHold := now.Sub(g.lease.IssuedAt) > g.cfg.MaxHold
	if !expired && !overHold && !g.reclaimPending {
		return nil
	}
	owner := g.lease.Owner
	g.lease = nil
	g.reclaimPending = false
	g.stats.Reclaimed++
	g.grantHeadLocked()
	return []string{owner}
}

// grantHeadLocked 只放行队首写者，调用时必须持有锁。
func (g *FreezeLeaseGuard) grantHeadLocked() {
	if len(g.queue) == 0 {
		return
	}
	head := g.queue[0]
	g.queue = g.queue[1:]
	g.granted[head.ID] = true
}

type snapshotState struct {
	Lease          *FreezeLease      `json:"lease"`
	ReclaimPending bool              `json:"reclaimPending"`
	Queue          []Ticket          `json:"queue"`
	Tickets        map[string]Ticket `json:"tickets"`
	Granted        []string          `json:"granted"`
	Stats          *FreezeStats      `json:"stats"`
	LeaseSeq       *uint64           `json:"leaseSeq"`
	TicketSeq      *uint64           `json:"ticketSeq"`
}

// Snapshot 导出可恢复的状态快照。
func (g *FreezeLeaseGuard) Snapshot() ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	state := snapshotState{
		ReclaimPending: g.reclaimPending,
		Queue:          append([]Ticket(nil), g.queue...),
		Tickets:        make(map[string]Ticket, len(g.tickets)),
		Granted:        make([]string, 0, len(g.granted)),
		Stats:          &FreezeStats{},
		LeaseSeq:       new(uint64),
		TicketSeq:      new(uint64),
	}
	if g.lease != nil {
		lease := *g.lease
		state.Lease = &lease
	}
	for owner, t := range g.tickets {
		state.Tickets[owner] = t
	}
	for id := range g.granted {
		state.Granted = append(state.Granted, id)
	}
	*state.Stats = g.stats
	*state.LeaseSeq = g.leaseSeq
	*state.TicketSeq = g.ticketSeq
	return json.Marshal(state)
}

// Restore 从快照恢复状态。
func (g *FreezeLeaseGuard) Restore(data []byte) error {
	var state snapshotState
	if err := json.Unmarshal(data, &state); err != nil {
		return ErrCorruptSnapshot
	}
	if state.Stats == nil || state.LeaseSeq == nil || state.TicketSeq == nil ||
		state.Queue == nil || state.Tickets == nil || state.Granted == nil {
		return ErrCorruptSnapshot
	}
	if state.Lease != nil && (state.Lease.ID == "" || state.Lease.Owner == "") {
		return ErrCorruptSnapshot
	}
	tickets := make(map[string]Ticket, len(state.Tickets))
	for owner, t := range state.Tickets {
		if owner == "" || t.ID == "" {
			return ErrCorruptSnapshot
		}
		tickets[owner] = t
	}
	granted := make(map[string]bool, len(state.Granted))
	for _, id := range state.Granted {
		if id == "" {
			return ErrCorruptSnapshot
		}
		granted[id] = true
	}
	for _, t := range state.Queue {
		if t.ID == "" {
			return ErrCorruptSnapshot
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if state.Lease != nil {
		lease := *state.Lease
		g.lease = &lease
	} else {
		g.lease = nil
	}
	g.reclaimPending = state.ReclaimPending
	g.queue = append([]Ticket(nil), state.Queue...)
	g.tickets = tickets
	g.granted = granted
	g.stats = *state.Stats
	g.leaseSeq = *state.LeaseSeq
	g.ticketSeq = *state.TicketSeq
	return nil
}

// Stats 返回累计统计。
func (g *FreezeLeaseGuard) Stats() FreezeStats {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stats
}
