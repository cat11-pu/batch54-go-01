package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-10"
)

type fixedClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFixedClock() *fixedClock {
	return &fixedClock{now: time.Unix(1700000000, 0)}
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fixedClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func TestRequestIssuesTicket(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0x11)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if tk.ID != 1 {
		t.Fatalf("id = %d, want 1", tk.ID)
	}
	if tk.Tracer != 500 || tk.Tracee != 900 || tk.Flags != 0x11 {
		t.Fatalf("ticket = %+v, want tracer 500 tracee 900 flags 0x11", tk)
	}
	if tk.State != impl.TicketIssued {
		t.Fatalf("state = %v, want issued", tk.State)
	}
	if !tk.IssuedAt.Equal(clock.Now()) {
		t.Fatalf("issued at = %v, want %v", tk.IssuedAt, clock.Now())
	}
}

func TestRequestRejectsInvalidPeer(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	if _, err := g.Request(0, 900, 0); !errors.Is(err, impl.ErrInvalidPeer) {
		t.Fatalf("zero tracer: want ErrInvalidPeer, got %v", err)
	}
	if _, err := g.Request(500, 0, 0); !errors.Is(err, impl.ErrInvalidPeer) {
		t.Fatalf("zero tracee: want ErrInvalidPeer, got %v", err)
	}
	if _, err := g.Request(700, 700, 0); !errors.Is(err, impl.ErrInvalidPeer) {
		t.Fatalf("same peer: want ErrInvalidPeer, got %v", err)
	}
}

func TestRequestAssignsIncreasingIDs(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	for i, tracee := range []uint32{10, 11, 12} {
		tk, err := g.Request(500, tracee, 0)
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
		if want := impl.TicketID(i + 1); tk.ID != want {
			t.Fatalf("request %d id = %d, want %d", i, tk.ID, want)
		}
	}
}

func TestGrantMovesTicketToGranted(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := g.Grant(tk.ID); err != nil {
		t.Fatalf("grant: %v", err)
	}
	stored, ok := g.Ticket(tk.ID)
	if !ok {
		t.Fatalf("ticket %d missing", tk.ID)
	}
	if stored.State != impl.TicketGranted {
		t.Fatalf("state = %v, want granted", stored.State)
	}
}

func TestGrantUnknownTicket(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	if err := g.Grant(99); !errors.Is(err, impl.ErrUnknownTicket) {
		t.Fatalf("want ErrUnknownTicket, got %v", err)
	}
}

func TestGrantExpiredTicket(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	clock.Advance(impl.TicketTTL)
	if err := g.Grant(tk.ID); !errors.Is(err, impl.ErrTicketExpired) {
		t.Fatalf("want ErrTicketExpired, got %v", err)
	}
}

func TestDeliverRequiresGrant(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := g.Deliver(tk.ID); !errors.Is(err, impl.ErrTicketNotGranted) {
		t.Fatalf("want ErrTicketNotGranted, got %v", err)
	}
}

func TestDeliverSetsHolder(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := g.Grant(tk.ID); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := g.Deliver(tk.ID); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	holder, ok := g.Holder(900)
	if !ok || holder != 500 {
		t.Fatalf("holder = %d ok=%v, want 500 true", holder, ok)
	}
	stored, _ := g.Ticket(tk.ID)
	if stored.State != impl.TicketDelivered {
		t.Fatalf("state = %v, want delivered", stored.State)
	}
}

func TestDeliverExpiredTicket(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := g.Grant(tk.ID); err != nil {
		t.Fatalf("grant: %v", err)
	}
	clock.Advance(impl.TicketTTL + time.Second)
	if err := g.Deliver(tk.ID); !errors.Is(err, impl.ErrTicketExpired) {
		t.Fatalf("want ErrTicketExpired, got %v", err)
	}
	if _, ok := g.Holder(900); ok {
		t.Fatalf("expired delivery must not register a holder")
	}
}

func TestDenyRecordsReason(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := g.Grant(tk.ID); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := g.Deny(tk.ID, "policy denied"); err != nil {
		t.Fatalf("deny: %v", err)
	}
	stored, ok := g.Ticket(tk.ID)
	if !ok {
		t.Fatalf("ticket %d missing", tk.ID)
	}
	if stored.State != impl.TicketDenied {
		t.Fatalf("state = %v, want denied", stored.State)
	}
	if stored.Reason != "policy denied" {
		t.Fatalf("reason = %q, want policy denied", stored.Reason)
	}
	if _, ok := g.Holder(900); ok {
		t.Fatalf("denied ticket must not register a holder")
	}
}

func TestDenyThenDeliverRejected(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := g.Grant(tk.ID); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := g.Deny(tk.ID, "audit hold"); err != nil {
		t.Fatalf("deny: %v", err)
	}
	if err := g.Deliver(tk.ID); !errors.Is(err, impl.ErrTicketNotGranted) {
		t.Fatalf("want ErrTicketNotGranted, got %v", err)
	}
}

func TestReleaseClearsHolderAndIsIdempotent(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := g.Grant(tk.ID); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := g.Deliver(tk.ID); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if err := g.Release(900); err != nil {
		t.Fatalf("release: %v", err)
	}
	if _, ok := g.Holder(900); ok {
		t.Fatalf("holder still set after release")
	}
	if err := g.Release(900); err != nil {
		t.Fatalf("second release must be nil, got %v", err)
	}
}

func TestPendingCountsPerTracee(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	if _, err := g.Request(500, 20, 0); err != nil {
		t.Fatalf("request tracee 20: %v", err)
	}
	if _, err := g.Request(501, 21, 0); err != nil {
		t.Fatalf("request tracee 21: %v", err)
	}
	if got := g.Pending(20); got != 1 {
		t.Fatalf("pending(20) = %d, want 1", got)
	}
	if got := g.Pending(21); got != 1 {
		t.Fatalf("pending(21) = %d, want 1", got)
	}
	if got := g.Pending(22); got != 0 {
		t.Fatalf("pending(22) = %d, want 0", got)
	}
}

func TestTicketLookupReturnsCopy(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	tk, err := g.Request(500, 900, 0x40)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	stored, ok := g.Ticket(tk.ID)
	if !ok {
		t.Fatalf("ticket %d missing", tk.ID)
	}
	if stored.Tracer != 500 || stored.Tracee != 900 || stored.Flags != 0x40 {
		t.Fatalf("ticket = %+v, want the issued fields", stored)
	}
	stored.Reason = "mutated"
	again, _ := g.Ticket(tk.ID)
	if again.Reason != "" {
		t.Fatalf("mutating the returned copy leaked into the gate: %q", again.Reason)
	}
	if _, ok := g.Ticket(12345); ok {
		t.Fatalf("unknown ticket reported as present")
	}
}

func TestConcurrentRequestAssignsUniqueIDs(t *testing.T) {
	clock := newFixedClock()
	g := impl.NewPtraceGate(clock.Now)
	const goroutines = 40
	ids := make(chan impl.TicketID, goroutines)
	errs := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			tk, err := g.Request(500, uint32(1000+n), 0)
			if err != nil {
				errs <- fmt.Errorf("request %d: %w", n, err)
				return
			}
			ids <- tk.ID
		}(i)
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent request: %v", err)
	}
	seen := make(map[impl.TicketID]bool, goroutines)
	for id := range ids {
		if id == 0 {
			t.Fatalf("ticket id 0 must not be assigned")
		}
		if seen[id] {
			t.Fatalf("duplicate ticket id %d", id)
		}
		seen[id] = true
	}
	if len(seen) != goroutines {
		t.Fatalf("unique ids = %d, want %d", len(seen), goroutines)
	}
}
