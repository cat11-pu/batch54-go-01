package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrUnknownToken   = errors.New("unknown token")
	ErrTokenConsumed  = errors.New("token already consumed")
	ErrSessionUnknown = errors.New("unknown session")
	ErrTooManyPending = errors.New("too many pending tokens")
)

// Verdict 是令牌校验的裁决结果。
type Verdict string

const (
	VerdictOK                 Verdict = "ok"
	VerdictReused             Verdict = "reused"
	VerdictInvalid            Verdict = "invalid"
	VerdictExpired            Verdict = "expired"
	VerdictActionMismatch     Verdict = "action_mismatch"
	VerdictSessionMismatch    Verdict = "session_mismatch"
	VerdictSessionInvalidated Verdict = "session_invalidated"
)

// SessionState 描述会话令牌族的状态。
type SessionState string

const (
	SessionActive      SessionState = "active"
	SessionInvalidated SessionState = "invalidated"
)

// Token 是一次签发返回的令牌记录。
type Token struct {
	Raw       string
	Session   string
	Action    string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// LedgerConfig 控制令牌有效期、宽限期、墓碑期与会话容量。
type LedgerConfig struct {
	TTL          time.Duration
	Grace        time.Duration
	TombstoneTTL time.Duration
	MaxPending   int
	Now          func() time.Time
}

// LedgerStats 是账本的聚合计数。
type LedgerStats struct {
	Sessions   int
	Pending    int
	Consumed   int
	Tombstones int
}

// ReuseLedger 按会话签发、校验与吊销一次性令牌。
type ReuseLedger struct {
	cfg LedgerConfig
}

// NewReuseLedger 创建令牌账本。
func NewReuseLedger(cfg LedgerConfig) *ReuseLedger { return &ReuseLedger{cfg: cfg} }

// Issue 为会话的指定动作签发一次性令牌。
func (l *ReuseLedger) Issue(session, action string) (Token, error) {
	return Token{}, errNotImplemented
}

// Verify 校验并消费令牌。
func (l *ReuseLedger) Verify(session, action, token string) (Verdict, error) {
	return "", errNotImplemented
}

// Consume 按令牌值直接消费。
func (l *ReuseLedger) Consume(token string) error { return errNotImplemented }

// OnReuse 吊销会话全部在途令牌并返回失效条数。
func (l *ReuseLedger) OnReuse(session string) (int, error) { return 0, errNotImplemented }

// Rotate 切换会话令牌代际。
func (l *ReuseLedger) Rotate(session string) error { return errNotImplemented }

// GC 清理超过墓碑期的记录并返回清理条数。
func (l *ReuseLedger) GC(now time.Time) int { return 0 }

// Pending 返回会话当前在途令牌数。
func (l *ReuseLedger) Pending(session string) int { return 0 }

// HashToken 返回令牌值的 SHA-256 十六进制摘要。
func (l *ReuseLedger) HashToken(raw string) string { return "" }

// Tombstones 返回墓碑记录数。
func (l *ReuseLedger) Tombstones() int { return 0 }

// Stats 返回账本聚合计数。
func (l *ReuseLedger) Stats() LedgerStats { return LedgerStats{} }

// SessionStatus 返回会话令牌族状态。
func (l *ReuseLedger) SessionStatus(session string) SessionState { return "" }
