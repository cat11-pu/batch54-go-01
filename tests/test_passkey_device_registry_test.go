package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-05"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newRegistry(clock *testClock) *impl.PasskeyRegistry {
	return impl.NewPasskeyRegistry(clock.Now)
}

func mustChallenge(t *testing.T, r *impl.PasskeyRegistry, userID, deviceID string, opts impl.RegisterOptions) impl.Challenge {
	t.Helper()
	ch, err := r.BeginRegister(userID, deviceID, opts)
	if err != nil {
		t.Fatalf("begin register %q/%q: %v", userID, deviceID, err)
	}
	return ch
}

func testAttestation(credentialID string, signCount uint32) impl.Attestation {
	return impl.Attestation{
		CredentialID:      credentialID,
		ClientDataJSON:    []byte("client-data"),
		AttestationObject: []byte("attestation-object"),
		BackupEligible:    true,
		BackupState:       true,
		SignCount:         signCount,
	}
}

func mustFinish(t *testing.T, r *impl.PasskeyRegistry, ch impl.Challenge, credentialID string, signCount uint32) impl.CredentialSlot {
	t.Helper()
	slot, err := r.FinishRegister(ch.ID, testAttestation(credentialID, signCount))
	if err != nil {
		t.Fatalf("finish register %q: %v", credentialID, err)
	}
	return slot
}

func TestBeginRegisterReturnsChallenge(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{SyncGroup: "sg-1"})
	if ch.ID == "" || ch.Value == "" {
		t.Fatalf("challenge id and value must be non-empty, got %+v", ch)
	}
	if ch.UserID != "u1" || ch.DeviceID != "d1" {
		t.Fatalf("challenge binding: got user=%q device=%q", ch.UserID, ch.DeviceID)
	}
	if ch.State != impl.ChallengeStateIssued {
		t.Fatalf("state: want %q, got %q", impl.ChallengeStateIssued, ch.State)
	}
	wantExpiry := now.Add(impl.ChallengeTTL)
	if !ch.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("expiry: want %v, got %v", wantExpiry, ch.ExpiresAt)
	}
}

func TestBeginRegisterRejectsEmptyUser(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	_, err := r.BeginRegister("", "d1", impl.RegisterOptions{})
	if !errors.Is(err, impl.ErrInvalidUser) {
		t.Fatalf("want ErrInvalidUser, got %v", err)
	}
}

func TestBeginRegisterRejectsEmptyDevice(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	_, err := r.BeginRegister("u1", "", impl.RegisterOptions{})
	if !errors.Is(err, impl.ErrInvalidDevice) {
		t.Fatalf("want ErrInvalidDevice, got %v", err)
	}
}

func TestFinishRegisterUnknownChallenge(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	_, err := r.FinishRegister("missing-challenge", testAttestation("c-1", 1))
	if !errors.Is(err, impl.ErrUnknownChallenge) {
		t.Fatalf("want ErrUnknownChallenge, got %v", err)
	}
}

func TestFinishRegisterExpiredChallenge(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{})
	clock.now = now.Add(impl.ChallengeTTL + time.Second)
	_, err := r.FinishRegister(ch.ID, testAttestation("c-1", 1))
	if !errors.Is(err, impl.ErrChallengeExpired) {
		t.Fatalf("want ErrChallengeExpired, got %v", err)
	}
}

func TestFinishRegisterIsOneTime(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{})
	if _, err := r.FinishRegister(ch.ID, testAttestation("c-1", 1)); err != nil {
		t.Fatalf("first finish: %v", err)
	}
	if _, err := r.FinishRegister(ch.ID, testAttestation("c-2", 1)); !errors.Is(err, impl.ErrChallengeUsed) {
		t.Fatalf("want ErrChallengeUsed, got %v", err)
	}
}

func TestFinishRegisterActivatesSlot(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{SyncGroup: "sg-1"})
	slot := mustFinish(t, r, ch, "c-1", 3)
	if slot.State != impl.SlotStateActive {
		t.Fatalf("state: want %q, got %q", impl.SlotStateActive, slot.State)
	}
	if slot.UserID != "u1" || slot.DeviceID != "d1" || slot.CredentialID != "c-1" || slot.SyncGroup != "sg-1" {
		t.Fatalf("slot binding: got %+v", slot)
	}
	if !slot.CreatedAt.Equal(now) {
		t.Fatalf("created at: want %v, got %v", now, slot.CreatedAt)
	}
	if got := len(r.List("u1")); got != 1 {
		t.Fatalf("list: want 1, got %d", got)
	}
	stored, err := r.Get("u1", "c-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored.SignCount != 3 {
		t.Fatalf("sign count: want 3, got %d", stored.SignCount)
	}
}

func TestRegisterEightSlotsSucceeds(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	for i := 0; i < 8; i++ {
		cred := "c-" + string(rune('a'+i))
		device := "d-" + string(rune('a'+i))
		ch := mustChallenge(t, r, "u1", device, impl.RegisterOptions{})
		mustFinish(t, r, ch, cred, 1)
	}
	if got := len(r.List("u1")); got != 8 {
		t.Fatalf("list: want 8, got %d", got)
	}
	if got := r.Count("u1"); got != 8 {
		t.Fatalf("count: want 8, got %d", got)
	}
}

func TestListIsolatesUsers(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	ch1 := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{})
	mustFinish(t, r, ch1, "c-1", 1)
	ch2 := mustChallenge(t, r, "u2", "d2", impl.RegisterOptions{})
	mustFinish(t, r, ch2, "c-2", 1)

	list1 := r.List("u1")
	if len(list1) != 1 || list1[0].CredentialID != "c-1" {
		t.Fatalf("u1 list: got %+v", list1)
	}
	list2 := r.List("u2")
	if len(list2) != 1 || list2[0].CredentialID != "c-2" {
		t.Fatalf("u2 list: got %+v", list2)
	}
}

func TestTouchRejectsRegression(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{})
	mustFinish(t, r, ch, "c-1", 5)
	if err := r.Touch("u1", "c-1", 5); !errors.Is(err, impl.ErrSignCountRegression) {
		t.Fatalf("equal sign count: want ErrSignCountRegression, got %v", err)
	}
	if err := r.Touch("u1", "c-1", 4); !errors.Is(err, impl.ErrSignCountRegression) {
		t.Fatalf("lower sign count: want ErrSignCountRegression, got %v", err)
	}
}

func TestTouchAcceptsHigherCount(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{})
	mustFinish(t, r, ch, "c-1", 5)
	clock.now = now.Add(30 * time.Second)
	if err := r.Touch("u1", "c-1", 9); err != nil {
		t.Fatalf("touch: %v", err)
	}
	slot, err := r.Get("u1", "c-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if slot.SignCount != 9 {
		t.Fatalf("sign count: want 9, got %d", slot.SignCount)
	}
	if !slot.LastUsedAt.Equal(clock.now) {
		t.Fatalf("last used at: want %v, got %v", clock.now, slot.LastUsedAt)
	}
}

func TestRevokeReturnsGroupDelta(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	opts := impl.RegisterOptions{SyncGroup: "sg-1"}
	ch1 := mustChallenge(t, r, "u1", "d1", opts)
	mustFinish(t, r, ch1, "c-1", 1)
	ch2 := mustChallenge(t, r, "u1", "d2", opts)
	mustFinish(t, r, ch2, "c-2", 1)

	delta, err := r.Revoke("u1", "c-1")
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if delta.SyncGroup != "sg-1" || delta.Revoked != "c-1" {
		t.Fatalf("delta identity: got %+v", delta)
	}
	if len(delta.Remaining) != 1 || delta.Remaining[0] != "c-2" {
		t.Fatalf("remaining: got %v", delta.Remaining)
	}
	if delta.ActiveCount != 1 {
		t.Fatalf("active count: want 1, got %d", delta.ActiveCount)
	}
	revoked, err := r.Get("u1", "c-1")
	if err != nil {
		t.Fatalf("get revoked: %v", err)
	}
	if revoked.State != impl.SlotStateRevoked {
		t.Fatalf("state: want %q, got %q", impl.SlotStateRevoked, revoked.State)
	}
	if got := len(r.List("u1")); got != 1 {
		t.Fatalf("list: want 1, got %d", got)
	}
}

func TestRevokeUnknownCredential(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	_, err := r.Revoke("u1", "missing")
	if !errors.Is(err, impl.ErrUnknownCredential) {
		t.Fatalf("want ErrUnknownCredential, got %v", err)
	}
}

func TestConcurrentFinishOnlyOnce(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{})

	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		cred := "c-" + string(rune('a'+i))
		wg.Add(1)
		go func(credentialID string) {
			defer wg.Done()
			_, err := r.FinishRegister(ch.ID, testAttestation(credentialID, 1))
			errs <- err
		}(cred)
	}
	wg.Wait()
	close(errs)

	ok, used := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, impl.ErrChallengeUsed):
			used++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || used != 1 {
		t.Fatalf("want one success and one used, got ok=%d used=%d", ok, used)
	}
	if got := len(r.List("u1")); got != 1 {
		t.Fatalf("list: want 1, got %d", got)
	}
}

func TestSnapshotRestoreKeepsRevoked(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRegistry(clock)
	ch := mustChallenge(t, r, "u1", "d1", impl.RegisterOptions{SyncGroup: "sg-1"})
	mustFinish(t, r, ch, "c-1", 1)
	if _, err := r.Revoke("u1", "c-1"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	snap, err := r.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	other := newRegistry(clock)
	if err := other.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	slot, err := other.Get("u1", "c-1")
	if err != nil {
		t.Fatalf("get after restore: %v", err)
	}
	if slot.State != impl.SlotStateRevoked {
		t.Fatalf("state: want %q, got %q", impl.SlotStateRevoked, slot.State)
	}
	if got := len(other.List("u1")); got != 0 {
		t.Fatalf("list: want 0, got %d", got)
	}
	if _, err := other.Revoke("u1", "c-1"); !errors.Is(err, impl.ErrCredentialRevoked) {
		t.Fatalf("want ErrCredentialRevoked, got %v", err)
	}
}
