package task

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-b-22"
)

func TestNewGuardDefaultHopBudget(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	if got := g.HopBudget(); got != 8 {
		t.Fatalf("want default hop budget 8, got %d", got)
	}
}

func TestNormalizeRejectsEmpty(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	if _, err := g.Normalize(""); !errors.Is(err, impl.ErrInvalidHost) {
		t.Fatalf("want ErrInvalidHost, got %v", err)
	}
}

func TestNormalizeCanonicalIPv4(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	addr, err := g.Normalize(" 10.0.0.7 ")
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if addr != netip.MustParseAddr("10.0.0.7") || !addr.Is4() {
		t.Fatalf("want 10.0.0.7, got %v", addr)
	}
}

func TestClassifyRejectsEmpty(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	if _, err := g.Classify(""); !errors.Is(err, impl.ErrInvalidHost) {
		t.Fatalf("want ErrInvalidHost, got %v", err)
	}
}

func TestClassifyRejectsNonMetadata(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	if _, err := g.Classify("example.com"); !errors.Is(err, impl.ErrNotMetadata) {
		t.Fatalf("want ErrNotMetadata, got %v", err)
	}
}

func TestRequireTokenIMDSv1AlwaysTrue(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	ok, err := g.RequireToken(impl.KindIMDSv1, "GET")
	if err != nil || !ok {
		t.Fatalf("legacy address must require token, ok=%v err=%v", ok, err)
	}
	ok, err = g.RequireToken(impl.KindIMDSv1, "put")
	if err != nil || !ok {
		t.Fatalf("legacy address must require token for put, ok=%v err=%v", ok, err)
	}
}

func TestRequireTokenIMDSv2PutExempt(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	ok, err := g.RequireToken(impl.KindIMDSv2, "PUT")
	if err != nil || ok {
		t.Fatalf("token acquisition must be exempt, ok=%v err=%v", ok, err)
	}
	ok, err = g.RequireToken(impl.KindIMDSv2, "get")
	if err != nil || !ok {
		t.Fatalf("GET must require token, ok=%v err=%v", ok, err)
	}
}

func TestRequireTokenGCPAndECSPass(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	ok, err := g.RequireToken(impl.KindGCP, "GET")
	if err != nil || ok {
		t.Fatalf("GCP must not use the token, ok=%v err=%v", ok, err)
	}
	ok, err = g.RequireToken(impl.KindECS, "GET")
	if err != nil || ok {
		t.Fatalf("ECS must not use the token, ok=%v err=%v", ok, err)
	}
}

func TestRequireTokenInvalidKindAndMethod(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	if _, err := g.RequireToken(impl.KindUnknown, "GET"); !errors.Is(err, impl.ErrUnknownKind) {
		t.Fatalf("want ErrUnknownKind, got %v", err)
	}
	if _, err := g.RequireToken(impl.KindGCP, "  "); !errors.Is(err, impl.ErrInvalidMethod) {
		t.Fatalf("want ErrInvalidMethod, got %v", err)
	}
}

func TestIssueTokenShape(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	tok, err := g.IssueToken("svc-a")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if len(tok.Value) != 64 {
		t.Fatalf("want 64 hex chars, got %d", len(tok.Value))
	}
	for _, r := range tok.Value {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Fatalf("token contains non hex char %q", r)
		}
	}
	if tok.Audience != "svc-a" {
		t.Fatalf("audience want svc-a, got %q", tok.Audience)
	}
}

func TestVerifyTokenAudienceAndForgery(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	tok, err := g.IssueToken("svc-a")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := g.VerifyToken(tok, "svc-a"); err != nil {
		t.Fatalf("fresh token must verify, got %v", err)
	}
	if err := g.VerifyToken(tok, "svc-b"); !errors.Is(err, impl.ErrTokenAudience) {
		t.Fatalf("want ErrTokenAudience, got %v", err)
	}
	forged := impl.Token{Value: strings.Repeat("a", 64), Audience: "svc-a", Epoch: tok.Epoch}
	if err := g.VerifyToken(forged, "svc-a"); !errors.Is(err, impl.ErrTokenInvalid) {
		t.Fatalf("want ErrTokenInvalid for forged token, got %v", err)
	}
}

func TestRotateInvalidatesIssuedTokens(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	tok, err := g.IssueToken("svc-a")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := g.Rotate(time.Unix(3600, 0)); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if err := g.VerifyToken(tok, "svc-a"); !errors.Is(err, impl.ErrTokenStale) {
		t.Fatalf("want ErrTokenStale after rotation, got %v", err)
	}
	fresh, err := g.IssueToken("svc-a")
	if err != nil {
		t.Fatalf("issue after rotate: %v", err)
	}
	if err := g.VerifyToken(fresh, "svc-a"); err != nil {
		t.Fatalf("fresh token after rotate must verify, got %v", err)
	}
}

func TestCheckHopValidAndMalformed(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	if err := g.CheckHop(impl.Hop{Status: 200}); err != nil {
		t.Fatalf("plain 200 hop must pass, got %v", err)
	}
	if err := g.CheckHop(impl.Hop{Status: 302}); !errors.Is(err, impl.ErrInvalidHop) {
		t.Fatalf("302 without location want ErrInvalidHop, got %v", err)
	}
	if err := g.CheckHop(impl.Hop{Status: 302, Location: "https://example.com/next"}); err != nil {
		t.Fatalf("ordinary redirect must pass, got %v", err)
	}
}

func TestCheckChainEnforcesHopBudget(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	hops := make([]impl.Hop, 8)
	for i := range hops {
		hops[i] = impl.Hop{Status: 302, Location: "https://example.com/next"}
	}
	if err := g.CheckChain(hops); err != nil {
		t.Fatalf("8 hops must pass, got %v", err)
	}
	hops = append(hops, impl.Hop{Status: 302, Location: "https://example.com/last"})
	if err := g.CheckChain(hops); !errors.Is(err, impl.ErrTooManyHops) {
		t.Fatalf("9 hops want ErrTooManyHops, got %v", err)
	}
}

func TestEndpointsSnapshotCopy(t *testing.T) {
	g := impl.NewGuard(impl.GuardConfig{})
	eps := g.Endpoints()
	if len(eps) == 0 {
		t.Fatalf("endpoint snapshot must not be empty")
	}
	first := eps[0].Host
	eps[0].Host = "evil.invalid"
	again := g.Endpoints()
	if again[0].Host != first {
		t.Fatalf("Endpoints must return a copy, got %q", again[0].Host)
	}
	if again[0].Host == "evil.invalid" {
		t.Fatalf("mutation leaked into the snapshot")
	}
}
