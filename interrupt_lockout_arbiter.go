package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidCast        = errors.New("invalid cast")
	ErrCastExists         = errors.New("cast already exists")
	ErrCastNotFound       = errors.New("cast not found")
	ErrCastEnded          = errors.New("cast already ended")
	ErrAlreadyInterrupted = errors.New("cast already interrupted")
	ErrInvalidWindow      = errors.New("invalid immunity window")
	ErrInvalidKind        = errors.New("invalid interrupt kind")
)

// InterruptKind 表示打断类型。
type InterruptKind string

const (
	KindHard InterruptKind = "hard"
	KindSoft InterruptKind = "soft"
)

// LockoutConfig 描述打断裁决的时长参数。
type LockoutConfig struct {
	HardLockout time.Duration
	SoftShorten time.Duration
	Now         func() time.Time
}

// InterruptResult 描述一次打断裁决的结果。
type InterruptResult struct {
	CastID    string
	SourceID  string
	Kind      InterruptKind
	Applied   bool
	Immune    bool
	Lockout   time.Duration
	Remaining time.Duration
}

// Expiry 描述一条到期的封锁或免疫。
type Expiry struct {
	Kind     string
	TargetID string
	School   string
	At       time.Time
}

// CastRecord 描述一次施法的最终记录。
type CastRecord struct {
	CastID      string
	CasterID    string
	School      string
	Interrupted bool
	SourceID    string
	Kind        InterruptKind
	Ended       bool
}

// CastLockout 裁决同一战斗帧内多个来源的打断请求。
type CastLockout struct {
	cfg LockoutConfig
}

func NewCastLockout(cfg LockoutConfig) *CastLockout {
	return &CastLockout{cfg: cfg}
}

func (l *CastLockout) Begin(castID, casterID, school string, endsAt time.Time) error {
	return errNotImplemented
}

func (l *CastLockout) SetResilient(castID string) error {
	return errNotImplemented
}

func (l *CastLockout) Interrupt(castID, sourceID string, kind InterruptKind) (InterruptResult, error) {
	return InterruptResult{}, errNotImplemented
}

func (l *CastLockout) Immune(casterID, school string, until time.Time) error {
	return errNotImplemented
}

func (l *CastLockout) IsImmune(casterID, school string, at time.Time) (bool, error) {
	return false, errNotImplemented
}

func (l *CastLockout) Locked(casterID, school string) (bool, time.Time) {
	return false, time.Time{}
}

func (l *CastLockout) Tick(now time.Time) []Expiry {
	return nil
}

func (l *CastLockout) Record(castID string) (CastRecord, bool) {
	return CastRecord{}, false
}

func (l *CastLockout) Remaining(castID string, now time.Time) (time.Duration, error) {
	return 0, errNotImplemented
}

func (l *CastLockout) Cancel(castID string) error {
	return errNotImplemented
}

func (l *CastLockout) Active(now time.Time) []string {
	return nil
}
