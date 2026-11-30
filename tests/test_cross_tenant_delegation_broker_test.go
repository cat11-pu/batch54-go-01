package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-09"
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

func baseRequest() impl.DelegationRequest {
	return impl.DelegationRequest{
		SourceTenant: "tenant-a",
		TargetTenant: "tenant-b",
		Principal:    "svc-billing",
		Scopes:       []string{"billing.read"},
		TTL:          2 * time.Hour,
		Depth:        1,
	}
}

func mustScopes(t *testing.T, b *impl.DelegationBroker) {
	t.Helper()
	if err := b.SetDelegableScope("tenant-a", []string{"billing.read", "billing.write"}); err != nil {
		t.Fatalf("SetDelegableScope: %v", err)
	}
	if err := b.SetAllowedScope("tenant-b", []string{"billing.read"}); err != nil {
		t.Fatalf("SetAllowedScope: %v", err)
	}
}

func mustPartners(t *testing.T, b *impl.DelegationBroker) {
	t.Helper()
	if err := b.SetPartner("tenant-a", "tenant-b", true); err != nil {
		t.Fatalf("SetPartner a->b: %v", err)
	}
	if err := b.SetPartner("tenant-b", "tenant-a", true); err != nil {
		t.Fatalf("SetPartner b->a: %v", err)
	}
}

func mustRequest(t *testing.T, b *impl.DelegationBroker, req impl.DelegationRequest) impl.DelegationTicket {
	t.Helper()
	tk, err := b.Request(req)
	if err != nil {
		t.Fatalf("Request(%+v): %v", req, err)
	}
	return tk
}

func mustApprove(t *testing.T, b *impl.DelegationBroker, ticketID, approver string) {
	t.Helper()
	if err := b.Approve(ticketID, approver); err != nil {
		t.Fatalf("Approve(%s): %v", ticketID, err)
	}
}

func mustActivate(t *testing.T, b *impl.DelegationBroker, ticketID string) impl.Grant {
	t.Helper()
	code, ok := b.ActivationCode(ticketID)
	if !ok || code == "" {
		t.Fatalf("ActivationCode(%s) = %q, %v", ticketID, code, ok)
	}
	g, err := b.Activate(ticketID, code)
	if err != nil {
		t.Fatalf("Activate(%s): %v", ticketID, err)
	}
	return g
}

func TestRequestRequiresBothPartnerDirections(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	if err := b.SetPartner("tenant-a", "tenant-b", true); err != nil {
		t.Fatalf("SetPartner a->b: %v", err)
	}
	if _, err := b.Request(baseRequest()); !errors.Is(err, impl.ErrPartnerMissing) {
		t.Fatalf("single direction: got %v, want ErrPartnerMissing", err)
	}
	if err := b.SetPartner("tenant-b", "tenant-a", true); err != nil {
		t.Fatalf("SetPartner b->a: %v", err)
	}
	if _, err := b.Request(baseRequest()); err != nil {
		t.Fatalf("both directions: %v", err)
	}
}

func TestRequestCreatesTicketInRequestedState(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	if tk.ID == "" {
		t.Fatalf("empty ticket ID")
	}
	if tk.State != impl.TicketRequested {
		t.Fatalf("state = %q, want %q", tk.State, impl.TicketRequested)
	}
	if len(tk.Scopes) != 1 || tk.Scopes[0] != "billing.read" {
		t.Fatalf("scopes = %v, want [billing.read]", tk.Scopes)
	}
	if !tk.ExpiresAt.Equal(c.Now().Add(2 * time.Hour)) {
		t.Fatalf("expiresAt = %v, want %v", tk.ExpiresAt, c.Now().Add(2*time.Hour))
	}
	if tk.Depth != 1 {
		t.Fatalf("depth = %d, want 1", tk.Depth)
	}
}

func TestRequestRejectsTTLOverLimit(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	req := baseRequest()
	req.TTL = 25 * time.Hour
	if _, err := b.Request(req); !errors.Is(err, impl.ErrLifetimeExceeded) {
		t.Fatalf("25h TTL: got %v, want ErrLifetimeExceeded", err)
	}
}

func TestRequestRejectsExcessiveDepth(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	deep := baseRequest()
	deep.Depth = 3
	if _, err := b.Request(deep); !errors.Is(err, impl.ErrDepthExceeded) {
		t.Fatalf("depth 3: got %v, want ErrDepthExceeded", err)
	}
	ok := baseRequest()
	ok.Depth = 2
	if _, err := b.Request(ok); err != nil {
		t.Fatalf("depth 2: %v", err)
	}
}

func TestRequestRejectsEmptyScopes(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	req := baseRequest()
	req.Scopes = nil
	if _, err := b.Request(req); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("empty scopes: got %v, want ErrInvalidInput", err)
	}
}

func TestApproveTransitionsTicket(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	got, ok := b.Get(tk.ID)
	if !ok {
		t.Fatalf("Get(%s) not found", tk.ID)
	}
	if got.State != impl.TicketApproved {
		t.Fatalf("state = %q, want %q", got.State, impl.TicketApproved)
	}
	if got.Approver != "carol" {
		t.Fatalf("approver = %q, want carol", got.Approver)
	}
}

func TestApproveTwiceRejected(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	if err := b.Approve(tk.ID, "dave"); !errors.Is(err, impl.ErrInvalidState) {
		t.Fatalf("second approve: got %v, want ErrInvalidState", err)
	}
}

func TestActivateRejectsWrongCode(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	if _, err := b.Activate(tk.ID, "code-bogus"); !errors.Is(err, impl.ErrInvalidCode) {
		t.Fatalf("wrong code: got %v, want ErrInvalidCode", err)
	}
	got, ok := b.Get(tk.ID)
	if !ok || got.State != impl.TicketApproved {
		t.Fatalf("ticket after wrong code = %+v, want approved", got)
	}
}

func TestActivateCreatesGrant(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	g := mustActivate(t, b, tk.ID)
	if g.ID == "" || g.TicketID != tk.ID {
		t.Fatalf("grant = %+v", g)
	}
	if g.State != impl.GrantActive {
		t.Fatalf("grant state = %q, want %q", g.State, impl.GrantActive)
	}
	if g.Principal != "svc-billing" || len(g.Scopes) != 1 || g.Scopes[0] != "billing.read" {
		t.Fatalf("grant principal/scopes = %q/%v", g.Principal, g.Scopes)
	}
	got, ok := b.Get(tk.ID)
	if !ok || got.State != impl.TicketActivated {
		t.Fatalf("ticket after activate = %+v", got)
	}
}

func TestActivateAfterExpiryRejected(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	code, ok := b.ActivationCode(tk.ID)
	if !ok || code == "" {
		t.Fatalf("ActivationCode(%s) = %q, %v", tk.ID, code, ok)
	}
	c.Advance(3 * time.Hour)
	if _, err := b.Activate(tk.ID, code); !errors.Is(err, impl.ErrTicketExpired) {
		t.Fatalf("expired ticket: got %v, want ErrTicketExpired", err)
	}
}

func TestRevokeCascadesGrantAndIsIdempotent(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	g := mustActivate(t, b, tk.ID)
	revoked := b.Revoke(tk.ID, "offboarding")
	if len(revoked) != 1 || revoked[0] != g.ID {
		t.Fatalf("revoked = %v, want [%s]", revoked, g.ID)
	}
	if got, ok := b.Grant(tk.ID); !ok || got.State != impl.GrantRevoked {
		t.Fatalf("grant after revoke = %+v", got)
	}
	if got, ok := b.Get(tk.ID); !ok || got.State != impl.TicketRevoked {
		t.Fatalf("ticket after revoke = %+v", got)
	}
	if again := b.Revoke(tk.ID, "offboarding"); len(again) != 0 {
		t.Fatalf("second revoke = %v, want empty", again)
	}
}

func TestPartnerDeactivationRevokesActiveGrant(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	mustActivate(t, b, tk.ID)
	if err := b.SetPartner("tenant-a", "tenant-b", false); err != nil {
		t.Fatalf("SetPartner(false): %v", err)
	}
	if got, ok := b.Grant(tk.ID); !ok || got.State != impl.GrantRevoked {
		t.Fatalf("grant after partner off = %+v, want revoked", got)
	}
	if got, ok := b.Get(tk.ID); !ok || got.State != impl.TicketRevoked {
		t.Fatalf("ticket after partner off = %+v, want revoked", got)
	}
}

func TestRequestAfterPartnerDeactivationFails(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	if err := b.SetPartner("tenant-b", "tenant-a", false); err != nil {
		t.Fatalf("SetPartner(false): %v", err)
	}
	if _, err := b.Request(baseRequest()); !errors.Is(err, impl.ErrPartnerMissing) {
		t.Fatalf("request after deactivation: got %v, want ErrPartnerMissing", err)
	}
}

func TestSnapshotRestorePreservesApprovedTicketAndCode(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	mustApprove(t, b, tk.ID, "carol")
	code, ok := b.ActivationCode(tk.ID)
	if !ok || code == "" {
		t.Fatalf("ActivationCode(%s) = %q, %v", tk.ID, code, ok)
	}
	state, err := b.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored := impl.NewDelegationBroker(c.Now)
	if err := restored.Restore(state); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.Tickets(); got != 1 {
		t.Fatalf("restored tickets = %d, want 1", got)
	}
	g, err := restored.Activate(tk.ID, code)
	if err != nil {
		t.Fatalf("Activate after restore: %v", err)
	}
	if g.State != impl.GrantActive {
		t.Fatalf("grant state = %q, want %q", g.State, impl.GrantActive)
	}
}

func TestActivateBeforeApproveRejected(t *testing.T) {
	c := newFakeClock()
	b := impl.NewDelegationBroker(c.Now)
	mustScopes(t, b)
	mustPartners(t, b)
	tk := mustRequest(t, b, baseRequest())
	if _, err := b.Activate(tk.ID, "code-any"); !errors.Is(err, impl.ErrInvalidState) {
		t.Fatalf("activate before approve: got %v, want ErrInvalidState", err)
	}
}
