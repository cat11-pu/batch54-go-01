package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-08"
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

func mustPut(t *testing.T, g *impl.PageSnapshotGuard, tenant string, res impl.Resource) {
	t.Helper()
	if err := g.Put(tenant, res); err != nil {
		t.Fatalf("Put(%s/%s): %v", tenant, res.ID, err)
	}
}

func seedUsers(t *testing.T, g *impl.PageSnapshotGuard, tenant string, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("u-%03d", i)
		mustPut(t, g, tenant, impl.Resource{ID: id, UserName: id, DisplayName: fmt.Sprintf("User %03d", i)})
	}
}

func mustQuery(t *testing.T, g *impl.PageSnapshotGuard, tenant, filter, sortBy string) impl.PageHandle {
	t.Helper()
	h, err := g.Query(tenant, filter, sortBy)
	if err != nil {
		t.Fatalf("Query(%s,%q,%q): %v", tenant, filter, sortBy, err)
	}
	return h
}

func mustPage(t *testing.T, g *impl.PageSnapshotGuard, handle string, startIndex, count int) impl.ResultPage {
	t.Helper()
	p, err := g.Page(handle, startIndex, count)
	if err != nil {
		t.Fatalf("Page(%s,%d,%d): %v", handle, startIndex, count, err)
	}
	return p
}

func TestQueryReturnsOpenHandle(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 3)
	h := mustQuery(t, g, "t1", "", "")
	if h.ID == "" {
		t.Fatalf("Query returned empty handle ID")
	}
	if h.State != impl.HandleStateOpen {
		t.Fatalf("handle state = %q, want %q", h.State, impl.HandleStateOpen)
	}
	if h.Tenant != "t1" {
		t.Fatalf("handle tenant = %q, want t1", h.Tenant)
	}
}

func TestFirstPageReturnsOrderedSlice(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "")
	p := mustPage(t, g, h.ID, 1, 100)
	if p.TotalResults != 250 {
		t.Fatalf("totalResults = %d, want 250", p.TotalResults)
	}
	if len(p.Resources) != 100 {
		t.Fatalf("len = %d, want 100", len(p.Resources))
	}
	if p.Resources[0].UserName != "u-001" || p.Resources[99].UserName != "u-100" {
		t.Fatalf("first page spans %q..%q", p.Resources[0].UserName, p.Resources[99].UserName)
	}
	if p.StartIndex != 1 || p.ItemsPerPage != 100 {
		t.Fatalf("startIndex=%d itemsPerPage=%d", p.StartIndex, p.ItemsPerPage)
	}
}

func TestSecondPageAndFinalPartialPage(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "")
	if _, err := g.Page(h.ID, 1, 100); err != nil {
		t.Fatalf("page 1: %v", err)
	}
	p2 := mustPage(t, g, h.ID, 101, 100)
	if len(p2.Resources) != 100 {
		t.Fatalf("page 2 len=%d, want 100", len(p2.Resources))
	}
	if p2.Resources[0].UserName != "u-101" || p2.Resources[99].UserName != "u-200" {
		t.Fatalf("page 2 spans %q..%q", p2.Resources[0].UserName, p2.Resources[99].UserName)
	}
	p3 := mustPage(t, g, h.ID, 201, 100)
	if len(p3.Resources) != 50 || p3.Resources[0].UserName != "u-201" || p3.Resources[49].UserName != "u-250" {
		t.Fatalf("page 3 len=%d", len(p3.Resources))
	}
	if p3.TotalResults != 250 {
		t.Fatalf("page 3 totalResults = %d, want 250", p3.TotalResults)
	}
}

func TestPageRejectsInvalidWindow(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 10)
	h := mustQuery(t, g, "t1", "", "")
	if _, err := g.Page(h.ID, 0, 10); !errors.Is(err, impl.ErrInvalidIndex) {
		t.Fatalf("startIndex 0: got %v, want ErrInvalidIndex", err)
	}
	if _, err := g.Page(h.ID, 1, 0); !errors.Is(err, impl.ErrInvalidCount) {
		t.Fatalf("count 0: got %v, want ErrInvalidCount", err)
	}
}

func TestPageClampsCountTo100(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "")
	p := mustPage(t, g, h.ID, 1, 500)
	if len(p.Resources) != 100 {
		t.Fatalf("len = %d, want 100", len(p.Resources))
	}
	if p.ItemsPerPage != 100 {
		t.Fatalf("itemsPerPage = %d, want 100", p.ItemsPerPage)
	}
}

func TestPageBeyondTotalReturnsEmptyWithTotal(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "")
	p := mustPage(t, g, h.ID, 1000, 100)
	if len(p.Resources) != 0 {
		t.Fatalf("len = %d, want 0", len(p.Resources))
	}
	if p.TotalResults != 250 {
		t.Fatalf("totalResults = %d, want 250", p.TotalResults)
	}
}

func TestPageUnknownHandleFails(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	if _, err := g.Page("ph-missing", 1, 10); !errors.Is(err, impl.ErrHandleNotFound) {
		t.Fatalf("unknown handle: got %v, want ErrHandleNotFound", err)
	}
}

func TestPageAfterIdleTimeoutExpires(t *testing.T) {
	c := newFakeClock()
	g := impl.NewPageSnapshotGuard(c.Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "")
	if _, err := g.Page(h.ID, 1, 100); err != nil {
		t.Fatalf("page 1: %v", err)
	}
	c.Advance(601 * time.Second)
	if _, err := g.Page(h.ID, 101, 100); !errors.Is(err, impl.ErrHandleExpired) {
		t.Fatalf("after idle: got %v, want ErrHandleExpired", err)
	}
}

func TestTenantSnapshotCapacityAndRelease(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 10)
	var handles []string
	for i := 0; i < 5; i++ {
		h := mustQuery(t, g, "t1", "", "")
		handles = append(handles, h.ID)
	}
	if _, err := g.Query("t1", "", ""); !errors.Is(err, impl.ErrTooManySnapshots) {
		t.Fatalf("sixth query: got %v, want ErrTooManySnapshots", err)
	}
	if err := g.Release(handles[0]); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := g.Query("t1", "", ""); err != nil {
		t.Fatalf("query after release: %v", err)
	}
	if got := g.ActiveSnapshots("t1"); got != 5 {
		t.Fatalf("active snapshots = %d, want 5", got)
	}
}

func TestOversizeTenantRejected(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	for i := 1; i <= 10001; i++ {
		id := fmt.Sprintf("r-%05d", i)
		if err := g.Put("big", impl.Resource{ID: id, UserName: id}); err != nil {
			t.Fatalf("Put #%d: %v", i, err)
		}
	}
	if got := g.Count("big"); got != 10001 {
		t.Fatalf("count = %d, want 10001", got)
	}
	if _, err := g.Query("big", "", ""); !errors.Is(err, impl.ErrSnapshotTooLarge) {
		t.Fatalf("oversize query: got %v, want ErrSnapshotTooLarge", err)
	}
}

func TestSortDescendingByUserName(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "-userName")
	p := mustPage(t, g, h.ID, 1, 100)
	if len(p.Resources) != 100 {
		t.Fatalf("len = %d, want 100", len(p.Resources))
	}
	if p.Resources[0].UserName != "u-250" {
		t.Fatalf("desc first = %q, want u-250", p.Resources[0].UserName)
	}
	if p.Resources[99].UserName != "u-151" {
		t.Fatalf("desc last = %q, want u-151", p.Resources[99].UserName)
	}
}

func TestFilterPrefixSelectsSubset(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	for i := 1; i <= 10; i++ {
		id := fmt.Sprintf("u-%03d", i)
		mustPut(t, g, "t1", impl.Resource{ID: id, UserName: id})
	}
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("a-%03d", i)
		mustPut(t, g, "t1", impl.Resource{ID: id, UserName: id})
	}
	h := mustQuery(t, g, "t1", `userName sw "a-"`, "userName")
	p := mustPage(t, g, h.ID, 1, 100)
	if p.TotalResults != 3 {
		t.Fatalf("totalResults = %d, want 3", p.TotalResults)
	}
	if len(p.Resources) != 3 || p.Resources[0].UserName != "a-001" {
		t.Fatalf("filtered page = %+v", p.Resources)
	}
}

func TestReleaseRemovesHandle(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 10)
	h := mustQuery(t, g, "t1", "", "")
	if _, err := g.Page(h.ID, 1, 10); err != nil {
		t.Fatalf("page: %v", err)
	}
	if err := g.Release(h.ID); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := g.Page(h.ID, 1, 10); !errors.Is(err, impl.ErrHandleNotFound) {
		t.Fatalf("page after release: got %v, want ErrHandleNotFound", err)
	}
	if err := g.Release(h.ID); !errors.Is(err, impl.ErrHandleNotFound) {
		t.Fatalf("double release: got %v, want ErrHandleNotFound", err)
	}
}

func TestRefreshOpensNewChain(t *testing.T) {
	g := impl.NewPageSnapshotGuard(newFakeClock().Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "")
	if _, err := g.Page(h.ID, 1, 100); err != nil {
		t.Fatalf("page 1: %v", err)
	}
	next, err := g.Refresh(h.ID)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if next.ID == h.ID {
		t.Fatalf("refresh returned same handle %q", next.ID)
	}
	if next.State != impl.HandleStateOpen {
		t.Fatalf("refreshed state = %q, want %q", next.State, impl.HandleStateOpen)
	}
	if _, err := g.Page(h.ID, 1, 100); !errors.Is(err, impl.ErrHandleNotFound) {
		t.Fatalf("old handle after refresh: got %v, want ErrHandleNotFound", err)
	}
	p := mustPage(t, g, next.ID, 1, 100)
	if len(p.Resources) != 100 || p.TotalResults != 250 {
		t.Fatalf("refreshed page len=%d total=%d", len(p.Resources), p.TotalResults)
	}
}

func TestSnapshotRestorePreservesPagination(t *testing.T) {
	c := newFakeClock()
	g := impl.NewPageSnapshotGuard(c.Now)
	seedUsers(t, g, "t1", 250)
	h := mustQuery(t, g, "t1", "", "")
	if _, err := g.Page(h.ID, 1, 100); err != nil {
		t.Fatalf("page 1: %v", err)
	}
	state, err := g.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored := impl.NewPageSnapshotGuard(c.Now)
	if err := restored.Restore(state); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.ActiveSnapshots("t1"); got != 1 {
		t.Fatalf("restored active snapshots = %d, want 1", got)
	}
	p := mustPage(t, restored, h.ID, 101, 100)
	if len(p.Resources) != 100 || p.Resources[0].UserName != "u-101" {
		t.Fatalf("restored page 2 starts at %q", p.Resources[0].UserName)
	}
	if p.TotalResults != 250 {
		t.Fatalf("restored totalResults = %d, want 250", p.TotalResults)
	}
}
