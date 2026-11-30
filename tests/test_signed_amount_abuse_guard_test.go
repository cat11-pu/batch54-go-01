package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-b-r1"
)

func TestReserveReturnsOpenHold(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	hold, err := g.Reserve("acct-1", 250, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if hold.ID == "" {
		t.Fatal("hold ID is empty")
	}
	if hold.Account != "acct-1" || hold.Amount != 250 {
		t.Fatalf("hold = %+v, want account acct-1 amount 250", hold)
	}
	if hold.State != impl.HoldOpen {
		t.Fatalf("hold state = %v, want HoldOpen", hold.State)
	}
	if got := g.Available("acct-1"); got != 750 {
		t.Fatalf("Available = %d, want 750", got)
	}
	stored, ok := g.Inspect(hold.ID)
	if !ok {
		t.Fatalf("Inspect(%q) not found", hold.ID)
	}
	if stored.Amount != 250 || stored.Account != "acct-1" {
		t.Fatalf("inspect = %+v, want amount 250 account acct-1", stored)
	}
}

func TestReserveRejectsAmountAboveQuota(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 100})
	if _, err := g.Reserve("acct-1", 101, 100); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("want ErrQuotaExceeded, got %v", err)
	}
	if got := g.Available("acct-1"); got != 100 {
		t.Fatalf("Available = %d, want 100", got)
	}
	if got := g.Stats().Rejected; got != 1 {
		t.Fatalf("Stats.Rejected = %d, want 1", got)
	}
	if got := g.Stats().Reserved; got != 0 {
		t.Fatalf("Stats.Reserved = %d, want 0", got)
	}
}

func TestReserveRejectsRemainingExceeded(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 100})
	if _, err := g.Reserve("acct-1", 60, 100); err != nil {
		t.Fatalf("first Reserve: %v", err)
	}
	if _, err := g.Reserve("acct-1", 50, 100); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("second Reserve: want ErrQuotaExceeded, got %v", err)
	}
	if got := g.Available("acct-1"); got != 40 {
		t.Fatalf("Available = %d, want 40", got)
	}
	if got := g.Stats().Reserved; got != 60 {
		t.Fatalf("Stats.Reserved = %d, want 60", got)
	}
	if got := g.Stats().Rejected; got != 1 {
		t.Fatalf("Stats.Rejected = %d, want 1", got)
	}
}

func TestReserveIsolatesAccounts(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 50})
	if _, err := g.Reserve("acct-a", 60, 100); err != nil {
		t.Fatalf("Reserve acct-a: %v", err)
	}
	if _, err := g.Reserve("acct-b", 90, 120); err != nil {
		t.Fatalf("Reserve acct-b: %v", err)
	}
	if got := g.Available("acct-a"); got != 40 {
		t.Fatalf("Available(acct-a) = %d, want 40", got)
	}
	if got := g.Available("acct-b"); got != 30 {
		t.Fatalf("Available(acct-b) = %d, want 30", got)
	}
	if _, err := g.Reserve("acct-a", 50, 100); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("acct-a over quota: want ErrQuotaExceeded, got %v", err)
	}
	if _, err := g.Reserve("acct-b", 120, 120); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("acct-b over quota: want ErrQuotaExceeded, got %v", err)
	}
	if _, err := g.Reserve("acct-a", 40, 100); err != nil {
		t.Fatalf("Reserve remaining acct-a: %v", err)
	}
	stats := g.Stats()
	if stats.Accounts != 2 {
		t.Fatalf("Stats.Accounts = %d, want 2", stats.Accounts)
	}
	if stats.OpenHolds != 3 {
		t.Fatalf("Stats.OpenHolds = %d, want 3", stats.OpenHolds)
	}
	if stats.Reserved != 190 {
		t.Fatalf("Stats.Reserved = %d, want 190", stats.Reserved)
	}
}

func TestCommitReleasesUnusedAmount(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	hold, err := g.Reserve("acct-1", 400, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Commit(hold, 150); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	stored, ok := g.Inspect(hold.ID)
	if !ok {
		t.Fatalf("Inspect(%q) not found", hold.ID)
	}
	if stored.State != impl.HoldCommitted {
		t.Fatalf("state = %v, want HoldCommitted", stored.State)
	}
	if stored.Committed != 150 {
		t.Fatalf("Committed = %d, want 150", stored.Committed)
	}
	if got := g.Available("acct-1"); got != 850 {
		t.Fatalf("Available = %d, want 850", got)
	}
	if got := g.Stats().Committed; got != 150 {
		t.Fatalf("Stats.Committed = %d, want 150", got)
	}
	if got := g.Stats().OpenHolds; got != 0 {
		t.Fatalf("Stats.OpenHolds = %d, want 0", got)
	}
}

func TestCommitRejectsAmountAboveHold(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	hold, err := g.Reserve("acct-1", 100, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Commit(hold, 101); !errors.Is(err, impl.ErrBadAmount) {
		t.Fatalf("want ErrBadAmount, got %v", err)
	}
	stored, _ := g.Inspect(hold.ID)
	if stored.State != impl.HoldOpen || stored.Committed != 0 {
		t.Fatalf("hold changed after rejection: %+v", stored)
	}
	if got := g.Available("acct-1"); got != 900 {
		t.Fatalf("Available = %d, want 900", got)
	}
	if got := g.Stats().Committed; got != 0 {
		t.Fatalf("Stats.Committed = %d, want 0", got)
	}
}

func TestCommitUnknownHold(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	err := g.Commit(impl.AmountHold{ID: "hold-missing", Account: "acct-1", Amount: 10}, 10)
	if !errors.Is(err, impl.ErrUnknownHold) {
		t.Fatalf("want ErrUnknownHold, got %v", err)
	}
	if got := g.Stats().Committed; got != 0 {
		t.Fatalf("Stats.Committed = %d, want 0", got)
	}
}

func TestCommitTwiceRejected(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	hold, err := g.Reserve("acct-1", 50, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Commit(hold, 50); err != nil {
		t.Fatalf("first Commit: %v", err)
	}
	if err := g.Commit(hold, 50); !errors.Is(err, impl.ErrHoldState) {
		t.Fatalf("second Commit: want ErrHoldState, got %v", err)
	}
	if got := g.Available("acct-1"); got != 950 {
		t.Fatalf("Available = %d, want 950", got)
	}
	if got := g.Stats().Committed; got != 50 {
		t.Fatalf("Stats.Committed = %d, want 50", got)
	}
}

func TestRefundReturnsToAvailable(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	hold, err := g.Reserve("acct-1", 500, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Commit(hold, 300); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := g.Refund(hold, 120); err != nil {
		t.Fatalf("Refund 120: %v", err)
	}
	if got := g.Available("acct-1"); got != 820 {
		t.Fatalf("Available = %d, want 820", got)
	}
	stored, _ := g.Inspect(hold.ID)
	if stored.Refunded != 120 || stored.State != impl.HoldCommitted {
		t.Fatalf("hold after partial refund = %+v", stored)
	}
	if err := g.Refund(hold, 180); err != nil {
		t.Fatalf("Refund 180: %v", err)
	}
	if got := g.Available("acct-1"); got != 1000 {
		t.Fatalf("Available = %d, want 1000", got)
	}
	stored, _ = g.Inspect(hold.ID)
	if stored.State != impl.HoldRefunded || stored.Refunded != 300 {
		t.Fatalf("hold after full refund = %+v", stored)
	}
	if err := g.Refund(hold, 1); !errors.Is(err, impl.ErrDuplicateRefund) {
		t.Fatalf("refund after full: want ErrDuplicateRefund, got %v", err)
	}
	if got := g.Available("acct-1"); got != 1000 {
		t.Fatalf("Available = %d, want 1000", got)
	}
	if got := g.Stats().Refunded; got != 300 {
		t.Fatalf("Stats.Refunded = %d, want 300", got)
	}
}

func TestRefundExceedingCommittedRejected(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	hold, err := g.Reserve("acct-1", 500, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Commit(hold, 300); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := g.Refund(hold, 301); !errors.Is(err, impl.ErrRefundExceeded) {
		t.Fatalf("want ErrRefundExceeded, got %v", err)
	}
	if got := g.Available("acct-1"); got != 700 {
		t.Fatalf("Available = %d, want 700", got)
	}
	stored, _ := g.Inspect(hold.ID)
	if stored.Refunded != 0 || stored.State != impl.HoldCommitted {
		t.Fatalf("hold changed after rejection: %+v", stored)
	}
}

func TestRefundRequiresCommittedState(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	open, err := g.Reserve("acct-1", 500, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Refund(open, 100); !errors.Is(err, impl.ErrHoldState) {
		t.Fatalf("refund open hold: want ErrHoldState, got %v", err)
	}
	if got := g.Available("acct-1"); got != 500 {
		t.Fatalf("Available = %d, want 500", got)
	}
	cancelled, err := g.Reserve("acct-2", 100, 1000)
	if err != nil {
		t.Fatalf("Reserve acct-2: %v", err)
	}
	if err := g.Cancel(cancelled); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if err := g.Refund(cancelled, 10); !errors.Is(err, impl.ErrHoldState) {
		t.Fatalf("refund cancelled hold: want ErrHoldState, got %v", err)
	}
}

func TestCancelHoldLifecycle(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 100})
	hold, err := g.Reserve("acct-1", 40, 100)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Cancel(hold); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if got := g.Available("acct-1"); got != 100 {
		t.Fatalf("Available = %d, want 100", got)
	}
	stored, _ := g.Inspect(hold.ID)
	if stored.State != impl.HoldCancelled {
		t.Fatalf("state = %v, want HoldCancelled", stored.State)
	}
	if err := g.Cancel(hold); !errors.Is(err, impl.ErrHoldState) {
		t.Fatalf("second Cancel: want ErrHoldState, got %v", err)
	}
	committed, err := g.Reserve("acct-1", 30, 100)
	if err != nil {
		t.Fatalf("Reserve committed: %v", err)
	}
	if err := g.Commit(committed, 10); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := g.Cancel(committed); !errors.Is(err, impl.ErrHoldState) {
		t.Fatalf("Cancel committed: want ErrHoldState, got %v", err)
	}
	if got := g.Available("acct-1"); got != 90 {
		t.Fatalf("Available = %d, want 90", got)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	committed, err := g.Reserve("acct-1", 400, 1000)
	if err != nil {
		t.Fatalf("Reserve committed: %v", err)
	}
	if err := g.Commit(committed, 250); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	open, err := g.Reserve("acct-1", 100, 1000)
	if err != nil {
		t.Fatalf("Reserve open: %v", err)
	}
	cancelled, err := g.Reserve("acct-1", 50, 1000)
	if err != nil {
		t.Fatalf("Reserve cancelled: %v", err)
	}
	if err := g.Cancel(cancelled); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	before := g.Stats()
	data, err := g.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("Snapshot returned empty data")
	}
	restored := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	if err := restored.Restore(data); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.Available("acct-1"); got != 750 {
		t.Fatalf("restored Available = %d, want 750", got)
	}
	if after := restored.Stats(); after != before {
		t.Fatalf("stats after restore = %+v, want %+v", after, before)
	}
	for _, id := range []string{committed.ID, open.ID, cancelled.ID} {
		if _, ok := restored.Inspect(id); !ok {
			t.Fatalf("restored Inspect(%q) not found", id)
		}
	}
	if _, err := restored.Reserve("acct-1", 700, 1000); err != nil {
		t.Fatalf("Reserve after restore: %v", err)
	}
	if _, err := restored.Reserve("acct-1", 60, 1000); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("over quota after restore: want ErrQuotaExceeded, got %v", err)
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 1000})
	hold, err := g.Reserve("acct-1", 100, 1000)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if err := g.Restore(nil); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("Restore(nil): want ErrCorruptSnapshot, got %v", err)
	}
	if err := g.Restore([]byte("{broken")); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("Restore(broken): want ErrCorruptSnapshot, got %v", err)
	}
	if got := g.Available("acct-1"); got != 900 {
		t.Fatalf("Available after failed restore = %d, want 900", got)
	}
	if _, ok := g.Inspect(hold.ID); !ok {
		t.Fatalf("hold %q lost after failed restore", hold.ID)
	}
}

func TestConcurrentReserveRespectsQuota(t *testing.T) {
	g := impl.NewAmountGuard(impl.AmountPolicy{DefaultQuota: 100})
	const workers = 8
	const amount = 20
	results := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := g.Reserve("acct-1", amount, 100)
			results[idx] = err
		}(i)
	}
	wg.Wait()
	success := 0
	rejected := 0
	for i, err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, impl.ErrQuotaExceeded):
			rejected++
		default:
			t.Fatalf("worker %d: unexpected error %v", i, err)
		}
	}
	if success != 5 {
		t.Fatalf("successes = %d, want 5", success)
	}
	if rejected != 3 {
		t.Fatalf("rejections = %d, want 3", rejected)
	}
	if got := g.Available("acct-1"); got != 0 {
		t.Fatalf("Available = %d, want 0", got)
	}
	stats := g.Stats()
	if stats.Reserved != 100 {
		t.Fatalf("Stats.Reserved = %d, want 100", stats.Reserved)
	}
	if stats.OpenHolds != 5 {
		t.Fatalf("Stats.OpenHolds = %d, want 5", stats.OpenHolds)
	}
}
