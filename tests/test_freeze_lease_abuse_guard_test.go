package task

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-r2"
)

func newFreezeGuard() *impl.FreezeLeaseGuard {
	return impl.NewFreezeLeaseGuard(impl.FreezePolicy{
		MaxRenewals: 3,
		MaxHold:     10 * time.Minute,
	})
}

func TestAcquireRejectsInvalidOwnerAndTTL(t *testing.T) {
	g := newFreezeGuard()
	if _, err := g.Acquire("", time.Minute); !errors.Is(err, impl.ErrInvalidLease) {
		t.Fatalf("want ErrInvalidLease for empty owner, got %v", err)
	}
	if _, err := g.Acquire("svc-a", 0); !errors.Is(err, impl.ErrInvalidLease) {
		t.Fatalf("want ErrInvalidLease for zero ttl, got %v", err)
	}
	if _, err := g.Acquire("svc-a", -time.Second); !errors.Is(err, impl.ErrInvalidLease) {
		t.Fatalf("want ErrInvalidLease for negative ttl, got %v", err)
	}
}

func TestAcquireRejectsSecondOwnerWhileFrozen(t *testing.T) {
	g := newFreezeGuard()
	if _, err := g.Acquire("svc-a", time.Minute); err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if _, err := g.Acquire("svc-b", time.Minute); !errors.Is(err, impl.ErrFrozen) {
		t.Fatalf("want ErrFrozen for second owner, got %v", err)
	}
	if owner, ok := g.Holder(); !ok || owner != "svc-a" {
		t.Fatalf("holder must stay svc-a, got %q ok=%v", owner, ok)
	}
}

func TestAcquireReturnsLeaseFields(t *testing.T) {
	g := newFreezeGuard()
	l, err := g.Acquire("svc-a", 2*time.Minute)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if l.ID == "" {
		t.Fatal("lease id must not be empty")
	}
	if l.Owner != "svc-a" || l.TTL != 2*time.Minute || l.Renewals != 0 {
		t.Fatalf("unexpected lease fields: %+v", l)
	}
	if l.ExpiresAt.Sub(l.IssuedAt) != 2*time.Minute {
		t.Fatalf("want expiry = issue + ttl, got %v", l.ExpiresAt.Sub(l.IssuedAt))
	}
}

func TestHolderReflectsLeaseState(t *testing.T) {
	g := newFreezeGuard()
	if owner, ok := g.Holder(); ok || owner != "" {
		t.Fatalf("fresh guard must have no holder, got %q ok=%v", owner, ok)
	}
	if _, err := g.Acquire("svc-a", time.Minute); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if owner, ok := g.Holder(); !ok || owner != "svc-a" {
		t.Fatalf("want holder svc-a, got %q ok=%v", owner, ok)
	}
}

func TestRenewExtendsExpiryAndCounts(t *testing.T) {
	g := newFreezeGuard()
	l1, err := g.Acquire("svc-a", time.Minute)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	l2, err := g.Renew(l1)
	if err != nil {
		t.Fatalf("renew: %v", err)
	}
	if l2.ID != l1.ID || l2.Owner != "svc-a" || l2.Renewals != 1 {
		t.Fatalf("unexpected renewed lease: %+v", l2)
	}
	if !l2.ExpiresAt.After(l1.ExpiresAt) {
		t.Fatalf("renew must extend expiry: %v vs %v", l2.ExpiresAt, l1.ExpiresAt)
	}
	if st := g.Stats(); st.Renewed != 1 {
		t.Fatalf("want renewed=1, got %+v", st)
	}
}

func TestRenewRejectsUnknownLease(t *testing.T) {
	g := newFreezeGuard()
	_, err := g.Renew(impl.FreezeLease{ID: "lease-404", Owner: "svc-x", TTL: time.Minute})
	if !errors.Is(err, impl.ErrLeaseNotFound) {
		t.Fatalf("want ErrLeaseNotFound, got %v", err)
	}
}

func TestReleaseRejectsMismatchedLease(t *testing.T) {
	g := newFreezeGuard()
	l, err := g.Acquire("svc-a", time.Minute)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	bad := l
	bad.Owner = "svc-b"
	if err := g.Release(bad); !errors.Is(err, impl.ErrLeaseNotFound) {
		t.Fatalf("want ErrLeaseNotFound for mismatched lease, got %v", err)
	}
	if owner, ok := g.Holder(); !ok || owner != "svc-a" {
		t.Fatalf("holder must stay svc-a, got %q ok=%v", owner, ok)
	}
}

func TestReleaseAllowsNextAcquire(t *testing.T) {
	g := newFreezeGuard()
	l, err := g.Acquire("svc-a", time.Minute)
	if err != nil {
		t.Fatalf("acquire svc-a: %v", err)
	}
	if err := g.Release(l); err != nil {
		t.Fatalf("release svc-a: %v", err)
	}
	if owner, ok := g.Holder(); ok || owner != "" {
		t.Fatalf("want no holder after release, got %q ok=%v", owner, ok)
	}
	if _, err := g.Acquire("svc-b", time.Minute); err != nil {
		t.Fatalf("acquire svc-b after release: %v", err)
	}
	st := g.Stats()
	if st.Acquired != 2 || st.Released != 1 || st.Reclaimed != 0 {
		t.Fatalf("want acquired=2 released=1 reclaimed=0, got %+v", st)
	}
}

func TestWriterTicketRequiresOwner(t *testing.T) {
	g := newFreezeGuard()
	if _, err := g.WriterTicket(""); !errors.Is(err, impl.ErrInvalidLease) {
		t.Fatalf("want ErrInvalidLease for empty writer, got %v", err)
	}
}

func TestWriterTicketIsIdempotentPerOwner(t *testing.T) {
	g := newFreezeGuard()
	if _, err := g.Acquire("svc-a", time.Minute); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	t1, err := g.WriterTicket("writer-a")
	if err != nil {
		t.Fatalf("ticket writer-a: %v", err)
	}
	t2, err := g.WriterTicket("writer-a")
	if err != nil {
		t.Fatalf("second ticket writer-a: %v", err)
	}
	if t1.ID == "" || t1.ID != t2.ID {
		t.Fatalf("same writer must keep one ticket, got %q and %q", t1.ID, t2.ID)
	}
	if got := g.Pending(); got != 1 {
		t.Fatalf("want pending=1, got %d", got)
	}
	t3, err := g.WriterTicket("writer-b")
	if err != nil {
		t.Fatalf("ticket writer-b: %v", err)
	}
	if t3.ID == t1.ID {
		t.Fatalf("different writers must get different tickets, both %q", t1.ID)
	}
	if got := g.Pending(); got != 2 {
		t.Fatalf("want pending=2, got %d", got)
	}
}

func TestWriterGrantedOnlyAfterFreezeReleased(t *testing.T) {
	g := newFreezeGuard()
	l, err := g.Acquire("svc-a", time.Minute)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	tk, err := g.WriterTicket("writer-a")
	if err != nil {
		t.Fatalf("ticket: %v", err)
	}
	if g.Granted(tk) {
		t.Fatal("writer must not be granted while the freeze is held")
	}
	if err := g.Release(l); err != nil {
		t.Fatalf("release: %v", err)
	}
	if !g.Granted(tk) {
		t.Fatal("waiting writer must be granted after the freeze is released")
	}
	if got := g.Pending(); got != 0 {
		t.Fatalf("granted writer must leave the queue, pending=%d", got)
	}
}

func TestSweepReclaimsExpiredLease(t *testing.T) {
	g := newFreezeGuard()
	if _, err := g.Acquire("svc-a", 50*time.Millisecond); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	reclaimed := g.Sweep(time.Now().Add(time.Minute))
	if len(reclaimed) != 1 || reclaimed[0] != "svc-a" {
		t.Fatalf("want [svc-a] reclaimed, got %v", reclaimed)
	}
	if _, ok := g.Holder(); ok {
		t.Fatal("holder must be cleared after sweep")
	}
	if st := g.Stats(); st.Reclaimed != 1 {
		t.Fatalf("want reclaimed=1, got %+v", st)
	}
}

func TestSweepEnforcesMaxHold(t *testing.T) {
	g := impl.NewFreezeLeaseGuard(impl.FreezePolicy{MaxRenewals: 3, MaxHold: 10 * time.Minute})
	if _, err := g.Acquire("svc-a", time.Hour); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	reclaimed := g.Sweep(time.Now().Add(11 * time.Minute))
	if len(reclaimed) != 1 || reclaimed[0] != "svc-a" {
		t.Fatalf("lease beyond MaxHold must be reclaimed, got %v", reclaimed)
	}
	if _, ok := g.Holder(); ok {
		t.Fatal("holder must be cleared after max hold sweep")
	}
}

func TestSnapshotRestorePreservesState(t *testing.T) {
	g := newFreezeGuard()
	l, err := g.Acquire("svc-a", time.Minute)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	tk, err := g.WriterTicket("writer-a")
	if err != nil {
		t.Fatalf("ticket: %v", err)
	}
	snap, err := g.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if !json.Valid(snap) {
		t.Fatalf("snapshot must be valid json: %q", snap)
	}
	h := newFreezeGuard()
	if err := h.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if owner, ok := h.Holder(); !ok || owner != "svc-a" {
		t.Fatalf("want restored holder svc-a, got %q ok=%v", owner, ok)
	}
	if got := h.Pending(); got != 1 {
		t.Fatalf("want restored pending=1, got %d", got)
	}
	if h.Granted(tk) {
		t.Fatal("restored writer must still be waiting")
	}
	if h.Stats() != g.Stats() {
		t.Fatalf("stats must survive restore: want %+v, got %+v", g.Stats(), h.Stats())
	}
	if err := h.Release(l); err != nil {
		t.Fatalf("release restored lease: %v", err)
	}
	if _, ok := h.Holder(); ok {
		t.Fatal("holder must be cleared after releasing the restored lease")
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	g := newFreezeGuard()
	if err := g.Restore([]byte(`{"leases":`)); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("want ErrCorruptSnapshot for malformed json, got %v", err)
	}
}
