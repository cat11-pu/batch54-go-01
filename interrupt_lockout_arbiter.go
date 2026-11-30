package task

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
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

type castState struct {
	castID      string
	casterID    string
	school      string
	endsAt      time.Time
	resilient   bool
	interrupted bool
	ended       bool
	sourceID    string
	kind        InterruptKind
}

type lockoutKey struct {
	casterID string
	school   string
}

// CastLockout 裁决同一战斗帧内多个来源的打断请求。
type CastLockout struct {
	mu       sync.Mutex
	cfg      LockoutConfig
	casts    map[string]*castState
	lockouts map[lockoutKey]time.Time
	immunes  map[lockoutKey]time.Time
}

func NewCastLockout(cfg LockoutConfig) *CastLockout {
	return &CastLockout{
		cfg:      cfg,
		casts:    make(map[string]*castState),
		lockouts: make(map[lockoutKey]time.Time),
		immunes:  make(map[lockoutKey]time.Time),
	}
}

func (l *CastLockout) now() time.Time {
	if l.cfg.Now != nil {
		return l.cfg.Now()
	}
	return time.Now()
}

func (l *CastLockout) Begin(castID, casterID, school string, endsAt time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, exists := l.casts[castID]; exists {
		return ErrCastExists
	}
	if casterID == "" || school == "" || !endsAt.After(l.now()) {
		return ErrInvalidCast
	}

	l.casts[castID] = &castState{
		castID:   castID,
		casterID: casterID,
		school:   school,
		endsAt:   endsAt,
	}
	return nil
}

func (l *CastLockout) SetResilient(castID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	cast, ok := l.casts[castID]
	if !ok {
		return ErrCastNotFound
	}
	cast.resilient = true
	return nil
}

func (l *CastLockout) Interrupt(castID, sourceID string, kind InterruptKind) (InterruptResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if kind != KindHard && kind != KindSoft {
		return InterruptResult{}, ErrInvalidKind
	}

	cast, ok := l.casts[castID]
	if !ok {
		return InterruptResult{}, ErrCastNotFound
	}
	if cast.interrupted {
		return InterruptResult{}, ErrAlreadyInterrupted
	}

	now := l.now()
	if cast.ended || !now.Before(cast.endsAt) {
		cast.ended = true
		return InterruptResult{}, ErrCastEnded
	}

	if kind == KindSoft && cast.resilient {
		shortenedEnd := now.Add(l.cfg.SoftShorten)
		if shortenedEnd.Before(cast.endsAt) {
			cast.endsAt = shortenedEnd
		}
		remaining := cast.endsAt.Sub(now)
		if remaining < 0 {
			remaining = 0
		}
		return InterruptResult{
			CastID:    castID,
			SourceID:  sourceID,
			Kind:      kind,
			Applied:   true,
			Remaining: remaining,
		}, nil
	}

	if kind == KindHard && l.isImmuneLocked(cast.casterID, cast.school, now) {
		remaining := cast.endsAt.Sub(now)
		if remaining < 0 {
			remaining = 0
		}
		return InterruptResult{
			CastID:    castID,
			SourceID:  sourceID,
			Kind:      kind,
			Immune:    true,
			Remaining: remaining,
		}, nil
	}

	cast.interrupted = true
	cast.ended = true
	cast.endsAt = now
	cast.sourceID = sourceID
	cast.kind = kind

	result := InterruptResult{
		CastID:   castID,
		SourceID: sourceID,
		Kind:     kind,
		Applied:  true,
	}
	if kind == KindHard {
		result.Lockout = l.cfg.HardLockout
		l.lockouts[lockoutKey{cast.casterID, cast.school}] = now.Add(l.cfg.HardLockout)
	}
	return result, nil
}

func (l *CastLockout) Immune(casterID, school string, until time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !until.After(l.now()) {
		return ErrInvalidWindow
	}

	key := lockoutKey{casterID, school}
	if existing, ok := l.immunes[key]; !ok || until.After(existing) {
		l.immunes[key] = until
	}
	return nil
}

func (l *CastLockout) IsImmune(casterID, school string, at time.Time) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.isImmuneLocked(casterID, school, at), nil
}

func (l *CastLockout) isImmuneLocked(casterID, school string, at time.Time) bool {
	until, ok := l.immunes[lockoutKey{casterID, school}]
	return ok && at.Before(until)
}

func (l *CastLockout) Locked(casterID, school string) (bool, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	until, ok := l.lockouts[lockoutKey{casterID, school}]
	if !ok || !l.now().Before(until) {
		return false, time.Time{}
	}
	return true, until
}

func (l *CastLockout) Tick(now time.Time) []Expiry {
	l.mu.Lock()
	defer l.mu.Unlock()

	expired := make([]Expiry, 0)
	for key, until := range l.lockouts {
		if !now.Before(until) {
			expired = append(expired, Expiry{
				Kind:     "lockout",
				TargetID: key.casterID,
				School:   key.school,
				At:       until,
			})
			delete(l.lockouts, key)
		}
	}
	for key, until := range l.immunes {
		if !now.Before(until) {
			expired = append(expired, Expiry{
				Kind:     "immune",
				TargetID: key.casterID,
				School:   key.school,
				At:       until,
			})
			delete(l.immunes, key)
		}
	}
	sort.Slice(expired, func(i, j int) bool {
		if !expired[i].At.Equal(expired[j].At) {
			return expired[i].At.Before(expired[j].At)
		}
		if expired[i].Kind != expired[j].Kind {
			return expired[i].Kind < expired[j].Kind
		}
		if expired[i].TargetID != expired[j].TargetID {
			return expired[i].TargetID < expired[j].TargetID
		}
		return expired[i].School < expired[j].School
	})
	return expired
}

func (l *CastLockout) Record(castID string) (CastRecord, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	cast, ok := l.casts[castID]
	if !ok {
		return CastRecord{}, false
	}
	if !cast.ended && !l.now().Before(cast.endsAt) {
		cast.ended = true
	}
	return CastRecord{
		CastID:      cast.castID,
		CasterID:    cast.casterID,
		School:      cast.school,
		Interrupted: cast.interrupted,
		SourceID:    cast.sourceID,
		Kind:        cast.kind,
		Ended:       cast.ended,
	}, true
}

func (l *CastLockout) Remaining(castID string, now time.Time) (time.Duration, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	cast, ok := l.casts[castID]
	if !ok {
		return 0, ErrCastNotFound
	}
	if cast.interrupted || cast.ended || !now.Before(cast.endsAt) {
		if !cast.interrupted && !now.Before(cast.endsAt) {
			cast.ended = true
		}
		return 0, nil
	}
	return cast.endsAt.Sub(now), nil
}

func (l *CastLockout) Cancel(castID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	cast, ok := l.casts[castID]
	if !ok || cast.ended || cast.interrupted {
		return ErrCastNotFound
	}
	if !l.now().Before(cast.endsAt) {
		cast.ended = true
		return ErrCastNotFound
	}
	cast.ended = true
	return nil
}

func (l *CastLockout) Active(now time.Time) []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	active := make([]string, 0, len(l.casts))
	for castID, cast := range l.casts {
		if cast.ended || cast.interrupted || !now.Before(cast.endsAt) {
			continue
		}
		active = append(active, castID)
	}
	sort.Strings(active)
	return active
}
