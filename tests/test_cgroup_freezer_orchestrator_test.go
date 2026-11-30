package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-18"
)

var errNoNode = errors.New("no such cgroup node")

type fakeController struct {
	children map[string][]string
	values   map[string]string
	writes   []string
}

func newFakeController() *fakeController {
	return &fakeController{
		children: map[string][]string{
			"/r":     {"/r/a", "/r/c"},
			"/r/a":   {"/r/a/b"},
			"/r/a/b": {},
			"/r/c":   {},
		},
		values: map[string]string{},
	}
}

func (f *fakeController) List(path string) ([]string, error) {
	kids, ok := f.children[path]
	if !ok {
		return nil, errNoNode
	}
	return kids, nil
}

func (f *fakeController) Write(path, value string) error {
	f.writes = append(f.writes, path+"="+value)
	f.values[path] = value
	return nil
}

func (f *fakeController) Read(path string) (string, error) {
	v, ok := f.values[path]
	if !ok {
		return "frozen 0", nil
	}
	return "frozen " + v, nil
}

func mustFreeze(t *testing.T, o *impl.FreezeCycle, path string) impl.CycleID {
	t.Helper()
	id, err := o.Freeze(path)
	if err != nil {
		t.Fatalf("Freeze(%s): %v", path, err)
	}
	return id
}

func TestEnumeratePreOrderIncludesRootAndChildren(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	nodes, err := o.Enumerate("/r")
	if err != nil {
		t.Fatalf("Enumerate: %v", err)
	}
	if len(nodes) != 4 {
		t.Fatalf("want 4 nodes, got %d", len(nodes))
	}
	want := []string{"/r", "/r/a", "/r/a/b", "/r/c"}
	for i, n := range nodes {
		if n.Path != want[i] {
			t.Fatalf("node %d: want %s, got %s", i, want[i], n.Path)
		}
	}
	if nodes[0].Level != 0 || nodes[2].Level != 2 {
		t.Fatalf("unexpected levels: %d %d", nodes[0].Level, nodes[2].Level)
	}
}

func TestEnumerateUnknownRootReturnsErrNoSuchNode(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	if _, err := o.Enumerate("/nope"); !errors.Is(err, impl.ErrNoSuchNode) {
		t.Fatalf("want ErrNoSuchNode, got %v", err)
	}
}

func TestFreezeWritesParentBeforeChildren(t *testing.T) {
	c := newFakeController()
	o := impl.NewFreezeCycle(c)
	mustFreeze(t, o, "/r")
	want := []string{"/r=1", "/r/a=1", "/r/a/b=1", "/r/c=1"}
	if len(c.writes) != len(want) {
		t.Fatalf("want %d writes, got %v", len(want), c.writes)
	}
	for i := range want {
		if c.writes[i] != want[i] {
			t.Fatalf("write %d: want %s, got %s", i, want[i], c.writes[i])
		}
	}
}

func TestFreezeReturnsIncreasingCycleIDs(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	first := mustFreeze(t, o, "/r")
	second := mustFreeze(t, o, "/r/a")
	if first != 1 || second != 2 {
		t.Fatalf("want cycle ids 1 then 2, got %d then %d", first, second)
	}
}

func TestStatusFrozenWhenAllNodesFrozen(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	mustFreeze(t, o, "/r")
	st, err := o.Status("/r")
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.State != impl.StateFrozen || !st.Converged() {
		t.Fatalf("want frozen/converged, got state=%v converged=%v", st.State, st.Converged())
	}
	if st.Total != 4 || len(st.Frozen) != 4 {
		t.Fatalf("want 4 frozen of 4, got %d of %d", len(st.Frozen), st.Total)
	}
}

func TestAwaitConvergedAllFrozenReturnsNil(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	id := mustFreeze(t, o, "/r")
	if err := o.AwaitConverged(id, 50*time.Millisecond); err != nil {
		t.Fatalf("want nil, got %v", err)
	}
}

func TestAwaitConvergedUnknownCycleReturnsErrUnknownCycle(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	if err := o.AwaitConverged(99, 10*time.Millisecond); !errors.Is(err, impl.ErrUnknownCycle) {
		t.Fatalf("want ErrUnknownCycle, got %v", err)
	}
}

func TestThawWritesChildrenBeforeParent(t *testing.T) {
	c := newFakeController()
	o := impl.NewFreezeCycle(c)
	mustFreeze(t, o, "/r")
	c.writes = nil
	if err := o.Thaw("/r"); err != nil {
		t.Fatalf("Thaw: %v", err)
	}
	want := []string{"/r/a/b=0", "/r/a=0", "/r/c=0", "/r=0"}
	if len(c.writes) != len(want) {
		t.Fatalf("want %d writes, got %v", len(want), c.writes)
	}
	for i := range want {
		if c.writes[i] != want[i] {
			t.Fatalf("write %d: want %s, got %s", i, want[i], c.writes[i])
		}
	}
}

func TestThawUnknownPathReturnsErrNoSuchNode(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	if err := o.Thaw("/nope"); !errors.Is(err, impl.ErrNoSuchNode) {
		t.Fatalf("want ErrNoSuchNode, got %v", err)
	}
}

func TestAbortUnknownCycleReturnsErrUnknownCycle(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	if err := o.Abort(5); !errors.Is(err, impl.ErrUnknownCycle) {
		t.Fatalf("want ErrUnknownCycle, got %v", err)
	}
}

func TestCyclesListsIssuedCycles(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	mustFreeze(t, o, "/r")
	mustFreeze(t, o, "/r/a")
	cycles := o.Cycles()
	if len(cycles) != 2 || cycles[0] != 1 || cycles[1] != 2 {
		t.Fatalf("want [1 2], got %v", cycles)
	}
}

func TestNodeDepthReportsLevel(t *testing.T) {
	if got := (impl.Node{Path: "/r/a/b", Level: 2}).Depth(); got != 2 {
		t.Fatalf("want depth 2, got %d", got)
	}
	if got := (impl.Node{Path: "/r", Level: 0}).Depth(); got != 0 {
		t.Fatalf("want depth 0, got %d", got)
	}
}

func TestFreezeRejectsEmptyPath(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	if _, err := o.Freeze(""); !errors.Is(err, impl.ErrInvalidPath) {
		t.Fatalf("want ErrInvalidPath, got %v", err)
	}
}

func TestStatusUnknownPathReturnsErrNoSuchNode(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	if _, err := o.Status("/nope"); !errors.Is(err, impl.ErrNoSuchNode) {
		t.Fatalf("want ErrNoSuchNode, got %v", err)
	}
}

func TestNodesRecordsWrittenPaths(t *testing.T) {
	o := impl.NewFreezeCycle(newFakeController())
	id := mustFreeze(t, o, "/r")
	got := o.Nodes(id)
	want := []string{"/r", "/r/a", "/r/a/b", "/r/c"}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("node %d: want %s, got %s", i, want[i], got[i])
		}
	}
}
