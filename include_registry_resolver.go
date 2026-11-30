package task

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrWrapperForbidden = errors.New("wrapper forbidden")
	ErrPathNotLogical   = errors.New("path not logical")
	ErrUnknownInclude   = errors.New("unknown include")
	ErrDuplicateLogical = errors.New("duplicate logical name")
	ErrRegistrySealed   = errors.New("registry sealed")
	ErrSegmentTooLong   = errors.New("segment too long")
	ErrTooDeep          = errors.New("include too deep")
	ErrIncludeCycle     = errors.New("include cycle")
	ErrInvalidTarget    = errors.New("invalid target")
)

const (
	maxSegmentLength = 128
	maxIncludeDepth  = 16
)

// IncludeTarget is a pinned include entry: the logical name, the file inside
// the registry root that backs it, its content digest and the logical names it
// requires.
type IncludeTarget struct {
	Logical  string
	Path     string
	Digest   string
	Requires []string
}

// Registry maps logical include names to pinned targets. It stays writable
// only until Seal is called.
type Registry struct {
	mu      sync.RWMutex
	root    string
	sealed  bool
	entries map[string]IncludeTarget
}

// NewRegistry returns an empty registry rooted at root.
func NewRegistry(root string) *Registry {
	return &Registry{
		root:    root,
		entries: make(map[string]IncludeTarget),
	}
}

// Register pins target under the logical name.
func (r *Registry) Register(logical string, target IncludeTarget) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.sealed {
		return ErrRegistrySealed
	}
	name, err := r.Normalize(logical)
	if err != nil {
		return err
	}
	if !validTarget(target) {
		return ErrInvalidTarget
	}
	if r.entries == nil {
		r.entries = make(map[string]IncludeTarget)
	}
	if _, exists := r.entries[name]; exists {
		return ErrDuplicateLogical
	}
	r.entries[name] = cloneTarget(target)
	return nil
}

// Resolve returns the pinned target registered under name.
func (r *Registry) Resolve(name string) (IncludeTarget, error) {
	normalized, err := r.Normalize(name)
	if err != nil {
		return IncludeTarget{}, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	target, ok := r.entries[normalized]
	if !ok {
		return IncludeTarget{}, ErrUnknownInclude
	}
	return cloneTarget(target), nil
}

// ResolveAll resolves names in request order.
func (r *Registry) ResolveAll(names []string) ([]IncludeTarget, error) {
	normalized := make([]string, len(names))
	for i, name := range names {
		n, err := r.Normalize(name)
		if err != nil {
			return nil, err
		}
		normalized[i] = n
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	resolved := make([]IncludeTarget, 0, len(normalized))
	for _, name := range normalized {
		target, ok := r.entries[name]
		if !ok {
			return nil, ErrUnknownInclude
		}
		resolved = append(resolved, cloneTarget(target))
	}
	return resolved, nil
}

// Normalize validates name as a logical include name and returns it unchanged.
func (r *Registry) Normalize(name string) (string, error) {
	if err := r.RejectWrapper(name); err != nil {
		return "", err
	}
	if strings.ContainsRune(name, '\x00') {
		return "", ErrUnknownInclude
	}
	if name == "" {
		return "", ErrPathNotLogical
	}
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) {
		return "", ErrPathNotLogical
	}
	if isDrivePath(name) || strings.ContainsAny(name, `\%`) {
		return "", ErrPathNotLogical
	}

	segments := strings.Split(name, "/")
	for _, segment := range segments {
		if segment == "" {
			return "", ErrPathNotLogical
		}
	}
	if len(segments) > maxIncludeDepth {
		return "", ErrTooDeep
	}
	for _, segment := range segments {
		if len(segment) > maxSegmentLength {
			return "", ErrSegmentTooLong
		}
		if strings.Contains(segment, "..") {
			return "", ErrPathNotLogical
		}
		for i := 0; i < len(segment); i++ {
			if !validSegmentByte(segment[i]) {
				return "", ErrPathNotLogical
			}
		}
	}
	if strings.HasSuffix(name, ".") {
		return "", ErrUnknownInclude
	}
	return name, nil
}

// RejectWrapper reports whether raw carries a stream wrapper or protocol
// prefix.
func (r *Registry) RejectWrapper(raw string) error {
	if hasProtocolPrefix(raw) {
		return ErrWrapperForbidden
	}
	return nil
}

// Seal makes the registry read only.
func (r *Registry) Seal() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sealed = true
	return nil
}

// Sealed reports whether the registry is already sealed.
func (r *Registry) Sealed() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.sealed
}

// Snapshot returns a sealed copy of the current entries.
func (r *Registry) Snapshot() Registry {
	r.mu.RLock()
	defer r.mu.RUnlock()

	entries := make(map[string]IncludeTarget, len(r.entries))
	for name, target := range r.entries {
		entries[name] = cloneTarget(target)
	}
	return Registry{
		root:    r.root,
		sealed:  true,
		entries: entries,
	}
}

// Names returns the registered logical names in ascending order.
func (r *Registry) Names() []string {
	r.mu.RLock()
	names := make([]string, 0, len(r.entries))
	for name := range r.entries {
		names = append(names, name)
	}
	r.mu.RUnlock()

	sort.Strings(names)
	return names
}

// Len returns the number of registered logical names.
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.entries)
}

// Closure returns the transitive include closure of names.
func (r *Registry) Closure(names []string) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	state := make(map[string]uint8)
	closure := make([]string, 0)
	for _, name := range names {
		if err := r.expandClosure(name, 1, state, &closure); err != nil {
			return nil, err
		}
	}
	return closure, nil
}

func validTarget(target IncludeTarget) bool {
	if target.Path == "" || len(target.Digest) != 64 {
		return false
	}
	for i := 0; i < len(target.Digest); i++ {
		if !isHex(target.Digest[i]) {
			return false
		}
	}
	return true
}

func cloneTarget(target IncludeTarget) IncludeTarget {
	if target.Requires != nil {
		requires := make([]string, len(target.Requires))
		copy(requires, target.Requires)
		target.Requires = requires
	}
	return target
}

func isDrivePath(name string) bool {
	return len(name) >= 2 &&
		isASCIILetter(name[0]) &&
		name[1] == ':'
}

func hasProtocolPrefix(raw string) bool {
	if raw == "" || !isASCIILetter(raw[0]) {
		return false
	}

	i := 1
	for i < len(raw) && isSchemeByte(raw[i]) {
		i++
	}
	if i >= len(raw) || raw[i] != ':' {
		return false
	}

	// A single-letter scheme is treated as a Windows drive path so that it
	// reaches the logical-name validation and reports ErrPathNotLogical.
	return i > 1
}

func isSchemeByte(b byte) bool {
	return isASCIILetter(b) ||
		(b >= '0' && b <= '9') ||
		b == '+' || b == '-' || b == '.'
}

func validSegmentByte(b byte) bool {
	return isASCIILetter(b) ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.'
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isHex(b byte) bool {
	return (b >= '0' && b <= '9') ||
		(b >= 'a' && b <= 'f') ||
		(b >= 'A' && b <= 'F')
}

func (r *Registry) expandClosure(
	name string,
	depth int,
	state map[string]uint8,
	closure *[]string,
) error {
	if depth > maxIncludeDepth {
		return ErrTooDeep
	}

	normalized, err := r.Normalize(name)
	if err != nil {
		return err
	}
	target, ok := r.entries[normalized]
	if !ok {
		return ErrUnknownInclude
	}

	switch state[normalized] {
	case 1:
		return ErrIncludeCycle
	case 2:
		return nil
	}

	state[normalized] = 1
	*closure = append(*closure, normalized)
	for _, required := range target.Requires {
		if err := r.expandClosure(required, depth+1, state, closure); err != nil {
			return err
		}
	}
	state[normalized] = 2
	return nil
}
