package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-b-18"
)

func TestParseOriginNormalizesCaseAndIgnoresPath(t *testing.T) {
	parts, err := impl.ParseOrigin("HTTPS://App.Example.COM:8443/oauth/callback?x=1")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parts.Scheme != "https" || parts.Host != "app.example.com" || parts.Port != "8443" {
		t.Fatalf("parts=%+v, want https app.example.com 8443", parts)
	}
}

func TestParseOriginRejectsMissingScheme(t *testing.T) {
	if _, err := impl.ParseOrigin("app.example.com/callback"); !errors.Is(err, impl.ErrInvalidOrigin) {
		t.Fatalf("want ErrInvalidOrigin, got %v", err)
	}
}

func TestMatchExactNormalizesCase(t *testing.T) {
	if !impl.MatchExact("HTTPS://APP.example.com", "https://app.example.com") {
		t.Fatal("case-insensitive origin should match")
	}
}

func TestMatchExactHonorsPort(t *testing.T) {
	if !impl.MatchExact("https://app.example.com", "https://app.example.com") {
		t.Fatal("identical origins must match")
	}
	if impl.MatchExact("https://app.example.com:8443", "https://app.example.com") {
		t.Fatal("different port must not match")
	}
}

func TestMatchSubdomainMatchesChild(t *testing.T) {
	if !impl.MatchSubdomain("https://app.example.com", "*.example.com") {
		t.Fatal("child host should match wildcard pattern")
	}
}

func TestEvaluateExactAllowEchoesOrigin(t *testing.T) {
	policy := impl.OriginPolicy{Allowed: []string{"https://app.example.com"}}
	v, err := impl.Evaluate("https://app.example.com", policy, false)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !v.Allowed {
		t.Fatalf("want allowed, got verdict %+v", v)
	}
	if v.EchoOrigin != "https://app.example.com" {
		t.Fatalf("echo=%q, want specific origin", v.EchoOrigin)
	}
	if v.Reason != "" {
		t.Fatalf("reason=%q, want empty", v.Reason)
	}
	if !impl.VaryRequired(v) {
		t.Fatal("specific origin must require Vary")
	}
}

func TestEvaluateWildcardWithoutCredentials(t *testing.T) {
	policy := impl.OriginPolicy{Allowed: []string{"*"}}
	v, err := impl.Evaluate("https://any.example.net", policy, false)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !v.Allowed || v.EchoOrigin != "*" {
		t.Fatalf("verdict=%+v, want allowed wildcard", v)
	}
	if impl.VaryRequired(v) {
		t.Fatal("wildcard without credentials must not require Vary")
	}
}

func TestEvaluateDeniesUnlistedOrigin(t *testing.T) {
	policy := impl.OriginPolicy{Allowed: []string{"https://app.example.com"}}
	v, err := impl.Evaluate("https://other.example.com", policy, false)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if v.Allowed {
		t.Fatal("unlisted origin must be denied")
	}
	if v.Reason != "origin_not_allowed" {
		t.Fatalf("reason=%q, want origin_not_allowed", v.Reason)
	}
	if v.HeaderValue() != "" {
		t.Fatalf("denied verdict header=%q, want empty", v.HeaderValue())
	}
}

func TestEvaluateSubdomainPatternAllow(t *testing.T) {
	policy := impl.OriginPolicy{Allowed: []string{"*.example.com"}}
	v, err := impl.Evaluate("https://app.example.com", policy, false)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !v.Allowed || v.EchoOrigin != "https://app.example.com" {
		t.Fatalf("verdict=%+v, want echoed child origin", v)
	}
	if !impl.VaryRequired(v) {
		t.Fatal("subdomain allow must require Vary")
	}
}

func TestEvaluateMalformedOriginReturnsErrInvalidOrigin(t *testing.T) {
	policy := impl.OriginPolicy{Allowed: []string{"*"}}
	v, err := impl.Evaluate("not a url", policy, false)
	if !errors.Is(err, impl.ErrInvalidOrigin) {
		t.Fatalf("want ErrInvalidOrigin, got err=%v verdict=%+v", err, v)
	}
}

func TestAllowVerdictRequiresVary(t *testing.T) {
	v := impl.Allow("https://app.example.com")
	if !v.Allowed {
		t.Fatal("Allow must produce an allowed verdict")
	}
	if !impl.VaryRequired(v) {
		t.Fatal("Allow verdict must require Vary")
	}
	if v.HeaderValue() != "https://app.example.com" {
		t.Fatalf("header=%q, want specific origin", v.HeaderValue())
	}
}

func TestDenyVerdictCarriesReasonAndNotes(t *testing.T) {
	v := impl.Deny("origin_not_allowed")
	if v.Allowed {
		t.Fatal("Deny must produce a denied verdict")
	}
	if v.Reason != "origin_not_allowed" {
		t.Fatalf("reason=%q, want origin_not_allowed", v.Reason)
	}
	if len(v.Explain()) == 0 {
		t.Fatal("denied verdict must explain itself")
	}
	if v.HeaderValue() != "" {
		t.Fatalf("header=%q, want empty", v.HeaderValue())
	}
}

func TestExplainReturnsDetachedCopy(t *testing.T) {
	v := impl.Allow("https://app.example.com")
	notes := v.Explain()
	if len(notes) == 0 {
		t.Fatal("allowed verdict must carry notes")
	}
	notes[0] = "tampered"
	again := v.Explain()
	if len(again) == 0 || again[0] == "tampered" {
		t.Fatalf("Explain must return a copy, got %v", again)
	}
}

func TestPolicyCloneDetachesSlices(t *testing.T) {
	policy := impl.OriginPolicy{Allowed: []string{"https://app.example.com"}}
	clone := policy.Clone()
	if len(clone.Allowed) != 1 {
		t.Fatalf("clone allowed=%v, want one entry", clone.Allowed)
	}
	policy.Allowed[0] = "https://evil.example.net"
	if clone.Allowed[0] != "https://app.example.com" {
		t.Fatalf("clone shares backing array: %v", clone.Allowed)
	}
}

func TestVerdictCacheEvictionAndSize(t *testing.T) {
	cache := impl.NewVerdictCache(2)
	cache.Put("https://a.example.com", impl.Allow("https://a.example.com"))
	cache.Put("https://b.example.com", impl.Allow("https://b.example.com"))
	if evicted := cache.Put("https://c.example.com", impl.Allow("https://c.example.com")); !evicted {
		t.Fatal("third Put must report an eviction")
	}
	if got := cache.Size(); got != 2 {
		t.Fatalf("size=%d, want 2", got)
	}
	if _, ok := cache.Get("https://c.example.com"); !ok {
		t.Fatal("newest entry must remain cached")
	}
	if _, ok := cache.Get("https://a.example.com"); ok {
		t.Fatal("oldest entry must be evicted")
	}
}
