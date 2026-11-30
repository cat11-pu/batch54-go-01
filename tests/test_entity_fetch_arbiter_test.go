package task

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	impl "gsb/batch54-go-safety-b-09"
)

func newTestArbiter(t *testing.T) *impl.Arbiter {
	t.Helper()
	a := impl.NewArbiter(impl.ArbiterConfig{})
	if err := a.AllowHost("cdn.example", []string{"/dtd/"}); err != nil {
		t.Fatalf("allow host: %v", err)
	}
	return a
}

func TestRequestAllowedHostCountsFetch(t *testing.T) {
	a := newTestArbiter(t)
	if err := a.SetBudget("doc1", 4, 8192); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	f, err := a.Request("doc1", "https://cdn.example/dtd/core.dtd", impl.EntityExternal)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if !f.Allowed {
		t.Fatalf("allowed = false, reason = %q", f.Reason)
	}
	if f.Host != "cdn.example" || f.Path != "/dtd/core.dtd" || f.DocID != "doc1" {
		t.Fatalf("fetch = %+v", f)
	}
	rep := a.Report("doc1")
	if rep.Fetches != 1 || rep.Blocked != 0 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestRequestWithoutBudgetBlocked(t *testing.T) {
	a := newTestArbiter(t)
	f, err := a.Request("doc1", "https://cdn.example/dtd/core.dtd", impl.EntityExternal)
	if err != nil {
		t.Fatalf("blocked request must not error: %v", err)
	}
	if f.Allowed {
		t.Fatalf("fetch must be blocked without a budget")
	}
	if f.Reason != "budget" {
		t.Fatalf("reason = %q, want budget", f.Reason)
	}
	if rep := a.Report("doc1"); rep.Fetches != 0 {
		t.Fatalf("fetches = %d, want 0", rep.Fetches)
	}
}

func TestPathPrefixBlockedKeepsBudget(t *testing.T) {
	a := newTestArbiter(t)
	if err := a.SetBudget("doc1", 1, 8192); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	f, err := a.Request("doc1", "https://cdn.example/other/x.dtd", impl.EntityExternal)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if f.Allowed {
		t.Fatalf("path outside the prefix must be blocked")
	}
	if f.Reason != "path" {
		t.Fatalf("reason = %q, want path", f.Reason)
	}
	if rep := a.Report("doc1"); rep.Fetches != 0 {
		t.Fatalf("blocked request consumed the budget")
	}
	f, err = a.Request("doc1", "https://cdn.example/dtd/a.dtd", impl.EntityExternal)
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	if !f.Allowed {
		t.Fatalf("budget must stay usable, reason = %q", f.Reason)
	}
	rep := a.Report("doc1")
	if rep.Fetches != 1 || rep.Blocked != 1 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestBudgetExhaustionBlocks(t *testing.T) {
	a := newTestArbiter(t)
	if err := a.SetBudget("doc1", 1, 8192); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	first, err := a.Request("doc1", "https://cdn.example/dtd/one.dtd", impl.EntityExternal)
	if err != nil || !first.Allowed {
		t.Fatalf("first fetch: %+v err=%v", first, err)
	}
	second, err := a.Request("doc1", "https://cdn.example/dtd/two.dtd", impl.EntityExternal)
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	if second.Allowed || second.Reason != "budget" {
		t.Fatalf("second fetch = %+v", second)
	}
	rep := a.Report("doc1")
	if rep.Fetches != 1 || rep.Blocked != 1 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestSetBudgetRejectsAboveLimit(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	if err := a.SetBudget("doc1", 5, 8192); !errors.Is(err, impl.ErrBudgetTooHigh) {
		t.Fatalf("5 fetches: want ErrBudgetTooHigh, got %v", err)
	}
	if err := a.SetBudget("doc1", 4, 8193); !errors.Is(err, impl.ErrBudgetTooHigh) {
		t.Fatalf("8193 bytes: want ErrBudgetTooHigh, got %v", err)
	}
}

func TestSetBudgetAcceptsExactLimits(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	if err := a.SetBudget("doc1", 4, 8192); err != nil {
		t.Fatalf("exact limits must be accepted: %v", err)
	}
	if err := a.SetBudget("doc2", 0, 0); err != nil {
		t.Fatalf("closed budget must be accepted: %v", err)
	}
	fetches, bytes, ok := a.Budget("doc1")
	if !ok || fetches != 4 || bytes != 8192 {
		t.Fatalf("budget = %d/%d ok=%v", fetches, bytes, ok)
	}
}

func TestRecordBytesEnforcesByteBudget(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	if err := a.SetBudget("doc1", 4, 1000); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	if err := a.RecordBytes("doc1", 600); err != nil {
		t.Fatalf("record 600: %v", err)
	}
	if err := a.RecordBytes("doc1", 500); !errors.Is(err, impl.ErrBudgetExceeded) {
		t.Fatalf("want ErrBudgetExceeded, got %v", err)
	}
	if rep := a.Report("doc1"); rep.Bytes != 600 {
		t.Fatalf("bytes = %d, want 600", rep.Bytes)
	}
}

func TestRecordBytesRejectsNegative(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	if err := a.SetBudget("doc1", 4, 1000); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	if err := a.RecordBytes("doc1", -1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("want ErrInvalidArgument, got %v", err)
	}
}

func TestRecordOOBDedupesHosts(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	a.RecordOOB("doc1", impl.OOBAttempt{Host: "evil-a.example", Protocol: "dns"})
	a.RecordOOB("doc1", impl.OOBAttempt{Host: "evil-a.example", Protocol: "http"})
	a.RecordOOB("doc1", impl.OOBAttempt{Host: "evil-b.example", Protocol: "dns"})
	rep := a.Report("doc1")
	if rep.OOBAttempts != 3 {
		t.Fatalf("oob attempts = %d, want 3", rep.OOBAttempts)
	}
	if len(rep.OOBHosts) != 2 {
		t.Fatalf("oob hosts = %v, want 2 distinct", rep.OOBHosts)
	}
	for i, h := range rep.OOBHosts {
		if h == "" {
			t.Fatalf("oob host[%d] is empty", i)
		}
	}
	if rep.OOBHosts[0] == rep.OOBHosts[1] {
		t.Fatalf("oob hosts must be distinct")
	}
}

func TestAllowHostRejectsInvalidHostname(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	for _, host := range []string{"", "cdn.example/dtd", " cdn.example"} {
		if err := a.AllowHost(host, nil); !errors.Is(err, impl.ErrInvalidHost) {
			t.Fatalf("AllowHost(%q): want ErrInvalidHost, got %v", host, err)
		}
	}
}

func TestAllowHostAcceptsMultiplePaths(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	if err := a.AllowHost("cdn.example", []string{"/a/"}); err != nil {
		t.Fatalf("allow /a/: %v", err)
	}
	if err := a.AllowHost("cdn.example", []string{"/b/"}); err != nil {
		t.Fatalf("allow /b/: %v", err)
	}
	if err := a.SetBudget("doc1", 4, 8192); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	for _, sysID := range []string{"https://cdn.example/a/one.dtd", "https://cdn.example/b/two.dtd"} {
		f, err := a.Request("doc1", sysID, impl.EntityExternal)
		if err != nil || !f.Allowed {
			t.Fatalf("request %s: %+v err=%v", sysID, f, err)
		}
	}
	f, err := a.Request("doc1", "https://cdn.example/c/three.dtd", impl.EntityExternal)
	if err != nil {
		t.Fatalf("request /c/: %v", err)
	}
	if f.Allowed || f.Reason != "path" {
		t.Fatalf("unlisted path = %+v", f)
	}
}

func TestResetDocumentClearsCounters(t *testing.T) {
	a := newTestArbiter(t)
	if err := a.SetBudget("doc1", 1, 8192); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	f, err := a.Request("doc1", "https://cdn.example/dtd/a.dtd", impl.EntityExternal)
	if err != nil || !f.Allowed {
		t.Fatalf("first fetch: %+v err=%v", f, err)
	}
	a.RecordOOB("doc1", impl.OOBAttempt{Host: "evil.example", Protocol: "dns"})
	if err := a.ResetDocument("doc1"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	rep := a.Report("doc1")
	if rep.Fetches != 0 || rep.Blocked != 0 || rep.OOBAttempts != 0 || len(rep.OOBHosts) != 0 {
		t.Fatalf("report after reset = %+v", rep)
	}
	blocked, err := a.Request("doc1", "https://cdn.example/dtd/a.dtd", impl.EntityExternal)
	if err != nil {
		t.Fatalf("request after reset: %v", err)
	}
	if blocked.Allowed || blocked.Reason != "budget" {
		t.Fatalf("reset must clear the budget: %+v", blocked)
	}
}

func TestRequestRejectsUnknownKind(t *testing.T) {
	a := newTestArbiter(t)
	if err := a.SetBudget("doc1", 4, 8192); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	if _, err := a.Request("doc1", "https://cdn.example/dtd/a.dtd", impl.EntityKind(99)); !errors.Is(err, impl.ErrInvalidKind) {
		t.Fatalf("want ErrInvalidKind, got %v", err)
	}
}

func TestReportCarriesDocumentID(t *testing.T) {
	a := impl.NewArbiter(impl.ArbiterConfig{})
	if err := a.SetBudget("doc2", 2, 100); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	rep := a.Report("doc2")
	if rep.DocID != "doc2" {
		t.Fatalf("doc id = %q, want doc2", rep.DocID)
	}
	if rep.Fetches != 0 || rep.Bytes != 0 || rep.Blocked != 0 || rep.OOBAttempts != 0 {
		t.Fatalf("fresh report = %+v", rep)
	}
}

func TestConcurrentRequestsRespectBudget(t *testing.T) {
	a := newTestArbiter(t)
	if err := a.SetBudget("doc1", 2, 8192); err != nil {
		t.Fatalf("set budget: %v", err)
	}
	const goroutines = 8
	var allowed atomic.Int64
	var wg sync.WaitGroup
	errs := make(chan error, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f, err := a.Request("doc1", "https://cdn.example/dtd/shared.dtd", impl.EntityExternal)
			if err != nil {
				errs <- err
				return
			}
			if f.Allowed {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent request: %v", err)
	}
	if got := allowed.Load(); got != 2 {
		t.Fatalf("allowed = %d, want 2", got)
	}
	rep := a.Report("doc1")
	if rep.Fetches != 2 || rep.Blocked != goroutines-2 {
		t.Fatalf("report = %+v", rep)
	}
}
