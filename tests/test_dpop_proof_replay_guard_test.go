package task

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-03"
)

const testJWK = `{"kty":"EC","crv":"P-256","x":"abc","y":"def"}`

func makeProof(t *testing.T, alg, typ, jwk string, claims map[string]any) string {
	t.Helper()
	header := map[string]any{"alg": alg, "typ": typ}
	if jwk != "" {
		header["jwk"] = json.RawMessage(jwk)
	}
	hb, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	pb, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(hb) + "." +
		base64.RawURLEncoding.EncodeToString(pb) + "." +
		base64.RawURLEncoding.EncodeToString([]byte("sig"))
}

func baseClaims(jti, htm, htu string, iat time.Time) map[string]any {
	return map[string]any{
		"jti":   jti,
		"htm":   htm,
		"htu":   htu,
		"iat":   iat.Unix(),
		"nonce": "",
	}
}

func jktOf(t *testing.T, jwk string) string {
	t.Helper()
	jkt, err := impl.JKTFromJWK(jwk)
	if err != nil {
		t.Fatalf("jkt: %v", err)
	}
	if jkt == "" {
		t.Fatal("jkt must not be empty")
	}
	return jkt
}

func TestParseProofRequiresThreeSegments(t *testing.T) {
	_, err := impl.ParseProof("a.b")
	if !errors.Is(err, impl.ErrMalformedProof) {
		t.Fatalf("want ErrMalformedProof, got %v", err)
	}
}

func TestParseProofRejectsUnsupportedAlg(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	raw := makeProof(t, "HS256", impl.ProofTyp, testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now))
	_, err := impl.ParseProof(raw)
	if !errors.Is(err, impl.ErrUnsupportedAlg) {
		t.Fatalf("want ErrUnsupportedAlg, got %v", err)
	}
}

func TestParseProofRejectsWrongTyp(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	raw := makeProof(t, impl.AlgES256, "JWT", testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now))
	_, err := impl.ParseProof(raw)
	if !errors.Is(err, impl.ErrInvalidTyp) {
		t.Fatalf("want ErrInvalidTyp, got %v", err)
	}
}

func TestParseProofDecodesClaims(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	claims := baseClaims("jti-1", "GET", "https://api.example.com/orders", now)
	claims["nonce"] = "n-1"
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, claims)
	p, err := impl.ParseProof(raw)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.Alg != impl.AlgES256 || p.Typ != impl.ProofTyp {
		t.Fatalf("header: got alg=%q typ=%q", p.Alg, p.Typ)
	}
	if p.JWK != testJWK {
		t.Fatalf("jwk: want %q, got %q", testJWK, p.JWK)
	}
	if p.Claims.JTI != "jti-1" || p.Claims.HTM != "GET" || p.Claims.HTU != "https://api.example.com/orders" {
		t.Fatalf("claims: got %+v", p.Claims)
	}
	if p.Claims.IAT.Unix() != now.Unix() {
		t.Fatalf("iat: want %d, got %d", now.Unix(), p.Claims.IAT.Unix())
	}
	if p.Claims.Nonce != "n-1" {
		t.Fatalf("nonce: got %q", p.Claims.Nonce)
	}
	if p.JKT != jktOf(t, testJWK) {
		t.Fatalf("jkt: want %q, got %q", jktOf(t, testJWK), p.JKT)
	}
}

func TestVerifyRejectsFingerprintMismatch(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	g := impl.NewDPoPGuard(func() time.Time { return now })
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now))
	req := impl.HTTPRequest{Method: "GET", URL: "https://api.example.com/orders"}
	token := impl.AccessToken{Value: "at-1", CNFJKT: "wrong-jkt"}
	_, err := g.Verify(raw, req, token)
	if !errors.Is(err, impl.ErrFingerprintMismatch) {
		t.Fatalf("want ErrFingerprintMismatch, got %v", err)
	}
}

func TestVerifyRejectsMethodMismatch(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	g := impl.NewDPoPGuard(func() time.Time { return now })
	jkt := jktOf(t, testJWK)
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, baseClaims("j-1", "POST", "https://api.example.com/orders", now))
	req := impl.HTTPRequest{Method: "GET", URL: "https://api.example.com/orders"}
	token := impl.AccessToken{Value: "at-1", CNFJKT: jkt}
	_, err := g.Verify(raw, req, token)
	if !errors.Is(err, impl.ErrMethodMismatch) {
		t.Fatalf("want ErrMethodMismatch, got %v", err)
	}
}

func TestVerifyRejectsPathMismatch(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	g := impl.NewDPoPGuard(func() time.Time { return now })
	jkt := jktOf(t, testJWK)
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now))
	req := impl.HTTPRequest{Method: "GET", URL: "https://api.example.com/invoices"}
	token := impl.AccessToken{Value: "at-1", CNFJKT: jkt}
	_, err := g.Verify(raw, req, token)
	if !errors.Is(err, impl.ErrTargetMismatch) {
		t.Fatalf("want ErrTargetMismatch, got %v", err)
	}
}

func TestVerifyAcceptsMatchingProof(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	g := impl.NewDPoPGuard(func() time.Time { return now })
	jkt := jktOf(t, testJWK)
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now))
	req := impl.HTTPRequest{Method: "GET", URL: "https://api.example.com/orders"}
	token := impl.AccessToken{Value: "at-1", CNFJKT: jkt}
	claims, err := g.Verify(raw, req, token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.JTI != "j-1" || claims.JKT != jkt {
		t.Fatalf("claims: got %+v", claims)
	}
}

func TestVerifyRejectsExpiredProof(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	g := impl.NewDPoPGuard(func() time.Time { return now })
	jkt := jktOf(t, testJWK)
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now.Add(-301*time.Second)))
	req := impl.HTTPRequest{Method: "GET", URL: "https://api.example.com/orders"}
	token := impl.AccessToken{Value: "at-1", CNFJKT: jkt}
	_, err := g.Verify(raw, req, token)
	if !errors.Is(err, impl.ErrProofExpired) {
		t.Fatalf("want ErrProofExpired, got %v", err)
	}
}

func TestVerifyRejectsFutureProof(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	g := impl.NewDPoPGuard(func() time.Time { return now })
	jkt := jktOf(t, testJWK)
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now.Add(120*time.Second)))
	req := impl.HTTPRequest{Method: "GET", URL: "https://api.example.com/orders"}
	token := impl.AccessToken{Value: "at-1", CNFJKT: jkt}
	_, err := g.Verify(raw, req, token)
	if !errors.Is(err, impl.ErrProofExpired) {
		t.Fatalf("want ErrProofExpired, got %v", err)
	}
}

func TestVerifyRejectsReplay(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	g := impl.NewDPoPGuard(func() time.Time { return now })
	jkt := jktOf(t, testJWK)
	raw := makeProof(t, impl.AlgES256, impl.ProofTyp, testJWK, baseClaims("j-1", "GET", "https://api.example.com/orders", now))
	req := impl.HTTPRequest{Method: "GET", URL: "https://api.example.com/orders"}
	token := impl.AccessToken{Value: "at-1", CNFJKT: jkt}
	if _, err := g.Verify(raw, req, token); err != nil {
		t.Fatalf("first verify: %v", err)
	}
	if _, err := g.Verify(raw, req, token); !errors.Is(err, impl.ErrProofReplay) {
		t.Fatalf("want ErrProofReplay, got %v", err)
	}
}

func TestConsumeRejectsDuplicate(t *testing.T) {
	g := impl.NewDPoPGuard(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err := g.Consume("jkt-1", "jti-1"); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if err := g.Consume("jkt-1", "jti-1"); !errors.Is(err, impl.ErrProofReplay) {
		t.Fatalf("want ErrProofReplay, got %v", err)
	}
}

func TestConsumeIsolatesJKT(t *testing.T) {
	g := impl.NewDPoPGuard(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	if err := g.Consume("jkt-1", "jti-9"); err != nil {
		t.Fatalf("consume jkt-1: %v", err)
	}
	if err := g.Consume("jkt-2", "jti-9"); err != nil {
		t.Fatalf("consume jkt-2: %v", err)
	}
}

func TestNonceRoundTrip(t *testing.T) {
	g := impl.NewDPoPGuard(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	nonce, err := g.IssueNonce("jkt-1")
	if err != nil {
		t.Fatalf("issue nonce: %v", err)
	}
	if nonce == "" {
		t.Fatal("nonce must not be empty")
	}
	if err := g.CheckNonce("jkt-1", nonce); err != nil {
		t.Fatalf("check nonce: %v", err)
	}
	if err := g.CheckNonce("jkt-1", "wrong"); !errors.Is(err, impl.ErrNonceInvalid) {
		t.Fatalf("want ErrNonceInvalid, got %v", err)
	}
}

func TestConcurrentConsumeOnlyOnce(t *testing.T) {
	g := impl.NewDPoPGuard(func() time.Time { return time.Unix(1700000000, 0).UTC() })
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- g.Consume("jkt-1", "jti-1")
		}()
	}
	wg.Wait()
	close(errs)

	ok, replay := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, impl.ErrProofReplay):
			replay++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || replay != 1 {
		t.Fatalf("want one success and one replay, got ok=%d replay=%d", ok, replay)
	}
}
