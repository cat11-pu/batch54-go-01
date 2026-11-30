package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that is still to be provided.
var errNotImplemented = errors.New("not implemented")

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

// PolicyResolver manages program bindings and their generations.
type PolicyResolver struct {
	mu       sync.Mutex
	programs map[string]*Program
	staged   []HookBinding
	pub      []HookBinding
	gen      Generation
	nextID   BindID
}

// NewPolicyResolver builds an empty resolver.
func NewPolicyResolver() *PolicyResolver {
	return &PolicyResolver{}
}

// Load registers a program definition.
func (r *PolicyResolver) Load(name string, prio int, ret Decision) (*Program, error) {
	return nil, errNotImplemented
}

// Attach stages a binding of p on hook h for object kind k.
func (r *PolicyResolver) Attach(h Hook, k ObjKind, p *Program) (BindID, error) {
	return 0, errNotImplemented
}

// Detach stages the removal of a binding.
func (r *PolicyResolver) Detach(id BindID) error {
	return errNotImplemented
}

// Evaluate resolves the decision for one hook invocation.
func (r *PolicyResolver) Evaluate(h Hook, k ObjKind, ctx Args) (Decision, error) {
	return DecisionNone, errNotImplemented
}

// Swap publishes the staged binding table under generation gen.
func (r *PolicyResolver) Swap(gen Generation) error {
	return errNotImplemented
}

// Bindings returns the published binding ids of one hook.
func (r *PolicyResolver) Bindings(h Hook) []BindID {
	return nil
}

// Binding returns one binding description by id.
func (r *PolicyResolver) Binding(id BindID) (HookBinding, bool) {
	return HookBinding{}, false
}

// Generation reports the current published generation.
func (r *PolicyResolver) Generation() Generation {
	return 0
}

// Staged reports how many bindings the staged table holds.
func (r *PolicyResolver) Staged() int {
	return 0
}

// Published reports how many bindings the published table holds.
func (r *PolicyResolver) Published() int {
	return 0
}

// Abort discards staged changes.
func (r *PolicyResolver) Abort() error {
	return errNotImplemented
}
