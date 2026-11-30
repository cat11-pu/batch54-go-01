package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrBadDsnCode reports a delivery status code that cannot be classified.
	ErrBadDsnCode = errors.New("bad dsn status code")
	// ErrInvalidRcpt reports an empty or malformed recipient.
	ErrInvalidRcpt = errors.New("invalid recipient")
	// ErrNoBounceLoop reports a DSN that would itself generate a bounce.
	ErrNoBounceLoop = errors.New("bounce loop dropped")
	// ErrSuppressionFull reports a suppression table that cannot accept an entry.
	ErrSuppressionFull = errors.New("suppression table full")
)

// Class is the delivery outcome family of a DSN status code.
type Class int

const (
	// ClassUnknown is the zero value and never returned for a valid code.
	ClassUnknown Class = iota
	// ClassSuccess marks an accepted or delivered report.
	ClassSuccess
	// ClassTemporary marks a report worth retrying later.
	ClassTemporary
	// ClassPermanent marks a report that will not succeed on retry.
	ClassPermanent
)

// LedgerConfig tunes retry backoff, the retry budget and suppression retention.
type LedgerConfig struct {
	BaseBackoff   time.Duration
	MaxBackoff    time.Duration
	MaxAttempts   int
	SuppressLimit int
	SuppressTTL   time.Duration
}

// DsnReport is one delivery status notification observed on the wire.
type DsnReport struct {
	Recipient  string
	Domain     string
	StatusCode string
	ReturnPath string
	AutoReply  bool
	Diagnostic string
}

// BounceRecord is the ledger entry produced for one DSN.
type BounceRecord struct {
	Recipient  string
	Domain     string
	Class      Class
	Attempt    int
	Suppressed bool
	NextTry    time.Time
}

// LedgerStats is a point in time summary of the ledger.
type LedgerStats struct {
	Total       int
	Temporary   int
	Permanent   int
	Suppressed  int
	LoopDropped int
	Domains     int
}

// LedgerSnapshot is the persisted form of the ledger.
type LedgerSnapshot struct {
	Suppressions map[string]time.Time
	Backoff      map[string]time.Time
	Attempts     map[string]int
}

// Ledger tracks bounce classification, per domain backoff and the suppression list.
type Ledger struct {
	cfg LedgerConfig
}

// NewLedger builds an empty ledger with the given limits.
func NewLedger(cfg LedgerConfig) *Ledger {
	return &Ledger{cfg: cfg}
}

// Classify maps a three part DSN status code onto a Class.
func (l *Ledger) Classify(code string) (Class, error) {
	return ClassUnknown, errNotImplemented
}

// Record classifies one DSN and updates backoff, suppression and counters.
func (l *Ledger) Record(dsn DsnReport, now time.Time) (BounceRecord, error) {
	return BounceRecord{}, errNotImplemented
}

// NextAttempt reports the domain level retry time for a recipient.
func (l *Ledger) NextAttempt(rcpt string, now time.Time) (time.Time, bool) {
	return time.Time{}, false
}

// Suppress adds one recipient to the suppression list.
func (l *Ledger) Suppress(rcpt string, reason string) error {
	return errNotImplemented
}

// IsSuppressed reports whether a recipient is currently suppressed.
func (l *Ledger) IsSuppressed(rcpt string) bool {
	return false
}

// Unsuppress removes a recipient from the suppression list.
func (l *Ledger) Unsuppress(rcpt string) bool {
	return false
}

// RetryCount reports the consecutive temporary failures of a recipient.
func (l *Ledger) RetryCount(rcpt string) int {
	return 0
}

// Pending returns due retry records ordered by NextTry.
func (l *Ledger) Pending(now time.Time) []BounceRecord {
	return nil
}

// Sweep expires suppression entries that outlived SuppressTTL.
func (l *Ledger) Sweep(now time.Time) int {
	return 0
}

// Stats reports a snapshot of the ledger counters.
func (l *Ledger) Stats() LedgerStats {
	return LedgerStats{}
}

// Snapshot exports the suppression list, domain backoff and attempt counters.
func (l *Ledger) Snapshot() LedgerSnapshot {
	return LedgerSnapshot{}
}

// Restore imports a previously exported snapshot.
func (l *Ledger) Restore(s LedgerSnapshot) error {
	return errNotImplemented
}
