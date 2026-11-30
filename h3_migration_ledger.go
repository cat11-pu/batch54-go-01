package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidInput  = errors.New("invalid input")
	ErrDuplicate     = errors.New("duplicate request")
	ErrLimitExceeded = errors.New("limit exceeded")
	ErrWouldBlock    = errors.New("amplification limited")
	ErrUnknownHandle = errors.New("unknown handle")
	ErrNotFound      = errors.New("not found")
	ErrCompleted     = errors.New("request completed")
)

// PathID identifies a network path of one migrated connection.
type PathID string

// Handle is the opaque identifier of one in-flight request.
type Handle string

// ResumeState reports the lifecycle state of a request handle.
type ResumeState int

const (
	ResumeUnknown ResumeState = iota
	ResumePending
	ResumeRunning
	ResumeCompleted
)

// LedgerConfig bounds the ledger resources.
type LedgerConfig struct {
	MaxInFlight         int
	MaxHandles          int
	MaxPathPending      int
	MaxCachedPrefix     int
	AmplificationFactor int
	HandleTTL           time.Duration
}

// LedgerStats is a point-in-time view of the ledger.
type LedgerStats struct {
	InFlight  int
	Pending   int
	Completed int
	Paths     int
}

// Ledger tracks in-flight requests across connection migration.
type Ledger struct {
	cfg LedgerConfig
}

// NewLedger builds an empty ledger with the given bounds.
func NewLedger(cfg LedgerConfig) *Ledger {
	return &Ledger{cfg: cfg}
}

// BeginRequest registers an in-flight request on the given path.
func (l *Ledger) BeginRequest(path PathID, streamID uint64, reqID string) (Handle, error) {
	return "", errNotImplemented
}

// BindPath rebinds an existing handle to a new path.
func (l *Ledger) BindPath(h Handle, newPath PathID, validated bool, now time.Time) error {
	return errNotImplemented
}

// NoteResponse records bytes already written for a request.
func (l *Ledger) NoteResponse(h Handle, n int) error {
	return errNotImplemented
}

// Complete marks a request as finished.
func (l *Ledger) Complete(h Handle) error {
	return errNotImplemented
}

// Resume looks a request up by stream and request identifier.
func (l *Ledger) Resume(streamID uint64, reqID string) (Handle, ResumeState, error) {
	return "", ResumeUnknown, errNotImplemented
}

// AmplificationAllowance reports the remaining bytes a path may send.
func (l *Ledger) AmplificationAllowance(path PathID) int {
	return 0
}

// NotePathReceived records bytes received on a path.
func (l *Ledger) NotePathReceived(path PathID, n int) error {
	return errNotImplemented
}

// PathOf reports the path currently bound to a handle.
func (l *Ledger) PathOf(h Handle) (PathID, bool) {
	return "", false
}

// CachedPrefix returns the response bytes cached for a handle.
func (l *Ledger) CachedPrefix(h Handle) []byte {
	return nil
}

// InFlight reports the number of unfinished requests.
func (l *Ledger) InFlight() int {
	return 0
}

// Sweep evicts handles idle beyond the configured TTL.
func (l *Ledger) Sweep(now time.Time) int {
	return 0
}

// Stats returns a point-in-time ledger view.
func (l *Ledger) Stats() LedgerStats {
	return LedgerStats{}
}

// Snapshot serializes the ledger state.
func (l *Ledger) Snapshot() ([]byte, error) {
	return nil, errNotImplemented
}

// Restore loads a previously serialized ledger state.
func (l *Ledger) Restore(data []byte) error {
	return errNotImplemented
}
