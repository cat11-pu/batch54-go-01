package task

import (
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"
)

var (
	ErrInvalidSession   = errors.New("invalid session")
	ErrNoSession        = errors.New("no session")
	ErrSessionOwnership = errors.New("session ownership mismatch")
	ErrBadPacket        = errors.New("bad packet id")
	ErrQueueFull        = errors.New("queue full")
	ErrUnknownPacket    = errors.New("unknown packet id")
	ErrCorruptSnapshot  = errors.New("corrupt snapshot")
)

// SessionPolicy 是离线队列与会话过期的策略。
type SessionPolicy struct {
	MaxQueuedPerClient int
	TTL                time.Duration
}

// QueuedMessage 是一条待投递的离线消息。
type QueuedMessage struct {
	PacketID   uint16
	Topic      string
	Payload    []byte
	QoS        byte
	EnqueuedAt time.Time
}

// SessionState 是一次会话恢复的结果。
type SessionState struct {
	ClientID   string
	SessionID  string
	CleanStart bool
	Queued     int
	Inflight   int
}

// SessionStats 是会话与队列的累计统计。
type SessionStats struct {
	Sessions       int
	Queued         int
	Inflight       int
	Duplicates     int
	Dropped        int
	Expired        int
	HijackRejected int
}

// SessionGuard 持有客户端会话、离线队列与 inflight 记录。
type SessionGuard struct {
	mu       sync.Mutex
	cfg      SessionPolicy
	sessions map[string]*session

	// 仅维护累计计数；Sessions/Queued/Inflight 由 Stats 实时汇总。
	duplicates     int
	dropped        int
	expired        int
	hijackRejected int
}

// session 是单个 clientID 的会话状态，所有字段都由 SessionGuard.mu 保护。
type session struct {
	sessionID  string
	queued     []QueuedMessage
	inflight   []QueuedMessage
	lastActive time.Time
}

func NewSessionGuard(cfg SessionPolicy) *SessionGuard {
	return &SessionGuard{
		cfg:      cfg,
		sessions: make(map[string]*session),
	}
}

func cloneMessage(msg QueuedMessage) QueuedMessage {
	if msg.Payload != nil {
		msg.Payload = append([]byte(nil), msg.Payload...)
	}
	return msg
}

func (g *SessionGuard) statsLocked() SessionStats {
	stats := SessionStats{
		Sessions:       len(g.sessions),
		Duplicates:     g.duplicates,
		Dropped:        g.dropped,
		Expired:        g.expired,
		HijackRejected: g.hijackRejected,
	}
	for _, sess := range g.sessions {
		stats.Queued += len(sess.queued)
		stats.Inflight += len(sess.inflight)
	}
	return stats
}

func (g *SessionGuard) Resume(clientID, sessionID string, cleanStart bool) (SessionState, error) {
	if clientID == "" || sessionID == "" {
		return SessionState{}, ErrInvalidSession
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now()
	sess, exists := g.sessions[clientID]
	if !exists {
		g.sessions[clientID] = &session{
			sessionID:  sessionID,
			lastActive: now,
		}
		return SessionState{
			ClientID:   clientID,
			SessionID:  sessionID,
			CleanStart: cleanStart,
		}, nil
	}

	if !cleanStart && sess.sessionID != sessionID {
		g.hijackRejected++
		return SessionState{}, ErrSessionOwnership
	}

	// cleanStart=true（无论 sessionID 是否变化）必须丢弃旧队列后重建会话；
	// cleanStart=false 且 sessionID 相同则原样保留两条队列。
	if cleanStart {
		g.sessions[clientID] = &session{
			sessionID:  sessionID,
			lastActive: now,
		}
		sess = g.sessions[clientID]
	} else {
		sess.lastActive = now
	}

	return SessionState{
		ClientID:   clientID,
		SessionID:  sess.sessionID,
		CleanStart: cleanStart,
		Queued:     len(sess.queued),
		Inflight:   len(sess.inflight),
	}, nil
}

func (g *SessionGuard) Enqueue(clientID string, msg QueuedMessage) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	sess, ok := g.sessions[clientID]
	if !ok {
		return ErrNoSession
	}
	if msg.PacketID == 0 {
		return ErrBadPacket
	}

	// 同一 packetID 在待发队列或 inflight 中只保留最早的一条。
	for _, existing := range sess.queued {
		if existing.PacketID == msg.PacketID {
			g.duplicates++
			sess.lastActive = time.Now()
			return nil
		}
	}
	for _, existing := range sess.inflight {
		if existing.PacketID == msg.PacketID {
			g.duplicates++
			sess.lastActive = time.Now()
			return nil
		}
	}

	if g.cfg.MaxQueuedPerClient > 0 && len(sess.queued) >= g.cfg.MaxQueuedPerClient {
		g.dropped++
		return ErrQueueFull
	}

	if msg.EnqueuedAt.IsZero() {
		msg.EnqueuedAt = time.Now()
	}
	sess.queued = append(sess.queued, cloneMessage(msg))
	sess.lastActive = msg.EnqueuedAt
	return nil
}

func (g *SessionGuard) Drain(clientID string) ([]QueuedMessage, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	sess, ok := g.sessions[clientID]
	if !ok {
		return nil, ErrNoSession
	}

	out := make([]QueuedMessage, len(sess.queued))
	for i, msg := range sess.queued {
		out[i] = cloneMessage(msg)
	}
	sess.inflight = append(sess.inflight, sess.queued...)
	sess.queued = nil
	sess.lastActive = time.Now()
	return out, nil
}

func (g *SessionGuard) Ack(clientID string, packetID uint16) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	sess, ok := g.sessions[clientID]
	if !ok {
		return ErrNoSession
	}
	for i, msg := range sess.inflight {
		if msg.PacketID == packetID {
			sess.inflight = append(sess.inflight[:i], sess.inflight[i+1:]...)
			sess.lastActive = time.Now()
			return nil
		}
	}
	return ErrUnknownPacket
}

func (g *SessionGuard) Pending(clientID string) (queued int, inflight int, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	sess, ok := g.sessions[clientID]
	if !ok {
		return 0, 0, ErrNoSession
	}
	return len(sess.queued), len(sess.inflight), nil
}

func (g *SessionGuard) Inflight(clientID string) ([]uint16, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	sess, ok := g.sessions[clientID]
	if !ok {
		return nil, ErrNoSession
	}
	packetIDs := make([]uint16, len(sess.inflight))
	for i, msg := range sess.inflight {
		packetIDs[i] = msg.PacketID
	}
	return packetIDs, nil
}

func (g *SessionGuard) Sweep(now time.Time) []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	cutoff := now.Add(-g.cfg.TTL)
	evicted := make([]string, 0)
	for clientID, sess := range g.sessions {
		if len(sess.queued) > 0 {
			kept := sess.queued[:0]
			for _, msg := range sess.queued {
				if msg.EnqueuedAt.Before(cutoff) {
					g.expired++
					continue
				}
				kept = append(kept, msg)
			}
			sess.queued = kept
		}
		if len(sess.queued) == 0 && len(sess.inflight) == 0 && sess.lastActive.Before(cutoff) {
			evicted = append(evicted, clientID)
			delete(g.sessions, clientID)
		}
	}
	sort.Strings(evicted)
	return evicted
}

func (g *SessionGuard) Close(clientID string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.sessions[clientID]; !ok {
		return ErrNoSession
	}
	delete(g.sessions, clientID)
	return nil
}

type sessionSnapshot struct {
	SessionID  string
	Queued     []QueuedMessage
	Inflight   []QueuedMessage
	LastActive time.Time
}

type guardSnapshot struct {
	Version  int
	Sessions map[string]sessionSnapshot
	Stats    SessionStats
}

func (g *SessionGuard) Snapshot() ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	snap := guardSnapshot{
		Version:  1,
		Sessions: make(map[string]sessionSnapshot, len(g.sessions)),
		Stats:    g.statsLocked(),
	}
	for clientID, sess := range g.sessions {
		ss := sessionSnapshot{
			SessionID:  sess.sessionID,
			Queued:     make([]QueuedMessage, len(sess.queued)),
			Inflight:   make([]QueuedMessage, len(sess.inflight)),
			LastActive: sess.lastActive,
		}
		for i, msg := range sess.queued {
			ss.Queued[i] = cloneMessage(msg)
		}
		for i, msg := range sess.inflight {
			ss.Inflight[i] = cloneMessage(msg)
		}
		snap.Sessions[clientID] = ss
	}
	return json.Marshal(snap)
}

func (g *SessionGuard) Restore(data []byte) error {
	if len(data) == 0 {
		return ErrCorruptSnapshot
	}

	var snap guardSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return ErrCorruptSnapshot
	}
	if snap.Version != 1 || snap.Sessions == nil {
		return ErrCorruptSnapshot
	}

	// 先在锁外完整构建新状态，任何异常都不能覆盖原有状态。
	newSessions := make(map[string]*session, len(snap.Sessions))
	for clientID, ss := range snap.Sessions {
		if clientID == "" || ss.SessionID == "" || ss.LastActive.IsZero() {
			return ErrCorruptSnapshot
		}
		sess := &session{
			sessionID:  ss.SessionID,
			queued:     make([]QueuedMessage, 0, len(ss.Queued)),
			inflight:   make([]QueuedMessage, 0, len(ss.Inflight)),
			lastActive: ss.LastActive,
		}
		seen := make(map[uint16]struct{}, len(ss.Queued)+len(ss.Inflight))
		for _, msg := range ss.Queued {
			if msg.PacketID == 0 {
				return ErrCorruptSnapshot
			}
			if _, dup := seen[msg.PacketID]; dup {
				return ErrCorruptSnapshot
			}
			seen[msg.PacketID] = struct{}{}
			sess.queued = append(sess.queued, cloneMessage(msg))
		}
		for _, msg := range ss.Inflight {
			if msg.PacketID == 0 {
				return ErrCorruptSnapshot
			}
			if _, dup := seen[msg.PacketID]; dup {
				return ErrCorruptSnapshot
			}
			seen[msg.PacketID] = struct{}{}
			sess.inflight = append(sess.inflight, cloneMessage(msg))
		}
		newSessions[clientID] = sess
	}

	g.mu.Lock()
	g.sessions = newSessions
	g.duplicates = snap.Stats.Duplicates
	g.dropped = snap.Stats.Dropped
	g.expired = snap.Stats.Expired
	g.hijackRejected = snap.Stats.HijackRejected
	g.mu.Unlock()

	return nil
}

func (g *SessionGuard) Stats() SessionStats {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.statsLocked()
}
