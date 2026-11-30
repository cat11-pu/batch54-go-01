package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-13"
)

var ledgerBase = time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)

func TestClassifyPermanentCodes(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{})
	for _, code := range []string{"5.2.2", "5.3.0", "5.4.0"} {
		got, err := l.Classify(code)
		if err != nil {
			t.Fatalf("Classify(%q) error: %v", code, err)
		}
		if got != impl.ClassPermanent {
			t.Fatalf("Classify(%q) = %v, want ClassPermanent", code, got)
		}
	}
}

func TestClassifyTemporaryCodes(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{})
	for _, code := range []string{"4.2.2", "4.4.1", "4.7.0"} {
		got, err := l.Classify(code)
		if err != nil {
			t.Fatalf("Classify(%q) error: %v", code, err)
		}
		if got != impl.ClassTemporary {
			t.Fatalf("Classify(%q) = %v, want ClassTemporary", code, got)
		}
	}
}

func TestClassifySuccessCodes(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{})
	got, err := l.Classify("2.0.0")
	if err != nil {
		t.Fatalf("Classify(2.0.0) error: %v", err)
	}
	if got != impl.ClassSuccess {
		t.Fatalf("Classify(2.0.0) = %v, want ClassSuccess", got)
	}
}

func TestClassifyRejectsMalformedCodes(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{})
	for _, code := range []string{"", "5.1", "5.1.1.1", "9.1.1", "5.x.1"} {
		if _, err := l.Classify(code); !errors.Is(err, impl.ErrBadDsnCode) {
			t.Fatalf("Classify(%q) error = %v, want ErrBadDsnCode", code, err)
		}
	}
}

func TestRecordRejectsEmptyRecipient(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{BaseBackoff: time.Minute})
	_, err := l.Record(impl.DsnReport{Domain: "example.com", StatusCode: "4.4.1"}, ledgerBase)
	if !errors.Is(err, impl.ErrInvalidRcpt) {
		t.Fatalf("Record error = %v, want ErrInvalidRcpt", err)
	}
	if st := l.Stats(); st.Total != 0 {
		t.Fatalf("Total = %d, want 0 after rejected report", st.Total)
	}
}

func TestRecordTemporarySchedulesBackoff(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{BaseBackoff: time.Minute, MaxBackoff: 10 * time.Minute, MaxAttempts: 5})
	if _, ok := l.NextAttempt("a@example.com", ledgerBase); ok {
		t.Fatalf("NextAttempt before any failure returned ok=true")
	}
	rec, err := l.Record(impl.DsnReport{Recipient: "a@example.com", Domain: "example.com", StatusCode: "4.4.1"}, ledgerBase)
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if rec.Class != impl.ClassTemporary {
		t.Fatalf("Class = %v, want ClassTemporary", rec.Class)
	}
	if rec.Attempt != 1 {
		t.Fatalf("Attempt = %d, want 1", rec.Attempt)
	}
	at, ok := l.NextAttempt("a@example.com", ledgerBase)
	if !ok {
		t.Fatalf("NextAttempt after failure returned ok=false")
	}
	if want := ledgerBase.Add(time.Minute); !at.Equal(want) {
		t.Fatalf("NextAttempt = %v, want %v", at, want)
	}
	if rc := l.RetryCount("a@example.com"); rc != 1 {
		t.Fatalf("RetryCount = %d, want 1", rc)
	}
}

func TestRecordTemporaryDoublesBackoff(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{BaseBackoff: time.Minute, MaxBackoff: 10 * time.Minute, MaxAttempts: 5})
	if _, err := l.Record(impl.DsnReport{Recipient: "a@example.com", Domain: "example.com", StatusCode: "4.4.1"}, ledgerBase); err != nil {
		t.Fatalf("first Record: %v", err)
	}
	second := ledgerBase.Add(10 * time.Second)
	rec, err := l.Record(impl.DsnReport{Recipient: "a@example.com", Domain: "example.com", StatusCode: "4.4.1"}, second)
	if err != nil {
		t.Fatalf("second Record: %v", err)
	}
	if rec.Attempt != 2 {
		t.Fatalf("Attempt = %d, want 2", rec.Attempt)
	}
	at, ok := l.NextAttempt("a@example.com", second)
	if !ok {
		t.Fatalf("NextAttempt returned ok=false")
	}
	if want := second.Add(2 * time.Minute); !at.Equal(want) {
		t.Fatalf("NextAttempt = %v, want %v", at, want)
	}
}

func TestRecordBackoffCappedAtMax(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{BaseBackoff: time.Minute, MaxBackoff: 3 * time.Minute, MaxAttempts: 10})
	var last impl.BounceRecord
	for i := 0; i < 4; i++ {
		rec, err := l.Record(impl.DsnReport{Recipient: "a@example.com", Domain: "example.com", StatusCode: "4.2.2"}, ledgerBase)
		if err != nil {
			t.Fatalf("Record #%d: %v", i+1, err)
		}
		last = rec
	}
	if last.Attempt != 4 {
		t.Fatalf("Attempt = %d, want 4", last.Attempt)
	}
	at, ok := l.NextAttempt("a@example.com", ledgerBase)
	if !ok {
		t.Fatalf("NextAttempt returned ok=false")
	}
	if want := ledgerBase.Add(3 * time.Minute); !at.Equal(want) {
		t.Fatalf("NextAttempt = %v, want capped %v", at, want)
	}
}

func TestRecordEscalatesAfterRetryBudget(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{BaseBackoff: time.Minute, MaxBackoff: 10 * time.Minute, MaxAttempts: 2, SuppressLimit: 8, SuppressTTL: time.Hour})
	if _, err := l.Record(impl.DsnReport{Recipient: "a@example.com", Domain: "example.com", StatusCode: "4.4.1"}, ledgerBase); err != nil {
		t.Fatalf("first Record: %v", err)
	}
	rec, err := l.Record(impl.DsnReport{Recipient: "a@example.com", Domain: "example.com", StatusCode: "4.4.1"}, ledgerBase.Add(time.Second))
	if err != nil {
		t.Fatalf("second Record: %v", err)
	}
	if rec.Attempt != 2 {
		t.Fatalf("Attempt = %d, want 2", rec.Attempt)
	}
	if !rec.Suppressed {
		t.Fatalf("Suppressed = false, want true after retry budget exhausted")
	}
	if rec.Class != impl.ClassPermanent {
		t.Fatalf("Class = %v, want ClassPermanent after escalation", rec.Class)
	}
	if !l.IsSuppressed("a@example.com") {
		t.Fatalf("IsSuppressed = false, want true")
	}
}

func TestRecordPermanentUpdatesStats(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{BaseBackoff: time.Minute, MaxBackoff: time.Minute, MaxAttempts: 3})
	rec, err := l.Record(impl.DsnReport{Recipient: "b@example.com", Domain: "example.com", StatusCode: "5.3.0"}, ledgerBase)
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if rec.Class != impl.ClassPermanent {
		t.Fatalf("Class = %v, want ClassPermanent", rec.Class)
	}
	st := l.Stats()
	if st.Total != 1 || st.Permanent != 1 || st.Temporary != 0 {
		t.Fatalf("Stats = %+v, want Total 1 Permanent 1 Temporary 0", st)
	}
}

func TestSuppressIsIdempotent(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{SuppressLimit: 4, SuppressTTL: time.Hour})
	if err := l.Suppress("x@example.com", "manual"); err != nil {
		t.Fatalf("first Suppress: %v", err)
	}
	if err := l.Suppress("x@example.com", "manual"); err != nil {
		t.Fatalf("second Suppress: %v", err)
	}
	if !l.IsSuppressed("x@example.com") {
		t.Fatalf("IsSuppressed = false, want true")
	}
	if n := l.Stats().Suppressed; n != 1 {
		t.Fatalf("Suppressed count = %d, want 1", n)
	}
}

func TestSuppressEvictsLeastRecentlyUsed(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{SuppressLimit: 2, SuppressTTL: time.Hour})
	if err := l.Suppress("a@example.com", "manual"); err != nil {
		t.Fatalf("Suppress a: %v", err)
	}
	if err := l.Suppress("b@example.com", "manual"); err != nil {
		t.Fatalf("Suppress b: %v", err)
	}
	if !l.IsSuppressed("a@example.com") {
		t.Fatalf("IsSuppressed(a) = false, want true")
	}
	if err := l.Suppress("c@example.com", "manual"); err != nil {
		t.Fatalf("Suppress c: %v", err)
	}
	if n := l.Stats().Suppressed; n != 2 {
		t.Fatalf("Suppressed count = %d, want 2", n)
	}
	if !l.IsSuppressed("c@example.com") {
		t.Fatalf("IsSuppressed(c) = false, want true")
	}
	if !l.IsSuppressed("a@example.com") {
		t.Fatalf("IsSuppressed(a) = false, want true after recent hit")
	}
	if l.IsSuppressed("b@example.com") {
		t.Fatalf("IsSuppressed(b) = true, want evicted")
	}
}

func TestUnsuppressRemovesEntry(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{SuppressLimit: 4, SuppressTTL: time.Hour})
	if err := l.Suppress("x@example.com", "manual"); err != nil {
		t.Fatalf("Suppress: %v", err)
	}
	if !l.Unsuppress("x@example.com") {
		t.Fatalf("Unsuppress = false, want true")
	}
	if l.IsSuppressed("x@example.com") {
		t.Fatalf("IsSuppressed = true, want false after removal")
	}
	if l.Unsuppress("x@example.com") {
		t.Fatalf("second Unsuppress = true, want false")
	}
	if n := l.Stats().Suppressed; n != 0 {
		t.Fatalf("Suppressed count = %d, want 0", n)
	}
}

func TestSweepExpiresSuppression(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{SuppressLimit: 4, SuppressTTL: 10 * time.Minute})
	if err := l.Suppress("a@example.com", "manual"); err != nil {
		t.Fatalf("Suppress a: %v", err)
	}
	if err := l.Suppress("b@example.com", "manual"); err != nil {
		t.Fatalf("Suppress b: %v", err)
	}
	if n := l.Sweep(time.Now().Add(11 * time.Minute)); n != 2 {
		t.Fatalf("Sweep = %d, want 2", n)
	}
	if n := l.Stats().Suppressed; n != 0 {
		t.Fatalf("Suppressed count = %d, want 0 after sweep", n)
	}
	if l.IsSuppressed("a@example.com") {
		t.Fatalf("IsSuppressed(a) = true, want false after sweep")
	}
}

func TestConcurrentTemporaryRecords(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{BaseBackoff: time.Minute, MaxBackoff: 5 * time.Minute, MaxAttempts: 100, SuppressLimit: 50, SuppressTTL: time.Hour})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = l.Record(impl.DsnReport{
				Recipient:  fmt.Sprintf("u%d@example.com", i),
				Domain:     "example.com",
				StatusCode: "4.2.2",
			}, ledgerBase)
		}(i)
	}
	wg.Wait()
	st := l.Stats()
	if st.Temporary != 20 {
		t.Fatalf("Temporary = %d, want 20", st.Temporary)
	}
	if st.Domains != 1 {
		t.Fatalf("Domains = %d, want 1", st.Domains)
	}
}
