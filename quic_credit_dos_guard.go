package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrBadCredit       = errors.New("bad credit")
	ErrUnknownConn     = errors.New("unknown connection")
	ErrUnknownStream   = errors.New("unknown stream")
	ErrDuplicateStream = errors.New("duplicate stream")
	ErrStreamQuota     = errors.New("stream quota exceeded")
	ErrStreamExhausted = errors.New("stream credit exhausted")
	ErrConnExhausted   = errors.New("connection credit exhausted")
	ErrBadWindow       = errors.New("bad window")
	ErrCorruptSnapshot = errors.New("corrupt snapshot")
)

// CreditPolicy 是连接级与流级窗口的默认配置。
type CreditPolicy struct {
	ConnWindow        uint64
	StreamWindow      uint64
	MaxStreamsPerConn int
}

// StreamCredit 是一条流的额度视角。
type StreamCredit struct {
	ConnID   string
	StreamID string
	Limit    uint64
	Used     uint64
	Released uint64
}

// CreditStats 是流控额度的累计统计。
type CreditStats struct {
	Connections    int
	Streams        int
	Consumed       uint64
	Released       uint64
	Rejected       int
	BlockedCount   int
	PendingBlocked int
}

// CreditGuard 持有连接窗口、流窗口与待发送标记。
type CreditGuard struct {
	cfg CreditPolicy
}

func NewCreditGuard(cfg CreditPolicy) *CreditGuard { return &CreditGuard{cfg: cfg} }

func (g *CreditGuard) OpenStream(connID, streamID string) (StreamCredit, error) {
	return StreamCredit{}, errNotImplemented
}

func (g *CreditGuard) Credit(connID, streamID string) (StreamCredit, error) {
	return StreamCredit{}, errNotImplemented
}

func (g *CreditGuard) Available(connID, streamID string) (uint64, error) {
	return 0, errNotImplemented
}

func (g *CreditGuard) ConnAvailable(connID string) (uint64, error) {
	return 0, errNotImplemented
}

func (g *CreditGuard) Consume(credit StreamCredit, n uint64) error { return errNotImplemented }

func (g *CreditGuard) Release(credit StreamCredit, n uint64) error { return errNotImplemented }

func (g *CreditGuard) Blocked(connID, streamID string) error { return errNotImplemented }

func (g *CreditGuard) PendingBlocked(connID string) int { return 0 }

func (g *CreditGuard) SetWindow(connID string, limit uint64) error { return errNotImplemented }

func (g *CreditGuard) CloseStream(credit StreamCredit) error { return errNotImplemented }

func (g *CreditGuard) Snapshot() ([]byte, error) { return nil, errNotImplemented }

func (g *CreditGuard) Restore(data []byte) error { return errNotImplemented }

func (g *CreditGuard) Stats() CreditStats { return CreditStats{} }
