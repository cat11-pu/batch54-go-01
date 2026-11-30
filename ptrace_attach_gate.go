package task

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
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
func (s TicketState) String() string {
	switch s {
	case TicketIssued:
		return "issued"
	case TicketGranted:
		return "granted"
	case TicketDelivered:
		return "delivered"
	case TicketDenied:
		return "denied"
	case TicketRetryable:
		return "retryable"
	default:
		return "unknown"
	}
}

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
	mu      sync.Mutex
	now     func() time.Time
	nextID  TicketID
	tickets map[TicketID]*PtraceTicket
	holders map[uint32]uint32
}

// NewPtraceGate returns a gate that reads time through now.
func NewPtraceGate(now func() time.Time) *PtraceGate {
	return &PtraceGate{
		now:     now,
		tickets: make(map[TicketID]*PtraceTicket),
		holders: make(map[uint32]uint32),
	}
}

// expired reports whether the ticket has reached its TTL. The caller must
// hold g.mu.
func (g *PtraceGate) expired(t *PtraceTicket) bool {
	return !g.now().Before(t.IssuedAt.Add(TicketTTL))
}

// waiting reports whether the ticket is queued for delivery. The caller must
// hold g.mu.
func waiting(t *PtraceTicket) bool {
	return t.State == TicketIssued || t.State == TicketGranted || t.State == TicketRetryable
}

// Request issues a ticket without occupying the tracee.
func (g *PtraceGate) Request(tracer, tracee uint32, flags uint64) (PtraceTicket, error) {
	if tracer == 0 || tracee == 0 || tracer == tracee {
		return PtraceTicket{}, ErrInvalidPeer
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.nextID++
	tk := &PtraceTicket{
		ID:       g.nextID,
		Tracer:   tracer,
		Tracee:   tracee,
		Flags:    flags,
		State:    TicketIssued,
		IssuedAt: g.now(),
	}
	g.tickets[tk.ID] = tk
	return *tk, nil
}

// Grant admits the ticket for delivery.
func (g *PtraceGate) Grant(id TicketID) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	tk, ok := g.tickets[id]
	if !ok {
		return ErrUnknownTicket
	}
	switch tk.State {
	case TicketGranted:
		return nil
	case TicketDelivered, TicketDenied:
		return ErrTicketState
	}
	if g.expired(tk) {
		return ErrTicketExpired
	}
	tk.State = TicketGranted
	return nil
}

// Deliver attaches the tracer, making it the holder of the tracee.
func (g *PtraceGate) Deliver(id TicketID) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	tk, ok := g.tickets[id]
	if !ok {
		return ErrUnknownTicket
	}
	if holder, taken := g.holders[tk.Tracee]; taken && holder == tk.Tracer {
		return ErrAlreadyHolder
	}
	if tk.State != TicketGranted {
		return ErrTicketNotGranted
	}
	if g.expired(tk) {
		return ErrTicketExpired
	}
	if _, taken := g.holders[tk.Tracee]; taken {
		return ErrTraceeBusy
	}
	g.holders[tk.Tracee] = tk.Tracer
	tk.State = TicketDelivered
	return nil
}

// Deny rejects the ticket with a reason.
func (g *PtraceGate) Deny(id TicketID, reason string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	tk, ok := g.tickets[id]
	if !ok {
		return ErrUnknownTicket
	}
	if tk.State == TicketDelivered {
		return ErrTicketState
	}
	tk.State = TicketDenied
	tk.Reason = reason
	return nil
}

// Release drops the holder of tracee and wakes the head of its queue.
func (g *PtraceGate) Release(tracee uint32) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.holders[tracee]; !ok {
		return nil
	}
	delete(g.holders, tracee)
	var head *PtraceTicket
	for _, tk := range g.tickets {
		if tk.Tracee != tracee || !waiting(tk) {
			continue
		}
		if head == nil || tk.ID < head.ID {
			head = tk
		}
	}
	if head != nil {
		head.State = TicketRetryable
	}
	return nil
}

// Holder reports the tracer currently attached to tracee.
func (g *PtraceGate) Holder(tracee uint32) (uint32, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	holder, ok := g.holders[tracee]
	return holder, ok
}

// Pending returns the number of queued tickets for tracee.
func (g *PtraceGate) Pending(tracee uint32) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, tk := range g.tickets {
		if tk.Tracee == tracee && waiting(tk) {
			n++
		}
	}
	return n
}

// Ticket returns a copy of the stored ticket.
func (g *PtraceGate) Ticket(id TicketID) (PtraceTicket, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	tk, ok := g.tickets[id]
	if !ok {
		return PtraceTicket{}, false
	}
	return *tk, true
}

// Waiters returns the queued tracer ids in ticket order.
func (g *PtraceGate) Waiters(tracee uint32) []uint32 {
	g.mu.Lock()
	defer g.mu.Unlock()
	var queued []*PtraceTicket
	for _, tk := range g.tickets {
		if tk.Tracee == tracee && waiting(tk) {
			queued = append(queued, tk)
		}
	}
	sort.Slice(queued, func(i, j int) bool { return queued[i].ID < queued[j].ID })
	tracers := make([]uint32, len(queued))
	for i, tk := range queued {
		tracers[i] = tk.Tracer
	}
	return tracers
}
