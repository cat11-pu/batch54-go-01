package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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
	cfg SessionPolicy
}

func NewSessionGuard(cfg SessionPolicy) *SessionGuard { return &SessionGuard{cfg: cfg} }

func (g *SessionGuard) Resume(clientID, sessionID string, cleanStart bool) (SessionState, error) {
	return SessionState{}, errNotImplemented
}

func (g *SessionGuard) Enqueue(clientID string, msg QueuedMessage) error {
	return errNotImplemented
}

func (g *SessionGuard) Drain(clientID string) ([]QueuedMessage, error) {
	return nil, errNotImplemented
}

func (g *SessionGuard) Ack(clientID string, packetID uint16) error { return errNotImplemented }

func (g *SessionGuard) Pending(clientID string) (queued int, inflight int, err error) {
	return 0, 0, errNotImplemented
}

func (g *SessionGuard) Inflight(clientID string) ([]uint16, error) {
	return nil, errNotImplemented
}

func (g *SessionGuard) Sweep(now time.Time) []string { return nil }

func (g *SessionGuard) Close(clientID string) error { return errNotImplemented }

func (g *SessionGuard) Snapshot() ([]byte, error) { return nil, errNotImplemented }

func (g *SessionGuard) Restore(data []byte) error { return errNotImplemented }

func (g *SessionGuard) Stats() SessionStats { return SessionStats{} }
