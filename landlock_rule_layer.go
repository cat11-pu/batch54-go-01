package task

import (
	"errors"
	"strings"
	"sync"
)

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
	if handled == 0 || handled&^AccessAll != 0 {
		return nil, ErrBadMask
	}
	return &PathGrant{
		handled: handled,
		rules:   make(map[string]AccessMask),
		depth:   1,
	}, nil
}

// Inherit builds a child layer linked to parent.
func Inherit(parent *PathGrant) (*PathGrant, error) {
	if parent == nil {
		return nil, ErrNilLayer
	}
	if parent.depth >= MaxDepth {
		return nil, ErrTooDeep
	}
	return &PathGrant{
		handled: parent.handled,
		rules:   make(map[string]AccessMask),
		parent:  parent,
		depth:   parent.depth + 1,
	}, nil
}

// Restrict validates the inherited chain and seals it.
func Restrict(g *PathGrant) error {
	if g == nil {
		return ErrNilLayer
	}

	layers := chainLayers(g)
	for _, layer := range layers {
		layer.mu.Lock()
	}
	defer func() {
		for i := len(layers) - 1; i >= 0; i-- {
			layers[i].mu.Unlock()
		}
	}()

	for i := 1; i < len(layers); i++ {
		if layers[i].handled&^layers[i-1].handled != 0 {
			return ErrRestrictWiden
		}
	}
	for _, layer := range layers {
		layer.sealed = true
	}
	return nil
}

// Handled returns the access bits the layer handles.
func (g *PathGrant) Handled() AccessMask {
	if g == nil {
		return 0
	}
	return g.handled
}

// AddRule grants access on path (and its subtree) inside this layer.
func (g *PathGrant) AddRule(path string, access AccessMask) error {
	if g == nil {
		return ErrNilLayer
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.sealed {
		return ErrSealed
	}
	if !isAbsolutePath(path) {
		return ErrBadPath
	}
	if access == 0 || access&^g.handled != 0 {
		return ErrAccessNotHandled
	}

	old, exists := g.rules[path]
	if !exists && len(g.rules) >= MaxRules {
		return ErrRuleLimit
	}
	g.rules[path] = old | access
	return nil
}

// Check reports whether the whole layer stack grants access on path.
func (g *PathGrant) Check(path string, access AccessMask) (bool, error) {
	if g == nil {
		return false, ErrNilLayer
	}
	if !isAbsolutePath(path) {
		return false, ErrBadPath
	}
	if access&^AccessAll != 0 {
		return false, ErrBadMask
	}
	if access == 0 {
		return true, nil
	}

	layers := chainLayers(g)
	for _, layer := range layers {
		layer.mu.Lock()
	}
	defer func() {
		for i := len(layers) - 1; i >= 0; i-- {
			layers[i].mu.Unlock()
		}
	}()

	for bit := AccessExecute; bit <= AccessRemove; bit <<= 1 {
		if access&bit == 0 {
			continue
		}

		for _, layer := range layers {
			if layer.handled&bit == 0 {
				continue
			}
			if layer.granted(path)&bit == 0 {
				return false, nil
			}
		}
	}
	return true, nil
}

// Depth returns the position of the layer in its inherited chain.
func (g *PathGrant) Depth() int {
	if g == nil {
		return 0
	}
	return g.depth
}

// RuleCount returns how many distinct paths the layer grants.
func (g *PathGrant) RuleCount() int {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.rules)
}

// RulesFor returns the union of access granted exactly on path.
func (g *PathGrant) RulesFor(path string) (AccessMask, bool) {
	if g == nil {
		return 0, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	access, ok := g.rules[path]
	return access, ok
}

// Parent returns the parent layer or nil for a root layer.
func (g *PathGrant) Parent() *PathGrant {
	if g == nil {
		return nil
	}
	return g.parent
}

// Handles reports whether the layer handles every bit of m.
func (g *PathGrant) Handles(m AccessMask) bool {
	if g == nil {
		return false
	}
	return m&^g.handled == 0
}

func chainLayers(g *PathGrant) []*PathGrant {
	var reversed []*PathGrant
	for layer := g; layer != nil; layer = layer.parent {
		reversed = append(reversed, layer)
	}
	for left, right := 0, len(reversed)-1; left < right; left, right = left+1, right-1 {
		reversed[left], reversed[right] = reversed[right], reversed[left]
	}
	return reversed
}

func (g *PathGrant) granted(path string) AccessMask {
	var access AccessMask
	for rulePath, ruleAccess := range g.rules {
		if coversPath(rulePath, path) {
			access |= ruleAccess
		}
	}
	return access
}

func isAbsolutePath(path string) bool {
	return path != "" && path[0] == '/'
}

func coversPath(grantedPath, path string) bool {
	if grantedPath == path {
		return true
	}
	if grantedPath == "/" {
		return true
	}
	if !strings.HasPrefix(path, grantedPath) {
		return false
	}
	if strings.HasSuffix(grantedPath, "/") {
		return true
	}
	return len(path) > len(grantedPath) && path[len(grantedPath)] == '/'
}
