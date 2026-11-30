package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-r5"
)

func onePage(start uint64) []impl.VmaRegion {
	return []impl.VmaRegion{{Start: start, End: start + 0x1000, Kind: impl.VmaAnon}}
}

func TestNewAppliesPolicyDefaults(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{})
	if got := g.PageSize(); got != impl.PageSize4K {
		t.Fatalf("default page size: want %d, got %d", impl.PageSize4K, got)
	}
	if got := impl.NewCoreDumpPlan(impl.DumpPolicy{PageSize: 1000}).PageSize(); got != impl.PageSize4K {
		t.Fatalf("non power of two page size must fall back to 4096, got %d", got)
	}
	if got := impl.NewCoreDumpPlan(impl.DumpPolicy{PageSize: 8192}).PageSize(); got != 8192 {
		t.Fatalf("explicit page size: want 8192, got %d", got)
	}
	st := g.Stats()
	if st.Seq != 0 || st.Plans != 0 || st.Commits != 0 {
		t.Fatalf("fresh guard stats must be zero, got %+v", st)
	}
}

func TestPlanRejectsInvalidPID(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	if _, err := g.Plan(0, onePage(0x1000)); !errors.Is(err, impl.ErrInvalidPID) {
		t.Fatalf("pid 0: want ErrInvalidPID, got %v", err)
	}
	if _, err := g.Plan(-3, onePage(0x1000)); !errors.Is(err, impl.ErrInvalidPID) {
		t.Fatalf("pid -3: want ErrInvalidPID, got %v", err)
	}
}

func TestPlanRejectsUnalignedRegion(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	if _, err := g.Plan(5, []impl.VmaRegion{{Start: 0x1000, End: 0x2FFF, Kind: impl.VmaAnon}}); !errors.Is(err, impl.ErrInvalidRegion) {
		t.Fatalf("unaligned end: want ErrInvalidRegion, got %v", err)
	}
	if _, err := g.Plan(5, []impl.VmaRegion{{Start: 0x3000, End: 0x1000, Kind: impl.VmaAnon}}); !errors.Is(err, impl.ErrInvalidRegion) {
		t.Fatalf("inverted region: want ErrInvalidRegion, got %v", err)
	}
	if _, err := g.GetPlan(5); !errors.Is(err, impl.ErrNoPlan) {
		t.Fatalf("rejected region must not create a plan: %v", err)
	}
}

func TestPlanSelectsByFilter(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon, DefaultBudget: impl.DefaultBudget})
	plan, err := g.Plan(11, []impl.VmaRegion{
		{Start: 0x1000, End: 0x3000, Kind: impl.VmaAnon},
		{Start: 0x5000, End: 0x6000, Kind: impl.VmaStack},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.PID != 11 {
		t.Fatalf("plan pid: want 11, got %d", plan.PID)
	}
	if len(plan.Pages) != 2 {
		t.Fatalf("pages: want 2, got %d", len(plan.Pages))
	}
	if plan.Total != 8192 {
		t.Fatalf("total: want 8192, got %d", plan.Total)
	}
	if plan.Budget != impl.DefaultBudget {
		t.Fatalf("budget: want %d, got %d", impl.DefaultBudget, plan.Budget)
	}
	if plan.Truncated {
		t.Fatal("plan under budget must not be truncated")
	}
	if plan.Pages[0].Addr != 0x1000 || plan.Pages[1].Addr != 0x2000 {
		t.Fatalf("page order: got %#x %#x", plan.Pages[0].Addr, plan.Pages[1].Addr)
	}
	if st := g.Stats(); st.Plans != 1 {
		t.Fatalf("plan counter: want 1, got %d", st.Plans)
	}
}

func TestPlanRequiresSharedBitForSharedRegion(t *testing.T) {
	regions := []impl.VmaRegion{{Start: 0x1000, End: 0x2000, Kind: impl.VmaAnon, Shared: true}}
	plain := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	p1, err := plain.Plan(12, regions)
	if err != nil {
		t.Fatalf("plan without shared bit: %v", err)
	}
	if len(p1.Pages) != 0 || p1.Total != 0 {
		t.Fatalf("shared region without FilterShared must be skipped, got %d pages", len(p1.Pages))
	}
	shared := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon | impl.FilterShared})
	p2, err := shared.Plan(12, regions)
	if err != nil {
		t.Fatalf("plan with shared bit: %v", err)
	}
	if len(p2.Pages) != 1 || p2.Pages[0].Addr != 0x1000 {
		t.Fatalf("shared region with FilterShared must be kept, got %+v", p2.Pages)
	}
}

func TestPlanForcesElfHeaderPage(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	plan, err := g.Plan(13, []impl.VmaRegion{
		{Start: 0x400000, End: 0x403000, Kind: impl.VmaFile, ELF: true},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Pages) != 1 {
		t.Fatalf("only the ELF header page is forced, got %d pages", len(plan.Pages))
	}
	if plan.Pages[0].Addr != 0x400000 || !plan.Pages[0].Forced {
		t.Fatalf("forced page: got %+v", plan.Pages[0])
	}
	if plan.Forced != 1 || plan.Total != impl.PageSize4K {
		t.Fatalf("forced=%d total=%d, want 1 and 4096", plan.Forced, plan.Total)
	}
}

func TestPlanBudgetTruncates(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon, DefaultBudget: 8192})
	plan, err := g.Plan(14, []impl.VmaRegion{
		{Start: 0x1000, End: 0x6000, Kind: impl.VmaAnon},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Pages) != 2 {
		t.Fatalf("pages under a 8192 budget: want 2, got %d", len(plan.Pages))
	}
	if plan.Total != 8192 {
		t.Fatalf("total: want 8192, got %d", plan.Total)
	}
	if !plan.Truncated {
		t.Fatal("plan over budget must report truncation")
	}
}

func TestPlanKeepsForcedPageOverBudget(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon, DefaultBudget: 4096})
	plan, err := g.Plan(15, []impl.VmaRegion{
		{Start: 0x1000, End: 0x3000, Kind: impl.VmaAnon},
		{Start: 0x900000, End: 0x901000, Kind: impl.VmaFile, ELF: true},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(plan.Pages) != 2 {
		t.Fatalf("pages: want 2, got %d", len(plan.Pages))
	}
	if plan.Total != 8192 {
		t.Fatalf("forced page must exceed the budget, total=%d", plan.Total)
	}
	if plan.Pages[0].Addr != 0x1000 || plan.Pages[1].Addr != 0x900000 {
		t.Fatalf("page order: got %#x %#x", plan.Pages[0].Addr, plan.Pages[1].Addr)
	}
	if !plan.Truncated || plan.Forced != 1 {
		t.Fatalf("truncated=%v forced=%d, want true and 1", plan.Truncated, plan.Forced)
	}
}

func TestPlanRejectsSecondPending(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	p1, err := g.Plan(16, onePage(0x1000))
	if err != nil {
		t.Fatalf("first plan: %v", err)
	}
	if _, err := g.Plan(16, onePage(0x2000)); !errors.Is(err, impl.ErrDumpPending) {
		t.Fatalf("want ErrDumpPending, got %v", err)
	}
	if _, err := g.Commit(p1); err != nil {
		t.Fatalf("commit: %v", err)
	}
	p2, err := g.Plan(16, onePage(0x2000))
	if err != nil {
		t.Fatalf("plan after commit: %v", err)
	}
	if p2.ID != p1.ID+1 {
		t.Fatalf("plan id must increase: %d then %d", p1.ID, p2.ID)
	}
}

func TestRedactZeroesOverlappingPages(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	plan, err := g.Plan(21, []impl.VmaRegion{
		{Start: 0x1000, End: 0x5000, Kind: impl.VmaAnon},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := g.Redact(plan, []impl.Range{{Start: 0x1800, End: 0x3800}}); err != nil {
		t.Fatalf("redact: %v", err)
	}
	res, err := g.Commit(plan)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if res.Pages != 4 {
		t.Fatalf("pages: want 4, got %d", res.Pages)
	}
	if res.Redacted != 3 {
		t.Fatalf("redacted pages: want 3, got %d", res.Redacted)
	}
	if res.RedactedBytes != 3*impl.PageSize4K {
		t.Fatalf("redacted bytes: want %d, got %d", 3*impl.PageSize4K, res.RedactedBytes)
	}
	if len(res.Zeroed) != 3 || res.Zeroed[0] != 0x1000 || res.Zeroed[1] != 0x2000 || res.Zeroed[2] != 0x3000 {
		t.Fatalf("zeroed pages: got %#v", res.Zeroed)
	}
	if len(res.Digest) != 16 {
		t.Fatalf("digest: want 16 hex chars, got %q", res.Digest)
	}
	if st := g.Stats(); st.RedactedPages != 3 || st.Commits != 1 {
		t.Fatalf("stats: got %+v", st)
	}
}

func TestCommitReleasesPIDAndBumpsID(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	p1, err := g.Plan(31, onePage(0x1000))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if _, err := g.Commit(p1); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if _, err := g.Commit(p1); !errors.Is(err, impl.ErrStalePlan) {
		t.Fatalf("recommit: want ErrStalePlan, got %v", err)
	}
	p2, err := g.Plan(31, onePage(0x3000))
	if err != nil {
		t.Fatalf("plan after commit: %v", err)
	}
	if p2.ID != p1.ID+1 {
		t.Fatalf("plan id: want %d, got %d", p1.ID+1, p2.ID)
	}
	if st := g.Stats(); st.Commits != 1 || st.Aborts != 0 {
		t.Fatalf("stats: got %+v", st)
	}
}

func TestAbortReleasesPlan(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	plan, err := g.Plan(41, onePage(0x1000))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := g.Abort(plan); err != nil {
		t.Fatalf("abort: %v", err)
	}
	if _, err := g.Commit(plan); !errors.Is(err, impl.ErrStalePlan) {
		t.Fatalf("commit after abort: want ErrStalePlan, got %v", err)
	}
	if _, err := g.Plan(41, onePage(0x2000)); err != nil {
		t.Fatalf("plan after abort: %v", err)
	}
	if st := g.Stats(); st.Aborts != 1 || st.Commits != 0 {
		t.Fatalf("stats: got %+v", st)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon, DefaultBudget: impl.DefaultBudget})
	plan, err := g.Plan(51, []impl.VmaRegion{
		{Start: 0x1000, End: 0x4000, Kind: impl.VmaAnon},
	})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := g.Redact(plan, []impl.Range{{Start: 0x2000, End: 0x2100}}); err != nil {
		t.Fatalf("redact: %v", err)
	}
	data, err := g.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("snapshot must not be empty")
	}
	before := g.Stats()
	g2 := impl.NewCoreDumpPlan(impl.DumpPolicy{})
	if err := g2.Restore(data); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, err := g2.GetPlan(51)
	if err != nil {
		t.Fatalf("get plan after restore: %v", err)
	}
	if len(restored.Pages) != 3 || restored.Redacted != 1 {
		t.Fatalf("restored plan: pages=%d redacted=%d", len(restored.Pages), restored.Redacted)
	}
	res, err := g2.Commit(plan)
	if err != nil {
		t.Fatalf("commit after restore: %v", err)
	}
	if res.Redacted != 1 || len(res.Zeroed) != 1 || res.Zeroed[0] != 0x2000 {
		t.Fatalf("restored redaction lost: %+v", res)
	}
	st := g2.Stats()
	if st.Restores != 1 || st.Plans != 1 || st.Commits != 1 {
		t.Fatalf("stats after restore: %+v", st)
	}
	if st.Seq != before.Seq+1 {
		t.Fatalf("sequence: want %d, got %d", before.Seq+1, st.Seq)
	}
}

func TestRestoreRejectsCorrupt(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon})
	if _, err := g.Plan(61, onePage(0x1000)); err != nil {
		t.Fatalf("plan: %v", err)
	}
	if err := g.Restore([]byte("not-a-snapshot")); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("want ErrBadSnapshot, got %v", err)
	}
	st := g.Stats()
	if st.Plans != 1 || st.Restores != 0 || st.Seq != 1 {
		t.Fatalf("failed restore must keep state, got %+v", st)
	}
	if _, err := g.GetPlan(61); err != nil {
		t.Fatalf("pending plan must survive a failed restore: %v", err)
	}
}

func TestConcurrentPlansDistinctPIDs(t *testing.T) {
	g := impl.NewCoreDumpPlan(impl.DumpPolicy{Filter: impl.FilterAnon, MaxPlans: 64})
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := 1; i <= 24; i++ {
		wg.Add(1)
		go func(pid int) {
			defer wg.Done()
			_, err := g.Plan(pid, onePage(0x1000))
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	failures := 0
	for err := range errs {
		if err != nil {
			failures++
			t.Logf("plan error: %v", err)
		}
	}
	if failures != 0 {
		t.Fatalf("all distinct pid plans must succeed, %d failed", failures)
	}
	if st := g.Stats(); st.Plans != 24 {
		t.Fatalf("plan counter: want 24, got %d", st.Plans)
	}
	for i := 1; i <= 24; i++ {
		if _, err := g.GetPlan(i); err != nil {
			t.Fatalf("plan for pid %d missing: %v", i, err)
		}
	}
}
