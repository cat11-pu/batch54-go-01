package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-b-16"
)

func TestIssueReturnsBoundToken(t *testing.T) {
	now := time.Unix(1700000000, 0)
	l := impl.NewReuseLedger(impl.LedgerConfig{TTL: 5 * time.Minute, Now: func() time.Time { return now }})
	tok, err := l.Issue("s1", "transfer")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if tok.Session != "s1" || tok.Action != "transfer" {
		t.Fatalf("token binding: session=%q action=%q", tok.Session, tok.Action)
	}
	if tok.Raw == "" {
		t.Fatal("token value is empty")
	}
	if !tok.IssuedAt.Equal(now) {
		t.Fatalf("issued at %v, want %v", tok.IssuedAt, now)
	}
	if !tok.ExpiresAt.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("expires at %v, want %v", tok.ExpiresAt, now.Add(5*time.Minute))
	}
	if got := l.Pending("s1"); got != 1 {
		t.Fatalf("pending=%d, want 1", got)
	}
}

func TestIssueAppliesDefaultTTL(t *testing.T) {
	now := time.Unix(1710000000, 0)
	l := impl.NewReuseLedger(impl.LedgerConfig{Now: func() time.Time { return now }})
	tok, err := l.Issue("s1", "pay")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if got := tok.ExpiresAt.Sub(tok.IssuedAt); got != 30*time.Minute {
		t.Fatalf("ttl=%v, want 30m", got)
	}
}

func TestIssueEnforcesPendingLimit(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{MaxPending: 2})
	first, err := l.Issue("s1", "a")
	if err != nil {
		t.Fatalf("first issue: %v", err)
	}
	second, err := l.Issue("s1", "b")
	if err != nil {
		t.Fatalf("second issue: %v", err)
	}
	if first.Raw == second.Raw {
		t.Fatal("two issues returned the same token value")
	}
	if _, err := l.Issue("s1", "c"); !errors.Is(err, impl.ErrTooManyPending) {
		t.Fatalf("want ErrTooManyPending, got %v", err)
	}
	if got := l.Pending("s1"); got != 2 {
		t.Fatalf("pending=%d, want 2", got)
	}
}

func TestConcurrentIssueRespectsPendingLimit(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{MaxPending: 4})
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, rejected := 0, 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := l.Issue("race", "a")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, impl.ErrTooManyPending):
				rejected++
			}
		}()
	}
	wg.Wait()
	if ok != 4 || rejected != 8 {
		t.Fatalf("ok=%d rejected=%d, want 4 and 8", ok, rejected)
	}
	if got := l.Pending("race"); got != 4 {
		t.Fatalf("pending=%d, want 4", got)
	}
}

func TestConcurrentSessionsRemainIsolated(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{MaxPending: 8})
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			session := fmt.Sprintf("s%d", i)
			for j := 0; j < 5; j++ {
				if _, err := l.Issue(session, "act"); err != nil {
					errs[i] = err
					return
				}
			}
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("session %d: %v", i, err)
		}
	}
	for i := 0; i < 8; i++ {
		if got := l.Pending(fmt.Sprintf("s%d", i)); got != 5 {
			t.Fatalf("session %d pending=%d, want 5", i, got)
		}
	}
}

func TestVerifyValidTokenReturnsOK(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	tok, err := l.Issue("s1", "transfer")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	v, err := l.Verify("s1", "transfer", tok.Raw)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if v != impl.VerdictOK {
		t.Fatalf("verdict=%q, want %q", v, impl.VerdictOK)
	}
	if got := l.Pending("s1"); got != 0 {
		t.Fatalf("pending=%d, want 0", got)
	}
}

func TestVerifyUnknownTokenReturnsInvalid(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	v, err := l.Verify("s1", "transfer", "token-that-was-never-issued")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if v != impl.VerdictInvalid {
		t.Fatalf("verdict=%q, want %q", v, impl.VerdictInvalid)
	}
}

func TestVerifyExpiredTokenReturnsExpired(t *testing.T) {
	now := time.Unix(1720000000, 0)
	clock := now
	l := impl.NewReuseLedger(impl.LedgerConfig{TTL: time.Minute, Now: func() time.Time { return clock }})
	tok, err := l.Issue("s1", "transfer")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	clock = now.Add(2 * time.Minute)
	v, err := l.Verify("s1", "transfer", tok.Raw)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if v != impl.VerdictExpired {
		t.Fatalf("verdict=%q, want %q", v, impl.VerdictExpired)
	}
}

func TestConsumeUnknownTokenReturnsErrUnknownToken(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	if err := l.Consume("missing-token"); !errors.Is(err, impl.ErrUnknownToken) {
		t.Fatalf("want ErrUnknownToken, got %v", err)
	}
}

func TestConsumeDropsPendingCount(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	tok, err := l.Issue("s1", "a")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := l.Consume(tok.Raw); err != nil {
		t.Fatalf("consume: %v", err)
	}
	if got := l.Pending("s1"); got != 0 {
		t.Fatalf("pending=%d, want 0", got)
	}
}

func TestOnReuseInvalidatesOutstandingTokens(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	for i := 0; i < 2; i++ {
		if _, err := l.Issue("s1", "a"); err != nil {
			t.Fatalf("issue %d: %v", i, err)
		}
	}
	n, err := l.OnReuse("s1")
	if err != nil {
		t.Fatalf("on reuse: %v", err)
	}
	if n != 2 {
		t.Fatalf("invalidated=%d, want 2", n)
	}
	if got := l.Pending("s1"); got != 0 {
		t.Fatalf("pending=%d, want 0", got)
	}
}

func TestOnReuseUnknownSessionReturnsErrSessionUnknown(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	if _, err := l.OnReuse("never-seen"); !errors.Is(err, impl.ErrSessionUnknown) {
		t.Fatalf("want ErrSessionUnknown, got %v", err)
	}
}

func TestStatsAggregatesLedgerActivity(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	tok, err := l.Issue("s1", "a")
	if err != nil {
		t.Fatalf("issue s1: %v", err)
	}
	if _, err := l.Issue("s2", "b"); err != nil {
		t.Fatalf("issue s2: %v", err)
	}
	if _, err := l.Verify("s1", "a", tok.Raw); err != nil {
		t.Fatalf("verify: %v", err)
	}
	stats := l.Stats()
	if stats.Sessions != 2 || stats.Pending != 1 || stats.Consumed != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats=%+v, want sessions=2 pending=1 consumed=1 tombstones=1", stats)
	}
}

func TestHashTokenIsSHA256Hex(t *testing.T) {
	l := impl.NewReuseLedger(impl.LedgerConfig{})
	first := l.HashToken("token-alpha")
	second := l.HashToken("token-alpha")
	other := l.HashToken("token-beta")
	if len(first) != 64 {
		t.Fatalf("hash length=%d, want 64", len(first))
	}
	if first != second {
		t.Fatal("hash of the same token must be stable")
	}
	if first == other {
		t.Fatal("different tokens produced the same hash")
	}
	if first == "token-alpha" {
		t.Fatal("hash must not echo the raw token")
	}
}

func TestGCReclaimsExpiredTombstones(t *testing.T) {
	now := time.Unix(1730000000, 0)
	clock := now
	l := impl.NewReuseLedger(impl.LedgerConfig{TTL: time.Minute, TombstoneTTL: 24 * time.Hour, Now: func() time.Time { return clock }})
	tok, err := l.Issue("s1", "a")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := l.Verify("s1", "a", tok.Raw); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got := l.Tombstones(); got != 1 {
		t.Fatalf("tombstones=%d, want 1", got)
	}
	clock = now.Add(25 * time.Hour)
	if n := l.GC(clock); n != 1 {
		t.Fatalf("gc removed %d, want 1", n)
	}
	if got := l.Tombstones(); got != 0 {
		t.Fatalf("tombstones after gc=%d, want 0", got)
	}
}
