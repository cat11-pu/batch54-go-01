package task

import (
	"errors"
	"sync"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidEvent   = errors.New("invalid event")
	ErrOutOfWindow    = errors.New("event outside reorder window")
	ErrSubjectUnknown = errors.New("unknown subject")
)

// Level 是审计风险级别。
type Level string

const (
	LevelNone   Level = "none"
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

// 事件种类。
const (
	KindSessionCreated = "session_created"
	KindLogin          = "login"
	KindRotate         = "rotate"
	KindSetCookie      = "set_cookie"
	KindRequest        = "request"
)

// 发现种类。
const (
	FindingLoginIDEqual    = "login_id_equal"
	FindingSIDAdopted      = "client_sid_adopted"
	FindingDomainWidened   = "domain_widened"
	FindingMissingSecure   = "missing_secure"
	FindingMissingHTTPOnly = "missing_httponly"
	FindingRotationMissing = "rotation_missing"
	FindingStaleSession    = "stale_session_open"
)

// CookieAttrs 是需要审计的 Cookie 属性。
type CookieAttrs struct {
	Name     string
	Value    string
	Domain   string
	Path     string
	Secure   bool
	HTTPOnly bool
}

// Event 是会话事件流中的一条事件。
type Event struct {
	Kind    string
	Subject string
	Session string
	SID     string
	PrevID  string
	Cookie  CookieAttrs
	Seq     int
	At      time.Time
}

// Finding 是一条会话安全发现。
type Finding struct {
	Kind    string
	Subject string
	Session string
	Detail  string
}

// Report 是一个 subject 的审计结论。
type Report struct {
	Subject  string
	Level    Level
	Findings []Finding
	Events   int
}

// TraceConfig 控制事件保留上限与乱序容忍窗口。
type TraceConfig struct {
	MaxEvents     int
	ReorderWindow time.Duration
}

// SessionTrace 按 subject 聚合会话事件并给出审计结论。
type SessionTrace struct {
	cfg    TraceConfig
	events []Event
	seq    int
	mu     *sync.Mutex

	Subject string
}

// NewSessionTrace 创建会话事件审计器。
func NewSessionTrace(cfg TraceConfig) *SessionTrace { return &SessionTrace{cfg: cfg} }

// Ingest 写入一条会话事件。
func (t *SessionTrace) Ingest(ev Event) error { return errNotImplemented }

// Audit 返回 subject 的事件快照与审计报告。
func (t *SessionTrace) Audit(subject string) (SessionTrace, Report, error) {
	return SessionTrace{}, Report{}, errNotImplemented
}

// AdoptionCheck 判断会话是否采用了客户端预置的 SID。
func (t *SessionTrace) AdoptionCheck(session string) (bool, error) {
	return false, errNotImplemented
}

// RotationCheck 判断会话标识在登录或轮换后是否已变化。
func (t *SessionTrace) RotationCheck(session string) (bool, error) {
	return false, errNotImplemented
}

// CookieScopeCheck 返回会话 Cookie 的作用域类发现。
func (t *SessionTrace) CookieScopeCheck(session string) ([]Finding, error) {
	return nil, errNotImplemented
}

// Score 按发现集合给出风险级别。
func (t *SessionTrace) Score(report Report) Level { return "" }

// Events 返回 subject 的事件副本，按时间升序。
func (t *SessionTrace) Events(subject string) []Event { return nil }

// EventCount 返回当前保存的事件总数。
func (t *SessionTrace) EventCount() int { return 0 }

// Count 返回当前保存的事件总数。
func (t *SessionTrace) Count() int { return 0 }

// Subjects 返回出现过的 subject，升序。
func (t *SessionTrace) Subjects() []string { return nil }

// Reset 清空全部事件与索引。
func (t *SessionTrace) Reset() {}

// Replay 幂等重放一批事件。
func (t *SessionTrace) Replay(events []Event) error { return errNotImplemented }
