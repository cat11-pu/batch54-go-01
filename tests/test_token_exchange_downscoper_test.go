package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-13"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newDownscoper() (*impl.Downscoper, *testClock) {
	clk := &testClock{now: time.Date(2026, 11, 2, 11, 0, 0, 0, time.UTC)}
	return impl.NewDownscoper(clk.Now), clk
}

func rootToken(t *testing.T, d *impl.Downscoper) impl.ExchangedToken {
	t.Helper()
	root, err := d.Issue("alice", []string{"orders.read", "orders.write", "users.read"}, time.Hour)
	if err != nil {
		t.Fatalf("issue root: %v", err)
	}
	return root
}

func TestIssueRootToken(t *testing.T) {
	d, clk := newDownscoper()
	root, err := d.Issue("alice", []string{"orders.read", "users.read"}, time.Hour)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if root.Depth != 0 || root.State != "active" {
		t.Fatalf("unexpected root: %+v", root)
	}
	if len(root.JTI) < 7 || root.JTI[:7] != "xt-r-00" {
		t.Fatalf("want jti prefixed xt-r-00, got %q", root.JTI)
	}
	if len(root.Scopes) != 2 || root.Scopes[0] != "orders.read" || root.Scopes[1] != "users.read" {
		t.Fatalf("unexpected scopes: %v", root.Scopes)
	}
	if !root.IssuedAt.Equal(clk.now) || !root.ExpiresAt.Equal(clk.now.Add(time.Hour)) {
		t.Fatalf("unexpected times: %+v", root)
	}
}

func TestIssueRejectsInvalidRequest(t *testing.T) {
	d, _ := newDownscoper()
	if _, err := d.Issue("", []string{"orders.read"}, time.Hour); !errors.Is(err, impl.ErrInvalidRequest) {
		t.Fatalf("empty subject: want ErrInvalidRequest, got %v", err)
	}
	if _, err := d.Issue("alice", nil, time.Hour); !errors.Is(err, impl.ErrInvalidRequest) {
		t.Fatalf("empty scopes: want ErrInvalidRequest, got %v", err)
	}
	if _, err := d.Issue("alice", []string{"orders.read"}, 0); !errors.Is(err, impl.ErrInvalidRequest) {
		t.Fatalf("zero ttl: want ErrInvalidRequest, got %v", err)
	}
}

func TestExchangeCreatesChild(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "req-1",
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if child.Depth != 1 || child.ParentJTI != root.JTI || child.Subject != "alice" || child.State != "active" {
		t.Fatalf("unexpected child: %+v", child)
	}
	if child.JTI == root.JTI || len(child.JTI) < 7 || child.JTI[:7] != "xt-c-00" {
		t.Fatalf("unexpected child jti %q", child.JTI)
	}
}

func TestExchangePreservesParentScopeOrder(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"users.read", "orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "req-order",
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if len(child.Scopes) != 2 || child.Scopes[0] != "orders.read" || child.Scopes[1] != "users.read" {
		t.Fatalf("want parent order [orders.read users.read], got %v", child.Scopes)
	}
}

func TestExchangeUsesRequestedTTL(t *testing.T) {
	d, clk := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        120 * time.Second,
		RequestKey: "req-ttl",
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if !child.ExpiresAt.Equal(clk.now.Add(120 * time.Second)) {
		t.Fatalf("want expiry %v, got %v", clk.now.Add(120*time.Second), child.ExpiresAt)
	}
}

func TestExchangeIdempotentWithinWindow(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	req := impl.ExchangeRequest{Scopes: []string{"orders.read"}, TTL: 60 * time.Second, RequestKey: "same-key"}
	first, err := d.Exchange(root.JTI, req)
	if err != nil {
		t.Fatalf("first exchange: %v", err)
	}
	second, err := d.Exchange(root.JTI, req)
	if err != nil {
		t.Fatalf("second exchange: %v", err)
	}
	if first.JTI != second.JTI {
		t.Fatalf("want idempotent jti %q, got %q", first.JTI, second.JTI)
	}
	desc := d.Descendants(root.JTI)
	if len(desc) != 1 || desc[0] != first.JTI {
		t.Fatalf("want exactly one child %q, got %v", first.JTI, desc)
	}
}

func TestExchangeDifferentRequestKeyNewToken(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	one, err := d.Exchange(root.JTI, impl.ExchangeRequest{Scopes: []string{"orders.read"}, TTL: 60 * time.Second, RequestKey: "key-a"})
	if err != nil {
		t.Fatalf("exchange a: %v", err)
	}
	two, err := d.Exchange(root.JTI, impl.ExchangeRequest{Scopes: []string{"orders.read"}, TTL: 60 * time.Second, RequestKey: "key-b"})
	if err != nil {
		t.Fatalf("exchange b: %v", err)
	}
	if one.JTI == two.JTI {
		t.Fatalf("want distinct children, both %q", one.JTI)
	}
	desc := d.Descendants(root.JTI)
	if len(desc) != 2 || desc[0] != one.JTI || desc[1] != two.JTI {
		t.Fatalf("want [%q %q], got %v", one.JTI, two.JTI, desc)
	}
}

func TestExchangeAfterWindowNewToken(t *testing.T) {
	d, clk := newDownscoper()
	root := rootToken(t, d)
	req := impl.ExchangeRequest{Scopes: []string{"orders.read"}, TTL: 60 * time.Second, RequestKey: "window-key"}
	first, err := d.Exchange(root.JTI, req)
	if err != nil {
		t.Fatalf("first exchange: %v", err)
	}
	clk.now = clk.now.Add(impl.IdempotencyWindow + time.Second)
	second, err := d.Exchange(root.JTI, req)
	if err != nil {
		t.Fatalf("second exchange: %v", err)
	}
	if first.JTI == second.JTI {
		t.Fatalf("want a fresh child after the window, got %q", second.JTI)
	}
	if desc := d.Descendants(root.JTI); len(desc) != 2 {
		t.Fatalf("want 2 descendants, got %v", desc)
	}
}

func TestExchangeDepthLimit(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	level := root
	for depth := 1; depth <= impl.MaxExchangeDepth; depth++ {
		child, err := d.Exchange(level.JTI, impl.ExchangeRequest{
			Scopes:     level.Scopes,
			TTL:        300 * time.Second,
			RequestKey: "depth-key",
		})
		if err != nil {
			t.Fatalf("exchange to depth %d: %v", depth, err)
		}
		if child.Depth != depth {
			t.Fatalf("want depth %d, got %d", depth, child.Depth)
		}
		level = child
	}
	if _, err := d.Exchange(level.JTI, impl.ExchangeRequest{
		Scopes:     level.Scopes,
		TTL:        60 * time.Second,
		RequestKey: "too-deep",
	}); !errors.Is(err, impl.ErrExchangeDepth) {
		t.Fatalf("want ErrExchangeDepth, got %v", err)
	}
}

func TestVerifyValidChild(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "verify-key",
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	claims, err := d.Verify(child.JTI)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.Subject != "alice" || claims.JTI != child.JTI || claims.Depth != 1 {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if len(claims.Scopes) != 1 || claims.Scopes[0] != "orders.read" {
		t.Fatalf("unexpected scopes: %v", claims.Scopes)
	}
	if !claims.ExpiresAt.Equal(child.ExpiresAt) {
		t.Fatalf("want expiry %v, got %v", child.ExpiresAt, claims.ExpiresAt)
	}
}

func TestVerifyUnknownToken(t *testing.T) {
	d, _ := newDownscoper()
	if _, err := d.Verify("xt-c-9999"); !errors.Is(err, impl.ErrUnknownToken) {
		t.Fatalf("want ErrUnknownToken, got %v", err)
	}
}

func TestVerifyExpiredChild(t *testing.T) {
	d, clk := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "expire-key",
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	clk.now = clk.now.Add(61 * time.Second)
	if _, err := d.Verify(child.JTI); !errors.Is(err, impl.ErrTokenExpired) {
		t.Fatalf("want ErrTokenExpired, got %v", err)
	}
}

func TestRevokeLeafToken(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "revoke-key",
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if got := d.Revoke(child.JTI); got != 0 {
		t.Fatalf("leaf token has no descendants, want 0, got %d", got)
	}
	if _, err := d.Verify(child.JTI); !errors.Is(err, impl.ErrRevoked) {
		t.Fatalf("want ErrRevoked, got %v", err)
	}
	if got := d.Revoke(child.JTI); got != 0 {
		t.Fatalf("second revoke: want 0, got %d", got)
	}
	if claims, err := d.Verify(root.JTI); err != nil || claims.Subject != "alice" {
		t.Fatalf("root must stay valid, got %+v err=%v", claims, err)
	}
}

func TestRevokeConcurrentOnlyOnce(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "concurrent-child",
	})
	if err != nil {
		t.Fatalf("exchange child: %v", err)
	}
	if _, err := d.Exchange(child.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "concurrent-grandchild",
	}); err != nil {
		t.Fatalf("exchange grandchild: %v", err)
	}
	const workers = 4
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n := d.Revoke(child.JTI)
			mu.Lock()
			total += n
			mu.Unlock()
		}()
	}
	wg.Wait()
	if total != 1 {
		t.Fatalf("want one newly revoked descendant across concurrent revokes, got %d", total)
	}
}

func TestRestoreRejectsRevokedRevival(t *testing.T) {
	d, _ := newDownscoper()
	root := rootToken(t, d)
	child, err := d.Exchange(root.JTI, impl.ExchangeRequest{
		Scopes:     []string{"orders.read"},
		TTL:        60 * time.Second,
		RequestKey: "snapshot-key",
	})
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	snap, err := d.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	d.Revoke(child.JTI)
	if _, err := d.Verify(child.JTI); !errors.Is(err, impl.ErrRevoked) {
		t.Fatalf("want ErrRevoked, got %v", err)
	}
	if err := d.Restore(snap); !errors.Is(err, impl.ErrStateRollback) {
		t.Fatalf("want ErrStateRollback, got %v", err)
	}
	if _, err := d.Verify(child.JTI); !errors.Is(err, impl.ErrRevoked) {
		t.Fatalf("revocation lost after failed restore: %v", err)
	}
}
