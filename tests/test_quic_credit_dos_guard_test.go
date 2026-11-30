package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-c-r1"
)

func mustOpenStream(t *testing.T, g *impl.CreditGuard, connID, streamID string) impl.StreamCredit {
	t.Helper()
	credit, err := g.OpenStream(connID, streamID)
	if err != nil {
		t.Fatalf("OpenStream(%q, %q): %v", connID, streamID, err)
	}
	return credit
}

func TestOpenStreamInitializesCredits(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000, MaxStreamsPerConn: 8})
	credit := mustOpenStream(t, g, "conn-1", "s1")
	if credit.ConnID != "conn-1" || credit.StreamID != "s1" {
		t.Fatalf("credit identity = %+v", credit)
	}
	if credit.Limit != 1000 || credit.Used != 0 || credit.Released != 0 {
		t.Fatalf("credit = %+v, want limit 1000 used 0 released 0", credit)
	}
	avail, err := g.Available("conn-1", "s1")
	if err != nil {
		t.Fatalf("Available: %v", err)
	}
	if avail != 1000 {
		t.Fatalf("Available = %d, want 1000", avail)
	}
	connAvail, err := g.ConnAvailable("conn-1")
	if err != nil {
		t.Fatalf("ConnAvailable: %v", err)
	}
	if connAvail != 10000 {
		t.Fatalf("ConnAvailable = %d, want 10000", connAvail)
	}
	stats := g.Stats()
	if stats.Connections != 1 || stats.Streams != 1 {
		t.Fatalf("stats = %+v, want 1 connection 1 stream", stats)
	}
}

func TestOpenStreamRejectsDuplicateStream(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	mustOpenStream(t, g, "conn-1", "s1")
	if _, err := g.OpenStream("conn-1", "s1"); !errors.Is(err, impl.ErrDuplicateStream) {
		t.Fatalf("want ErrDuplicateStream, got %v", err)
	}
	if got := g.Stats().Streams; got != 1 {
		t.Fatalf("Stats.Streams = %d, want 1", got)
	}
}

func TestOpenStreamRejectsStreamCap(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000, MaxStreamsPerConn: 2})
	mustOpenStream(t, g, "conn-1", "s1")
	mustOpenStream(t, g, "conn-1", "s2")
	if _, err := g.OpenStream("conn-1", "s3"); !errors.Is(err, impl.ErrStreamQuota) {
		t.Fatalf("want ErrStreamQuota, got %v", err)
	}
	if got := g.Stats().Streams; got != 2 {
		t.Fatalf("Stats.Streams = %d, want 2", got)
	}
}

func TestConsumeWithinWindow(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	credit := mustOpenStream(t, g, "conn-1", "s1")
	if err := g.Consume(credit, 100); err != nil {
		t.Fatalf("Consume 100: %v", err)
	}
	if err := g.Consume(credit, 150); err != nil {
		t.Fatalf("Consume 150: %v", err)
	}
	avail, err := g.Available("conn-1", "s1")
	if err != nil {
		t.Fatalf("Available: %v", err)
	}
	if avail != 750 {
		t.Fatalf("Available = %d, want 750", avail)
	}
	connAvail, err := g.ConnAvailable("conn-1")
	if err != nil {
		t.Fatalf("ConnAvailable: %v", err)
	}
	if connAvail != 9750 {
		t.Fatalf("ConnAvailable = %d, want 9750", connAvail)
	}
	view, err := g.Credit("conn-1", "s1")
	if err != nil {
		t.Fatalf("Credit: %v", err)
	}
	if view.Used != 250 || view.Released != 0 {
		t.Fatalf("credit view = %+v, want used 250 released 0", view)
	}
	if got := g.Stats().Consumed; got != 250 {
		t.Fatalf("Stats.Consumed = %d, want 250", got)
	}
}

func TestConsumeRejectsStreamWindowExceeded(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	credit := mustOpenStream(t, g, "conn-1", "s1")
	if err := g.Consume(credit, 900); err != nil {
		t.Fatalf("Consume 900: %v", err)
	}
	if err := g.Consume(credit, 101); !errors.Is(err, impl.ErrStreamExhausted) {
		t.Fatalf("want ErrStreamExhausted, got %v", err)
	}
	avail, _ := g.Available("conn-1", "s1")
	if avail != 100 {
		t.Fatalf("Available = %d, want 100", avail)
	}
	stats := g.Stats()
	if stats.Consumed != 900 {
		t.Fatalf("Stats.Consumed = %d, want 900", stats.Consumed)
	}
	if stats.Rejected != 1 {
		t.Fatalf("Stats.Rejected = %d, want 1", stats.Rejected)
	}
}

func TestConsumeRejectsConnWindowExceeded(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 1500, StreamWindow: 1000})
	s1 := mustOpenStream(t, g, "conn-1", "s1")
	s2 := mustOpenStream(t, g, "conn-1", "s2")
	if err := g.Consume(s1, 800); err != nil {
		t.Fatalf("Consume s1 800: %v", err)
	}
	if err := g.Consume(s2, 700); err != nil {
		t.Fatalf("Consume s2 700: %v", err)
	}
	if connAvail, _ := g.ConnAvailable("conn-1"); connAvail != 0 {
		t.Fatalf("ConnAvailable = %d, want 0", connAvail)
	}
	if err := g.Consume(s1, 1); !errors.Is(err, impl.ErrConnExhausted) {
		t.Fatalf("want ErrConnExhausted, got %v", err)
	}
	if avail, _ := g.Available("conn-1", "s1"); avail != 200 {
		t.Fatalf("Available = %d, want 200", avail)
	}
	stats := g.Stats()
	if stats.Consumed != 1500 {
		t.Fatalf("Stats.Consumed = %d, want 1500", stats.Consumed)
	}
	if stats.Rejected != 1 {
		t.Fatalf("Stats.Rejected = %d, want 1", stats.Rejected)
	}
}

func TestUnknownStreamRejected(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	mustOpenStream(t, g, "conn-1", "s1")
	ghost := impl.StreamCredit{ConnID: "conn-1", StreamID: "ghost", Limit: 1000}
	if err := g.Consume(ghost, 5); !errors.Is(err, impl.ErrUnknownStream) {
		t.Fatalf("Consume ghost: want ErrUnknownStream, got %v", err)
	}
	if err := g.Release(ghost, 5); !errors.Is(err, impl.ErrUnknownStream) {
		t.Fatalf("Release ghost: want ErrUnknownStream, got %v", err)
	}
	if _, err := g.Available("conn-1", "ghost"); !errors.Is(err, impl.ErrUnknownStream) {
		t.Fatalf("Available ghost: want ErrUnknownStream, got %v", err)
	}
	if err := g.Blocked("conn-1", "ghost"); !errors.Is(err, impl.ErrUnknownStream) {
		t.Fatalf("Blocked ghost: want ErrUnknownStream, got %v", err)
	}
	if _, err := g.ConnAvailable("conn-ghost"); !errors.Is(err, impl.ErrUnknownConn) {
		t.Fatalf("ConnAvailable ghost: want ErrUnknownConn, got %v", err)
	}
}

func TestReleaseRestoresCredits(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	credit := mustOpenStream(t, g, "conn-1", "s1")
	if err := g.Consume(credit, 400); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if err := g.Release(credit, 150); err != nil {
		t.Fatalf("Release: %v", err)
	}
	avail, _ := g.Available("conn-1", "s1")
	if avail != 750 {
		t.Fatalf("Available = %d, want 750", avail)
	}
	connAvail, _ := g.ConnAvailable("conn-1")
	if connAvail != 9750 {
		t.Fatalf("ConnAvailable = %d, want 9750", connAvail)
	}
	view, _ := g.Credit("conn-1", "s1")
	if view.Used != 400 || view.Released != 150 {
		t.Fatalf("credit view = %+v, want used 400 released 150", view)
	}
	if got := g.Stats().Released; got != 150 {
		t.Fatalf("Stats.Released = %d, want 150", got)
	}
}

func TestBlockedMarksStreamPending(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	mustOpenStream(t, g, "conn-1", "s1")
	mustOpenStream(t, g, "conn-1", "s2")
	if err := g.Blocked("conn-1", "s1"); err != nil {
		t.Fatalf("Blocked s1: %v", err)
	}
	if got := g.PendingBlocked("conn-1"); got != 1 {
		t.Fatalf("PendingBlocked = %d, want 1", got)
	}
	if got := g.Stats().BlockedCount; got != 1 {
		t.Fatalf("Stats.BlockedCount = %d, want 1", got)
	}
	if err := g.Blocked("conn-1", "s2"); err != nil {
		t.Fatalf("Blocked s2: %v", err)
	}
	if got := g.PendingBlocked("conn-1"); got != 2 {
		t.Fatalf("PendingBlocked = %d, want 2", got)
	}
	if got := g.Stats().BlockedCount; got != 2 {
		t.Fatalf("Stats.BlockedCount = %d, want 2", got)
	}
}

func TestCloseStreamFreesConnCredit(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	s1 := mustOpenStream(t, g, "conn-1", "s1")
	s2 := mustOpenStream(t, g, "conn-1", "s2")
	if err := g.Consume(s1, 500); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if connAvail, _ := g.ConnAvailable("conn-1"); connAvail != 9500 {
		t.Fatalf("ConnAvailable = %d, want 9500", connAvail)
	}
	if err := g.CloseStream(s1); err != nil {
		t.Fatalf("CloseStream s1: %v", err)
	}
	if got := g.Stats().Streams; got != 1 {
		t.Fatalf("Stats.Streams = %d, want 1", got)
	}
	if connAvail, _ := g.ConnAvailable("conn-1"); connAvail != 10000 {
		t.Fatalf("ConnAvailable after close = %d, want 10000", connAvail)
	}
	if err := g.CloseStream(s1); !errors.Is(err, impl.ErrUnknownStream) {
		t.Fatalf("second CloseStream: want ErrUnknownStream, got %v", err)
	}
	if err := g.CloseStream(s2); err != nil {
		t.Fatalf("CloseStream s2: %v", err)
	}
	if got := g.Stats().Connections; got != 0 {
		t.Fatalf("Stats.Connections = %d, want 0", got)
	}
}

func TestSetWindowAdjustsConnLimit(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 3000})
	s1 := mustOpenStream(t, g, "conn-1", "s1")
	if err := g.SetWindow("conn-1", 2000); err != nil {
		t.Fatalf("SetWindow 2000: %v", err)
	}
	if connAvail, _ := g.ConnAvailable("conn-1"); connAvail != 2000 {
		t.Fatalf("ConnAvailable = %d, want 2000", connAvail)
	}
	if err := g.Consume(s1, 1500); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if connAvail, _ := g.ConnAvailable("conn-1"); connAvail != 500 {
		t.Fatalf("ConnAvailable = %d, want 500", connAvail)
	}
	if err := g.SetWindow("conn-1", 1400); !errors.Is(err, impl.ErrBadWindow) {
		t.Fatalf("SetWindow below outstanding: want ErrBadWindow, got %v", err)
	}
	if connAvail, _ := g.ConnAvailable("conn-1"); connAvail != 500 {
		t.Fatalf("ConnAvailable after rejection = %d, want 500", connAvail)
	}
	if err := g.SetWindow("conn-1", 1500); err != nil {
		t.Fatalf("SetWindow 1500: %v", err)
	}
	if connAvail, _ := g.ConnAvailable("conn-1"); connAvail != 0 {
		t.Fatalf("ConnAvailable = %d, want 0", connAvail)
	}
	if err := g.SetWindow("conn-ghost", 10); !errors.Is(err, impl.ErrUnknownConn) {
		t.Fatalf("SetWindow unknown conn: want ErrUnknownConn, got %v", err)
	}
}

func TestStatsAggregatesCounters(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 3000})
	s1 := mustOpenStream(t, g, "conn-1", "s1")
	s2 := mustOpenStream(t, g, "conn-1", "s2")
	if err := g.Consume(s1, 1200); err != nil {
		t.Fatalf("Consume s1 1200: %v", err)
	}
	if err := g.Consume(s2, 300); err != nil {
		t.Fatalf("Consume s2 300: %v", err)
	}
	if err := g.Release(s1, 200); err != nil {
		t.Fatalf("Release s1 200: %v", err)
	}
	if err := g.Blocked("conn-1", "s2"); err != nil {
		t.Fatalf("Blocked s2: %v", err)
	}
	if err := g.Consume(s1, 2000); err != nil {
		t.Fatalf("Consume s1 2000: %v", err)
	}
	if err := g.Consume(s2, 4000); !errors.Is(err, impl.ErrStreamExhausted) {
		t.Fatalf("Consume s2 4000: want ErrStreamExhausted, got %v", err)
	}
	stats := g.Stats()
	if stats.Connections != 1 || stats.Streams != 2 {
		t.Fatalf("stats = %+v, want 1 connection 2 streams", stats)
	}
	if stats.Consumed != 3500 {
		t.Fatalf("Stats.Consumed = %d, want 3500", stats.Consumed)
	}
	if stats.Released != 200 {
		t.Fatalf("Stats.Released = %d, want 200", stats.Released)
	}
	if stats.Rejected != 1 {
		t.Fatalf("Stats.Rejected = %d, want 1", stats.Rejected)
	}
	if stats.BlockedCount != 1 || stats.PendingBlocked != 1 {
		t.Fatalf("blocked counters = %+v, want 1/1", stats)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 5000, StreamWindow: 3000})
	s1 := mustOpenStream(t, g, "conn-1", "s1")
	mustOpenStream(t, g, "conn-1", "s2")
	if err := g.Consume(s1, 300); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if err := g.Release(s1, 100); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := g.Blocked("conn-1", "s2"); err != nil {
		t.Fatalf("Blocked: %v", err)
	}
	before := g.Stats()
	data, err := g.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("Snapshot returned empty data")
	}
	restored := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 5000, StreamWindow: 3000})
	if err := restored.Restore(data); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if after := restored.Stats(); after != before {
		t.Fatalf("stats after restore = %+v, want %+v", after, before)
	}
	if avail, _ := restored.Available("conn-1", "s1"); avail != 2800 {
		t.Fatalf("Available s1 = %d, want 2800", avail)
	}
	if connAvail, _ := restored.ConnAvailable("conn-1"); connAvail != 4800 {
		t.Fatalf("ConnAvailable = %d, want 4800", connAvail)
	}
	if got := restored.PendingBlocked("conn-1"); got != 1 {
		t.Fatalf("PendingBlocked = %d, want 1", got)
	}
	view, err := restored.Credit("conn-1", "s1")
	if err != nil {
		t.Fatalf("Credit: %v", err)
	}
	if err := restored.Consume(view, 800); err != nil {
		t.Fatalf("Consume after restore: %v", err)
	}
	if avail, _ := restored.Available("conn-1", "s1"); avail != 2000 {
		t.Fatalf("Available s1 = %d, want 2000", avail)
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 5000, StreamWindow: 3000})
	credit := mustOpenStream(t, g, "conn-1", "s1")
	if err := g.Consume(credit, 100); err != nil {
		t.Fatalf("Consume: %v", err)
	}
	if err := g.Restore(nil); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("Restore(nil): want ErrCorruptSnapshot, got %v", err)
	}
	if err := g.Restore([]byte("{broken")); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("Restore(broken): want ErrCorruptSnapshot, got %v", err)
	}
	if avail, _ := g.Available("conn-1", "s1"); avail != 2900 {
		t.Fatalf("Available after failed restore = %d, want 2900", avail)
	}
	if got := g.Stats().Consumed; got != 100 {
		t.Fatalf("Stats.Consumed = %d, want 100", got)
	}
}

func TestConcurrentConsumeRespectsStreamWindow(t *testing.T) {
	g := impl.NewCreditGuard(impl.CreditPolicy{ConnWindow: 10000, StreamWindow: 1000})
	credit := mustOpenStream(t, g, "conn-1", "s1")
	const workers = 8
	const rounds = 20
	const chunk = uint64(10)
	success := make([]int, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for r := 0; r < rounds; r++ {
				if err := g.Consume(credit, chunk); err == nil {
					success[idx]++
				}
			}
		}(i)
	}
	wg.Wait()
	total := 0
	for i, n := range success {
		total += n
		if n < 0 || n > rounds {
			t.Fatalf("worker %d success count %d out of range", i, n)
		}
	}
	if total != 100 {
		t.Fatalf("total successful consumes = %d, want 100", total)
	}
	if avail, _ := g.Available("conn-1", "s1"); avail != 0 {
		t.Fatalf("Available = %d, want 0", avail)
	}
	if got := g.Stats().Consumed; got != 1000 {
		t.Fatalf("Stats.Consumed = %d, want 1000", got)
	}
}
