package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrTicketNotFound   = errors.New("ticket not found")
	ErrTicketExpired    = errors.New("ticket expired")
	ErrAlreadyApproved  = errors.New("already approved")
	ErrSelfApproval     = errors.New("self approval")
	ErrVersionConflict  = errors.New("version conflict")
	ErrTicketCancelled  = errors.New("ticket cancelled")
	ErrAlreadyCommitted = errors.New("already committed")
	ErrPendingExists    = errors.New("pending ticket exists")
	ErrInvalidChange    = errors.New("invalid change")
	ErrNotApproved      = errors.New("not approved")
	ErrCorruptJournal   = errors.New("corrupt journal")
)

// Subject is the principal a privilege change is requested for or approved by.
type Subject struct {
	ID    string
	Roles []string
}

// Change describes the role mutation carried by a ticket.
type Change struct {
	Role   string
	Action string
}

// TicketState is the lifecycle state of a privilege ticket.
type TicketState string

const (
	StatePending   TicketState = "pending"
	StateCommitted TicketState = "committed"
	StateCancelled TicketState = "cancelled"
)

// PrivilegeTicket is a versioned privilege change waiting for dual approval.
type PrivilegeTicket struct {
	ID        string
	SubjectID string
	Change    Change
	Version   uint64
	Approvals []string
	State     TicketState
	ExpiresAt time.Time
}

// Result is the outcome of a committed ticket.
type Result struct {
	TicketID  string
	Version   uint64
	Approvals int
	Committed bool
}

// Config carries the ticket lifetime and the logical clock.
type Config struct {
	TTL time.Duration
	Now func() time.Time
}

// JournalRecord is one append only record of the privilege log.
type JournalRecord struct {
	Seq      uint64
	Kind     string
	TicketID string
	Subject  string
	Actor    string
	Version  uint64
	At       time.Time
}

// Serializer serializes privilege checks and commits.
type Serializer struct {
	cfg Config
}

// NewSerializer returns a serializer using cfg.
func NewSerializer(cfg Config) *Serializer {
	return &Serializer{cfg: cfg}
}

// Begin opens a pending ticket for subject.
func (s *Serializer) Begin(subject Subject, change Change) (PrivilegeTicket, error) {
	return PrivilegeTicket{}, errNotImplemented
}

// Approve records one approver on the ticket.
func (s *Serializer) Approve(ticketID string, approver Subject) (PrivilegeTicket, error) {
	return PrivilegeTicket{}, errNotImplemented
}

// Commit applies the change when expectedVersion still matches.
func (s *Serializer) Commit(ticketID string, expectedVersion uint64) (Result, error) {
	return Result{}, errNotImplemented
}

// Cancel aborts a pending ticket.
func (s *Serializer) Cancel(ticketID, reason string) error {
	return errNotImplemented
}

// Recheck verifies that a pending ticket is still valid.
func (s *Serializer) Recheck(ticketID string) error {
	return errNotImplemented
}

// Pending returns the open tickets of subject in Begin order.
func (s *Serializer) Pending(subject Subject) []PrivilegeTicket {
	return nil
}

// Ticket looks a ticket up by id.
func (s *Serializer) Ticket(ticketID string) (PrivilegeTicket, bool) {
	return PrivilegeTicket{}, false
}

// RoleVersion returns the current role version of subjectID.
func (s *Serializer) RoleVersion(subjectID string) uint64 {
	return 0
}

// BumpVersion advances the role version of subjectID by one.
func (s *Serializer) BumpVersion(subjectID string) uint64 {
	return 0
}

// Journal returns the append only privilege log.
func (s *Serializer) Journal() []JournalRecord {
	return nil
}

// Replay rebuilds state from a journal.
func (s *Serializer) Replay(records []JournalRecord) error {
	return errNotImplemented
}
