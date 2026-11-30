package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-07"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func issueTicket(t *testing.T, g *impl.RenewalGuard, req impl.TicketRequest) impl.RenewableTicket {
	t.Helper()
	tk, err := g.Issue(req)
	if err != nil {
		t.Fatalf("Issue(%+v): %v", req, err)
	}
	return tk
}

func TestIssueSetsWindowAndRenewTill(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	t0 := c.Now()
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 7 * 24 * time.Hour,
		Renewable: true,
	})
	if tk.ID == "" || tk.Blob == "" {
		t.Fatalf("issue returned empty ID/blob: %+v", tk)
	}
	if !tk.StartTime.Equal(t0) {
		t.Fatalf("start = %v, want %v", tk.StartTime, t0)
	}
	if !tk.EndTime.Equal(t0.Add(10 * time.Hour)) {
		t.Fatalf("end = %v, want %v", tk.EndTime, t0.Add(10*time.Hour))
	}
	if !tk.RenewTill.Equal(t0.Add(7 * 24 * time.Hour)) {
		t.Fatalf("renewTill = %v, want %v", tk.RenewTill, t0.Add(7*24*time.Hour))
	}
	if tk.State != impl.TicketStateIssued {
		t.Fatalf("state = %q, want %q", tk.State, impl.TicketStateIssued)
	}
	if !tk.Renewable {
		t.Fatalf("ticket lost renewable flag")
	}
}

func TestIssueRejectsEmptyPrincipal(t *testing.T) {
	g := impl.NewRenewalGuard(newFakeClock().Now)
	_, err := g.Issue(impl.TicketRequest{Principal: "", Lifetime: time.Hour, Renewable: false})
	if !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("empty principal: got %v, want ErrInvalidInput", err)
	}
}

func TestIssueRejectsRenewTillShorterThanLifetime(t *testing.T) {
	g := impl.NewRenewalGuard(newFakeClock().Now)
	_, err := g.Issue(impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 5 * time.Hour,
		Renewable: true,
	})
	if !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("renewTill before end: got %v, want ErrInvalidInput", err)
	}
}

func TestRenewRejectsWellBeforeHalfLife(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 7 * 24 * time.Hour,
		Renewable: true,
	})
	c.Advance(time.Hour)
	_, err := g.Renew(tk.Blob, impl.Authenticator{Principal: "alice", Timestamp: c.Now(), Usec: 1})
	if !errors.Is(err, impl.ErrTooEarly) {
		t.Fatalf("renew at 1h: got %v, want ErrTooEarly", err)
	}
}

func TestRenewAfterHalfLifeExtendsEndTime(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	t0 := c.Now()
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 7 * 24 * time.Hour,
		Renewable: true,
	})
	c.Advance(6 * time.Hour)
	now := c.Now()
	got, err := g.Renew(tk.Blob, impl.Authenticator{Principal: "alice", Timestamp: now, Usec: 2})
	if err != nil {
		t.Fatalf("Renew at 6h: %v", err)
	}
	if !got.EndTime.Equal(now.Add(10 * time.Hour)) {
		t.Fatalf("renewed end = %v, want %v", got.EndTime, now.Add(10*time.Hour))
	}
	if !got.StartTime.Equal(now) {
		t.Fatalf("renewed start = %v, want %v", got.StartTime, now)
	}
	if !got.RenewTill.Equal(t0.Add(7 * 24 * time.Hour)) {
		t.Fatalf("renewTill moved to %v", got.RenewTill)
	}
	if got.State != impl.TicketStateRenewed {
		t.Fatalf("state = %q, want %q", got.State, impl.TicketStateRenewed)
	}
}

func TestRenewRejectsAfterEndTimeAndExpire(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 7 * 24 * time.Hour,
		Renewable: true,
	})
	c.Advance(10 * time.Hour)
	expired := g.Expire(c.Now())
	if len(expired) != 1 || expired[0] != tk.ID {
		t.Fatalf("Expire = %v, want [%s]", expired, tk.ID)
	}
	got, ok := g.Ticket(tk.ID)
	if !ok {
		t.Fatalf("Ticket(%q) not found", tk.ID)
	}
	if got.State != impl.TicketStateExpired {
		t.Fatalf("state after expire = %q, want %q", got.State, impl.TicketStateExpired)
	}
	if again := g.Expire(c.Now()); len(again) != 0 {
		t.Fatalf("second Expire = %v, want empty", again)
	}
	_, err := g.Renew(tk.Blob, impl.Authenticator{Principal: "alice", Timestamp: c.Now(), Usec: 3})
	if !errors.Is(err, impl.ErrTicketExpired) {
		t.Fatalf("renew expired: got %v, want ErrTicketExpired", err)
	}
}

func TestRenewRejectsUnknownBlob(t *testing.T) {
	g := impl.NewRenewalGuard(newFakeClock().Now)
	_, err := g.Renew("blob-missing", impl.Authenticator{Principal: "alice", Timestamp: newFakeClock().Now(), Usec: 4})
	if !errors.Is(err, impl.ErrTicketNotFound) {
		t.Fatalf("unknown blob: got %v, want ErrTicketNotFound", err)
	}
}

func TestRenewRejectsNonRenewableTicket(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		Renewable: false,
	})
	c.Advance(6 * time.Hour)
	_, err := g.Renew(tk.Blob, impl.Authenticator{Principal: "alice", Timestamp: c.Now(), Usec: 5})
	if !errors.Is(err, impl.ErrNotRenewable) {
		t.Fatalf("non-renewable: got %v, want ErrNotRenewable", err)
	}
}

func TestCheckReplayAcceptsFreshAuthenticator(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	if err := g.CheckReplay("alice", c.Now(), 6); err != nil {
		t.Fatalf("fresh authenticator: %v", err)
	}
}

func TestCheckReplayRejectsDuplicate(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	now := c.Now()
	if err := g.CheckReplay("alice", now, 7); err != nil {
		t.Fatalf("first check: %v", err)
	}
	if err := g.CheckReplay("alice", now, 7); !errors.Is(err, impl.ErrAuthenticatorReplay) {
		t.Fatalf("duplicate: got %v, want ErrAuthenticatorReplay", err)
	}
}

func TestCheckReplayRejectsClockSkew(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	now := c.Now()
	if err := g.CheckReplay("alice", now.Add(-301*time.Second), 8); !errors.Is(err, impl.ErrClockSkew) {
		t.Fatalf("stale timestamp: got %v, want ErrClockSkew", err)
	}
	if err := g.CheckReplay("alice", now.Add(301*time.Second), 9); !errors.Is(err, impl.ErrClockSkew) {
		t.Fatalf("future timestamp: got %v, want ErrClockSkew", err)
	}
	if err := g.CheckReplay("alice", now.Add(-100*time.Second), 10); err != nil {
		t.Fatalf("within window: %v", err)
	}
}

func TestCheckReplayConcurrentSingleWinner(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	now := c.Now()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func(idx int) {
			defer wg.Done()
			errs[idx] = g.CheckReplay("alice", now, 11)
		}(i)
	}
	wg.Wait()
	okCount := 0
	replayCount := 0
	for _, err := range errs {
		switch {
		case err == nil:
			okCount++
		case errors.Is(err, impl.ErrAuthenticatorReplay):
			replayCount++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if okCount != 1 || replayCount != 1 {
		t.Fatalf("ok=%d replay=%d, want 1/1", okCount, replayCount)
	}
}

func TestRenewRejectsPrincipalMismatch(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 7 * 24 * time.Hour,
		Renewable: true,
	})
	c.Advance(6 * time.Hour)
	_, err := g.Renew(tk.Blob, impl.Authenticator{Principal: "bob", Timestamp: c.Now(), Usec: 12})
	if !errors.Is(err, impl.ErrPrincipalMismatch) {
		t.Fatalf("principal mismatch: got %v, want ErrPrincipalMismatch", err)
	}
}

func TestRenewRejectsStaleKeyGeneration(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 7 * 24 * time.Hour,
		Renewable: true,
	})
	if err := g.SetKeyGeneration(2); err != nil {
		t.Fatalf("SetKeyGeneration(2): %v", err)
	}
	if err := g.SetKeyGeneration(2); !errors.Is(err, impl.ErrKeyGenerationInvalid) {
		t.Fatalf("repeat generation: got %v, want ErrKeyGenerationInvalid", err)
	}
	c.Advance(6 * time.Hour)
	_, err := g.Renew(tk.Blob, impl.Authenticator{Principal: "alice", Timestamp: c.Now(), Usec: 13})
	if !errors.Is(err, impl.ErrKeyGenerationStale) {
		t.Fatalf("stale generation: got %v, want ErrKeyGenerationStale", err)
	}
}

func TestSnapshotRestoreKeepsTicketsAndReplay(t *testing.T) {
	c := newFakeClock()
	g := impl.NewRenewalGuard(c.Now)
	tk := issueTicket(t, g, impl.TicketRequest{
		Principal: "alice",
		Lifetime:  10 * time.Hour,
		RenewTill: 7 * 24 * time.Hour,
		Renewable: true,
	})
	c.Advance(6 * time.Hour)
	now := c.Now()
	if err := g.CheckReplay("alice", now, 14); err != nil {
		t.Fatalf("CheckReplay: %v", err)
	}
	if _, err := g.Renew(tk.Blob, impl.Authenticator{Principal: "alice", Timestamp: now, Usec: 15}); err != nil {
		t.Fatalf("Renew: %v", err)
	}
	state, err := g.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored := impl.NewRenewalGuard(c.Now)
	if err := restored.Restore(state); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.Tickets(); got != 1 {
		t.Fatalf("restored tickets = %d, want 1", got)
	}
	if rem := restored.Remaining(tk.ID); rem != 10*time.Hour {
		t.Fatalf("restored remaining = %v, want 10h", rem)
	}
	got, ok := restored.Ticket(tk.ID)
	if !ok {
		t.Fatalf("restored ticket missing")
	}
	if !got.RenewTill.Equal(tk.RenewTill) {
		t.Fatalf("renewTill after restore = %v, want %v", got.RenewTill, tk.RenewTill)
	}
	if err := restored.CheckReplay("alice", now, 14); !errors.Is(err, impl.ErrAuthenticatorReplay) {
		t.Fatalf("replay after restore: got %v, want ErrAuthenticatorReplay", err)
	}
}
