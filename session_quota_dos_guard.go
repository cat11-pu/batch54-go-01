package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrInvalidSession 表示登录会话请求参数非法。
	ErrInvalidSession = errors.New("invalid session request")
	// ErrQuotaExceeded 表示该用户的并发会话配额已经占满。
	ErrQuotaExceeded = errors.New("session quota exceeded")
	// ErrSlotNotFound 表示会话槽位不存在或已经失效。
	ErrSlotNotFound = errors.New("session slot not found")
	// ErrInvalidQuota 表示配额设置参数非法。
	ErrInvalidQuota = errors.New("invalid quota")
	// ErrCorruptSnapshot 表示快照数据无法解析或缺少必需字段。
	ErrCorruptSnapshot = errors.New("corrupt snapshot")
)

// SessionQuotaPolicy 是会话配额服务的静态策略。
type SessionQuotaPolicy struct {
	DefaultQuota int
	IdleTimeout  time.Duration
}

// SessionSlot 是一个在线登录会话占用的槽位。
type SessionSlot struct {
	ID       string
	UserID   string
	DeviceID string
	IssuedAt time.Time
	LastSeen time.Time
}

// SessionStats 是会话配额服务的累计统计。
type SessionStats struct {
	Acquired   int
	Released   int
	Reclaimed  int
	Heartbeats int
	Active     int
}

// SessionQuotaGuard 负责账号并发会话配额、登录幂等与残留会话收割。
type SessionQuotaGuard struct {
	cfg SessionQuotaPolicy
}

// NewSessionQuotaGuard 创建会话配额服务。
func NewSessionQuotaGuard(cfg SessionQuotaPolicy) *SessionQuotaGuard {
	return &SessionQuotaGuard{cfg: cfg}
}

// Acquire 为 userID 在 deviceID 上申请一个并发登录会话槽位。
func (g *SessionQuotaGuard) Acquire(userID, deviceID string) (SessionSlot, error) {
	return SessionSlot{}, errNotImplemented
}

// Release 释放一个在线会话槽位。
func (g *SessionQuotaGuard) Release(slot SessionSlot) error {
	return errNotImplemented
}

// Heartbeat 更新一个在线会话槽位的最近活跃时刻。
func (g *SessionQuotaGuard) Heartbeat(slot SessionSlot, now time.Time) error {
	return errNotImplemented
}

// Sweep 回收 now 时刻已经空闲超时的会话槽位，返回被回收的槽位 ID。
func (g *SessionQuotaGuard) Sweep(now time.Time) []string {
	return nil
}

// SetQuota 设置指定用户的并发会话配额。
func (g *SessionQuotaGuard) SetQuota(userID string, limit int) error {
	return errNotImplemented
}

// Quota 查询指定用户生效中的并发会话配额。
func (g *SessionQuotaGuard) Quota(userID string) (int, bool) {
	return 0, false
}

// Used 返回指定用户当前占用的会话槽位数量。
func (g *SessionQuotaGuard) Used(userID string) int {
	return 0
}

// List 返回指定用户当前在线的会话槽位。
func (g *SessionQuotaGuard) List(userID string) []SessionSlot {
	return nil
}

// Snapshot 导出可恢复的状态快照。
func (g *SessionQuotaGuard) Snapshot() ([]byte, error) {
	return nil, errNotImplemented
}

// Restore 从快照恢复状态。
func (g *SessionQuotaGuard) Restore(data []byte) error {
	return errNotImplemented
}

// Stats 返回累计统计。
func (g *SessionQuotaGuard) Stats() SessionStats {
	return SessionStats{}
}
