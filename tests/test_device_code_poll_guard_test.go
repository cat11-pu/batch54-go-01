package task

import (
	"errors"
	"reflect"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-02"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newGuard(clock *testClock) *impl.DeviceCodePollGuard {
	return impl.NewDeviceCodePollGuard(impl.NewMemoryGrantStore(), clock.Now)
}

func mustBegin(t *testing.T, g *impl.DeviceCodePollGuard, deviceID string, scopes ...string) impl.DeviceGrant {
	t.Helper()
	grant, err := g.Begin(deviceID, scopes)
	if err != nil {
		t.Fatalf("begin %q: %v", deviceID, err)
	}
	return grant
}

func TestBeginReturnsGrant(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile", "email")
	if grant.DeviceCode == "" || grant.UserCode == "" {
		t.Fatalf("device code and user code must be non-empty, got %+v", grant)
	}
	if grant.State != impl.GrantStatePending {
		t.Fatalf("state: want %q, got %q", impl.GrantStatePending, grant.State)
	}
	if grant.Interval != impl.InitialInterval {
		t.Fatalf("interval: want %v, got %v", impl.InitialInterval, grant.Interval)
	}
	wantExpiry := now.Add(impl.PendingTTL)
	if !grant.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("expiry: want %v, got %v", wantExpiry, grant.ExpiresAt)
	}
}

func TestBeginRejectsEmptyDevice(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	_, err := g.Begin("", []string{"profile"})
	if !errors.Is(err, impl.ErrInvalidDevice) {
		t.Fatalf("want ErrInvalidDevice, got %v", err)
	}
}

func TestBeginRejectsEmptyScopes(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	_, err := g.Begin("tv-1", nil)
	if !errors.Is(err, impl.ErrInvalidScope) {
		t.Fatalf("want ErrInvalidScope, got %v", err)
	}
}

func TestBeginNormalizesScopes(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "email", "profile", "email")
	want := []string{"email", "profile"}
	if !reflect.DeepEqual(grant.Scopes, want) {
		t.Fatalf("scopes: want %v, got %v", want, grant.Scopes)
	}
}

func TestBeginStoresHashOnly(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")
	raw := grant.DeviceCode
	digest := impl.HashDeviceCode(raw)
	if len(digest) != 64 {
		t.Fatalf("digest length: want 64, got %d", len(digest))
	}
	if digest == impl.HashDeviceCode(raw+"x") {
		t.Fatal("different device codes must not share a digest")
	}
	state, err := g.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(state.Grants) != 1 {
		t.Fatalf("want 1 grant in state, got %d", len(state.Grants))
	}
	for key := range state.Grants {
		if key == raw {
			t.Fatal("raw device code must not be stored as a key")
		}
		if key != digest {
			t.Fatalf("state key: want %q, got %q", digest, key)
		}
	}
}

func TestNormalizeUserCode(t *testing.T) {
	cases := map[string]string{
		"o0-i1-l":   "00111",
		"bcdf-ghjk": "BCDFGHJK",
		" ab cd ":   "ABCD",
	}
	for raw, want := range cases {
		if got := impl.NormalizeUserCode(raw); got != want {
			t.Fatalf("normalize %q: want %q, got %q", raw, want, got)
		}
	}
}

func TestApproveUnknownUserCode(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	err := g.Approve("ZZZZ-ZZZZ", "alice")
	if !errors.Is(err, impl.ErrUnknownUserCode) {
		t.Fatalf("want ErrUnknownUserCode, got %v", err)
	}
}

func TestApproveTwiceRejects(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")
	if err := g.Approve(grant.UserCode, "alice"); err != nil {
		t.Fatalf("first approve: %v", err)
	}
	if err := g.Approve(grant.UserCode, "bob"); !errors.Is(err, impl.ErrGrantState) {
		t.Fatalf("want ErrGrantState, got %v", err)
	}
}

func TestPollEarlyReturnsSlowDown(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")

	clock.now = now.Add(3 * time.Second)
	res, err := g.Poll(grant.DeviceCode)
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if res.State != impl.PollResultSlowDown {
		t.Fatalf("state: want %q, got %q", impl.PollResultSlowDown, res.State)
	}
	if res.NextInterval != 10*time.Second {
		t.Fatalf("next interval: want 10s, got %v", res.NextInterval)
	}
}

func TestPollOnSchedulePending(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")

	clock.now = now.Add(6 * time.Second)
	res, err := g.Poll(grant.DeviceCode)
	if err != nil {
		t.Fatalf("poll: %v", err)
	}
	if res.State != impl.PollResultPending {
		t.Fatalf("state: want %q, got %q", impl.PollResultPending, res.State)
	}
	if res.NextInterval != impl.InitialInterval {
		t.Fatalf("next interval: want %v, got %v", impl.InitialInterval, res.NextInterval)
	}
}

func TestPollExpiredPending(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")

	clock.now = now.Add(601 * time.Second)
	if _, err := g.Poll(grant.DeviceCode); !errors.Is(err, impl.ErrExpiredToken) {
		t.Fatalf("want ErrExpiredToken, got %v", err)
	}
}

func TestApproveThenRedeem(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile", "email")
	if err := g.Approve(grant.UserCode, "alice"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	clock.now = now.Add(10 * time.Second)
	tok, err := g.Redeem(grant.DeviceCode)
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if tok.Value == "" || tok.Subject != "alice" {
		t.Fatalf("token: got %+v", tok)
	}
	if !reflect.DeepEqual(tok.Scopes, []string{"email", "profile"}) {
		t.Fatalf("scopes: got %v", tok.Scopes)
	}
	st, err := g.State(grant.DeviceCode)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st != impl.GrantStateRedeemed {
		t.Fatalf("state: want %q, got %q", impl.GrantStateRedeemed, st)
	}
}

func TestRedeemBeforeApproval(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")
	if _, err := g.Redeem(grant.DeviceCode); !errors.Is(err, impl.ErrAuthorizationPending) {
		t.Fatalf("want ErrAuthorizationPending, got %v", err)
	}
}

func TestRedeemTwiceRejected(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")
	if err := g.Approve(grant.UserCode, "alice"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := g.Redeem(grant.DeviceCode); err != nil {
		t.Fatalf("first redeem: %v", err)
	}
	if _, err := g.Redeem(grant.DeviceCode); !errors.Is(err, impl.ErrAlreadyRedeemed) {
		t.Fatalf("want ErrAlreadyRedeemed, got %v", err)
	}
}

func TestSnapshotRestorePreservesGrant(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	g := newGuard(clock)
	grant := mustBegin(t, g, "tv-1", "profile")
	if err := g.Approve(grant.UserCode, "alice"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	snap, err := g.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	other := newGuard(clock)
	if err := other.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	st, err := other.State(grant.DeviceCode)
	if err != nil {
		t.Fatalf("state after restore: %v", err)
	}
	if st != impl.GrantStateApproved {
		t.Fatalf("state: want %q, got %q", impl.GrantStateApproved, st)
	}
	tok, err := other.Redeem(grant.DeviceCode)
	if err != nil {
		t.Fatalf("redeem after restore: %v", err)
	}
	if tok.Subject != "alice" {
		t.Fatalf("subject: got %q", tok.Subject)
	}
}
