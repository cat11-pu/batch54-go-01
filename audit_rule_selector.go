package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrBucketFull  = errors.New("rule bucket full")
	ErrUnknownRule = errors.New("unknown rule")
	ErrInvalidRule = errors.New("invalid rule")
	ErrInvalidSpec = errors.New("invalid spec")
	ErrCrossBucket = errors.New("cross bucket order")
	ErrInvalidRec  = errors.New("invalid record")
)

// RuleID identifies one audit rule for its whole lifetime.
type RuleID uint64

// FilterRule is one audit rule inside a syscall bucket.
type FilterRule struct {
	Syscall  string
	Arch     string
	Keys     []string
	Never    bool
	Disabled bool
}

// AuditRecord is one record delivered by the audit stream.
type AuditRecord struct {
	Arch    string
	Syscall string
	PID     int
	UID     uint32
}

// MatchResult is the outcome of evaluating one record.
type MatchResult struct {
	Keys     []string
	Matched  []RuleID
	Excluded bool
}

// FilterStats is a snapshot of the filter counters.
type FilterStats struct {
	Buckets  int
	Rules    int
	Created  uint64
	Matches  uint64
	Excluded uint64
}

// AuditFilter evaluates audit records against ordered per-syscall rules.
type AuditFilter struct {
	rules  []FilterRule
	nextID RuleID
}

// NewAuditFilter returns an empty filter.
func NewAuditFilter() *AuditFilter {
	return &AuditFilter{}
}

// AddRule appends one rule to its syscall bucket.
func (f *AuditFilter) AddRule(r FilterRule) (RuleID, error) { return 0, errNotImplemented }

// Delete removes the rule with the given id.
func (f *AuditFilter) Delete(id RuleID) error { return errNotImplemented }

// SetEnabled toggles whether the rule participates in matching.
func (f *AuditFilter) SetEnabled(id RuleID, enabled bool) error { return errNotImplemented }

// Rule returns a copy of the stored rule.
func (f *AuditFilter) Rule(id RuleID) (FilterRule, bool) { return FilterRule{}, false }

// Match evaluates rec against the rules of its syscall bucket.
func (f *AuditFilter) Match(rec AuditRecord) (MatchResult, error) {
	return MatchResult{}, errNotImplemented
}

// Reload replaces the whole rule set from a text spec.
func (f *AuditFilter) Reload(spec []byte) error { return errNotImplemented }

// Order moves the given rules to the front of their bucket.
func (f *AuditFilter) Order(ids []RuleID) error { return errNotImplemented }

// Stats returns the current counters.
func (f *AuditFilter) Stats() FilterStats { return FilterStats{} }

// Disabled returns the disabled rule ids in ascending order.
func (f *AuditFilter) Disabled() []RuleID { return nil }

// Len returns the number of live rules.
func (f *AuditFilter) Len() int { return 0 }
