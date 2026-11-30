package task

import (
	"errors"
	"strings"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-11"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newClock() *testClock {
	return &testClock{now: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)}
}

func TestStageRecordsEpoch(t *testing.T) {
	clk := newClock()
	ring := impl.NewKeyRingRollout(clk.Now)
	ep, err := ring.Stage(1, []byte("key-one"))
	if err != nil {
		t.Fatalf("stage gen 1: %v", err)
	}
	if ep.Generation != 1 {
		t.Fatalf("want generation 1, got %d", ep.Generation)
	}
	if ep.State != "staged" {
		t.Fatalf("want state staged, got %q", ep.State)
	}
	if got := ring.CurrentGeneration(); got != 1 {
		t.Fatalf("want current generation 1, got %d", got)
	}
}

func TestPublishUnknownGenerationRejected(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if err := ring.Publish(5); !errors.Is(err, impl.ErrEpochNotFound) {
		t.Fatalf("want ErrEpochNotFound, got %v", err)
	}
}

func TestPublishExposesKeyInJWKS(t *testing.T) {
	clk := newClock()
	ring := impl.NewKeyRingRollout(clk.Now)
	ep, err := ring.Stage(1, []byte("key-one"))
	if err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	jwks := ring.JWKS()
	if len(jwks) != 1 {
		t.Fatalf("want 1 jwk, got %d", len(jwks))
	}
	if jwks[0].Kid != ep.Kid {
		t.Fatalf("want kid %q, got %q", ep.Kid, jwks[0].Kid)
	}
	if jwks[0].Use != "sig" || jwks[0].Kty != "OKP" || jwks[0].Alg != "Ed25519" {
		t.Fatalf("unexpected jwk header: %+v", jwks[0])
	}
	if jwks[0].N == "" {
		t.Fatalf("want public key material in N")
	}
}

func TestStatusWalksStateMachine(t *testing.T) {
	clk := newClock()
	ring := impl.NewKeyRingRollout(clk.Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage 1: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish 1: %v", err)
	}
	if state, err := ring.Status(1); err != nil || state != "published" {
		t.Fatalf("want published, got %q err=%v", state, err)
	}
	if _, _, err := ring.Sign([]byte(`{"subject":"alice"}`)); err != nil {
		t.Fatalf("sign: %v", err)
	}
	if state, err := ring.Status(1); err != nil || state != "signing" {
		t.Fatalf("want signing, got %q err=%v", state, err)
	}
	if _, err := ring.Stage(2, []byte("key-two")); err != nil {
		t.Fatalf("stage 2: %v", err)
	}
	if err := ring.Publish(2); err != nil {
		t.Fatalf("publish 2: %v", err)
	}
	if state, err := ring.Status(1); err != nil || state != "verifying_only" {
		t.Fatalf("want verifying_only, got %q err=%v", state, err)
	}
	if state, err := ring.Status(2); err != nil || state != "published" {
		t.Fatalf("want gen 2 published, got %q err=%v", state, err)
	}
}

func TestSignWithoutPublishedEpoch(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	_, _, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if !errors.Is(err, impl.ErrNoSigningKey) {
		t.Fatalf("want ErrNoSigningKey, got %v", err)
	}
}

func TestSignReturnsEpochKid(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	tok, kid, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if !strings.HasPrefix(kid, "k1-") || len(kid) != 11 {
		t.Fatalf("want kid k1-xxxxxxxx, got %q", kid)
	}
	if !strings.HasPrefix(tok, kid+".") {
		t.Fatalf("want token prefixed by %q, got %q", kid, tok)
	}
}

func TestSignKidStableForSameEpoch(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	_, kid1, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("first sign: %v", err)
	}
	_, kid2, err := ring.Sign([]byte(`{"subject":"bob"}`))
	if err != nil {
		t.Fatalf("second sign: %v", err)
	}
	if kid1 != kid2 {
		t.Fatalf("want stable kid, got %q and %q", kid1, kid2)
	}
}

func TestSignKidChangesAcrossEpochs(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage 1: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish 1: %v", err)
	}
	_, kid1, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("sign 1: %v", err)
	}
	if _, err := ring.Stage(2, []byte("key-two")); err != nil {
		t.Fatalf("stage 2: %v", err)
	}
	if err := ring.Publish(2); err != nil {
		t.Fatalf("publish 2: %v", err)
	}
	_, kid2, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("sign 2: %v", err)
	}
	if kid1 == kid2 {
		t.Fatalf("want different kids, both %q", kid1)
	}
	if !strings.HasPrefix(kid2, "k2-") {
		t.Fatalf("want kid for generation 2, got %q", kid2)
	}
}

func TestVerifyReturnsClaims(t *testing.T) {
	clk := newClock()
	ring := impl.NewKeyRingRollout(clk.Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	tok, kid, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	claims, err := ring.Verify(tok)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.Subject != "alice" {
		t.Fatalf("want subject alice, got %q", claims.Subject)
	}
	if claims.KeyID != kid || claims.Generation != 1 {
		t.Fatalf("want kid %q gen 1, got kid %q gen %d", kid, claims.KeyID, claims.Generation)
	}
	if !claims.IssuedAt.Equal(clk.now) {
		t.Fatalf("want issued at %v, got %v", clk.now, claims.IssuedAt)
	}
	if !claims.ExpiresAt.Equal(clk.now.Add(impl.TokenTTL)) {
		t.Fatalf("want expires at %v, got %v", clk.now.Add(impl.TokenTTL), claims.ExpiresAt)
	}
}

func TestVerifyRejectsTamperedSignature(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	tok, _, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := ring.Verify(tok + "0"); !errors.Is(err, impl.ErrInvalidSignature) {
		t.Fatalf("want ErrInvalidSignature, got %v", err)
	}
}

func TestVerifyRejectsMalformedToken(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if _, err := ring.Verify("not-a-token"); !errors.Is(err, impl.ErrInvalidToken) {
		t.Fatalf("want ErrInvalidToken, got %v", err)
	}
}

func TestVerifyRejectsUnknownKid(t *testing.T) {
	ring := impl.NewKeyRingRollout(newClock().Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	fake := "k9-00000000.e30.0000000000000000"
	if _, err := ring.Verify(fake); !errors.Is(err, impl.ErrUnknownKey) {
		t.Fatalf("want ErrUnknownKey, got %v", err)
	}
}

func TestVerifyRejectsExpiredToken(t *testing.T) {
	clk := newClock()
	ring := impl.NewKeyRingRollout(clk.Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	tok, _, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	clk.now = clk.now.Add(301 * time.Second)
	if _, err := ring.Verify(tok); !errors.Is(err, impl.ErrTokenExpired) {
		t.Fatalf("want ErrTokenExpired, got %v", err)
	}
}

func TestVerifyAcceptsTokenJustBeforeExpiry(t *testing.T) {
	clk := newClock()
	ring := impl.NewKeyRingRollout(clk.Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	tok, _, err := ring.Sign([]byte(`{"subject":"alice"}`))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	clk.now = clk.now.Add(299 * time.Second)
	claims, err := ring.Verify(tok)
	if err != nil {
		t.Fatalf("verify before expiry: %v", err)
	}
	if claims.Subject != "alice" {
		t.Fatalf("want subject alice, got %q", claims.Subject)
	}
	if !claims.ExpiresAt.Equal(time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC).Add(impl.TokenTTL)) {
		t.Fatalf("unexpected expiry %v", claims.ExpiresAt)
	}
}

func TestRestoreRejectsRevivedRetiredEpoch(t *testing.T) {
	clk := newClock()
	ring := impl.NewKeyRingRollout(clk.Now)
	if _, err := ring.Stage(1, []byte("key-one")); err != nil {
		t.Fatalf("stage 1: %v", err)
	}
	if err := ring.Publish(1); err != nil {
		t.Fatalf("publish 1: %v", err)
	}
	if _, _, err := ring.Sign([]byte(`{"subject":"alice"}`)); err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := ring.Stage(2, []byte("key-two")); err != nil {
		t.Fatalf("stage 2: %v", err)
	}
	if err := ring.Publish(2); err != nil {
		t.Fatalf("publish 2: %v", err)
	}
	snap, err := ring.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	clk.now = clk.now.Add(400 * time.Second)
	if err := ring.Retire(1, clk.Now()); err != nil {
		t.Fatalf("retire: %v", err)
	}
	if state, err := ring.Status(1); err != nil || state != "retired" {
		t.Fatalf("want retired, got %q err=%v", state, err)
	}
	if err := ring.Restore(snap); !errors.Is(err, impl.ErrRetiredEpochRevive) {
		t.Fatalf("want ErrRetiredEpochRevive, got %v", err)
	}
	if state, err := ring.Status(1); err != nil || state != "retired" {
		t.Fatalf("ring mutated by failed restore: state=%q err=%v", state, err)
	}
}
