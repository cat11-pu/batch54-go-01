package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-25"
)

// charRule 构造一条字符设备规则。
func charRule(major, minor uint32, allow bool, perm impl.Perm) impl.DeviceRule {
	return impl.DeviceRule{Type: impl.DeviceChar, Major: major, Minor: minor, Perm: perm, Allow: allow}
}

func TestParseRuleReadsDeviceRule(t *testing.T) {
	r, err := impl.ParseRule("c 1:3 rwm")
	if err != nil {
		t.Fatalf("ParseRule: %v", err)
	}
	if r.All {
		t.Fatal("device rule must not set All")
	}
	if r.Type != impl.DeviceChar || r.Major != 1 || r.Minor != 3 {
		t.Fatalf("rule = %d %d:%d, want c 1:3", r.Type, r.Major, r.Minor)
	}
	if r.Perm != impl.PermRead|impl.PermWrite|impl.PermMknod {
		t.Fatalf("perm = %v, want rwm", r.Perm)
	}
	if !r.Allow {
		t.Fatal("parsed rule must allow")
	}
}

func TestParseRuleParsesAll(t *testing.T) {
	r, err := impl.ParseRule("a")
	if err != nil {
		t.Fatalf("ParseRule(a): %v", err)
	}
	if !r.All {
		t.Fatal("All = false, want true")
	}
	if !r.Allow {
		t.Fatal("Allow = false, want true")
	}
}

func TestParseRuleRejectsMissingPermission(t *testing.T) {
	if _, err := impl.ParseRule("c 1:3"); !errors.Is(err, impl.ErrBadRule) {
		t.Fatalf("missing perm: want ErrBadRule, got %v", err)
	}
	if _, err := impl.ParseRule("c 1:3 rw x"); !errors.Is(err, impl.ErrBadRule) {
		t.Fatalf("extra field: want ErrBadRule, got %v", err)
	}
}

func TestParseRuleRejectsUnknownType(t *testing.T) {
	if _, err := impl.ParseRule("d 1:3 r"); !errors.Is(err, impl.ErrBadRule) {
		t.Fatalf("type d: want ErrBadRule, got %v", err)
	}
	if _, err := impl.ParseRule("c 1:3 xyz"); !errors.Is(err, impl.ErrBadRule) {
		t.Fatalf("bad perm letter: want ErrBadRule, got %v", err)
	}
	if _, err := impl.ParseRule(""); !errors.Is(err, impl.ErrBadRule) {
		t.Fatalf("empty line: want ErrBadRule, got %v", err)
	}
}

func TestAddRuleRejectsZeroPerm(t *testing.T) {
	e := impl.NewEngine()
	if _, err := e.AddRule(impl.DeviceRule{Type: impl.DeviceChar, Major: 1, Minor: 3}); !errors.Is(err, impl.ErrBadRule) {
		t.Fatalf("zero perm: want ErrBadRule, got %v", err)
	}
	if _, err := e.AddRule(impl.DeviceRule{Type: impl.DeviceType('x'), Major: 1, Minor: 3, Perm: impl.PermRead}); !errors.Is(err, impl.ErrBadRule) {
		t.Fatalf("bad type: want ErrBadRule, got %v", err)
	}
}

func TestAddRuleAssignsIncreasingIDs(t *testing.T) {
	e := impl.NewEngine()
	first, err := e.AddRule(charRule(1, 3, true, impl.PermRead|impl.PermWrite))
	if err != nil {
		t.Fatalf("first AddRule: %v", err)
	}
	second, err := e.AddRule(charRule(2, 0, true, impl.PermRead))
	if err != nil {
		t.Fatalf("second AddRule: %v", err)
	}
	if first != 1 {
		t.Fatalf("first ID = %d, want 1", first)
	}
	if second != 2 {
		t.Fatalf("second ID = %d, want 2", second)
	}
}

func TestCompileBuildsEngineWithRules(t *testing.T) {
	rules := []impl.DeviceRule{
		charRule(1, 3, true, impl.PermRead|impl.PermWrite),
		charRule(2, 0, false, impl.PermRead|impl.PermWrite),
	}
	e, err := impl.Compile(rules)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	got := e.Rules()
	if len(got) != 2 {
		t.Fatalf("Rules len = %d, want 2", len(got))
	}
	if got[0].Major != 1 || got[1].Major != 2 {
		t.Fatalf("rule order = %d,%d, want 1,2", got[0].Major, got[1].Major)
	}
}

func TestCompileRejectsTooManyRules(t *testing.T) {
	rules := make([]impl.DeviceRule, 0, impl.MaxRules+1)
	for i := 0; i <= impl.MaxRules; i++ {
		rules = append(rules, charRule(uint32(i), 0, true, impl.PermRead))
	}
	if _, err := impl.Compile(rules); !errors.Is(err, impl.ErrTooManyRules) {
		t.Fatalf("want ErrTooManyRules, got %v", err)
	}
}

func TestAllowGrantsMatchingPermission(t *testing.T) {
	e := impl.NewEngine()
	if _, err := e.AddRule(charRule(1, 3, true, impl.PermRead|impl.PermWrite)); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	allowed, err := e.Allow(impl.Device{Type: impl.DeviceChar, Major: 1, Minor: 3, Perm: impl.PermRead | impl.PermWrite})
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if !allowed {
		t.Fatal("read-write access on rw rule must be allowed")
	}
}

func TestAllowDeniesMissingPermission(t *testing.T) {
	e := impl.NewEngine()
	if _, err := e.AddRule(charRule(1, 3, true, impl.PermRead|impl.PermWrite)); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	allowed, err := e.Allow(impl.Device{Type: impl.DeviceChar, Major: 1, Minor: 3, Perm: impl.PermRead | impl.PermMknod})
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if allowed {
		t.Fatal("mknod is not covered by rw rule, must be denied")
	}
}

func TestAllowDeniesUnmatchedDevice(t *testing.T) {
	e := impl.NewEngine()
	if _, err := e.AddRule(charRule(1, 3, true, impl.PermRead|impl.PermWrite)); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	allowed, err := e.Allow(impl.Device{Type: impl.DeviceChar, Major: 2, Minor: 3, Perm: impl.PermRead})
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if allowed {
		t.Fatal("unmatched device must fall back to deny")
	}
}

func TestDefaultAllowChangesFallback(t *testing.T) {
	e := impl.NewEngine()
	dev := impl.Device{Type: impl.DeviceBlock, Major: 8, Minor: 1, Perm: impl.PermRead}
	allowed, err := e.Allow(dev)
	if err != nil {
		t.Fatalf("Allow: %v", err)
	}
	if allowed {
		t.Fatal("default fallback must be deny")
	}
	if err := e.Default(true); err != nil {
		t.Fatalf("Default(true): %v", err)
	}
	allowed, err = e.Allow(dev)
	if err != nil {
		t.Fatalf("Allow after Default: %v", err)
	}
	if !allowed {
		t.Fatal("after Default(true) unmatched device must be allowed")
	}
}

func TestAllowRejectsUnknownDeviceType(t *testing.T) {
	e := impl.NewEngine()
	_, err := e.Allow(impl.Device{Type: impl.DeviceType('x'), Major: 1, Minor: 1, Perm: impl.PermRead})
	if !errors.Is(err, impl.ErrBadDevice) {
		t.Fatalf("want ErrBadDevice, got %v", err)
	}
}

func TestRemoveDeletesRule(t *testing.T) {
	e := impl.NewEngine()
	id, err := e.AddRule(charRule(1, 3, true, impl.PermRead|impl.PermWrite))
	if err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	if err := e.Remove(id); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	allowed, err := e.Allow(impl.Device{Type: impl.DeviceChar, Major: 1, Minor: 3, Perm: impl.PermRead})
	if err != nil {
		t.Fatalf("Allow after remove: %v", err)
	}
	if allowed {
		t.Fatal("removed rule must no longer allow access")
	}
	if err := e.Remove(id); !errors.Is(err, impl.ErrNoRule) {
		t.Fatalf("second Remove: want ErrNoRule, got %v", err)
	}
}

func TestRulesReturnsInsertionOrder(t *testing.T) {
	e := impl.NewEngine()
	for _, major := range []uint32{3, 1, 2} {
		if _, err := e.AddRule(charRule(major, 0, true, impl.PermRead)); err != nil {
			t.Fatalf("AddRule(%d): %v", major, err)
		}
	}
	got := e.Rules()
	if len(got) != 3 {
		t.Fatalf("Rules len = %d, want 3", len(got))
	}
	for i, want := range []uint32{3, 1, 2} {
		if got[i].Major != want {
			t.Fatalf("rule %d major = %d, want %d", i, got[i].Major, want)
		}
	}
}
