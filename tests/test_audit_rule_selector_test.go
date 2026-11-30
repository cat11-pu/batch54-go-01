package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-07"
)

func keySet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	return set
}

func TestAddRuleAssignsSequentialIDs(t *testing.T) {
	f := impl.NewAuditFilter()
	specs := []impl.FilterRule{
		{Syscall: "execve", Keys: []string{"exec"}},
		{Syscall: "openat", Keys: []string{"open"}},
		{Syscall: "execve", Keys: []string{"shell"}},
	}
	for i, spec := range specs {
		id, err := f.AddRule(spec)
		if err != nil {
			t.Fatalf("add rule %d: %v", i, err)
		}
		if want := impl.RuleID(i + 1); id != want {
			t.Fatalf("rule %d id = %d, want %d", i, id, want)
		}
	}
}

func TestAddRuleRejectsEmptySyscall(t *testing.T) {
	f := impl.NewAuditFilter()
	if _, err := f.AddRule(impl.FilterRule{Keys: []string{"exec"}}); !errors.Is(err, impl.ErrInvalidRule) {
		t.Fatalf("want ErrInvalidRule, got %v", err)
	}
	if got := f.Len(); got != 0 {
		t.Fatalf("len = %d, want 0", got)
	}
}

func TestBucketCapacityLimit(t *testing.T) {
	f := impl.NewAuditFilter()
	for i := 0; i < 128; i++ {
		if _, err := f.AddRule(impl.FilterRule{Syscall: "execve", Keys: []string{fmt.Sprintf("k%d", i)}}); err != nil {
			t.Fatalf("add rule %d: %v", i, err)
		}
	}
	if _, err := f.AddRule(impl.FilterRule{Syscall: "execve", Keys: []string{"overflow"}}); !errors.Is(err, impl.ErrBucketFull) {
		t.Fatalf("want ErrBucketFull, got %v", err)
	}
	if _, err := f.AddRule(impl.FilterRule{Syscall: "openat", Keys: []string{"open"}}); err != nil {
		t.Fatalf("other bucket must still accept rules: %v", err)
	}
}

func TestDeleteRemovesRule(t *testing.T) {
	f := impl.NewAuditFilter()
	id, err := f.AddRule(impl.FilterRule{Syscall: "execve", Keys: []string{"exec"}})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := f.Delete(id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := f.Rule(id); ok {
		t.Fatalf("deleted rule is still visible")
	}
	res, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve"})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if len(res.Matched) != 0 || len(res.Keys) != 0 {
		t.Fatalf("deleted rule still matched: %+v", res)
	}
}

func TestDeleteTwiceReturnsUnknown(t *testing.T) {
	f := impl.NewAuditFilter()
	id, err := f.AddRule(impl.FilterRule{Syscall: "execve", Keys: []string{"exec"}})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := f.Delete(id); err != nil {
		t.Fatalf("first delete: %v", err)
	}
	if err := f.Delete(id); !errors.Is(err, impl.ErrUnknownRule) {
		t.Fatalf("second delete: want ErrUnknownRule, got %v", err)
	}
}

func TestMatchCollectsKeysFromMatchingRules(t *testing.T) {
	f := impl.NewAuditFilter()
	first, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"k_zeta"}})
	if err != nil {
		t.Fatalf("add first: %v", err)
	}
	second, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"k_alpha"}})
	if err != nil {
		t.Fatalf("add second: %v", err)
	}
	res, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve", PID: 42, UID: 0})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if res.Excluded {
		t.Fatalf("excluded = true, want false")
	}
	set := keySet(res.Keys)
	if len(set) != 2 || !set["k_alpha"] || !set["k_zeta"] {
		t.Fatalf("keys = %v, want k_alpha and k_zeta", res.Keys)
	}
	if len(res.Matched) != 2 {
		t.Fatalf("matched = %v, want 2 rules", res.Matched)
	}
	if res.Matched[0] != first || res.Matched[1] != second {
		t.Fatalf("matched order = %v, want [%d %d]", res.Matched, first, second)
	}
}

func TestMatchSkipsArchMismatch(t *testing.T) {
	f := impl.NewAuditFilter()
	if _, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b32", Keys: []string{"exec32"}}); err != nil {
		t.Fatalf("add: %v", err)
	}
	res, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve"})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if len(res.Matched) != 0 || len(res.Keys) != 0 {
		t.Fatalf("arch mismatch must not match: %+v", res)
	}
}

func TestMatchRejectsEmptySyscall(t *testing.T) {
	f := impl.NewAuditFilter()
	if _, err := f.Match(impl.AuditRecord{Arch: "b64"}); !errors.Is(err, impl.ErrInvalidRec) {
		t.Fatalf("want ErrInvalidRec, got %v", err)
	}
}

func TestNeverOnlyRuleExcludes(t *testing.T) {
	f := impl.NewAuditFilter()
	id, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"exec"}, Never: true})
	if err != nil {
		t.Fatalf("add never rule: %v", err)
	}
	res, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve"})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if !res.Excluded {
		t.Fatalf("excluded = false, want true")
	}
	if len(res.Keys) != 0 {
		t.Fatalf("keys = %v, want none", res.Keys)
	}
	if len(res.Matched) != 1 || res.Matched[0] != id {
		t.Fatalf("matched = %v, want [%d]", res.Matched, id)
	}
}

func TestOrderMovesRulesToFront(t *testing.T) {
	f := impl.NewAuditFilter()
	first, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"k1"}})
	if err != nil {
		t.Fatalf("add first: %v", err)
	}
	second, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"k2"}})
	if err != nil {
		t.Fatalf("add second: %v", err)
	}
	if err := f.Order([]impl.RuleID{second}); err != nil {
		t.Fatalf("order: %v", err)
	}
	res, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve"})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if len(res.Matched) != 2 || res.Matched[0] != second || res.Matched[1] != first {
		t.Fatalf("matched = %v, want [%d %d]", res.Matched, second, first)
	}
}

func TestOrderRejectsCrossBucket(t *testing.T) {
	f := impl.NewAuditFilter()
	execID, err := f.AddRule(impl.FilterRule{Syscall: "execve", Keys: []string{"exec"}})
	if err != nil {
		t.Fatalf("add exec: %v", err)
	}
	openID, err := f.AddRule(impl.FilterRule{Syscall: "openat", Keys: []string{"open"}})
	if err != nil {
		t.Fatalf("add open: %v", err)
	}
	if err := f.Order([]impl.RuleID{execID, openID}); !errors.Is(err, impl.ErrCrossBucket) {
		t.Fatalf("want ErrCrossBucket, got %v", err)
	}
}

func TestReloadReplacesRuleSet(t *testing.T) {
	f := impl.NewAuditFilter()
	if _, err := f.AddRule(impl.FilterRule{Syscall: "openat", Keys: []string{"old"}}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := f.Reload([]byte("# hot reload\nsyscall=execve arch=b64 keys=exec,shell\n")); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := f.Len(); got != 1 {
		t.Fatalf("len = %d, want 1", got)
	}
	old, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "openat"})
	if err != nil {
		t.Fatalf("match old: %v", err)
	}
	if len(old.Matched) != 0 {
		t.Fatalf("old rule survived reload: %+v", old)
	}
	fresh, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve"})
	if err != nil {
		t.Fatalf("match new: %v", err)
	}
	set := keySet(fresh.Keys)
	if len(set) != 2 || !set["exec"] || !set["shell"] {
		t.Fatalf("keys = %v, want exec and shell", fresh.Keys)
	}
}

func TestReloadInvalidSpecKeepsRules(t *testing.T) {
	f := impl.NewAuditFilter()
	if _, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"exec"}}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := f.Reload([]byte("this line has no syscall field\n")); !errors.Is(err, impl.ErrInvalidSpec) {
		t.Fatalf("want ErrInvalidSpec, got %v", err)
	}
	res, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve"})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if len(res.Matched) != 1 {
		t.Fatalf("matched = %v, want the previous rule", res.Matched)
	}
}

func TestDisabledRuleSkippedAndListed(t *testing.T) {
	f := impl.NewAuditFilter()
	first, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"k1"}})
	if err != nil {
		t.Fatalf("add first: %v", err)
	}
	second, err := f.AddRule(impl.FilterRule{Syscall: "execve", Arch: "b64", Keys: []string{"k2"}})
	if err != nil {
		t.Fatalf("add second: %v", err)
	}
	if err := f.SetEnabled(second, false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	disabled := f.Disabled()
	if len(disabled) != 1 || disabled[0] != second {
		t.Fatalf("disabled = %v, want [%d]", disabled, second)
	}
	res, err := f.Match(impl.AuditRecord{Arch: "b64", Syscall: "execve"})
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if len(res.Matched) != 1 || res.Matched[0] != first {
		t.Fatalf("matched = %v, want [%d]", res.Matched, first)
	}
}

func TestConcurrentAddAssignsUniqueIDs(t *testing.T) {
	f := impl.NewAuditFilter()
	const goroutines = 40
	ids := make(chan impl.RuleID, goroutines)
	errs := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id, err := f.AddRule(impl.FilterRule{
				Syscall: fmt.Sprintf("sys_%d", n),
				Keys:    []string{fmt.Sprintf("k_%d", n)},
			})
			if err != nil {
				errs <- err
				return
			}
			ids <- id
		}(i)
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent add: %v", err)
	}
	seen := make(map[impl.RuleID]bool, goroutines)
	for id := range ids {
		if id == 0 {
			t.Fatalf("rule id 0 must not be assigned")
		}
		if seen[id] {
			t.Fatalf("duplicate rule id %d", id)
		}
		seen[id] = true
	}
	if len(seen) != goroutines {
		t.Fatalf("unique ids = %d, want %d", len(seen), goroutines)
	}
	if got := f.Len(); got != goroutines {
		t.Fatalf("len = %d, want %d", got, goroutines)
	}
}
