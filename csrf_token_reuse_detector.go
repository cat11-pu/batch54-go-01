package task

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

var (
	ErrUnknownToken   = errors.New("unknown token")
	ErrTokenConsumed  = errors.New("token already consumed")
	ErrSessionUnknown = errors.New("unknown session")
	ErrTooManyPending = errors.New("too many pending tokens")
)

const (
	defaultTTL          = 30 * time.Minute
	defaultGrace        = 10 * time.Second
	defaultTombstoneTTL = 24 * time.Hour
	defaultMaxPending   = 32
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

type tokenStatus uint8

const (
	tokenPending tokenStatus = iota
	tokenConsumed
	tokenInvalidated
)

type tokenRecord struct {
	hash        string
	session     string
	action      string
	issuedAt    time.Time
	expiresAt   time.Time
	generation  uint64
	status      tokenStatus
	tombstoneAt time.Time
	owner       *sessionRecord
}

type sessionRecord struct {
	mu         sync.Mutex
	id         string
	state      SessionState
	generation uint64
	graceUntil map[uint64]time.Time
	pending    map[string]*tokenRecord
	tombstones map[string]*tokenRecord
}

// ReuseLedger 按会话签发、校验与吊销一次性令牌。
type ReuseLedger struct {
	cfg LedgerConfig

	mu       sync.RWMutex
	sessions map[string]*sessionRecord
	index    map[string]*tokenRecord
}

// NewReuseLedger 创建令牌账本。
func NewReuseLedger(cfg LedgerConfig) *ReuseLedger {
	if cfg.TTL <= 0 {
		cfg.TTL = defaultTTL
	}
	if cfg.Grace <= 0 {
		cfg.Grace = defaultGrace
	}
	if cfg.TombstoneTTL <= 0 {
		cfg.TombstoneTTL = defaultTombstoneTTL
	}
	if cfg.MaxPending <= 0 {
		cfg.MaxPending = defaultMaxPending
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &ReuseLedger{
		cfg:      cfg,
		sessions: make(map[string]*sessionRecord),
		index:    make(map[string]*tokenRecord),
	}
}

// Issue 为会话的指定动作签发一次性令牌。
func (l *ReuseLedger) Issue(session, action string) (Token, error) {
	sess := l.getOrCreateSession(session)

	sess.mu.Lock()
	defer sess.mu.Unlock()

	if len(sess.pending) >= l.cfg.MaxPending {
		return Token{}, ErrTooManyPending
	}

	now := l.cfg.Now()
	raw, digest, err := l.makeToken()
	if err != nil {
		return Token{}, err
	}

	rec := &tokenRecord{
		hash:       digest,
		session:    session,
		action:     action,
		issuedAt:   now,
		expiresAt:  now.Add(l.cfg.TTL),
		generation: sess.generation,
		status:     tokenPending,
		owner:      sess,
	}
	sess.pending[digest] = rec

	l.mu.Lock()
	l.index[digest] = rec
	l.mu.Unlock()

	return Token{
		Raw:       raw,
		Session:   session,
		Action:    action,
		IssuedAt:  now,
		ExpiresAt: rec.expiresAt,
	}, nil
}

// Verify 校验并消费令牌。
func (l *ReuseLedger) Verify(session, action, token string) (Verdict, error) {
	digest := l.HashToken(token)

	l.mu.RLock()
	rec := l.index[digest]
	l.mu.RUnlock()
	if rec == nil {
		return VerdictInvalid, nil
	}
	if rec.session != session {
		return VerdictSessionMismatch, nil
	}

	sess := rec.owner
	sess.mu.Lock()
	defer sess.mu.Unlock()

	if !l.indexed(digest, rec) {
		return VerdictInvalid, nil
	}

	now := l.cfg.Now()

	switch rec.status {
	case tokenConsumed:
		l.invalidateSessionLocked(sess, now)
		return VerdictReused, nil
	case tokenInvalidated:
		return VerdictSessionInvalidated, nil
	}

	if sess.state == SessionInvalidated {
		return VerdictSessionInvalidated, nil
	}
	if rec.action != action {
		return VerdictActionMismatch, nil
	}
	if rec.generation != sess.generation {
		graceUntil, ok := sess.graceUntil[rec.generation]
		if !ok || now.After(graceUntil) {
			return VerdictExpired, nil
		}
	}
	if now.After(rec.expiresAt) {
		return VerdictExpired, nil
	}

	rec.status = tokenConsumed
	rec.tombstoneAt = now
	delete(sess.pending, digest)
	sess.tombstones[digest] = rec
	return VerdictOK, nil
}

// Consume 按令牌值直接消费。
func (l *ReuseLedger) Consume(token string) error {
	digest := l.HashToken(token)

	l.mu.RLock()
	rec := l.index[digest]
	l.mu.RUnlock()
	if rec == nil {
		return ErrUnknownToken
	}

	sess := rec.owner
	sess.mu.Lock()
	defer sess.mu.Unlock()

	if !l.indexed(digest, rec) {
		return ErrUnknownToken
	}
	if rec.status != tokenPending || sess.state == SessionInvalidated {
		return ErrTokenConsumed
	}

	now := l.cfg.Now()
	rec.status = tokenConsumed
	rec.tombstoneAt = now
	delete(sess.pending, digest)
	sess.tombstones[digest] = rec
	return nil
}

// OnReuse 吊销会话全部在途令牌并返回失效条数。
func (l *ReuseLedger) OnReuse(session string) (int, error) {
	sess := l.getSession(session)
	if sess == nil {
		return 0, ErrSessionUnknown
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()
	return l.invalidateSessionLocked(sess, l.cfg.Now()), nil
}

// Rotate 切换会话令牌代际。
func (l *ReuseLedger) Rotate(session string) error {
	sess := l.getSession(session)
	if sess == nil {
		return ErrSessionUnknown
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()

	now := l.cfg.Now()
	sess.graceUntil[sess.generation] = now.Add(l.cfg.Grace)
	sess.generation++
	sess.state = SessionActive
	return nil
}

// GC 清理超过墓碑期的记录并返回清理条数。
func (l *ReuseLedger) GC(now time.Time) int {
	l.mu.RLock()
	sessions := make([]*sessionRecord, 0, len(l.sessions))
	for _, sess := range l.sessions {
		sessions = append(sessions, sess)
	}
	l.mu.RUnlock()

	removed := 0
	for _, sess := range sessions {
		sess.mu.Lock()
		for digest, rec := range sess.tombstones {
			if now.Sub(rec.tombstoneAt) <= l.cfg.TombstoneTTL {
				continue
			}
			delete(sess.tombstones, digest)
			l.mu.Lock()
			if l.index[digest] == rec {
				delete(l.index, digest)
			}
			l.mu.Unlock()
			removed++
		}
		sess.mu.Unlock()
	}
	return removed
}

// Pending 返回会话当前在途令牌数。
func (l *ReuseLedger) Pending(session string) int {
	sess := l.getSession(session)
	if sess == nil {
		return 0
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return len(sess.pending)
}

// HashToken 返回令牌值的 SHA-256 十六进制摘要。
func (l *ReuseLedger) HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Tombstones 返回墓碑记录数。
func (l *ReuseLedger) Tombstones() int {
	sessions := l.sessionSnapshot()
	total := 0
	for _, sess := range sessions {
		sess.mu.Lock()
		total += len(sess.tombstones)
		sess.mu.Unlock()
	}
	return total
}

// Stats 返回账本聚合计数。
func (l *ReuseLedger) Stats() LedgerStats {
	sessions := l.sessionSnapshot()
	stats := LedgerStats{Sessions: len(sessions)}
	for _, sess := range sessions {
		sess.mu.Lock()
		stats.Pending += len(sess.pending)
		stats.Tombstones += len(sess.tombstones)
		for _, rec := range sess.tombstones {
			if rec.status == tokenConsumed {
				stats.Consumed++
			}
		}
		sess.mu.Unlock()
	}
	return stats
}

// SessionStatus 返回会话令牌族状态。
func (l *ReuseLedger) SessionStatus(session string) SessionState {
	sess := l.getSession(session)
	if sess == nil {
		return ""
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.state
}

func (l *ReuseLedger) getOrCreateSession(id string) *sessionRecord {
	l.mu.Lock()
	defer l.mu.Unlock()

	if sess := l.sessions[id]; sess != nil {
		return sess
	}
	sess := &sessionRecord{
		id:         id,
		state:      SessionActive,
		graceUntil: make(map[uint64]time.Time),
		pending:    make(map[string]*tokenRecord),
		tombstones: make(map[string]*tokenRecord),
	}
	l.sessions[id] = sess
	return sess
}

func (l *ReuseLedger) getSession(id string) *sessionRecord {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.sessions[id]
}

func (l *ReuseLedger) sessionSnapshot() []*sessionRecord {
	l.mu.RLock()
	defer l.mu.RUnlock()
	sessions := make([]*sessionRecord, 0, len(l.sessions))
	for _, sess := range l.sessions {
		sessions = append(sessions, sess)
	}
	return sessions
}

func (l *ReuseLedger) indexed(digest string, rec *tokenRecord) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.index[digest] == rec
}

func (l *ReuseLedger) invalidateSessionLocked(sess *sessionRecord, now time.Time) int {
	sess.state = SessionInvalidated
	count := 0
	for digest, rec := range sess.pending {
		rec.status = tokenInvalidated
		rec.tombstoneAt = now
		delete(sess.pending, digest)
		sess.tombstones[digest] = rec
		count++
	}
	return count
}

func (l *ReuseLedger) makeToken() (string, string, error) {
	for {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return "", "", err
		}
		raw := hex.EncodeToString(buf)
		digest := l.HashToken(raw)

		l.mu.RLock()
		_, exists := l.index[digest]
		l.mu.RUnlock()
		if !exists {
			return raw, digest, nil
		}
	}
}
