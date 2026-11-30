package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-06"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func mustBegin(t *testing.T, l *impl.BindRetryLedger, connID, dn string) impl.BindAttempt {
	t.Helper()
	att, err := l.Begin(connID, dn, []byte("s3cret"))
	if err != nil {
		t.Fatalf("Begin(%q, %q): %v", connID, dn, err)
	}
	return att
}

func TestBeginCreatesNewAttemptWithBudget(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc,dc=corp")
	if att.ID == "" {
		t.Fatalf("Begin returned empty attempt ID")
	}
	if att.State != impl.BindStateNew {
		t.Fatalf("state = %q, want %q", att.State, impl.BindStateNew)
	}
	if att.RetryRemaining != 4 {
		t.Fatalf("retry remaining = %d, want 4", att.RetryRemaining)
	}
	if att.ConnID != "conn-1" || att.DN != "cn=svc,dc=corp" {
		t.Fatalf("attempt bound to %q/%q", att.ConnID, att.DN)
	}
	if got := l.Attempts(); got != 1 {
		t.Fatalf("Attempts() = %d, want 1", got)
	}
}

func TestBeginRejectsEmptyDN(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	if _, err := l.Begin("conn-1", "", []byte("s3cret")); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("empty DN: got %v, want ErrInvalidInput", err)
	}
	if _, err := l.Begin("", "cn=svc", []byte("s3cret")); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("empty connID: got %v, want ErrInvalidInput", err)
	}
}

func TestClassifyRetryableCodes(t *testing.T) {
	l := impl.NewBindRetryLedger(newFakeClock().Now)
	for _, code := range []int{3, 51, 52} {
		if got := l.Classify(code); got != impl.RetryClassRetryable {
			t.Fatalf("Classify(%d) = %q, want %q", code, got, impl.RetryClassRetryable)
		}
	}
}

func TestClassifyReferralCode(t *testing.T) {
	l := impl.NewBindRetryLedger(newFakeClock().Now)
	if got := l.Classify(10); got != impl.RetryClassReferral {
		t.Fatalf("Classify(10) = %q, want %q", got, impl.RetryClassReferral)
	}
}

func TestClassifyUnknownCodeIsTerminal(t *testing.T) {
	l := impl.NewBindRetryLedger(newFakeClock().Now)
	if got := l.Classify(80); got != impl.RetryClassTerminal {
		t.Fatalf("Classify(80) = %q, want %q", got, impl.RetryClassTerminal)
	}
}

func TestRecordRetryableSchedulesBackoff(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc")
	t0 := c.Now()
	got, err := l.Record(att.ID, 51)
	if err != nil {
		t.Fatalf("Record(51): %v", err)
	}
	if got.State != impl.BindStateRetryScheduled {
		t.Fatalf("state = %q, want %q", got.State, impl.BindStateRetryScheduled)
	}
	if got.RetryRemaining != 3 {
		t.Fatalf("retry remaining = %d, want 3", got.RetryRemaining)
	}
	if want := t0.Add(100 * time.Millisecond); !got.NextRetryAt.Equal(want) {
		t.Fatalf("next retry at %v, want %v", got.NextRetryAt, want)
	}
	c.Advance(100 * time.Millisecond)
	if _, err := l.Next(att.ID); err != nil {
		t.Fatalf("Next after first backoff: %v", err)
	}
	got2, err := l.Record(att.ID, 52)
	if err != nil {
		t.Fatalf("Record(52): %v", err)
	}
	if want := t0.Add(300 * time.Millisecond); !got2.NextRetryAt.Equal(want) {
		t.Fatalf("second next retry at %v, want %v", got2.NextRetryAt, want)
	}
	if got2.RetryRemaining != 2 {
		t.Fatalf("retry remaining = %d, want 2", got2.RetryRemaining)
	}
}

func TestNextRejectsBeforeBackoffElapsed(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc")
	if _, err := l.Record(att.ID, 51); err != nil {
		t.Fatalf("Record(51): %v", err)
	}
	if _, err := l.Next(att.ID); !errors.Is(err, impl.ErrBackoffPending) {
		t.Fatalf("early Next: got %v, want ErrBackoffPending", err)
	}
	c.Advance(100 * time.Millisecond)
	if _, err := l.Next(att.ID); err != nil {
		t.Fatalf("Next at deadline: %v", err)
	}
}

func TestNextRejectsUnscheduledAttempt(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc")
	if _, err := l.Next(att.ID); !errors.Is(err, impl.ErrNotScheduled) {
		t.Fatalf("Next on new attempt: got %v, want ErrNotScheduled", err)
	}
}

func TestRecordExhaustsRetryBudget(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc")
	for i := 1; i <= 4; i++ {
		got, err := l.Record(att.ID, 51)
		if err != nil {
			t.Fatalf("Record #%d: %v", i, err)
		}
		if got.RetryRemaining != 4-i {
			t.Fatalf("after retry #%d remaining = %d, want %d", i, got.RetryRemaining, 4-i)
		}
		c.Advance(2 * time.Second)
		if _, err := l.Next(att.ID); err != nil {
			t.Fatalf("Next #%d: %v", i, err)
		}
	}
	if _, err := l.Record(att.ID, 3); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("over-budget Record: got %v, want ErrBudgetExhausted", err)
	}
	st, err := l.State(att.ID)
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if st != impl.BindStateFailedTerminal {
		t.Fatalf("state = %q, want %q", st, impl.BindStateFailedTerminal)
	}
	rem, err := l.RetryRemaining(att.ID)
	if err != nil {
		t.Fatalf("RetryRemaining: %v", err)
	}
	if rem != 0 {
		t.Fatalf("remaining = %d, want 0", rem)
	}
}

func TestMarkBoundMovesToBoundState(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc,dc=corp")
	if err := l.MarkBound(att.ID, "conn-1"); err != nil {
		t.Fatalf("MarkBound: %v", err)
	}
	st, err := l.State(att.ID)
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	if st != impl.BindStateBound {
		t.Fatalf("state = %q, want %q", st, impl.BindStateBound)
	}
	if err := l.Reuse("conn-1", "cn=svc,dc=corp"); err != nil {
		t.Fatalf("Reuse right after bind: %v", err)
	}
}

func TestMarkBoundRejectsConnectionMismatch(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc,dc=corp")
	if err := l.MarkBound(att.ID, "conn-2"); !errors.Is(err, impl.ErrConnMismatch) {
		t.Fatalf("MarkBound with other conn: got %v, want ErrConnMismatch", err)
	}
}

func TestReuseRequiresRebindForDifferentDN(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc,dc=corp")
	if err := l.MarkBound(att.ID, "conn-1"); err != nil {
		t.Fatalf("MarkBound: %v", err)
	}
	if err := l.Reuse("conn-1", "cn=other,dc=corp"); !errors.Is(err, impl.ErrRebindRequired) {
		t.Fatalf("Reuse with other DN: got %v, want ErrRebindRequired", err)
	}
	if err := l.Reuse("conn-9", "cn=svc,dc=corp"); !errors.Is(err, impl.ErrConnNotFound) {
		t.Fatalf("Reuse unknown conn: got %v, want ErrConnNotFound", err)
	}
}

func TestSnapshotRestorePreservesRetryBudget(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc,dc=corp")
	if _, err := l.Record(att.ID, 51); err != nil {
		t.Fatalf("Record(51): %v", err)
	}
	c.Advance(100 * time.Millisecond)
	if _, err := l.Next(att.ID); err != nil {
		t.Fatalf("Next: %v", err)
	}
	if _, err := l.Record(att.ID, 52); err != nil {
		t.Fatalf("Record(52): %v", err)
	}
	state, err := l.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored := impl.NewBindRetryLedger(c.Now)
	if err := restored.Restore(state); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.Attempts(); got != 1 {
		t.Fatalf("restored attempts = %d, want 1", got)
	}
	rem, err := restored.RetryRemaining(att.ID)
	if err != nil {
		t.Fatalf("RetryRemaining after restore: %v", err)
	}
	if rem != 2 {
		t.Fatalf("restored remaining = %d, want 2", rem)
	}
	st, err := restored.State(att.ID)
	if err != nil {
		t.Fatalf("State after restore: %v", err)
	}
	if st != impl.BindStateRetryScheduled {
		t.Fatalf("restored state = %q, want %q", st, impl.BindStateRetryScheduled)
	}
}

func TestFollowReferralAllowsThreeDistinctHops(t *testing.T) {
	c := newFakeClock()
	l := impl.NewBindRetryLedger(c.Now)
	att := mustBegin(t, l, "conn-1", "cn=svc,dc=corp")
	if _, err := l.Record(att.ID, 10); err != nil {
		t.Fatalf("Record(10): %v", err)
	}
	for i, url := range []string{"ldap://dc-b", "ldap://dc-c", "ldap://dc-d"} {
		got, err := l.FollowReferral(att.ID, url)
		if err != nil {
			t.Fatalf("FollowReferral(%q): %v", url, err)
		}
		if got.ReferralHops != i+1 {
			t.Fatalf("after %q hops = %d, want %d", url, got.ReferralHops, i+1)
		}
	}
	if _, err := l.FollowReferral(att.ID, "ldap://dc-e"); !errors.Is(err, impl.ErrReferralBudgetExceeded) {
		t.Fatalf("fourth referral: got %v, want ErrReferralBudgetExceeded", err)
	}
}

func TestNextRejectsUnknownAttempt(t *testing.T) {
	l := impl.NewBindRetryLedger(newFakeClock().Now)
	if _, err := l.Next("attempt-missing"); !errors.Is(err, impl.ErrAttemptNotFound) {
		t.Fatalf("Next unknown: got %v, want ErrAttemptNotFound", err)
	}
}
