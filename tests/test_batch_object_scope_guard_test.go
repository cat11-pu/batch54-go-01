package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-b-03"
)

func testSubject() impl.Subject {
	return impl.Subject{ID: "u1", Tenant: "acme"}
}

func loadAcmeIndex(t *testing.T, g *impl.Guard) {
	t.Helper()
	entries := []impl.Entry{
		{Tenant: "acme", ID: "o1", Owner: "u1"},
		{Tenant: "acme", ID: "o2", Owner: "u1"},
		{Tenant: "acme", ID: "o9", Owner: "u2"},
	}
	if err := g.LoadIndex(entries); err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
}

func TestLoadIndexRejectsDuplicateEntry(t *testing.T) {
	g := impl.NewGuard()
	err := g.LoadIndex([]impl.Entry{
		{Tenant: "acme", ID: "o1", Owner: "u1"},
		{Tenant: "acme", ID: "o1", Owner: "u2"},
	})
	if !errors.Is(err, impl.ErrDuplicateEntry) {
		t.Fatalf("want ErrDuplicateEntry, got %v", err)
	}
}

func TestLoadIndexRejectsInvalidEntries(t *testing.T) {
	g := impl.NewGuard()
	cases := [][]impl.Entry{
		{{Tenant: "", ID: "o1", Owner: "u1"}},
		{{Tenant: "acme", ID: "", Owner: "u1"}},
		{{Tenant: "acme", ID: "o1", Owner: ""}},
	}
	for _, entries := range cases {
		if err := g.LoadIndex(entries); !errors.Is(err, impl.ErrInvalidEntry) {
			t.Fatalf("entries %+v: want ErrInvalidEntry, got %v", entries, err)
		}
	}
}

func TestLoadIndexReplacesSnapshotAtomically(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	subject := testSubject()
	grant, err := g.DecideOne(subject, "o1")
	if err != nil {
		t.Fatalf("DecideOne before reload: %v", err)
	}
	if !grant.Allowed || grant.Reason != "owner" {
		t.Fatalf("grant before reload = %+v, want owner", grant)
	}
	if err := g.LoadIndex([]impl.Entry{{Tenant: "acme", ID: "o1", Owner: "u2"}}); err != nil {
		t.Fatalf("second LoadIndex: %v", err)
	}
	grant, err = g.DecideOne(subject, "o1")
	if err != nil {
		t.Fatalf("DecideOne after reload: %v", err)
	}
	if grant.Allowed || grant.Reason != "forbidden" {
		t.Fatalf("grant after reload = %+v, want forbidden", grant)
	}
}

func TestAuthorizeRejectsEmptyBatch(t *testing.T) {
	g := impl.NewGuard()
	if _, err := g.Authorize(testSubject(), nil); !errors.Is(err, impl.ErrEmptyBatch) {
		t.Fatalf("nil batch: want ErrEmptyBatch, got %v", err)
	}
	if _, err := g.Authorize(testSubject(), []string{}); !errors.Is(err, impl.ErrEmptyBatch) {
		t.Fatalf("empty batch: want ErrEmptyBatch, got %v", err)
	}
}

func TestAuthorizeRejectsBatchOverLimit(t *testing.T) {
	g := impl.NewGuard()
	if got := g.BatchLimit(); got != 200 {
		t.Fatalf("BatchLimit() = %d, want 200", got)
	}
	ids := make([]string, 201)
	for i := range ids {
		ids[i] = fmt.Sprintf("o%d", i)
	}
	if _, err := g.Authorize(testSubject(), ids); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("want ErrBatchTooLarge, got %v", err)
	}
}

func TestAuthorizeRejectsBlankID(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	if _, err := g.Authorize(testSubject(), []string{"o1", "   "}); !errors.Is(err, impl.ErrInvalidID) {
		t.Fatalf("want ErrInvalidID, got %v", err)
	}
}

func TestAuthorizeReturnsOwnedGrantsInOrder(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	grants, err := g.Authorize(testSubject(), []string{"o2", "o1"})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if len(grants) != 2 {
		t.Fatalf("len(grants) = %d, want 2", len(grants))
	}
	if grants[0].ID != "o2" || grants[1].ID != "o1" {
		t.Fatalf("grant order = %q,%q, want o2,o1", grants[0].ID, grants[1].ID)
	}
	for _, grant := range grants {
		if !grant.Allowed || grant.Reason != "owner" || grant.Tenant != "acme" {
			t.Fatalf("grant = %+v, want allowed owner in acme", grant)
		}
	}
}

func TestAuthorizeDeduplicatesIDs(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	grants, err := g.Authorize(testSubject(), []string{"o1", "o2", "o1"})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if len(grants) != 2 {
		t.Fatalf("len(grants) = %d, want 2 after dedupe", len(grants))
	}
	if grants[0].ID != "o1" || grants[1].ID != "o2" {
		t.Fatalf("grant order = %q,%q, want o1,o2", grants[0].ID, grants[1].ID)
	}
}

func TestAuthorizeOtherOwnerForbidden(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	grants, err := g.Authorize(testSubject(), []string{"o9"})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if len(grants) != 1 {
		t.Fatalf("len(grants) = %d, want 1", len(grants))
	}
	if grants[0].Allowed || grants[0].Reason != "forbidden" {
		t.Fatalf("grant = %+v, want forbidden", grants[0])
	}
	if grants[0].Tenant != "acme" {
		t.Fatalf("grant tenant = %q, want acme", grants[0].Tenant)
	}
}

func TestAuthorizeMissingObjectNotFound(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	grants, err := g.Authorize(testSubject(), []string{"ghost"})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if len(grants) != 1 {
		t.Fatalf("len(grants) = %d, want 1", len(grants))
	}
	if grants[0].Allowed || grants[0].Reason != "not_found" {
		t.Fatalf("grant = %+v, want not_found", grants[0])
	}
	if grants[0].Tenant != "" {
		t.Fatalf("grant tenant = %q, want empty", grants[0].Tenant)
	}
}

func TestDecideOneReturnsOwnerGrant(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	grant, err := g.DecideOne(testSubject(), "o1")
	if err != nil {
		t.Fatalf("DecideOne: %v", err)
	}
	if !grant.Allowed || grant.Reason != "owner" || grant.ID != "o1" || grant.Tenant != "acme" {
		t.Fatalf("grant = %+v, want allowed owner o1 in acme", grant)
	}
	authorized, err := g.Authorize(testSubject(), []string{"o1"})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if len(authorized) != 1 || authorized[0] != grant {
		t.Fatalf("DecideOne and Authorize disagree: %+v vs %+v", grant, authorized)
	}
}

func TestUniformizeMapsAllowedTo200(t *testing.T) {
	g := impl.NewGuard()
	responses := g.Uniformize([]impl.ObjectGrant{
		{ID: "o1", Tenant: "acme", Allowed: true, Reason: "owner"},
		{ID: "o2", Tenant: "acme", Allowed: true, Reason: "owner"},
	})
	if len(responses) != 2 {
		t.Fatalf("len(responses) = %d, want 2", len(responses))
	}
	if responses[0].ID != "o1" || responses[1].ID != "o2" {
		t.Fatalf("response order = %q,%q, want o1,o2", responses[0].ID, responses[1].ID)
	}
	for _, response := range responses {
		if response.Status != 200 || response.Error != "" {
			t.Fatalf("response = %+v, want 200 with empty error", response)
		}
	}
}

func TestObserveBelowThresholdNormal(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	subject := testSubject()
	signal, err := g.Observe(subject, []string{"g1", "g2", "g3", "g4", "g5"})
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if signal != impl.SignalNormal {
		t.Fatalf("signal = %v, want SignalNormal", signal)
	}
	window := g.Window(subject)
	if window.Count != 5 {
		t.Fatalf("window count = %d, want 5", window.Count)
	}
	if window.Subject != "acme:u1" {
		t.Fatalf("window subject = %q, want acme:u1", window.Subject)
	}
}

func TestObserveAtThresholdSweeps(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	subject := testSubject()
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = fmt.Sprintf("s%d", i)
	}
	signal, err := g.Observe(subject, ids)
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if signal != impl.SignalSequentialSweep {
		t.Fatalf("signal = %v, want SignalSequentialSweep", signal)
	}
	if window := g.Window(subject); window.Count != 20 {
		t.Fatalf("window count = %d, want 20", window.Count)
	}
}

func TestConcurrentDecideOneConsistent(t *testing.T) {
	g := impl.NewGuard()
	loadAcmeIndex(t, g)
	subject := testSubject()
	const workers = 8
	const rounds = 20
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				grant, err := g.DecideOne(subject, "o1")
				if err != nil {
					errs <- err
					return
				}
				if !grant.Allowed || grant.Reason != "owner" {
					errs <- fmt.Errorf("grant = %+v", grant)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent DecideOne: %v", err)
	}
}
