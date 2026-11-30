package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-b-23"
)

func TestKeyRejectsEmptyPath(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{Limit: 5, Window: time.Minute})
	if _, err := c.Key(impl.Request{Path: ""}, impl.Identity{UserID: "u-1"}); !errors.Is(err, impl.ErrInvalidRequest) {
		t.Fatalf("want ErrInvalidRequest, got %v", err)
	}
}

func TestKeyRejectsEmptyIdentity(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{Limit: 5, Window: time.Minute})
	if _, err := c.Key(impl.Request{Path: "/api/v1/login"}, impl.Identity{}); !errors.Is(err, impl.ErrInvalidIdentity) {
		t.Fatalf("want ErrInvalidIdentity, got %v", err)
	}
}

func TestKeyStableForSameInput(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{Limit: 5, Window: time.Minute})
	req := impl.Request{Method: "POST", Path: "/api/v1/login", Peer: "10.0.0.5"}
	id := impl.Identity{UserID: "u-1"}
	first, err := c.Key(req, id)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	second, err := c.Key(req, id)
	if err != nil {
		t.Fatalf("key again: %v", err)
	}
	if first != second {
		t.Fatalf("same input must map to same bucket: %+v vs %+v", first, second)
	}
	if first.Subject == "" {
		t.Fatalf("subject must not be empty")
	}
	if first.Path != "/api/v1/login" {
		t.Fatalf("path want /api/v1/login, got %q", first.Path)
	}
}

func TestCanonicalPathKeepsSimplePath(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{})
	got, err := c.CanonicalPath("/api/v1/login")
	if err != nil {
		t.Fatalf("canonical path: %v", err)
	}
	if got != "/api/v1/login" {
		t.Fatalf("want /api/v1/login, got %q", got)
	}
}

func TestCanonicalPathRejectsMissingLeadingSlash(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{})
	if _, err := c.CanonicalPath("api/v1/login"); !errors.Is(err, impl.ErrInvalidPath) {
		t.Fatalf("want ErrInvalidPath, got %v", err)
	}
}

func TestCanonicalPathRejectsBadPercent(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{})
	if _, err := c.CanonicalPath("/api/%zz/login"); !errors.Is(err, impl.ErrInvalidPath) {
		t.Fatalf("want ErrInvalidPath, got %v", err)
	}
}

func TestTrustProxyChainRejectsBadPeer(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{TrustedProxies: []string{"10.0.0.0/8"}})
	if _, err := c.TrustProxyChain("not-an-ip", []string{"1.2.3.4"}); !errors.Is(err, impl.ErrInvalidPeer) {
		t.Fatalf("want ErrInvalidPeer, got %v", err)
	}
}

func TestTrustProxyChainRejectsBadEntry(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{TrustedProxies: []string{"10.0.0.0/8"}})
	if _, err := c.TrustProxyChain("10.0.0.5", []string{"1.2.3.4", "bogus"}); !errors.Is(err, impl.ErrInvalidChain) {
		t.Fatalf("want ErrInvalidChain, got %v", err)
	}
}

func TestTrustProxyChainEmptyChainUsesPeer(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{TrustedProxies: []string{"10.0.0.0/8"}})
	got, err := c.TrustProxyChain("10.0.0.5", nil)
	if err != nil {
		t.Fatalf("trust chain: %v", err)
	}
	if len(got) != 1 || got[0] != "10.0.0.5" {
		t.Fatalf("want [10.0.0.5], got %v", got)
	}
}

func TestAliasMergeRejectsEmptyIdentity(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{})
	if _, err := c.AliasMerge(impl.Identity{}); !errors.Is(err, impl.ErrInvalidIdentity) {
		t.Fatalf("want ErrInvalidIdentity, got %v", err)
	}
}

func TestAliasMergeStableForExactIdentity(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{})
	id := impl.Identity{UserID: "u-42"}
	first, err := c.AliasMerge(id)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	second, err := c.AliasMerge(id)
	if err != nil {
		t.Fatalf("merge again: %v", err)
	}
	if first != second {
		t.Fatalf("same identity must merge to same subject: %q vs %q", first, second)
	}
	if !first.Valid() {
		t.Fatalf("merged subject must be valid")
	}
}

func TestWindowAllowsUpToLimit(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{Limit: 3, Window: time.Minute})
	now := time.Unix(1700000000, 0)
	b := impl.BucketKey{Subject: "s-1", Path: "/api/v1/login"}
	cnt := c.Window(b)
	for i := 0; i < 3; i++ {
		if !cnt.Allow(now) {
			t.Fatalf("request %d within limit must pass", i)
		}
	}
	if cnt.Allow(now) {
		t.Fatalf("4th request must be rejected")
	}
	if got := cnt.Count(now); got != 3 {
		t.Fatalf("count want 3, got %d", got)
	}
	if got := cnt.Limit(); got != 3 {
		t.Fatalf("limit want 3, got %d", got)
	}
}

func TestWindowSlidesAfterWindowDuration(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{Limit: 3, Window: time.Minute})
	now := time.Unix(1700000000, 0)
	b := impl.BucketKey{Subject: "s-1", Path: "/api/v1/login"}
	cnt := c.Window(b)
	for i := 0; i < 3; i++ {
		if !cnt.Allow(now) {
			t.Fatalf("request %d within limit must pass", i)
		}
	}
	later := now.Add(61 * time.Second)
	if !cnt.Allow(later) {
		t.Fatalf("request after window must pass")
	}
	if got := cnt.Count(later); got != 1 {
		t.Fatalf("count after slide want 1, got %d", got)
	}
}

func TestWindowCapacityEvictsOldest(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{Limit: 10, Window: time.Minute, Capacity: 2})
	now := time.Unix(1700000000, 0)
	b1 := impl.BucketKey{Subject: "s-1", Path: "/a"}
	b2 := impl.BucketKey{Subject: "s-2", Path: "/b"}
	b3 := impl.BucketKey{Subject: "s-3", Path: "/c"}
	c1 := c.Window(b1)
	c1.Allow(now)
	c1.Allow(now)
	c2 := c.Window(b2)
	c2.Allow(now)
	if got := c1.Count(now); got != 2 {
		t.Fatalf("pre-eviction count want 2, got %d", got)
	}
	c3 := c.Window(b3)
	if !c3.Allow(now) {
		t.Fatalf("third bucket must be accepted")
	}
	reborn := c.Window(b1)
	if got := reborn.Count(now); got != 0 {
		t.Fatalf("oldest bucket want evicted, count=%d", got)
	}
	if got := c2.Count(now); got != 1 {
		t.Fatalf("surviving bucket count want 1, got %d", got)
	}
	if got := c.Stats().Evictions; got != 1 {
		t.Fatalf("evictions want 1, got %d", got)
	}
}

func TestDetectBypassPathFanout(t *testing.T) {
	c := impl.NewCanonicalizer(impl.RateConfig{})
	prev := []impl.BucketKey{{Subject: "s-1", Path: "/api/v1/login"}}
	cur := impl.BucketKey{Subject: "s-1", Path: "/api/v2/login"}
	got, err := c.DetectBypass(cur, prev)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if got.Code != impl.SignalPathFanout {
		t.Fatalf("want SignalPathFanout, got %v", got.Code)
	}
	if got.Subject != "s-1" || got.Path != "/api/v2/login" {
		t.Fatalf("signal must echo the bucket, got %+v", got)
	}
}
