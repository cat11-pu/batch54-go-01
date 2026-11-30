package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-01"
)

func testConfig() impl.GateConfig {
	return impl.GateConfig{
		QuotaBytes:        1000,
		TombstoneTTL:      10 * time.Second,
		MaxTombstones:     8,
		MaxPendingPerAddr: 8,
		BufferLimit:       8,
	}
}

func TestIssueTicketRejectsEmptyAddr(t *testing.T) {
	g := impl.NewGate(testConfig())
	if _, err := g.IssueTicket("", time.Unix(1700000000, 0)); !errors.Is(err, impl.ErrInvalidAddr) {
		t.Fatalf("want ErrInvalidAddr, got %v", err)
	}
}

func TestIssueTicketInitializesQuotaAndID(t *testing.T) {
	cfg := testConfig()
	g := impl.NewGate(cfg)
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if tk.ID == "" {
		t.Fatalf("ticket id must not be empty")
	}
	if tk.ClientAddr != "10.0.0.5" {
		t.Fatalf("client addr want 10.0.0.5, got %q", tk.ClientAddr)
	}
	if tk.Quota != cfg.QuotaBytes {
		t.Fatalf("quota want %d, got %d", cfg.QuotaBytes, tk.Quota)
	}
	if tk.IsZero() {
		t.Fatalf("issued ticket must not be a zero value")
	}
	if got := g.Stats().Active; got != 1 {
		t.Fatalf("active want 1, got %d", got)
	}
}

func TestIssueTicketEnforcesPendingPerAddr(t *testing.T) {
	cfg := testConfig()
	cfg.MaxPendingPerAddr = 2
	g := impl.NewGate(cfg)
	now := time.Unix(1700000000, 0)
	if _, err := g.IssueTicket("10.0.0.5", now); err != nil {
		t.Fatalf("first issue: %v", err)
	}
	if _, err := g.IssueTicket("10.0.0.5", now); err != nil {
		t.Fatalf("second issue: %v", err)
	}
	if _, err := g.IssueTicket("10.0.0.5", now); !errors.Is(err, impl.ErrTooManyPending) {
		t.Fatalf("want ErrTooManyPending, got %v", err)
	}
}

func TestAdmitRejectsUnknownTicket(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	fake := impl.EarlyDataTicket{ID: "missing", ClientAddr: "10.0.0.5", Quota: 100}
	if _, err := g.AdmitEarlyData(fake, "10.0.0.5", 10, now); !errors.Is(err, impl.ErrUnknownTicket) {
		t.Fatalf("want ErrUnknownTicket, got %v", err)
	}
}

func TestAdmitRejectsNegativeSize(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", -1, now); !errors.Is(err, impl.ErrInvalidSize) {
		t.Fatalf("want ErrInvalidSize, got %v", err)
	}
	dec, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now)
	if err != nil {
		t.Fatalf("ticket must stay usable after invalid size, got %v", err)
	}
	if dec.TicketID != tk.ID {
		t.Fatalf("decision must echo ticket id, got %q", dec.TicketID)
	}
}

func TestAdmitTracksRemainingQuota(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	dec, err := g.AdmitEarlyData(tk, "10.0.0.5", 400, now)
	if err != nil {
		t.Fatalf("first admit: %v", err)
	}
	if dec.Remaining != 600 {
		t.Fatalf("remaining want 600, got %d", dec.Remaining)
	}
	if dec.Buffered != 1 {
		t.Fatalf("buffered want 1, got %d", dec.Buffered)
	}
	dec, err = g.AdmitEarlyData(tk, "10.0.0.5", 100, now)
	if err != nil {
		t.Fatalf("second admit: %v", err)
	}
	if dec.Remaining != 500 {
		t.Fatalf("remaining want 500, got %d", dec.Remaining)
	}
	if dec.Buffered != 2 {
		t.Fatalf("buffered want 2, got %d", dec.Buffered)
	}
}

func TestAdmitTwiceIsReplayed(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now); err != nil {
		t.Fatalf("first admit: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now); !errors.Is(err, impl.ErrReplayed) {
		t.Fatalf("want ErrReplayed, got %v", err)
	}
}

func TestCommitThenAdmitIsReplayed(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now); err != nil {
		t.Fatalf("admit: %v", err)
	}
	if err := g.Commit(tk); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now); !errors.Is(err, impl.ErrReplayed) {
		t.Fatalf("want ErrReplayed after commit, got %v", err)
	}
	if got := g.Stats().Tombstones; got != 1 {
		t.Fatalf("tombstones want 1, got %d", got)
	}
}

func TestRollbackBurnsTicket(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 50, now); err != nil {
		t.Fatalf("admit: %v", err)
	}
	if err := g.Rollback(tk); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now); !errors.Is(err, impl.ErrReplayed) {
		t.Fatalf("want ErrReplayed after rollback, got %v", err)
	}
	if got := g.Stats().Tombstones; got != 1 {
		t.Fatalf("tombstones want 1, got %d", got)
	}
}

func TestDrainRejectedReturnsBuffered(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 30, now); err != nil {
		t.Fatalf("first admit: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 40, now); err != nil {
		t.Fatalf("second admit: %v", err)
	}
	if err := g.Rollback(tk); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	drained := g.DrainRejected(tk.ID)
	if len(drained) != 2 {
		t.Fatalf("want 2 buffered requests, got %d", len(drained))
	}
	if drained[0].Seq != 0 || drained[0].Bytes != 30 {
		t.Fatalf("first buffered want seq0/30, got %+v", drained[0])
	}
	if drained[1].Seq != 1 || drained[1].Bytes != 40 {
		t.Fatalf("second buffered want seq1/40, got %+v", drained[1])
	}
	if again := g.DrainRejected(tk.ID); len(again) != 0 {
		t.Fatalf("second drain must be empty, got %d", len(again))
	}
}

func TestConcurrentAdmitSingleWinner(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = g.AdmitEarlyData(tk, "10.0.0.5", 10, now)
		}(i)
	}
	wg.Wait()
	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
			continue
		}
		if !errors.Is(err, impl.ErrTicketInFlight) && !errors.Is(err, impl.ErrReplayed) {
			t.Fatalf("unexpected concurrent failure: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("want exactly 1 winner, got %d", wins)
	}
}

func TestSweepExpiresTombstones(t *testing.T) {
	g := impl.NewGate(testConfig())
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now); err != nil {
		t.Fatalf("admit: %v", err)
	}
	if err := g.Commit(tk); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if got := g.Sweep(now.Add(11 * time.Second)); got != 1 {
		t.Fatalf("sweep want 1 removed, got %d", got)
	}
	if got := g.Stats().Tombstones; got != 0 {
		t.Fatalf("tombstones want 0 after sweep, got %d", got)
	}
	if got := g.Sweep(now.Add(12 * time.Second)); got != 0 {
		t.Fatalf("second sweep want 0, got %d", got)
	}
}

func TestTombstoneCapacityEvictsOldest(t *testing.T) {
	cfg := testConfig()
	cfg.MaxTombstones = 2
	g := impl.NewGate(cfg)
	now := time.Unix(1700000000, 0)
	for _, addr := range []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"} {
		tk, err := g.IssueTicket(addr, now)
		if err != nil {
			t.Fatalf("issue %s: %v", addr, err)
		}
		if _, err := g.AdmitEarlyData(tk, addr, 10, now); err != nil {
			t.Fatalf("admit %s: %v", addr, err)
		}
		if err := g.Commit(tk); err != nil {
			t.Fatalf("commit %s: %v", addr, err)
		}
	}
	if got := g.Stats().Tombstones; got != 2 {
		t.Fatalf("tombstones want capped at 2, got %d", got)
	}
}

func TestSnapshotRestoreRejectsCommittedTicket(t *testing.T) {
	cfg := testConfig()
	g := impl.NewGate(cfg)
	now := time.Unix(1700000000, 0)
	tk, err := g.IssueTicket("10.0.0.5", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := g.AdmitEarlyData(tk, "10.0.0.5", 10, now); err != nil {
		t.Fatalf("admit: %v", err)
	}
	if err := g.Commit(tk); err != nil {
		t.Fatalf("commit: %v", err)
	}
	snap, err := g.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	g2 := impl.NewGate(cfg)
	if err := g2.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if _, err := g2.AdmitEarlyData(tk, "10.0.0.5", 10, now); !errors.Is(err, impl.ErrReplayed) {
		t.Fatalf("want ErrReplayed after restore, got %v", err)
	}
}

func TestRestoreRejectsEmptySnapshot(t *testing.T) {
	g := impl.NewGate(testConfig())
	if err := g.Restore(impl.GateSnapshot{}); !errors.Is(err, impl.ErrInvalidSnapshot) {
		t.Fatalf("want ErrInvalidSnapshot, got %v", err)
	}
}
