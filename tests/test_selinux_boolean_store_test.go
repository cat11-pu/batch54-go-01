package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-06"
)

func newBooleanState(t *testing.T) *impl.BooleanState {
	t.Helper()
	defs := []impl.BooleanDef{
		{Name: "b1", Default: false},
		{Name: "b2", Default: true},
		{Name: "b3", Default: false},
	}
	rules := []impl.RuleDef{
		{ID: "r_exec", Terms: []impl.Term{{Ref: "b1"}}},
		{ID: "r_nested", Terms: []impl.Term{{Ref: "r_exec"}}},
	}
	st, err := impl.NewBooleanState(defs, rules)
	if err != nil {
		t.Fatalf("new state: %v", err)
	}
	return st
}

func containsString(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

func TestNewRejectsDuplicateBoolean(t *testing.T) {
	defs := []impl.BooleanDef{{Name: "b1", Default: false}, {Name: "b1", Default: true}}
	_, err := impl.NewBooleanState(defs, nil)
	if !errors.Is(err, impl.ErrDuplicateBoolean) {
		t.Fatalf("want ErrDuplicateBoolean, got %v", err)
	}
}

func TestNewRejectsDuplicateRule(t *testing.T) {
	defs := []impl.BooleanDef{{Name: "b1", Default: false}}
	rules := []impl.RuleDef{
		{ID: "r_same", Terms: []impl.Term{{Ref: "b1"}}},
		{ID: "r_same", Terms: []impl.Term{{Ref: "b1"}}},
	}
	_, err := impl.NewBooleanState(defs, rules)
	if !errors.Is(err, impl.ErrDuplicateRule) {
		t.Fatalf("want ErrDuplicateRule, got %v", err)
	}
}

func TestNewRejectsRuleCycle(t *testing.T) {
	defs := []impl.BooleanDef{{Name: "b1", Default: false}}
	rules := []impl.RuleDef{
		{ID: "r_a", Terms: []impl.Term{{Ref: "r_b"}}},
		{ID: "r_b", Terms: []impl.Term{{Ref: "r_a"}}},
	}
	_, err := impl.NewBooleanState(defs, rules)
	if !errors.Is(err, impl.ErrRuleCycle) {
		t.Fatalf("want ErrRuleCycle, got %v", err)
	}
}

func TestSetPendingUnknownBoolean(t *testing.T) {
	st := newBooleanState(t)
	err := st.SetPending("b_missing", true)
	if !errors.Is(err, impl.ErrUnknownBoolean) {
		t.Fatalf("want ErrUnknownBoolean, got %v", err)
	}
	if got := st.PendingCount(); got != 0 {
		t.Fatalf("pending count = %d, want 0", got)
	}
}

func TestCommitWithoutPending(t *testing.T) {
	st := newBooleanState(t)
	if _, err := st.Commit(); !errors.Is(err, impl.ErrNoPending) {
		t.Fatalf("want ErrNoPending, got %v", err)
	}
}

func TestCommitAppliesStagedValue(t *testing.T) {
	st := newBooleanState(t)
	if err := st.SetPending("b1", true); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	cs, err := st.Commit()
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	v, err := st.Active("b1")
	if err != nil {
		t.Fatalf("active: %v", err)
	}
	if !v {
		t.Fatalf("active(b1) = false, want true")
	}
	if len(cs.Booleans) != 1 || cs.Booleans[0] != "b1" {
		t.Fatalf("change set booleans = %v, want [b1]", cs.Booleans)
	}
	if got := st.PendingCount(); got != 0 {
		t.Fatalf("pending count after commit = %d, want 0", got)
	}
}

func TestRollbackDropsStagedValues(t *testing.T) {
	st := newBooleanState(t)
	if err := st.SetPending("b1", true); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	if err := st.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if _, err := st.Commit(); !errors.Is(err, impl.ErrNoPending) {
		t.Fatalf("want ErrNoPending after rollback, got %v", err)
	}
}

func TestSetPendingEqualToActiveCancels(t *testing.T) {
	st := newBooleanState(t)
	if err := st.SetPending("b2", true); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	if got := st.PendingCount(); got != 0 {
		t.Fatalf("pending count = %d, want 0", got)
	}
	if _, err := st.Commit(); !errors.Is(err, impl.ErrNoPending) {
		t.Fatalf("want ErrNoPending, got %v", err)
	}
}

func TestDefaultAndActiveLookup(t *testing.T) {
	st := newBooleanState(t)
	d, err := st.Default("b2")
	if err != nil {
		t.Fatalf("default b2: %v", err)
	}
	if !d {
		t.Fatalf("default(b2) = false, want true")
	}
	a, err := st.Active("b3")
	if err != nil {
		t.Fatalf("active b3: %v", err)
	}
	if a {
		t.Fatalf("active(b3) = true, want false")
	}
	if _, err := st.Active("b_missing"); !errors.Is(err, impl.ErrUnknownBoolean) {
		t.Fatalf("want ErrUnknownBoolean, got %v", err)
	}
}

func TestDependentsReturnsDirectRulesSorted(t *testing.T) {
	defs := []impl.BooleanDef{{Name: "b1", Default: false}, {Name: "b2", Default: false}}
	rules := []impl.RuleDef{
		{ID: "r_zeta", Terms: []impl.Term{{Ref: "b1"}}},
		{ID: "r_alpha", Terms: []impl.Term{{Ref: "b1"}, {Ref: "b2"}}},
		{ID: "r_down", Terms: []impl.Term{{Ref: "r_zeta"}}},
	}
	st, err := impl.NewBooleanState(defs, rules)
	if err != nil {
		t.Fatalf("new state: %v", err)
	}
	got := st.Dependents("b1")
	want := []string{"r_alpha", "r_zeta"}
	if len(got) != len(want) {
		t.Fatalf("dependents(b1) = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dependents[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRuleVerdictEvaluatesTerms(t *testing.T) {
	defs := []impl.BooleanDef{{Name: "b1", Default: false}, {Name: "b2", Default: false}}
	rules := []impl.RuleDef{
		{ID: "r_guard", Terms: []impl.Term{{Ref: "b1"}, {Ref: "b2", Neg: true}}},
	}
	st, err := impl.NewBooleanState(defs, rules)
	if err != nil {
		t.Fatalf("new state: %v", err)
	}
	v, err := st.RuleVerdict("r_guard")
	if err != nil {
		t.Fatalf("verdict: %v", err)
	}
	if v {
		t.Fatalf("verdict = true, want false")
	}
	if err := st.SetPending("b1", true); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	if _, err := st.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	v, err = st.RuleVerdict("r_guard")
	if err != nil {
		t.Fatalf("verdict after commit: %v", err)
	}
	if !v {
		t.Fatalf("verdict = false, want true")
	}
	if _, err := st.RuleVerdict("r_missing"); !errors.Is(err, impl.ErrUnknownRule) {
		t.Fatalf("want ErrUnknownRule, got %v", err)
	}
}

func TestCommitChangeSetListsChangedRule(t *testing.T) {
	st := newBooleanState(t)
	if err := st.SetPending("b1", true); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	cs, err := st.Commit()
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if !containsString(cs.Rules, "r_exec") {
		t.Fatalf("change set rules = %v, want it to contain r_exec", cs.Rules)
	}
	if !containsString(cs.Booleans, "b1") {
		t.Fatalf("change set booleans = %v, want it to contain b1", cs.Booleans)
	}
}

func TestReloadAppliesLocalDocument(t *testing.T) {
	st := newBooleanState(t)
	if err := st.SetPending("b1", true); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	if err := st.Reload([]byte("# managed\nb2=0\n")); err != nil {
		t.Fatalf("reload: %v", err)
	}
	v, err := st.Active("b2")
	if err != nil {
		t.Fatalf("active b2: %v", err)
	}
	if v {
		t.Fatalf("active(b2) = true, want false")
	}
	if _, err := st.Commit(); !errors.Is(err, impl.ErrNoPending) {
		t.Fatalf("want ErrNoPending after reload, got %v", err)
	}
}

func TestReloadRejectsUnknownBooleanAtomically(t *testing.T) {
	st := newBooleanState(t)
	err := st.Reload([]byte("b1=1\nb_missing=1\n"))
	if !errors.Is(err, impl.ErrInvalidLocal) {
		t.Fatalf("want ErrInvalidLocal, got %v", err)
	}
	v, err := st.Active("b1")
	if err != nil {
		t.Fatalf("active b1: %v", err)
	}
	if v {
		t.Fatalf("active(b1) = true, want false")
	}
}

func TestConcurrentCommitOnlyOneSucceeds(t *testing.T) {
	st := newBooleanState(t)
	if err := st.SetPending("b1", true); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	const goroutines = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	noPending := 0
	var other []error
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.Commit()
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				success++
			case errors.Is(err, impl.ErrNoPending):
				noPending++
			default:
				other = append(other, err)
			}
		}()
	}
	wg.Wait()
	if len(other) != 0 {
		t.Fatalf("unexpected commit errors: %v", other)
	}
	if success != 1 {
		t.Fatalf("successful commits = %d, want 1", success)
	}
	if noPending != goroutines-1 {
		t.Fatalf("ErrNoPending commits = %d, want %d", noPending, goroutines-1)
	}
}
