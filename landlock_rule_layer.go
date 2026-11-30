package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that is still to be provided.
var errNotImplemented = errors.New("not implemented")

var (
	ErrBadMask          = errors.New("access mask invalid")
	ErrBadPath          = errors.New("path must be absolute")
	ErrAccessNotHandled = errors.New("access not handled by layer")
	ErrRuleLimit        = errors.New("rule limit reached")
	ErrNilLayer         = errors.New("layer is nil")
	ErrTooDeep          = errors.New("layer stack too deep")
	ErrRestrictWiden    = errors.New("restricted layer widens handled access")
	ErrSealed           = errors.New("layer sealed")
)

// AccessMask is the set of access rights a layer may handle.
type AccessMask uint32

const (
	AccessExecute AccessMask = 1 << 0
	AccessWrite   AccessMask = 1 << 1
	AccessRead    AccessMask = 1 << 2
	AccessRemove  AccessMask = 1 << 3
	AccessAll     AccessMask = AccessExecute | AccessWrite | AccessRead | AccessRemove
)

const (
	// MaxDepth is the maximum number of layers in one inherited stack.
	MaxDepth = 16
	// MaxRules is the maximum number of distinct paths one layer may grant.
	MaxRules = 1024
)

// PathGrant is one rule layer of a restricted filesystem view.
type PathGrant struct {
	handled AccessMask
	rules   map[string]AccessMask
	parent  *PathGrant
	depth   int
	sealed  bool
	mu      sync.Mutex
}

// NewLayer builds a root layer handling the given access bits.
func NewLayer(handled AccessMask) (*PathGrant, error) {
	return &PathGrant{}, nil
}

// Inherit builds a child layer linked to parent.
func Inherit(parent *PathGrant) (*PathGrant, error) {
	return nil, errNotImplemented
}

// Restrict validates the inherited chain and seals it.
func Restrict(g *PathGrant) error {
	return errNotImplemented
}

// Handled returns the access bits the layer handles.
func (g *PathGrant) Handled() AccessMask {
	return 0
}

// AddRule grants access on path (and its subtree) inside this layer.
func (g *PathGrant) AddRule(path string, access AccessMask) error {
	return errNotImplemented
}

// Check reports whether the whole layer stack grants access on path.
func (g *PathGrant) Check(path string, access AccessMask) (bool, error) {
	return false, errNotImplemented
}

// Depth returns the position of the layer in its inherited chain.
func (g *PathGrant) Depth() int {
	return 0
}

// RuleCount returns how many distinct paths the layer grants.
func (g *PathGrant) RuleCount() int {
	return 0
}

// RulesFor returns the union of access granted exactly on path.
func (g *PathGrant) RulesFor(path string) (AccessMask, bool) {
	return 0, false
}

// Parent returns the parent layer or nil for a root layer.
func (g *PathGrant) Parent() *PathGrant {
	return nil
}

// Handles reports whether the layer handles every bit of m.
func (g *PathGrant) Handles(m AccessMask) bool {
	return false
}
