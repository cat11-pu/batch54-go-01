package task

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-r3"
)

func newSessionGuard() *impl.SessionQuotaGuard {
	return impl.NewSessionQuotaGuard(impl.SessionQuotaPolicy{
		DefaultQuota: 2,
		IdleTimeout:  10 * time.Minute,
	})
}

func TestAcquireRejectsEmptyIDs(t *testing.T) {
	g := newSessionGuard()
	if _, err := g.Acquire("", "d1"); !errors.Is(err, impl.ErrInvalidSession) {
		t.Fatalf("want ErrInvalidSession for empty user, got %v", err)
	}
	if _, err := g.Acquire("u1", ""); !errors.Is(err, impl.ErrInvalidSession) {
		t.Fatalf("want ErrInvalidSession for empty device, got %v", err)
	}
}

func TestAcquireReturnsSlotAndCountsUsed(t *testing.T) {
	g := newSessionGuard()
	slot, err := g.Acquire("u1", "d1")
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if slot.ID == "" || slot.UserID != "u1" || slot.DeviceID != "d1" {
		t.Fatalf("unexpected slot: %+v", slot)
	}
	if slot.LastSeen != slot.IssuedAt {
		t.Fatalf("new slot must start with last seen = issued at, got %v vs %v", slot.LastSeen, slot.IssuedAt)
	}
	if got := g.Used("u1"); got != 1 {
		t.Fatalf("want used=1, got %d", got)
	}
	st := g.Stats()
	if st.Acquired != 1 || st.Active != 1 {
		t.Fatalf("want acquired=1 active=1, got %+v", st)
	}
}

func TestAcquireDistinctDevicesOccupyQuota(t *testing.T) {
	g := newSessionGuard()
	a, err := g.Acquire("u1", "d1")
	if err != nil {
		t.Fatalf("acquire d1: %v", err)
	}
	b, err := g.Acquire("u1", "d2")
	if err != nil {
		t.Fatalf("acquire d2: %v", err)
	}
	if a.ID == "" || a.ID == b.ID {
		t.Fatalf("different devices must get different slots, got %q and %q", a.ID, b.ID)
	}
	if got := g.Used("u1"); got != 2 {
		t.Fatalf("want used=2, got %d", got)
	}
	if list := g.List("u1"); len(list) != 2 {
		t.Fatalf("want 2 listed slots, got %d", len(list))
	}
}

func TestAcquireRejectsWhenQuotaFull(t *testing.T) {
	g := newSessionGuard()
	if _, err := g.Acquire("u1", "d1"); err != nil {
		t.Fatalf("acquire d1: %v", err)
	}
	if _, err := g.Acquire("u1", "d2"); err != nil {
		t.Fatalf("acquire d2: %v", err)
	}
	if _, err := g.Acquire("u1", "d3"); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("want ErrQuotaExceeded for third device, got %v", err)
	}
	if got := g.Used("u1"); got != 2 {
		t.Fatalf("rejected acquire must not occupy quota, used=%d", got)
	}
	if st := g.Stats(); st.Acquired != 2 {
		t.Fatalf("want acquired=2, got %+v", st)
	}
}

func TestQuotaIsolatedPerUser(t *testing.T) {
	g := newSessionGuard()
	if _, err := g.Acquire("u1", "d1"); err != nil {
		t.Fatalf("acquire u1: %v", err)
	}
	if _, err := g.Acquire("u2", "d1"); err != nil {
		t.Fatalf("acquire u2 d1: %v", err)
	}
	if _, err := g.Acquire("u2", "d2"); err != nil {
		t.Fatalf("acquire u2 d2: %v", err)
	}
	if got := g.Used("u1"); got != 1 {
		t.Fatalf("want u1 used=1, got %d", got)
	}
	if got := g.Used("u2"); got != 2 {
		t.Fatalf("want u2 used=2, got %d", got)
	}
	if got := g.Used("u3"); got != 0 {
		t.Fatalf("want unknown user used=0, got %d", got)
	}
}

func TestSetQuotaValidatesLimit(t *testing.T) {
	g := newSessionGuard()
	if err := g.SetQuota("", 2); !errors.Is(err, impl.ErrInvalidQuota) {
		t.Fatalf("want ErrInvalidQuota for empty user, got %v", err)
	}
	if err := g.SetQuota("u1", 0); !errors.Is(err, impl.ErrInvalidQuota) {
		t.Fatalf("want ErrInvalidQuota for zero limit, got %v", err)
	}
	if err := g.SetQuota("u1", -3); !errors.Is(err, impl.ErrInvalidQuota) {
		t.Fatalf("want ErrInvalidQuota for negative limit, got %v", err)
	}
}

func TestSetQuotaRaiseAllowsMoreDevices(t *testing.T) {
	g := newSessionGuard()
	if _, err := g.Acquire("u1", "d1"); err != nil {
		t.Fatalf("acquire d1: %v", err)
	}
	if _, err := g.Acquire("u1", "d2"); err != nil {
		t.Fatalf("acquire d2: %v", err)
	}
	if err := g.SetQuota("u1", 3); err != nil {
		t.Fatalf("raise quota: %v", err)
	}
	if limit, ok := g.Quota("u1"); !ok || limit != 3 {
		t.Fatalf("want quota 3 with override, got %d ok=%v", limit, ok)
	}
	if _, err := g.Acquire("u1", "d3"); err != nil {
		t.Fatalf("acquire d3 after raising quota: %v", err)
	}
	if got := g.Used("u1"); got != 3 {
		t.Fatalf("want used=3, got %d", got)
	}
}

func TestReleaseFreesSlot(t *testing.T) {
	g := newSessionGuard()
	slot, err := g.Acquire("u1", "d1")
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := g.Release(slot); err != nil {
		t.Fatalf("release: %v", err)
	}
	if got := g.Used("u1"); got != 0 {
		t.Fatalf("want used=0 after release, got %d", got)
	}
	if err := g.Release(slot); !errors.Is(err, impl.ErrSlotNotFound) {
		t.Fatalf("want ErrSlotNotFound on double release, got %v", err)
	}
	if _, err := g.Acquire("u1", "d2"); err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	if st := g.Stats(); st.Acquired != 2 || st.Released != 1 || st.Active != 1 {
		t.Fatalf("want acquired=2 released=1 active=1, got %+v", st)
	}
}

func TestReleaseUnknownSlotFails(t *testing.T) {
	g := newSessionGuard()
	unknown := impl.SessionSlot{ID: "slot-404", UserID: "u1", DeviceID: "d9"}
	if err := g.Release(unknown); !errors.Is(err, impl.ErrSlotNotFound) {
		t.Fatalf("want ErrSlotNotFound, got %v", err)
	}
}

func TestHeartbeatRejectsUnknownSlot(t *testing.T) {
	g := newSessionGuard()
	unknown := impl.SessionSlot{ID: "slot-404", UserID: "u1", DeviceID: "d9"}
	if err := g.Heartbeat(unknown, time.Now()); !errors.Is(err, impl.ErrSlotNotFound) {
		t.Fatalf("want ErrSlotNotFound, got %v", err)
	}
}

func TestHeartbeatUpdatesLastSeen(t *testing.T) {
	g := newSessionGuard()
	slot, err := g.Acquire("u1", "d1")
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	hb := slot.IssuedAt.Add(3 * time.Minute)
	if err := g.Heartbeat(slot, hb); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	list := g.List("u1")
	if len(list) != 1 {
		t.Fatalf("want 1 listed slot, got %d", len(list))
	}
	if list[0].LastSeen != hb {
		t.Fatalf("want last seen %v, got %v", hb, list[0].LastSeen)
	}
	if st := g.Stats(); st.Heartbeats != 1 {
		t.Fatalf("want heartbeats=1, got %+v", st)
	}
}

func TestSweepReclaimsIdleSlots(t *testing.T) {
	g := newSessionGuard()
	slot, err := g.Acquire("u1", "d1")
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	reclaimed := g.Sweep(slot.IssuedAt.Add(21 * time.Minute))
	if len(reclaimed) != 1 || reclaimed[0] != slot.ID {
		t.Fatalf("want [%s] reclaimed, got %v", slot.ID, reclaimed)
	}
	if got := g.Used("u1"); got != 0 {
		t.Fatalf("want used=0 after sweep, got %d", got)
	}
	if st := g.Stats(); st.Reclaimed != 1 || st.Active != 0 {
		t.Fatalf("want reclaimed=1 active=0, got %+v", st)
	}
}

func TestSweepKeepsHeartbeatedSlots(t *testing.T) {
	g := newSessionGuard()
	a, err := g.Acquire("u1", "d1")
	if err != nil {
		t.Fatalf("acquire a: %v", err)
	}
	b, err := g.Acquire("u1", "d2")
	if err != nil {
		t.Fatalf("acquire b: %v", err)
	}
	if err := g.Heartbeat(a, a.IssuedAt.Add(9*time.Minute)); err != nil {
		t.Fatalf("heartbeat a: %v", err)
	}
	reclaimed := g.Sweep(b.IssuedAt.Add(12 * time.Minute))
	if len(reclaimed) != 1 || reclaimed[0] != b.ID {
		t.Fatalf("want only idle slot %s reclaimed, got %v", b.ID, reclaimed)
	}
	if got := g.Used("u1"); got != 1 {
		t.Fatalf("want used=1, got %d", got)
	}
	list := g.List("u1")
	if len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("heartbeated slot must stay online, got %+v", list)
	}
}

func TestSnapshotRestorePreservesSessions(t *testing.T) {
	g := newSessionGuard()
	s1, err := g.Acquire("u1", "d1")
	if err != nil {
		t.Fatalf("acquire d1: %v", err)
	}
	s2, err := g.Acquire("u1", "d2")
	if err != nil {
		t.Fatalf("acquire d2: %v", err)
	}
	if err := g.SetQuota("u1", 3); err != nil {
		t.Fatalf("set quota: %v", err)
	}
	s3, err := g.Acquire("u1", "d3")
	if err != nil {
		t.Fatalf("acquire d3: %v", err)
	}
	if err := g.Release(s2); err != nil {
		t.Fatalf("release d2: %v", err)
	}
	snap, err := g.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if !json.Valid(snap) {
		t.Fatalf("snapshot must be valid json: %q", snap)
	}
	h := newSessionGuard()
	if err := h.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := h.Used("u1"); got != 2 {
		t.Fatalf("want restored used=2, got %d", got)
	}
	if limit, ok := h.Quota("u1"); !ok || limit != 3 {
		t.Fatalf("want restored quota 3, got %d ok=%v", limit, ok)
	}
	list := h.List("u1")
	if len(list) != 2 {
		t.Fatalf("want 2 restored slots, got %d", len(list))
	}
	seen := map[string]bool{}
	for _, slot := range list {
		seen[slot.ID] = true
	}
	if !seen[s1.ID] || !seen[s3.ID] || seen[s2.ID] {
		t.Fatalf("restored slots mismatch: want %s and %s, got %+v", s1.ID, s3.ID, list)
	}
	if h.Stats() != g.Stats() {
		t.Fatalf("stats must survive restore: want %+v, got %+v", g.Stats(), h.Stats())
	}
	if _, err := h.Acquire("u1", "d4"); err != nil {
		t.Fatalf("acquire after restore within raised quota: %v", err)
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	g := newSessionGuard()
	if err := g.Restore([]byte(`{"slots":`)); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("want ErrCorruptSnapshot for malformed json, got %v", err)
	}
}
