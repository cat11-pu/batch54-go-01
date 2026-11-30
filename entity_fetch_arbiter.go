package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrMalformedDocument = errors.New("malformed document")
	ErrHostNotAllowed    = errors.New("host not allowed")
	ErrBudgetTooHigh     = errors.New("budget too high")
	ErrBudgetExceeded    = errors.New("budget exceeded")
	ErrInvalidHost       = errors.New("invalid host")
	ErrInvalidKind       = errors.New("invalid kind")
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrDocumentLimit     = errors.New("document limit")
)

// EntityKind classifies an entity declaration.
type EntityKind int

const (
	EntityInternal EntityKind = iota
	EntityExternal
	EntityParameter
)

// EntityFetch is the arbitration outcome for one entity request.
type EntityFetch struct {
	DocID    string
	SystemID string
	Host     string
	Path     string
	Allowed  bool
	Reason   string
}

// OOBAttempt is one out of band callback attempted by a document.
type OOBAttempt struct {
	Host     string
	Protocol string
}

// FetchReport aggregates the fetch activity of one document.
type FetchReport struct {
	DocID       string
	Fetches     int
	Bytes       int
	Blocked     int
	OOBAttempts int
	OOBHosts    []string
}

// ArbiterConfig bounds the arbiter.
type ArbiterConfig struct {
	MaxFetchesPerDoc int
	MaxBytesPerDoc   int
	MaxDocuments     int
}

// Arbiter sits between a streaming parser and the entity resolver.
type Arbiter struct {
	cfg ArbiterConfig
}

// NewArbiter returns an arbiter using cfg.
func NewArbiter(cfg ArbiterConfig) *Arbiter {
	return &Arbiter{cfg: cfg}
}

// Request arbitrates one external entity reference.
func (a *Arbiter) Request(docID, systemID string, kind EntityKind) (EntityFetch, error) {
	return EntityFetch{}, errNotImplemented
}

// AllowHost adds host to the allowlist with its path prefixes.
func (a *Arbiter) AllowHost(host string, paths []string) error {
	return errNotImplemented
}

// RevokeHost removes host from the allowlist.
func (a *Arbiter) RevokeHost(host string) error {
	return errNotImplemented
}

// Allowed reports whether host is currently allowlisted.
func (a *Arbiter) Allowed(host string) bool {
	return false
}

// SetBudget opens the fetch and byte budget of docID.
func (a *Arbiter) SetBudget(docID string, fetches, bytes int) error {
	return errNotImplemented
}

// Budget returns the budget of docID.
func (a *Arbiter) Budget(docID string) (int, int, bool) {
	return 0, 0, false
}

// RecordBytes accounts bytes read for docID.
func (a *Arbiter) RecordBytes(docID string, n int) error {
	return errNotImplemented
}

// RecordOOB records an out of band callback attempt.
func (a *Arbiter) RecordOOB(docID string, attempt OOBAttempt) {
}

// SanitizeError maps an internal error to the externally visible one.
func (a *Arbiter) SanitizeError(err error) error {
	return errNotImplemented
}

// Report returns the fetch report of docID.
func (a *Arbiter) Report(docID string) FetchReport {
	return FetchReport{}
}

// ResetDocument clears the budget and counters of docID.
func (a *Arbiter) ResetDocument(docID string) error {
	return errNotImplemented
}
