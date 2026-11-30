package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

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
	root    string
	sealed  bool
	entries map[string]IncludeTarget
}

// NewRegistry returns an empty registry rooted at root.
func NewRegistry(root string) *Registry {
	return &Registry{root: root}
}

// Register pins target under the logical name.
func (r *Registry) Register(logical string, target IncludeTarget) error {
	return errNotImplemented
}

// Resolve returns the pinned target registered under name.
func (r *Registry) Resolve(name string) (IncludeTarget, error) {
	return IncludeTarget{}, errNotImplemented
}

// ResolveAll resolves names in request order.
func (r *Registry) ResolveAll(names []string) ([]IncludeTarget, error) {
	return nil, errNotImplemented
}

// Normalize validates name as a logical include name and returns it unchanged.
func (r *Registry) Normalize(name string) (string, error) {
	return "", errNotImplemented
}

// RejectWrapper reports whether raw carries a stream wrapper or protocol
// prefix.
func (r *Registry) RejectWrapper(raw string) error {
	return errNotImplemented
}

// Seal makes the registry read only.
func (r *Registry) Seal() error {
	return errNotImplemented
}

// Sealed reports whether the registry is already sealed.
func (r *Registry) Sealed() bool {
	return false
}

// Snapshot returns a sealed copy of the current entries.
func (r *Registry) Snapshot() Registry {
	return Registry{}
}

// Names returns the registered logical names in ascending order.
func (r *Registry) Names() []string {
	return nil
}

// Len returns the number of registered logical names.
func (r *Registry) Len() int {
	return 0
}

// Closure returns the transitive include closure of names.
func (r *Registry) Closure(names []string) ([]string, error) {
	return nil, errNotImplemented
}
