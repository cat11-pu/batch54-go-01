package task

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	impl "gsb/batch54-go-game-c-13"
)

var testBase = time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(start time.Time) *fakeClock {
	return &fakeClock{now: start}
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

func newIssuer(t *testing.T, clk *fakeClock) *impl.LicenseIssuer {
	t.Helper()
	cfg := impl.IssuerConfig{GraceWindow: 30 * time.Second, MaxOffline: 24 * time.Hour}
	if clk != nil {
		cfg.Clock = clk.Now
	}
	iss := impl.NewLicenseIssuer(cfg)
	if iss == nil {
		t.Fatalf("NewLicenseIssuer returned nil")
	}
	return iss
}

func registerContent(t *testing.T, iss *impl.LicenseIssuer, id string, pol impl.ContentPolicy) {
	t.Helper()
	if err := iss.RegisterContent(id, pol); err != nil {
		t.Fatalf("register %s: %v", id, err)
	}
}

func mustIssue(t *testing.T, iss *impl.LicenseIssuer, req impl.LicenseRequest) impl.LicenseGrant {
	t.Helper()
	g, err := iss.Issue(req)
	if err != nil {
		t.Fatalf("issue %s for %s: %v", req.RequestID, req.ContentID, err)
	}
	return g
}

func TestRegisterContentValidation(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	if err := iss.RegisterContent("", impl.ContentPolicy{PlayCount: 3, RentDuration: time.Hour, MaxResolution: "hd"}); !errors.Is(err, impl.ErrInvalidContent) {
		t.Fatalf("empty id: want ErrInvalidContent, got %v", err)
	}
	if err := iss.RegisterContent("c1", impl.ContentPolicy{PlayCount: 3, RentDuration: 0, MaxResolution: "hd"}); !errors.Is(err, impl.ErrInvalidPolicy) {
		t.Fatalf("zero rent: want ErrInvalidPolicy, got %v", err)
	}
	if err := iss.RegisterContent("c1", impl.ContentPolicy{PlayCount: 3, RentDuration: time.Hour, MaxResolution: "4k"}); !errors.Is(err, impl.ErrInvalidPolicy) {
		t.Fatalf("unknown resolution: want ErrInvalidPolicy, got %v", err)
	}
	if err := iss.RegisterContent("c1", impl.ContentPolicy{PlayCount: -3, RentDuration: time.Hour, MaxResolution: "hd"}); !errors.Is(err, impl.ErrInvalidPolicy) {
		t.Fatalf("negative plays: want ErrInvalidPolicy, got %v", err)
	}
	pol := impl.ContentPolicy{PlayCount: 3, RentDuration: time.Hour, MaxResolution: "hd"}
	registerContent(t, iss, "c1", pol)
	if err := iss.RegisterContent("c1", pol); !errors.Is(err, impl.ErrContentExists) {
		t.Fatalf("duplicate: want ErrContentExists, got %v", err)
	}
	if n := iss.ContentCount(); n != 1 {
		t.Fatalf("want 1 content, got %d", n)
	}
}

func TestIssueRejectsUnknownContent(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 2, RentDuration: time.Hour, MaxResolution: "hd"})
	_, err := iss.Issue(impl.LicenseRequest{RequestID: "r0", ContentID: "missing", DeviceID: "dev-1", Resolution: "hd", Now: testBase})
	if !errors.Is(err, impl.ErrUnknownContent) {
		t.Fatalf("want ErrUnknownContent, got %v", err)
	}
	_, err = iss.Issue(impl.LicenseRequest{RequestID: "", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Now: testBase})
	if !errors.Is(err, impl.ErrInvalidRequest) {
		t.Fatalf("empty request id: want ErrInvalidRequest, got %v", err)
	}
	_, err = iss.Issue(impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "", Resolution: "hd", Now: testBase})
	if !errors.Is(err, impl.ErrInvalidRequest) {
		t.Fatalf("empty device: want ErrInvalidRequest, got %v", err)
	}
	if n := iss.GrantCount(); n != 0 {
		t.Fatalf("want 0 grants, got %d", n)
	}
}

func TestIssueBindsDeviceAndCounts(t *testing.T) {
	clk := newFakeClock(testBase)
	iss := newIssuer(t, clk)
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 3, RentDuration: 24 * time.Hour, MaxResolution: "hd"})
	g := mustIssue(t, iss, impl.LicenseRequest{
		RequestID:  "r1",
		ContentID:  "c1",
		DeviceID:   "dev-1",
		Resolution: "hd",
		Now:        testBase,
	})
	if g.GrantID == "" {
		t.Fatalf("want non-empty grant id")
	}
	if g.ContentID != "c1" || g.DeviceID != "dev-1" {
		t.Fatalf("want c1/dev-1, got %s/%s", g.ContentID, g.DeviceID)
	}
	if g.RemainingPlays != 3 {
		t.Fatalf("want 3 remaining plays, got %d", g.RemainingPlays)
	}
	if !g.NotBefore.Equal(testBase) {
		t.Fatalf("want not-before %v, got %v", testBase, g.NotBefore)
	}
	if !g.NotAfter.Equal(testBase.Add(24 * time.Hour)) {
		t.Fatalf("want not-after %v, got %v", testBase.Add(24*time.Hour), g.NotAfter)
	}
	if g.MaxResolution != "hd" {
		t.Fatalf("want resolution cap hd, got %s", g.MaxResolution)
	}
	if n := iss.GrantCount(); n != 1 {
		t.Fatalf("want 1 grant, got %d", n)
	}
}

func TestIssueRejectsHdcpRequired(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{
		PlayCount:     2,
		RentDuration:  time.Hour,
		HDCPRequired:  true,
		MaxResolution: "uhd",
	})
	_, err := iss.Issue(impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "uhd", HDCP: false, Now: testBase})
	if !errors.Is(err, impl.ErrHDCPRequired) {
		t.Fatalf("want ErrHDCPRequired, got %v", err)
	}
	g := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r2", ContentID: "c1", DeviceID: "dev-1", Resolution: "uhd", HDCP: true, Now: testBase})
	if !g.HDCPRequired {
		t.Fatalf("want hdcp flag kept on grant")
	}
}

func TestIssueRejectsResolutionAboveCap(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 2, RentDuration: time.Hour, MaxResolution: "hd"})
	_, err := iss.Issue(impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "uhd", Now: testBase})
	if !errors.Is(err, impl.ErrResolutionExceeds) {
		t.Fatalf("want ErrResolutionExceeds, got %v", err)
	}
	g := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r2", ContentID: "c1", DeviceID: "dev-1", Resolution: "sd", Now: testBase})
	if g.MaxResolution != "hd" {
		t.Fatalf("want policy cap hd, got %s", g.MaxResolution)
	}
	if rank, ok := iss.ResolutionRank("uhd"); !ok || rank != impl.RankUHD {
		t.Fatalf("want uhd rank %d, got %d/%v", impl.RankUHD, rank, ok)
	}
	if _, ok := iss.ResolutionRank("4k"); ok {
		t.Fatalf("want unknown rank for 4k")
	}
}

func TestIssueRejectsOfflineLeaseTooLong(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	if err := iss.SetMaxOffline(24 * time.Hour); err != nil {
		t.Fatalf("set max offline: %v", err)
	}
	if err := iss.SetMaxOffline(-time.Second); !errors.Is(err, impl.ErrInvalidPolicy) {
		t.Fatalf("negative offline limit: want ErrInvalidPolicy, got %v", err)
	}
	registerContent(t, iss, "c1", impl.ContentPolicy{
		PlayCount:     2,
		RentDuration:  48 * time.Hour,
		MaxResolution: "hd",
		AllowOffline:  true,
	})
	_, err := iss.Issue(impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Offline: true, Now: testBase})
	if !errors.Is(err, impl.ErrOfflineLeaseLong) {
		t.Fatalf("want ErrOfflineLeaseLong, got %v", err)
	}
	registerContent(t, iss, "c2", impl.ContentPolicy{
		PlayCount:     2,
		RentDuration:  time.Hour,
		MaxResolution: "hd",
		AllowOffline:  false,
	})
	_, err = iss.Issue(impl.LicenseRequest{RequestID: "r2", ContentID: "c2", DeviceID: "dev-1", Resolution: "hd", Offline: true, Now: testBase})
	if !errors.Is(err, impl.ErrOfflineNotAllowed) {
		t.Fatalf("want ErrOfflineNotAllowed, got %v", err)
	}
}

func TestIssueReplayReturnsSameGrant(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 3, RentDuration: time.Hour, MaxResolution: "hd"})
	req := impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Now: testBase}
	first := mustIssue(t, iss, req)
	second := mustIssue(t, iss, req)
	if second.GrantID != first.GrantID {
		t.Fatalf("want same grant id %q, got %q", first.GrantID, second.GrantID)
	}
	if n := iss.GrantCount(); n != 1 {
		t.Fatalf("want 1 grant after replay, got %d", n)
	}
	if n, ok := iss.RemainingPlaysFor(first.GrantID); !ok || n != 3 {
		t.Fatalf("want 3 remaining, got %d/%v", n, ok)
	}
}

func TestRedeemDecrementsUntilExhausted(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 3, RentDuration: time.Hour, MaxResolution: "hd"})
	g := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Now: testBase})
	first, err := iss.Redeem(g.GrantID, "dev-1")
	if err != nil {
		t.Fatalf("first redeem: %v", err)
	}
	if first.RemainingPlays != 2 || first.ContentID != "c1" || first.GrantID != g.GrantID {
		t.Fatalf("want 2 remaining for c1, got %+v", first)
	}
	second, err := iss.Redeem(g.GrantID, "dev-1")
	if err != nil {
		t.Fatalf("second redeem: %v", err)
	}
	if second.RemainingPlays != 1 {
		t.Fatalf("want 1 remaining, got %d", second.RemainingPlays)
	}
	if n, ok := iss.RemainingPlaysFor(g.GrantID); !ok || n != 1 {
		t.Fatalf("want 1 remaining from state, got %d/%v", n, ok)
	}
	third, err := iss.Redeem(g.GrantID, "dev-1")
	if err != nil {
		t.Fatalf("third redeem: %v", err)
	}
	if third.RemainingPlays != 0 {
		t.Fatalf("want 0 remaining, got %d", third.RemainingPlays)
	}
	if _, err := iss.Redeem(g.GrantID, "dev-1"); !errors.Is(err, impl.ErrNoPlayRemaining) {
		t.Fatalf("want ErrNoPlayRemaining, got %v", err)
	}
}

func TestRedeemRejectsDeviceMismatch(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 3, RentDuration: time.Hour, MaxResolution: "hd"})
	g := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Now: testBase})
	if _, err := iss.Redeem(g.GrantID, "dev-2"); !errors.Is(err, impl.ErrDeviceMismatch) {
		t.Fatalf("want ErrDeviceMismatch, got %v", err)
	}
	if n, _ := iss.RemainingPlaysFor(g.GrantID); n != 3 {
		t.Fatalf("mismatch must not consume plays, got %d", n)
	}
}

func TestRedeemRejectsExpiredGrant(t *testing.T) {
	clk := newFakeClock(testBase)
	iss := newIssuer(t, clk)
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 2, RentDuration: time.Hour, MaxResolution: "hd"})
	g := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Now: testBase})
	clk.Advance(2 * time.Hour)
	if _, err := iss.Redeem(g.GrantID, "dev-1"); !errors.Is(err, impl.ErrLeaseExpired) {
		t.Fatalf("want ErrLeaseExpired, got %v", err)
	}
}

func TestRedeemRejectsUnknownGrant(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	if _, err := iss.Redeem("no-such-grant", "dev-1"); !errors.Is(err, impl.ErrGrantNotFound) {
		t.Fatalf("want ErrGrantNotFound, got %v", err)
	}
	if _, ok := iss.GrantState("no-such-grant"); ok {
		t.Fatalf("want no state for unknown grant")
	}
	if n := iss.GrantCount(); n != 0 {
		t.Fatalf("want 0 grants, got %d", n)
	}
}

func TestRenewExtendsLeaseWindow(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 3, RentDuration: 24 * time.Hour, MaxResolution: "hd"})
	g := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Now: testBase})
	renewed, err := iss.Renew(g.GrantID, testBase.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("renew: %v", err)
	}
	want := testBase.Add(2*time.Hour + 24*time.Hour)
	if !renewed.NotAfter.Equal(want) {
		t.Fatalf("want not-after %v, got %v", want, renewed.NotAfter)
	}
	if renewed.RemainingPlays != 3 {
		t.Fatalf("renew must keep plays, got %d", renewed.RemainingPlays)
	}
	if _, err := iss.Renew("no-such-grant", testBase); !errors.Is(err, impl.ErrGrantNotFound) {
		t.Fatalf("want ErrGrantNotFound, got %v", err)
	}
}

func TestRevokeCascadesToContentGrants(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 3, RentDuration: 24 * time.Hour, MaxResolution: "hd"})
	registerContent(t, iss, "c2", impl.ContentPolicy{PlayCount: 2, RentDuration: 24 * time.Hour, MaxResolution: "hd"})
	g1 := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-a", Resolution: "hd", Now: testBase})
	g2 := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r2", ContentID: "c1", DeviceID: "dev-b", Resolution: "hd", Now: testBase})
	g3 := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r3", ContentID: "c1", DeviceID: "dev-c", Resolution: "hd", Now: testBase})
	g4 := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r4", ContentID: "c2", DeviceID: "dev-a", Resolution: "hd", Now: testBase})
	if n := iss.Revoke("c1"); n != 3 {
		t.Fatalf("want 3 revoked, got %d", n)
	}
	for _, g := range []impl.LicenseGrant{g1, g2, g3} {
		if _, err := iss.Redeem(g.GrantID, g.DeviceID); !errors.Is(err, impl.ErrGrantRevoked) {
			t.Fatalf("redeem %s: want ErrGrantRevoked, got %v", g.GrantID, err)
		}
	}
	if _, err := iss.Redeem(g4.GrantID, g4.DeviceID); err != nil {
		t.Fatalf("redeem untouched content: %v", err)
	}
	if n := iss.Revoke("missing"); n != 0 {
		t.Fatalf("want 0 revoked for unknown content, got %d", n)
	}
	if n := iss.RevokedCount(); n != 3 {
		t.Fatalf("want 3 revoked grants, got %d", n)
	}
}

func TestSnapshotRestoreKeepsGrantsAndTombstones(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 3, RentDuration: 24 * time.Hour, MaxResolution: "hd"})
	registerContent(t, iss, "c2", impl.ContentPolicy{PlayCount: 2, RentDuration: 24 * time.Hour, MaxResolution: "hd"})
	g1 := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-a", Resolution: "hd", Now: testBase})
	if _, err := iss.Redeem(g1.GrantID, "dev-a"); err != nil {
		t.Fatalf("redeem g1: %v", err)
	}
	g2 := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r2", ContentID: "c2", DeviceID: "dev-b", Resolution: "hd", Now: testBase})
	if n := iss.Revoke("c1"); n != 1 {
		t.Fatalf("want 1 revoked, got %d", n)
	}
	snap := iss.Snapshot()
	if len(snap.Grants) != 2 {
		t.Fatalf("want 2 grants in snapshot, got %d", len(snap.Grants))
	}
	_ = mustIssue(t, iss, impl.LicenseRequest{RequestID: "r3", ContentID: "c2", DeviceID: "dev-c", Resolution: "hd", Now: testBase})
	if n := iss.GrantCount(); n != 3 {
		t.Fatalf("want 3 grants before restore, got %d", n)
	}
	if err := iss.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if n := iss.GrantCount(); n != 2 {
		t.Fatalf("want 2 grants after restore, got %d", n)
	}
	if n, ok := iss.RemainingPlaysFor(g1.GrantID); !ok || n != 2 {
		t.Fatalf("want 2 remaining after restore, got %d/%v", n, ok)
	}
	if _, err := iss.Redeem(g1.GrantID, "dev-a"); !errors.Is(err, impl.ErrGrantRevoked) {
		t.Fatalf("want tombstone kept, got %v", err)
	}
	if _, err := iss.Redeem(g2.GrantID, "dev-b"); err != nil {
		t.Fatalf("redeem g2 after restore: %v", err)
	}
	if n := iss.RevokedCount(); n != 1 {
		t.Fatalf("want 1 revoked after restore, got %d", n)
	}
}

func TestConcurrentRedeemIsAtomic(t *testing.T) {
	iss := newIssuer(t, newFakeClock(testBase))
	registerContent(t, iss, "c1", impl.ContentPolicy{PlayCount: 5, RentDuration: time.Hour, MaxResolution: "hd"})
	g := mustIssue(t, iss, impl.LicenseRequest{RequestID: "r1", ContentID: "c1", DeviceID: "dev-1", Resolution: "hd", Now: testBase})
	var wg sync.WaitGroup
	var okCount, deniedCount int32
	for k := 0; k < 20; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := iss.Redeem(g.GrantID, "dev-1")
			switch {
			case err == nil:
				atomic.AddInt32(&okCount, 1)
			case errors.Is(err, impl.ErrNoPlayRemaining):
				atomic.AddInt32(&deniedCount, 1)
			}
		}()
	}
	wg.Wait()
	if okCount != 5 {
		t.Fatalf("want 5 successful redeems, got %d", okCount)
	}
	if deniedCount != 15 {
		t.Fatalf("want 15 denied redeems, got %d", deniedCount)
	}
	if n, ok := iss.RemainingPlaysFor(g.GrantID); !ok || n != 0 {
		t.Fatalf("want 0 remaining, got %d/%v", n, ok)
	}
}
