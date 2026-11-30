package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidPeer      = errors.New("invalid tracer or tracee")
	ErrUnknownTicket    = errors.New("unknown ticket")
	ErrTicketState      = errors.New("bad ticket state")
	ErrTicketExpired    = errors.New("ticket expired")
	ErrTicketNotGranted = errors.New("ticket not granted")
	ErrTraceeBusy       = errors.New("tracee already traced")
	ErrAlreadyHolder    = errors.New("tracer already holds tracee")
)

// TicketTTL is how long a ticket stays deliverable after it was issued.
const TicketTTL = 10 * time.Second

// TicketID identifies one attach ticket.
type TicketID uint64

// TicketState is the lifecycle stage of a ticket.
type TicketState int

const (
	TicketIssued TicketState = iota
	TicketGranted
	TicketDelivered
	TicketDenied
	TicketRetryable
)

// String renders the state as a short lowercase word.
func (s TicketState) String() string { return "" }

// PtraceTicket is one issued attach ticket.
type PtraceTicket struct {
	ID       TicketID
	Tracer   uint32
	Tracee   uint32
	Flags    uint64
	State    TicketState
	IssuedAt time.Time
	Reason   string
}

// PtraceGate coordinates attach requests against tracees.
type PtraceGate struct {
	now func() time.Time
}

// NewPtraceGate returns a gate that reads time through now.
func NewPtraceGate(now func() time.Time) *PtraceGate { return &PtraceGate{now: now} }

// Request issues a ticket without occupying the tracee.
func (g *PtraceGate) Request(tracer, tracee uint32, flags uint64) (PtraceTicket, error) {
	return PtraceTicket{}, errNotImplemented
}

// Grant admits the ticket for delivery.
func (g *PtraceGate) Grant(id TicketID) error { return errNotImplemented }

// Deliver attaches the tracer, making it the holder of the tracee.
func (g *PtraceGate) Deliver(id TicketID) error { return errNotImplemented }

// Deny rejects the ticket with a reason.
func (g *PtraceGate) Deny(id TicketID, reason string) error { return errNotImplemented }

// Release drops the holder of tracee and wakes the head of its queue.
func (g *PtraceGate) Release(tracee uint32) error { return errNotImplemented }

// Holder reports the tracer currently attached to tracee.
func (g *PtraceGate) Holder(tracee uint32) (uint32, bool) { return 0, false }

// Pending returns the number of queued tickets for tracee.
func (g *PtraceGate) Pending(tracee uint32) int { return 0 }

// Ticket returns a copy of the stored ticket.
func (g *PtraceGate) Ticket(id TicketID) (PtraceTicket, bool) { return PtraceTicket{}, false }

// Waiters returns the queued tracer ids in ticket order.
func (g *PtraceGate) Waiters(tracee uint32) []uint32 { return nil }
