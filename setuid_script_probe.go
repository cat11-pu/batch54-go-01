package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrNoShebang     = errors.New("no shebang")
	ErrBadShebang    = errors.New("bad shebang")
	ErrInterpCycle   = errors.New("interpreter cycle")
	ErrInterpDepth   = errors.New("interpreter chain too deep")
	ErrResolveFailed = errors.New("resolve interpreter failed")
	ErrNotRegular    = errors.New("not a regular file")
)

// Kind is the coarse classification of a scanned file.
type Kind int

const (
	KindUnknown Kind = iota
	KindELF
	KindScript
	KindData
)

// String renders the kind as a short lowercase word.
func (k Kind) String() string { return "" }

// Elevation is the privilege elevation a file really produces.
type Elevation int

const (
	ElevationNone Elevation = iota
	ElevationOwner
	ElevationGroup
	ElevationBoth
)

// String renders the elevation as a short lowercase word.
func (e Elevation) String() string { return "" }

// InterpChain is the interpreter chain followed from a starting path.
type InterpChain struct {
	Entries []string
	Final   string
}

// Depth returns the number of entries in the chain.
func (c InterpChain) Depth() int { return 0 }

// String renders the chain as entries joined with " -> ".
func (c InterpChain) String() string { return "" }

// Finding is one inspected file.
type Finding struct {
	Path      string
	Mode      uint32
	Head      []byte
	Kind      Kind
	Script    bool
	Interp    string
	Arg       string
	Chain     InterpChain
	Elevation Elevation
}

// SUID reports whether the setuid mode bit is present.
func (f Finding) SUID() bool { return false }

// SGID reports whether the setgid mode bit is present.
func (f Finding) SGID() bool { return false }

// InterpResolver returns the leading bytes of the file at path.
type InterpResolver func(path string) ([]byte, error)

// ScriptProbe inspects files and calibrates their real elevation.
type ScriptProbe struct {
	resolve InterpResolver
}

// NewScriptProbe returns a probe that reads interpreter files through resolve.
func NewScriptProbe(resolve InterpResolver) *ScriptProbe {
	return &ScriptProbe{resolve: resolve}
}

// Inspect classifies one file from its mode and leading bytes.
func (p *ScriptProbe) Inspect(path string, mode uint32, head []byte) (Finding, error) {
	return Finding{}, errNotImplemented
}

// ParseShebang splits a shebang line into interpreter and first argument.
func (p *ScriptProbe) ParseShebang(head []byte) (interp, arg string, err error) {
	return "", "", errNotImplemented
}

// ResolveInterp follows the shebang chain starting at path.
func (p *ScriptProbe) ResolveInterp(path string, depth int) (InterpChain, error) {
	return InterpChain{}, errNotImplemented
}

// ActualElevation returns the elevation the kernel really applies.
func (p *ScriptProbe) ActualElevation(f Finding) Elevation { return ElevationNone }

// Scan walks root and inspects every regular file.
func (p *ScriptProbe) Scan(root string) ([]Finding, error) { return nil, errNotImplemented }

// Explain renders the finding as "kind/elevation".
func (p *ScriptProbe) Explain(f Finding) string { return "" }

// Classify returns the kind implied by the leading bytes of f.
func (p *ScriptProbe) Classify(f Finding) Kind { return KindUnknown }
