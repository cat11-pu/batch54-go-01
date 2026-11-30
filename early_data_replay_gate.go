package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented  = errors.New("not implemented")
	ErrInvalidAddr     = errors.New("invalid client address")
	ErrAddrMismatch    = errors.New("client address mismatch")
	ErrInvalidSize     = errors.New("invalid early data size")
	ErrUnknownTicket   = errors.New("unknown ticket")
	ErrTicketInFlight  = errors.New("ticket in flight")
	ErrReplayed        = errors.New("ticket replayed")
	ErrQuotaExceeded   = errors.New("quota exceeded")
	ErrTooManyPending  = errors.New("too many pending tickets")
	ErrInvalidSnapshot = errors.New("invalid snapshot")
	ErrTicketExpired   = errors.New("ticket expired")
	ErrBufferFull      = errors.New("early data buffer full")
)

// EarlyDataTicket is one 0-RTT session ticket issued to a client address.
type EarlyDataTicket struct {
	ID         string
	ClientAddr string
	Quota      int
	IssuedAt   time.Time
}

func (t EarlyDataTicket) IsZero() bool { return true }

// Decision is the outcome of one early data admission.
type Decision struct {
	TicketID  string
	Remaining int
	Buffered  int
}

// BufferedRequest is one accepted early data batch held for the ticket.
type BufferedRequest struct {
	TicketID string
	Seq      int
	Bytes    int
}

// GateStats is the observable state of the gate tables.
type GateStats struct {
	Active     int
	Tombstones int
	Buffered   int
	Rejected   int
}

func (s GateStats) Total() int { return 0 }

// GateConfig tunes quotas, tombstone retention and per-address limits.
type GateConfig struct {
	QuotaBytes        int
	TombstoneTTL      time.Duration
	MaxTombstones     int
	MaxPendingPerAddr int
	BufferLimit       int
}

// GateSnapshot is the opaque persisted state of one gate.
type GateSnapshot struct {
	Epoch    int
	BurntIDs []string
}

// Gate is the admission gate for TLS 1.3 early data.
type Gate struct {
	cfg GateConfig
}

func NewGate(cfg GateConfig) *Gate { return &Gate{cfg: cfg} }

func (g *Gate) IssueTicket(clientAddr string, now time.Time) (EarlyDataTicket, error) {
	return EarlyDataTicket{}, errNotImplemented
}

func (g *Gate) AdmitEarlyData(t EarlyDataTicket, clientAddr string, n int, now time.Time) (Decision, error) {
	return Decision{}, errNotImplemented
}

func (g *Gate) Commit(t EarlyDataTicket) error { return errNotImplemented }

func (g *Gate) Rollback(t EarlyDataTicket) error { return errNotImplemented }

func (g *Gate) DrainRejected(id string) []BufferedRequest { return nil }

func (g *Gate) Sweep(now time.Time) int { return 0 }

func (g *Gate) Stats() GateStats { return GateStats{} }

func (g *Gate) Snapshot() (GateSnapshot, error) { return GateSnapshot{}, errNotImplemented }

func (g *Gate) Restore(s GateSnapshot) error { return errNotImplemented }
