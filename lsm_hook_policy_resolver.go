package task

import (
	"errors"
	"sort"
	"sync"
	"sync/atomic"
)

var (
	ErrInvalidProgram   = errors.New("program invalid")
	ErrDuplicateName    = errors.New("program name already loaded")
	ErrInvalidHook      = errors.New("hook unknown")
	ErrInvalidObj       = errors.New("object kind unknown")
	ErrObjMismatch      = errors.New("object kind does not match hook")
	ErrDuplicateBinding = errors.New("binding already attached")
	ErrUnknownBinding   = errors.New("binding unknown")
	ErrTableFull        = errors.New("binding table full")
	ErrBadGeneration    = errors.New("generation must increase")
	ErrNoBinding        = errors.New("no binding for hook")
)

// Hook names one kernel hook point.
type Hook string

const (
	HookFileOpen      Hook = "file_open"
	HookTaskAlloc     Hook = "task_alloc"
	HookSocketConnect Hook = "socket_connect"
)

// ObjKind names the kernel object a hook observes.
type ObjKind string

const (
	ObjFile   ObjKind = "file"
	ObjSocket ObjKind = "socket"
	ObjTask   ObjKind = "task"
)

// Decision is the result a policy program returns.
type Decision uint8

const (
	DecisionNone  Decision = 0
	DecisionAllow Decision = 1
	DecisionDeny  Decision = 2
)

// Args carries the per-call context handed to policy programs.
type Args struct {
	UID  int32
	Mask uint64
}

// Program is one loaded policy program.
type Program struct {
	Name string
	Prio int
	Ret  Decision
}

// BindID identifies one published or staged binding.
type BindID uint64

// HookBinding is one (hook, object) binding of a program.
type HookBinding struct {
	ID      BindID
	Hook    Hook
	Kind    ObjKind
	Program string
	Prio    int
}

// Generation numbers one published binding snapshot.
type Generation uint64

// maxBindings caps the binding table size per generation.
const maxBindings = 64

// snapshot is one immutable published binding table.
type snapshot struct {
	gen      Generation
	bindings []HookBinding
}

// PolicyResolver manages program bindings and their generations.
type PolicyResolver struct {
	mu       sync.Mutex
	programs map[string]*Program
	staged   []HookBinding
	nextID   BindID
	pub      atomic.Pointer[snapshot]
}

// NewPolicyResolver builds an empty resolver.
func NewPolicyResolver() *PolicyResolver {
	r := &PolicyResolver{
		programs: make(map[string]*Program),
		nextID:   1,
	}
	r.pub.Store(&snapshot{})
	return r
}

func validHook(h Hook) bool {
	switch h {
	case HookFileOpen, HookTaskAlloc, HookSocketConnect:
		return true
	}
	return false
}

func validObjKind(k ObjKind) bool {
	switch k {
	case ObjFile, ObjSocket, ObjTask:
		return true
	}
	return false
}

func validDecision(d Decision) bool {
	return d == DecisionAllow || d == DecisionDeny
}

// hookObjKind reports the object kind a hook accepts.
func hookObjKind(h Hook) ObjKind {
	switch h {
	case HookFileOpen:
		return ObjFile
	case HookTaskAlloc:
		return ObjTask
	case HookSocketConnect:
		return ObjSocket
	}
	return ""
}

// Load registers a program definition.
func (r *PolicyResolver) Load(name string, prio int, ret Decision) (*Program, error) {
	if name == "" || !validDecision(ret) {
		return nil, ErrInvalidProgram
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.programs[name]; ok {
		return nil, ErrDuplicateName
	}
	p := &Program{Name: name, Prio: prio, Ret: ret}
	r.programs[name] = p
	return p, nil
}

// Attach stages a binding of p on hook h for object kind k.
func (r *PolicyResolver) Attach(h Hook, k ObjKind, p *Program) (BindID, error) {
	if !validHook(h) {
		return 0, ErrInvalidHook
	}
	if !validObjKind(k) {
		return 0, ErrInvalidObj
	}
	if hookObjKind(h) != k {
		return 0, ErrObjMismatch
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if p == nil || !validDecision(p.Ret) || r.programs[p.Name] != p {
		return 0, ErrInvalidProgram
	}
	for _, b := range r.staged {
		if b.Hook == h && b.Kind == k && b.Program == p.Name {
			return 0, ErrDuplicateBinding
		}
	}
	if len(r.staged) >= maxBindings {
		return 0, ErrTableFull
	}
	id := r.nextID
	r.nextID++
	r.staged = append(r.staged, HookBinding{
		ID:      id,
		Hook:    h,
		Kind:    k,
		Program: p.Name,
		Prio:    p.Prio,
	})
	return id, nil
}

// Detach stages the removal of a binding.
func (r *PolicyResolver) Detach(id BindID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, b := range r.staged {
		if b.ID == id {
			r.staged = append(r.staged[:i], r.staged[i+1:]...)
			return nil
		}
	}
	return ErrUnknownBinding
}

// Evaluate resolves the decision for one hook invocation.
func (r *PolicyResolver) Evaluate(h Hook, k ObjKind, ctx Args) (Decision, error) {
	if !validHook(h) {
		return DecisionNone, ErrInvalidHook
	}
	snap := r.pub.Load()
	matched := false
	for _, b := range snap.bindings {
		if b.Hook != h || b.Kind != k {
			continue
		}
		matched = true
		prog, ok := r.program(b.Program)
		if !ok {
			continue
		}
		if prog == DecisionDeny {
			return DecisionDeny, nil
		}
	}
	if !matched {
		return DecisionNone, ErrNoBinding
	}
	return DecisionAllow, nil
}

// program resolves the current decision of a loaded program.
func (r *PolicyResolver) program(name string) (Decision, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.programs[name]
	if !ok || !validDecision(p.Ret) {
		return DecisionNone, false
	}
	return p.Ret, true
}

// Swap publishes the staged binding table under generation gen.
func (r *PolicyResolver) Swap(gen Generation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if gen <= r.pub.Load().gen {
		return ErrBadGeneration
	}
	bindings := make([]HookBinding, len(r.staged))
	copy(bindings, r.staged)
	sort.SliceStable(bindings, func(i, j int) bool {
		return bindings[i].Prio < bindings[j].Prio
	})
	r.pub.Store(&snapshot{gen: gen, bindings: bindings})
	return nil
}

// Bindings returns the published binding ids of one hook.
func (r *PolicyResolver) Bindings(h Hook) []BindID {
	snap := r.pub.Load()
	var ids []BindID
	for _, b := range snap.bindings {
		if b.Hook == h {
			ids = append(ids, b.ID)
		}
	}
	return ids
}

// Binding returns one binding description by id.
func (r *PolicyResolver) Binding(id BindID) (HookBinding, bool) {
	snap := r.pub.Load()
	for _, b := range snap.bindings {
		if b.ID == id {
			return b, true
		}
	}
	return HookBinding{}, false
}

// Generation reports the current published generation.
func (r *PolicyResolver) Generation() Generation {
	return r.pub.Load().gen
}

// Staged reports how many bindings the staged table holds.
func (r *PolicyResolver) Staged() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.staged)
}

// Published reports how many bindings the published table holds.
func (r *PolicyResolver) Published() int {
	return len(r.pub.Load().bindings)
}

// Abort discards staged changes.
func (r *PolicyResolver) Abort() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	snap := r.pub.Load()
	r.staged = make([]HookBinding, len(snap.bindings))
	copy(r.staged, snap.bindings)
	return nil
}
