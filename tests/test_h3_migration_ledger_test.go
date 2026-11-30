package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-03"
)

func newLedger() *impl.Ledger {
	return impl.NewLedger(impl.LedgerConfig{
		MaxInFlight:         8,
		MaxHandles:          32,
		MaxPathPending:      4096,
		MaxCachedPrefix:     256,
		AmplificationFactor: 3,
		HandleTTL:           30 * time.Second,
	})
}

func TestBeginRequestCreatesPendingHandle(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 7, "req-1")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if h == "" {
		t.Fatalf("want non-empty handle")
	}
	if got := l.InFlight(); got != 1 {
		t.Fatalf("want inflight 1, got %d", got)
	}
	if p, ok := l.PathOf(h); !ok || p != impl.PathID("p1") {
		t.Fatalf("want path p1, got %q ok=%v", p, ok)
	}
	if st := l.Stats(); st.InFlight != 1 {
		t.Fatalf("want stats inflight 1, got %d", st.InFlight)
	}
}

func TestBeginRequestRejectsEmptyReqID(t *testing.T) {
	l := newLedger()
	if _, err := l.BeginRequest(impl.PathID("p1"), 7, ""); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestBeginRequestEnforcesInFlightLimit(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{
		MaxInFlight:         2,
		MaxHandles:          8,
		MaxPathPending:      4096,
		MaxCachedPrefix:     64,
		AmplificationFactor: 3,
		HandleTTL:           time.Minute,
	})
	if _, err := l.BeginRequest(impl.PathID("p1"), 1, "a"); err != nil {
		t.Fatalf("first begin: %v", err)
	}
	if _, err := l.BeginRequest(impl.PathID("p1"), 2, "b"); err != nil {
		t.Fatalf("second begin: %v", err)
	}
	if _, err := l.BeginRequest(impl.PathID("p1"), 3, "c"); !errors.Is(err, impl.ErrLimitExceeded) {
		t.Fatalf("want ErrLimitExceeded, got %v", err)
	}
}

func TestNoteResponseCachesPrefix(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 9, "req-2")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.NoteResponse(h, 100); err != nil {
		t.Fatalf("note 100: %v", err)
	}
	if err := l.NoteResponse(h, 100); err != nil {
		t.Fatalf("note 100 again: %v", err)
	}
	if got := len(l.CachedPrefix(h)); got != 200 {
		t.Fatalf("want cached 200 bytes, got %d", got)
	}
}

func TestNoteResponseRejectsNegative(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 10, "req-neg")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.NoteResponse(h, -1); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestCompleteThenResumeCompleted(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 11, "req-3")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.Complete(h); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if err := l.Complete(h); err != nil {
		t.Fatalf("second complete should be idempotent: %v", err)
	}
	got, st, err := l.Resume(11, "req-3")
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if st != impl.ResumeCompleted {
		t.Fatalf("want ResumeCompleted, got %d", st)
	}
	if got != h {
		t.Fatalf("want handle %q, got %q", h, got)
	}
}

func TestNoteResponseAfterCompleteFails(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 12, "req-4")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.Complete(h); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if err := l.NoteResponse(h, 10); !errors.Is(err, impl.ErrCompleted) {
		t.Fatalf("want ErrCompleted, got %v", err)
	}
}

func TestResumeUnknownReturnsErrNotFound(t *testing.T) {
	l := newLedger()
	if _, _, err := l.Resume(404, "missing"); !errors.Is(err, impl.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestAmplificationAllowanceTriplesReceived(t *testing.T) {
	l := newLedger()
	if err := l.NotePathReceived(impl.PathID("p2"), 1200); err != nil {
		t.Fatalf("note received: %v", err)
	}
	if got := l.AmplificationAllowance(impl.PathID("p2")); got != 3600 {
		t.Fatalf("want allowance 3600, got %d", got)
	}
}

func TestNoteResponseBlockedBeyondAllowance(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 21, "req-5")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.NotePathReceived(impl.PathID("p5"), 1200); err != nil {
		t.Fatalf("note received: %v", err)
	}
	if err := l.BindPath(h, impl.PathID("p5"), false, time.Unix(1000, 0)); err != nil {
		t.Fatalf("bind unvalidated path: %v", err)
	}
	if err := l.NoteResponse(h, 3600); err != nil {
		t.Fatalf("3600 bytes should fit: %v", err)
	}
	if err := l.NoteResponse(h, 1); !errors.Is(err, impl.ErrWouldBlock) {
		t.Fatalf("want ErrWouldBlock, got %v", err)
	}
}

func TestNotePathReceivedRejectsNegative(t *testing.T) {
	l := newLedger()
	if err := l.NotePathReceived(impl.PathID("p6"), -5); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestBindPathValidatedUpdatesBinding(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 31, "req-6")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.BindPath(h, impl.PathID("p9"), true, time.Unix(2000, 0)); err != nil {
		t.Fatalf("bind validated path: %v", err)
	}
	if p, ok := l.PathOf(h); !ok || p != impl.PathID("p9") {
		t.Fatalf("want path p9, got %q ok=%v", p, ok)
	}
	if err := l.NoteResponse(h, 100000); err != nil {
		t.Fatalf("validated path must not block sends: %v", err)
	}
}

func TestSweepEvictsIdlePending(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p1"), 41, "req-7")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if n := l.Sweep(time.Now().Add(2 * time.Hour)); n != 1 {
		t.Fatalf("want 1 evicted, got %d", n)
	}
	if _, _, err := l.Resume(41, "req-7"); !errors.Is(err, impl.ErrNotFound) {
		t.Fatalf("want ErrNotFound after sweep, got %v", err)
	}
	if h == "" {
		t.Fatalf("handle must not be empty")
	}
}

func TestSnapshotRestoreKeepsPending(t *testing.T) {
	l := newLedger()
	h, err := l.BeginRequest(impl.PathID("p3"), 55, "req-8")
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.NoteResponse(h, 64); err != nil {
		t.Fatalf("note 64: %v", err)
	}
	data, err := l.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatalf("want non-empty snapshot")
	}
	l2 := newLedger()
	if err := l2.Restore(data); err != nil {
		t.Fatalf("restore: %v", err)
	}
	got, st, err := l2.Resume(55, "req-8")
	if err != nil {
		t.Fatalf("resume after restore: %v", err)
	}
	if st != impl.ResumePending {
		t.Fatalf("want ResumePending, got %d", st)
	}
	if p, ok := l2.PathOf(got); !ok || p != impl.PathID("p3") {
		t.Fatalf("want path p3, got %q ok=%v", p, ok)
	}
	if n := len(l2.CachedPrefix(got)); n != 64 {
		t.Fatalf("want 64 cached bytes, got %d", n)
	}
}

func TestConcurrentBeginDistinctReqIDs(t *testing.T) {
	l := impl.NewLedger(impl.LedgerConfig{
		MaxInFlight:         64,
		MaxHandles:          128,
		MaxPathPending:      1 << 20,
		MaxCachedPrefix:     64,
		AmplificationFactor: 3,
		HandleTTL:           time.Minute,
	})
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := l.BeginRequest(impl.PathID("p1"), uint64(i+1), fmt.Sprintf("r-%d", i))
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent begin: %v", err)
	}
	if got := l.InFlight(); got != 16 {
		t.Fatalf("want inflight 16, got %d", got)
	}
}
