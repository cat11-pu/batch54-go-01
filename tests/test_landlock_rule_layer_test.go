package task

import (
	"errors"
	"fmt"
	"testing"

	impl "gsb/batch54-go-safety-d-05"
)

func mustLayer(t *testing.T, handled impl.AccessMask) *impl.PathGrant {
	t.Helper()
	g, err := impl.NewLayer(handled)
	if err != nil || g == nil {
		t.Fatalf("NewLayer: %v", err)
	}
	return g
}

func mustInherit(t *testing.T, parent *impl.PathGrant) *impl.PathGrant {
	t.Helper()
	child, err := impl.Inherit(parent)
	if err != nil || child == nil {
		t.Fatalf("Inherit: %v", err)
	}
	return child
}

func TestNewLayerRejectsZeroMask(t *testing.T) {
	if _, err := impl.NewLayer(0); !errors.Is(err, impl.ErrBadMask) {
		t.Fatalf("want ErrBadMask, got %v", err)
	}
}

func TestNewLayerRejectsUnknownBits(t *testing.T) {
	if _, err := impl.NewLayer(impl.AccessRead | impl.AccessMask(0x80000000)); !errors.Is(err, impl.ErrBadMask) {
		t.Fatalf("want ErrBadMask, got %v", err)
	}
}

func TestAddRuleRejectsRelativePath(t *testing.T) {
	g := mustLayer(t, impl.AccessAll)
	if err := g.AddRule("etc/passwd", impl.AccessRead); !errors.Is(err, impl.ErrBadPath) {
		t.Fatalf("want ErrBadPath for relative path, got %v", err)
	}
	if err := g.AddRule("", impl.AccessRead); !errors.Is(err, impl.ErrBadPath) {
		t.Fatalf("want ErrBadPath for empty path, got %v", err)
	}
}

func TestAddRuleRejectsAccessOutsideHandled(t *testing.T) {
	g := mustLayer(t, impl.AccessRead)
	if err := g.AddRule("/data", impl.AccessWrite); !errors.Is(err, impl.ErrAccessNotHandled) {
		t.Fatalf("want ErrAccessNotHandled, got %v", err)
	}
	if err := g.AddRule("/data", 0); !errors.Is(err, impl.ErrAccessNotHandled) {
		t.Fatalf("want ErrAccessNotHandled for empty access, got %v", err)
	}
}

func TestCheckGrantsDescendantOfRulePath(t *testing.T) {
	g := mustLayer(t, impl.AccessRead|impl.AccessWrite)
	if err := g.AddRule("/a", impl.AccessRead); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	ok, err := g.Check("/a/b/c", impl.AccessRead)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !ok {
		t.Fatal("rule on /a must grant read below it")
	}
}

func TestCheckDeniesPathWithoutRule(t *testing.T) {
	g := mustLayer(t, impl.AccessRead)
	if err := g.AddRule("/a", impl.AccessRead); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	ok, err := g.Check("/etc/passwd", impl.AccessRead)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if ok {
		t.Fatal("path outside every grant must be denied")
	}
}

func TestAddRuleEnforcesRuleLimit(t *testing.T) {
	g := mustLayer(t, impl.AccessAll)
	for i := 0; i < impl.MaxRules; i++ {
		if err := g.AddRule(fmt.Sprintf("/d/%d", i), impl.AccessRead); err != nil {
			t.Fatalf("AddRule %d: %v", i, err)
		}
	}
	if got := g.RuleCount(); got != impl.MaxRules {
		t.Fatalf("want %d rules, got %d", impl.MaxRules, got)
	}
	if err := g.AddRule("/d/overflow", impl.AccessRead); !errors.Is(err, impl.ErrRuleLimit) {
		t.Fatalf("want ErrRuleLimit, got %v", err)
	}
}

func TestInheritRejectsNilParent(t *testing.T) {
	if _, err := impl.Inherit(nil); !errors.Is(err, impl.ErrNilLayer) {
		t.Fatalf("want ErrNilLayer, got %v", err)
	}
}

func TestInheritEnforcesMaxDepth(t *testing.T) {
	cur := mustLayer(t, impl.AccessAll)
	for i := 0; i < impl.MaxDepth-1; i++ {
		cur = mustInherit(t, cur)
	}
	if got := cur.Depth(); got != impl.MaxDepth {
		t.Fatalf("want depth %d, got %d", impl.MaxDepth, got)
	}
	if _, err := impl.Inherit(cur); !errors.Is(err, impl.ErrTooDeep) {
		t.Fatalf("want ErrTooDeep, got %v", err)
	}
}

func TestDepthReportsChainLength(t *testing.T) {
	root := mustLayer(t, impl.AccessRead)
	child := mustInherit(t, root)
	if got := root.Depth(); got != 1 {
		t.Fatalf("want root depth 1, got %d", got)
	}
	if got := child.Depth(); got != 2 {
		t.Fatalf("want child depth 2, got %d", got)
	}
	if child.Parent() != root {
		t.Fatal("child does not point at its parent")
	}
}

func TestCheckAcrossTwoLayersRequiresBothGrants(t *testing.T) {
	parent := mustLayer(t, impl.AccessAll)
	if err := parent.AddRule("/srv", impl.AccessRead); err != nil {
		t.Fatalf("parent AddRule: %v", err)
	}
	child := mustInherit(t, parent)
	ok, err := child.Check("/srv/data", impl.AccessRead)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if ok {
		t.Fatal("child layer without its own grant must not allow read")
	}
	if err := child.AddRule("/srv/data", impl.AccessRead); err != nil {
		t.Fatalf("child AddRule: %v", err)
	}
	ok, err = child.Check("/srv/data", impl.AccessRead)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !ok {
		t.Fatal("both layers grant read, want allowed")
	}
}

func TestRestrictSealsLayerAgainstNewRules(t *testing.T) {
	g := mustLayer(t, impl.AccessAll)
	if err := g.AddRule("/a", impl.AccessRead); err != nil {
		t.Fatalf("AddRule: %v", err)
	}
	if err := impl.Restrict(g); err != nil {
		t.Fatalf("Restrict: %v", err)
	}
	if err := g.AddRule("/b", impl.AccessRead); !errors.Is(err, impl.ErrSealed) {
		t.Fatalf("want ErrSealed, got %v", err)
	}
	ok, err := g.Check("/a/child", impl.AccessRead)
	if err != nil {
		t.Fatalf("Check after seal: %v", err)
	}
	if !ok {
		t.Fatal("sealing must not drop existing rules")
	}
}

func TestRestrictRejectsNilLayer(t *testing.T) {
	if err := impl.Restrict(nil); !errors.Is(err, impl.ErrNilLayer) {
		t.Fatalf("want ErrNilLayer, got %v", err)
	}
}

func TestHandledReturnsConfiguredMask(t *testing.T) {
	g := mustLayer(t, impl.AccessRead|impl.AccessWrite)
	if got := g.Handled(); got != impl.AccessRead|impl.AccessWrite {
		t.Fatalf("handled mask mismatch: %d", got)
	}
	if !g.Handles(impl.AccessRead) {
		t.Fatal("layer must handle read")
	}
	if g.Handles(impl.AccessExecute) {
		t.Fatal("layer must not handle execute")
	}
}

func TestCheckRejectsBadAccessMask(t *testing.T) {
	g := mustLayer(t, impl.AccessAll)
	if _, err := g.Check("/a", impl.AccessMask(0x80000000)); !errors.Is(err, impl.ErrBadMask) {
		t.Fatalf("want ErrBadMask, got %v", err)
	}
}
