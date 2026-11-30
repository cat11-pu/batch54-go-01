package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-04"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newRotator(clock *testClock) *impl.KeyRotator {
	return impl.NewKeyRotator(impl.NewMemoryKeyStore(), clock.Now)
}

func bootstrap(t *testing.T, r *impl.KeyRotator, accountID string) impl.KeyGeneration {
	t.Helper()
	gen, err := r.Rotate(accountID, "req-bootstrap")
	if err != nil {
		t.Fatalf("bootstrap %q: %v", accountID, err)
	}
	return gen
}

func mustRotate(t *testing.T, r *impl.KeyRotator, accountID, requestKey string) impl.KeyGeneration {
	t.Helper()
	gen, err := r.Rotate(accountID, requestKey)
	if err != nil {
		t.Fatalf("rotate %q: %v", accountID, err)
	}
	return gen
}

func mustVerifyAndActivate(t *testing.T, r *impl.KeyRotator, accountID string, gen impl.KeyGeneration) {
	t.Helper()
	if err := r.Verify(accountID, gen.Gen, []byte(gen.Fingerprint)); err != nil {
		t.Fatalf("verify gen %d: %v", gen.Gen, err)
	}
	if err := r.Activate(accountID, gen.Gen); err != nil {
		t.Fatalf("activate gen %d: %v", gen.Gen, err)
	}
}

func TestRotateBootstrapsFirstGeneration(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	r := newRotator(clock)
	gen := bootstrap(t, r, "svc-1")
	if gen.Gen != 1 || gen.State != impl.GenStateCurrent {
		t.Fatalf("want gen=1 state=%q, got gen=%d state=%q", impl.GenStateCurrent, gen.Gen, gen.State)
	}
	if len(gen.Fingerprint) != 64 {
		t.Fatalf("fingerprint length: want 64, got %d", len(gen.Fingerprint))
	}
	if !gen.CreatedAt.Equal(now) {
		t.Fatalf("created at: want %v, got %v", now, gen.CreatedAt)
	}
	active, err := r.ActiveKey("svc-1")
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if active.Gen != 1 {
		t.Fatalf("active gen: want 1, got %d", active.Gen)
	}
	if active.State != impl.GenStateCurrent {
		t.Fatalf("active state: want %q, got %q", impl.GenStateCurrent, active.State)
	}
}

func TestRotateRejectsEmptyAccount(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	_, err := r.Rotate("", "req-1")
	if !errors.Is(err, impl.ErrInvalidAccount) {
		t.Fatalf("want ErrInvalidAccount, got %v", err)
	}
}

func TestRotateRejectsEmptyRequestKey(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	_, err := r.Rotate("svc-1", "")
	if !errors.Is(err, impl.ErrInvalidRequestKey) {
		t.Fatalf("want ErrInvalidRequestKey, got %v", err)
	}
}

func TestRotateCreatesPendingGeneration(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	if gen2.Gen != 2 {
		t.Fatalf("gen: want 2, got %d", gen2.Gen)
	}
	if gen2.State != impl.GenStatePending {
		t.Fatalf("state: want %q, got %q", impl.GenStatePending, gen2.State)
	}
	if gen2.Verified {
		t.Fatal("new generation must not be verified")
	}
	wantExpiry := now.Add(impl.RotationTTL)
	if !gen2.ExpiresAt.Equal(wantExpiry) {
		t.Fatalf("expiry: want %v, got %v", wantExpiry, gen2.ExpiresAt)
	}
	gen1, err := r.Generation("svc-1", 1)
	if err != nil {
		t.Fatalf("generation 1: %v", err)
	}
	if gen1.State != impl.GenStateCurrent {
		t.Fatalf("gen 1 state: want %q, got %q", impl.GenStateCurrent, gen1.State)
	}
	if got := len(r.Generations("svc-1")); got != 2 {
		t.Fatalf("generations: want 2, got %d", got)
	}
}

func TestVerifyRejectsWrongProof(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	mustRotate(t, r, "svc-1", "req-2")
	err := r.Verify("svc-1", 2, []byte("wrong-proof"))
	if !errors.Is(err, impl.ErrProofMismatch) {
		t.Fatalf("want ErrProofMismatch, got %v", err)
	}
}

func TestVerifyUnknownGeneration(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	err := r.Verify("svc-1", 9, []byte("any"))
	if !errors.Is(err, impl.ErrGenerationNotFound) {
		t.Fatalf("want ErrGenerationNotFound, got %v", err)
	}
}

func TestVerifyMarksNextActive(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	if err := r.Verify("svc-1", gen2.Gen, []byte(gen2.Fingerprint)); err != nil {
		t.Fatalf("verify: %v", err)
	}
	got, err := r.Generation("svc-1", 2)
	if err != nil {
		t.Fatalf("generation 2: %v", err)
	}
	if got.State != impl.GenStateNext || !got.Verified {
		t.Fatalf("want state=%q verified=true, got state=%q verified=%v", impl.GenStateNext, got.State, got.Verified)
	}
	active, err := r.ActiveKey("svc-1")
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if active.Gen != 1 {
		t.Fatalf("verification alone must not switch active gen, got %d", active.Gen)
	}
}

func TestActivatePromotesAndDrains(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	mustVerifyAndActivate(t, r, "svc-1", gen2)

	active, err := r.ActiveKey("svc-1")
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if active.Gen != 2 || active.State != impl.GenStateCurrent {
		t.Fatalf("want active gen=2 state=%q, got gen=%d state=%q", impl.GenStateCurrent, active.Gen, active.State)
	}
	gen1, err := r.Generation("svc-1", 1)
	if err != nil {
		t.Fatalf("generation 1: %v", err)
	}
	if gen1.State != impl.GenStateDraining {
		t.Fatalf("gen 1 state: want %q, got %q", impl.GenStateDraining, gen1.State)
	}
}

func TestRevokeDrainingGeneration(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	mustVerifyAndActivate(t, r, "svc-1", gen2)
	if err := r.Revoke("svc-1", 1); err != nil {
		t.Fatalf("revoke gen 1: %v", err)
	}
	gen1, err := r.Generation("svc-1", 1)
	if err != nil {
		t.Fatalf("generation 1: %v", err)
	}
	if gen1.State != impl.GenStateRevoked {
		t.Fatalf("gen 1 state: want %q, got %q", impl.GenStateRevoked, gen1.State)
	}
	active, err := r.ActiveKey("svc-1")
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if active.Gen != 2 {
		t.Fatalf("active gen: want 2, got %d", active.Gen)
	}
}

func TestRevokeTwiceRejected(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	mustVerifyAndActivate(t, r, "svc-1", gen2)
	if err := r.Revoke("svc-1", 1); err != nil {
		t.Fatalf("first revoke: %v", err)
	}
	if err := r.Revoke("svc-1", 1); !errors.Is(err, impl.ErrGenerationRevoked) {
		t.Fatalf("want ErrGenerationRevoked, got %v", err)
	}
}

func TestRotateAfterRevokeCreatesThird(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	mustVerifyAndActivate(t, r, "svc-1", gen2)
	if err := r.Revoke("svc-1", 1); err != nil {
		t.Fatalf("revoke gen 1: %v", err)
	}
	gen3 := mustRotate(t, r, "svc-1", "req-3")
	if gen3.Gen != 3 || gen3.State != impl.GenStatePending {
		t.Fatalf("want gen=3 state=%q, got gen=%d state=%q", impl.GenStatePending, gen3.Gen, gen3.State)
	}
	if got := len(r.Generations("svc-1")); got != 3 {
		t.Fatalf("generations: want 3, got %d", got)
	}
	gen1, err := r.Generation("svc-1", 1)
	if err != nil {
		t.Fatalf("generation 1: %v", err)
	}
	if gen1.State != impl.GenStateRevoked {
		t.Fatalf("gen 1 state: want %q, got %q", impl.GenStateRevoked, gen1.State)
	}
}

func TestExpireAfterNinetyDays(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	mustVerifyAndActivate(t, r, "svc-1", gen2)

	clock.now = now.Add(impl.RotationTTL + time.Second)
	got := r.Expire(clock.now)
	if len(got) != 1 || got[0].Gen != 1 {
		t.Fatalf("want one expired gen 1, got %+v", got)
	}
	if got[0].State != impl.GenStateRevoked {
		t.Fatalf("expired state: want %q, got %q", impl.GenStateRevoked, got[0].State)
	}
	if again := r.Expire(clock.now); len(again) != 0 {
		t.Fatalf("second expire: want none, got %+v", again)
	}
	gen1, err := r.Generation("svc-1", 1)
	if err != nil {
		t.Fatalf("generation 1: %v", err)
	}
	if gen1.State != impl.GenStateRevoked {
		t.Fatalf("gen 1 state: want %q, got %q", impl.GenStateRevoked, gen1.State)
	}
}

func TestRevokeCurrentLeavesNoActive(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	mustVerifyAndActivate(t, r, "svc-1", gen2)
	if err := r.Revoke("svc-1", 2); err != nil {
		t.Fatalf("revoke gen 2: %v", err)
	}
	if _, err := r.ActiveKey("svc-1"); !errors.Is(err, impl.ErrNoActiveGeneration) {
		t.Fatalf("want ErrNoActiveGeneration, got %v", err)
	}
	got, err := r.Generation("svc-1", 2)
	if err != nil {
		t.Fatalf("generation 2: %v", err)
	}
	if got.State != impl.GenStateRevoked {
		t.Fatalf("gen 2 state: want %q, got %q", impl.GenStateRevoked, got.State)
	}
}

func TestSnapshotRestorePreservesRevoked(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	mustVerifyAndActivate(t, r, "svc-1", gen2)
	if err := r.Revoke("svc-1", 1); err != nil {
		t.Fatalf("revoke gen 1: %v", err)
	}
	snap, err := r.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	other := newRotator(clock)
	if err := other.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	active, err := other.ActiveKey("svc-1")
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if active.Gen != 2 {
		t.Fatalf("active gen: want 2, got %d", active.Gen)
	}
	gen1, err := other.Generation("svc-1", 1)
	if err != nil {
		t.Fatalf("generation 1: %v", err)
	}
	if gen1.State != impl.GenStateRevoked {
		t.Fatalf("gen 1 state: want %q, got %q", impl.GenStateRevoked, gen1.State)
	}
	if got := len(other.Generations("svc-1")); got != 2 {
		t.Fatalf("generations: want 2, got %d", got)
	}
}

func TestConcurrentActivateOnlyOnce(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	r := newRotator(clock)
	bootstrap(t, r, "svc-1")
	gen2 := mustRotate(t, r, "svc-1", "req-2")
	if err := r.Verify("svc-1", gen2.Gen, []byte(gen2.Fingerprint)); err != nil {
		t.Fatalf("verify: %v", err)
	}

	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- r.Activate("svc-1", 2)
		}()
	}
	wg.Wait()
	close(errs)

	ok, conflicts := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, impl.ErrGenerationState):
			conflicts++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatalf("want one success and one conflict, got ok=%d conflicts=%d", ok, conflicts)
	}
	active, err := r.ActiveKey("svc-1")
	if err != nil {
		t.Fatalf("active key: %v", err)
	}
	if active.Gen != 2 {
		t.Fatalf("active gen: want 2, got %d", active.Gen)
	}
	gen1, err := r.Generation("svc-1", 1)
	if err != nil {
		t.Fatalf("generation 1: %v", err)
	}
	if gen1.State != impl.GenStateDraining {
		t.Fatalf("gen 1 state: want %q, got %q", impl.GenStateDraining, gen1.State)
	}
}
