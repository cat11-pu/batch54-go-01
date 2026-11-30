package task

import (
	"errors"
	"fmt"
	"testing"

	impl "gsb/batch54-go-safety-d-04"
)

func mustResolver(t *testing.T) *impl.PolicyResolver {
	t.Helper()
	r := impl.NewPolicyResolver()
	if r == nil {
		t.Fatal("nil resolver")
	}
	return r
}

func loadProgram(t *testing.T, r *impl.PolicyResolver, name string, prio int, ret impl.Decision) *impl.Program {
	t.Helper()
	p, err := r.Load(name, prio, ret)
	if err != nil || p == nil {
		t.Fatalf("Load(%s): %v", name, err)
	}
	return p
}

func attachBinding(t *testing.T, r *impl.PolicyResolver, h impl.Hook, k impl.ObjKind, p *impl.Program) impl.BindID {
	t.Helper()
	id, err := r.Attach(h, k, p)
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	return id
}

func evalDecision(t *testing.T, r *impl.PolicyResolver, h impl.Hook, k impl.ObjKind) impl.Decision {
	t.Helper()
	dec, err := r.Evaluate(h, k, impl.Args{UID: 1000, Mask: 1})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	return dec
}

func TestLoadRejectsEmptyName(t *testing.T) {
	r := mustResolver(t)
	if _, err := r.Load("", 1, impl.DecisionAllow); !errors.Is(err, impl.ErrInvalidProgram) {
		t.Fatalf("want ErrInvalidProgram, got %v", err)
	}
}

func TestLoadRejectsInvalidDecision(t *testing.T) {
	r := mustResolver(t)
	if _, err := r.Load("p1", 1, impl.DecisionNone); !errors.Is(err, impl.ErrInvalidProgram) {
		t.Fatalf("want ErrInvalidProgram, got %v", err)
	}
}

func TestLoadRejectsDuplicateName(t *testing.T) {
	r := mustResolver(t)
	if _, err := r.Load("p1", 1, impl.DecisionAllow); err != nil {
		t.Fatalf("first Load: %v", err)
	}
	if _, err := r.Load("p1", 2, impl.DecisionDeny); !errors.Is(err, impl.ErrDuplicateName) {
		t.Fatalf("want ErrDuplicateName, got %v", err)
	}
}

func TestAttachRejectsUnknownHook(t *testing.T) {
	r := mustResolver(t)
	p := loadProgram(t, r, "p1", 1, impl.DecisionAllow)
	if _, err := r.Attach(impl.Hook("file_close"), impl.ObjFile, p); !errors.Is(err, impl.ErrInvalidHook) {
		t.Fatalf("want ErrInvalidHook, got %v", err)
	}
}

func TestAttachVisibleOnlyAfterSwap(t *testing.T) {
	r := mustResolver(t)
	p := loadProgram(t, r, "p1", 1, impl.DecisionAllow)
	id := attachBinding(t, r, impl.HookFileOpen, impl.ObjFile, p)
	if id == 0 {
		t.Fatal("zero bind id")
	}
	if _, err := r.Evaluate(impl.HookFileOpen, impl.ObjFile, impl.Args{UID: 1000}); !errors.Is(err, impl.ErrNoBinding) {
		t.Fatalf("staged binding must stay unpublished, got %v", err)
	}
	if err := r.Swap(1); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	if got := evalDecision(t, r, impl.HookFileOpen, impl.ObjFile); got != impl.DecisionAllow {
		t.Fatalf("want DecisionAllow, got %v", got)
	}
	if got := r.Generation(); got != 1 {
		t.Fatalf("want generation 1, got %d", got)
	}
}

func TestAttachRejectsDuplicateBinding(t *testing.T) {
	r := mustResolver(t)
	p := loadProgram(t, r, "p1", 1, impl.DecisionAllow)
	attachBinding(t, r, impl.HookFileOpen, impl.ObjFile, p)
	if _, err := r.Attach(impl.HookFileOpen, impl.ObjFile, p); !errors.Is(err, impl.ErrDuplicateBinding) {
		t.Fatalf("want ErrDuplicateBinding, got %v", err)
	}
}

func TestAttachRejectsTableFull(t *testing.T) {
	r := mustResolver(t)
	for i := 0; i < 64; i++ {
		p := loadProgram(t, r, fmt.Sprintf("p%d", i), i, impl.DecisionAllow)
		attachBinding(t, r, impl.HookFileOpen, impl.ObjFile, p)
	}
	p := loadProgram(t, r, "overflow", 99, impl.DecisionAllow)
	if _, err := r.Attach(impl.HookFileOpen, impl.ObjFile, p); !errors.Is(err, impl.ErrTableFull) {
		t.Fatalf("want ErrTableFull, got %v", err)
	}
}

func TestDetachVisibleOnlyAfterSwap(t *testing.T) {
	r := mustResolver(t)
	p := loadProgram(t, r, "p1", 1, impl.DecisionAllow)
	id := attachBinding(t, r, impl.HookFileOpen, impl.ObjFile, p)
	if err := r.Swap(1); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	if got := evalDecision(t, r, impl.HookFileOpen, impl.ObjFile); got != impl.DecisionAllow {
		t.Fatalf("want DecisionAllow before detach publish, got %v", got)
	}
	if err := r.Detach(id); err != nil {
		t.Fatalf("Detach: %v", err)
	}
	if got := evalDecision(t, r, impl.HookFileOpen, impl.ObjFile); got != impl.DecisionAllow {
		t.Fatalf("detach must stay unpublished, got %v", got)
	}
	if err := r.Swap(2); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	if _, err := r.Evaluate(impl.HookFileOpen, impl.ObjFile, impl.Args{}); !errors.Is(err, impl.ErrNoBinding) {
		t.Fatalf("want ErrNoBinding after published detach, got %v", err)
	}
}

func TestDetachRejectsUnknownID(t *testing.T) {
	r := mustResolver(t)
	if err := r.Detach(impl.BindID(4242)); !errors.Is(err, impl.ErrUnknownBinding) {
		t.Fatalf("want ErrUnknownBinding, got %v", err)
	}
}

func TestSwapRejectsStaleGeneration(t *testing.T) {
	r := mustResolver(t)
	if err := r.Swap(1); err != nil {
		t.Fatalf("Swap(1): %v", err)
	}
	if got := r.Generation(); got != 1 {
		t.Fatalf("want generation 1, got %d", got)
	}
	if err := r.Swap(1); !errors.Is(err, impl.ErrBadGeneration) {
		t.Fatalf("want ErrBadGeneration for equal generation, got %v", err)
	}
	if err := r.Swap(0); !errors.Is(err, impl.ErrBadGeneration) {
		t.Fatalf("want ErrBadGeneration for lower generation, got %v", err)
	}
}

func TestEvaluateSingleDenyProgram(t *testing.T) {
	r := mustResolver(t)
	p := loadProgram(t, r, "deny-all", 5, impl.DecisionDeny)
	attachBinding(t, r, impl.HookFileOpen, impl.ObjFile, p)
	if err := r.Swap(1); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	if got := evalDecision(t, r, impl.HookFileOpen, impl.ObjFile); got != impl.DecisionDeny {
		t.Fatalf("want DecisionDeny, got %v", got)
	}
}

func TestEvaluateRejectsUnknownHook(t *testing.T) {
	r := mustResolver(t)
	if _, err := r.Evaluate(impl.Hook("file_close"), impl.ObjFile, impl.Args{}); !errors.Is(err, impl.ErrInvalidHook) {
		t.Fatalf("want ErrInvalidHook, got %v", err)
	}
}

func TestEvaluateReturnsErrNoBinding(t *testing.T) {
	r := mustResolver(t)
	if err := r.Swap(1); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	if _, err := r.Evaluate(impl.HookSocketConnect, impl.ObjSocket, impl.Args{}); !errors.Is(err, impl.ErrNoBinding) {
		t.Fatalf("want ErrNoBinding, got %v", err)
	}
}

func TestAbortDiscardsStagedChanges(t *testing.T) {
	r := mustResolver(t)
	p := loadProgram(t, r, "p1", 1, impl.DecisionAllow)
	attachBinding(t, r, impl.HookFileOpen, impl.ObjFile, p)
	if r.Staged() != 1 {
		t.Fatalf("want 1 staged binding, got %d", r.Staged())
	}
	if err := r.Abort(); err != nil {
		t.Fatalf("Abort: %v", err)
	}
	if r.Staged() != 0 {
		t.Fatalf("want empty staged table, got %d", r.Staged())
	}
	if err := r.Swap(1); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	if _, err := r.Evaluate(impl.HookFileOpen, impl.ObjFile, impl.Args{}); !errors.Is(err, impl.ErrNoBinding) {
		t.Fatalf("want ErrNoBinding after abort, got %v", err)
	}
}

func TestBindingsListsIDsForHook(t *testing.T) {
	r := mustResolver(t)
	p1 := loadProgram(t, r, "p1", 2, impl.DecisionAllow)
	p2 := loadProgram(t, r, "p2", 1, impl.DecisionAllow)
	id1 := attachBinding(t, r, impl.HookFileOpen, impl.ObjFile, p1)
	id2 := attachBinding(t, r, impl.HookTaskAlloc, impl.ObjTask, p2)
	if err := r.Swap(1); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	fileIDs := r.Bindings(impl.HookFileOpen)
	if len(fileIDs) != 1 || fileIDs[0] != id1 {
		t.Fatalf("unexpected file_open bindings: %v", fileIDs)
	}
	taskIDs := r.Bindings(impl.HookTaskAlloc)
	if len(taskIDs) != 1 || taskIDs[0] != id2 {
		t.Fatalf("unexpected task_alloc bindings: %v", taskIDs)
	}
	if got := r.Bindings(impl.HookSocketConnect); len(got) != 0 {
		t.Fatalf("want no socket_connect bindings, got %v", got)
	}
	b, ok := r.Binding(id1)
	if !ok {
		t.Fatalf("binding %d not found", id1)
	}
	if b.Hook != impl.HookFileOpen || b.Kind != impl.ObjFile || b.Program != "p1" {
		t.Fatalf("unexpected binding description %+v", b)
	}
}
