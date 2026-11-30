package task

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

var (
	ErrNoShebang     = errors.New("no shebang")
	ErrBadShebang    = errors.New("bad shebang")
	ErrInterpCycle   = errors.New("interpreter cycle")
	ErrInterpDepth   = errors.New("interpreter chain too deep")
	ErrResolveFailed = errors.New("resolve interpreter failed")
	ErrNotRegular    = errors.New("not a regular file")
)

const (
	maxInterpDepth = 4
	scanHeadBytes  = 512

	modeTypeMask = uint32(syscall.S_IFMT)
	modeTypeReg  = uint32(syscall.S_IFREG)
	modeSetuid   = uint32(syscall.S_ISUID)
	modeSetgid   = uint32(syscall.S_ISGID)
	modeOwnerX   = uint32(0o100)
	modeGroupX   = uint32(0o010)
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
func (k Kind) String() string {
	switch k {
	case KindELF:
		return "elf"
	case KindScript:
		return "script"
	case KindData:
		return "data"
	default:
		return "unknown"
	}
}

// Elevation is the privilege elevation a file really produces.
type Elevation int

const (
	ElevationNone Elevation = iota
	ElevationOwner
	ElevationGroup
	ElevationBoth
)

// String renders the elevation as a short lowercase word.
func (e Elevation) String() string {
	switch e {
	case ElevationOwner:
		return "setuid"
	case ElevationGroup:
		return "setgid"
	case ElevationBoth:
		return "setuid+setgid"
	default:
		return "none"
	}
}

// InterpChain is the interpreter chain followed from a starting path.
type InterpChain struct {
	Entries []string
	Final   string
}

// Depth returns the number of entries in the chain.
func (c InterpChain) Depth() int { return len(c.Entries) }

// String renders the chain as entries joined with " -> ".
func (c InterpChain) String() string { return strings.Join(c.Entries, " -> ") }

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
func (f Finding) SUID() bool { return f.Mode&modeSetuid != 0 }

// SGID reports whether the setgid mode bit is present.
func (f Finding) SGID() bool { return f.Mode&modeSetgid != 0 }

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
	if mode&modeTypeMask != modeTypeReg {
		return Finding{}, ErrNotRegular
	}

	found := Finding{
		Path: path,
		Mode: mode,
		Head: copyHead(head),
		Kind: classifyHead(head),
	}

	if found.Kind == KindScript {
		found.Script = true
		if interp, arg, err := p.ParseShebang(head); err == nil {
			found.Interp = interp
			found.Arg = arg
		}
	}

	found.Elevation = p.ActualElevation(found)
	return found, nil
}

// ParseShebang splits a shebang line into interpreter and first argument.
func (p *ScriptProbe) ParseShebang(head []byte) (interp, arg string, err error) {
	if len(head) < 2 || head[0] != '#' || head[1] != '!' {
		return "", "", ErrNoShebang
	}

	line := head[2:]
	if newline := bytes.IndexByte(line, '\n'); newline >= 0 {
		line = line[:newline]
	}

	text := string(line)
	start := 0
	for start < len(text) && isSpace(text[start]) {
		start++
	}

	end := start
	for end < len(text) && !isSpace(text[end]) {
		end++
	}

	interp = text[start:end]
	if interp == "" {
		return "", "", ErrBadShebang
	}

	arg = strings.TrimSpace(text[end:])
	return interp, arg, nil
}

// ResolveInterp follows the shebang chain starting at path.
func (p *ScriptProbe) ResolveInterp(path string, depth int) (InterpChain, error) {
	chain := InterpChain{}
	visited := make(map[string]struct{})
	current := path
	level := depth

	for {
		if _, seen := visited[current]; seen {
			return InterpChain{}, ErrInterpCycle
		}
		if level >= maxInterpDepth {
			return InterpChain{}, ErrInterpDepth
		}

		head, err := p.resolve(current)
		if err != nil {
			return InterpChain{}, fmt.Errorf("%w: %s: %v", ErrResolveFailed, current, err)
		}

		visited[current] = struct{}{}
		chain.Entries = append(chain.Entries, current)
		level++

		if classifyHead(head) != KindScript {
			chain.Final = current
			return chain, nil
		}

		interp, arg, err := p.ParseShebang(head)
		if err != nil {
			chain.Final = current
			return chain, nil
		}

		if interp == "/usr/bin/env" {
			next := firstToken(arg)
			if next == "" {
				chain.Final = current
				return chain, nil
			}
			current = next
		} else {
			current = interp
		}
	}
}

// ActualElevation returns the elevation the kernel really applies.
func (p *ScriptProbe) ActualElevation(f Finding) Elevation {
	if f.Kind != KindELF {
		return ElevationNone
	}

	suid := f.Mode&modeSetuid != 0 && f.Mode&modeOwnerX != 0
	sgid := f.Mode&modeSetgid != 0 && f.Mode&modeGroupX != 0

	switch {
	case suid && sgid:
		return ElevationBoth
	case suid:
		return ElevationOwner
	case sgid:
		return ElevationGroup
	default:
		return ElevationNone
	}
}

// Scan walks root and inspects every regular file.
func (p *ScriptProbe) Scan(root string) ([]Finding, error) {
	var findings []Finding

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}

		mode, err := statMode(path)
		if err != nil {
			return err
		}

		head, err := readHead(path, scanHeadBytes)
		if err != nil {
			return err
		}

		found, err := p.Inspect(path, mode, head)
		if err != nil {
			return err
		}
		findings = append(findings, found)
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(findings, func(i, j int) bool {
		return findings[i].Path < findings[j].Path
	})
	return findings, nil
}

// Explain renders the finding as "kind/elevation".
func (p *ScriptProbe) Explain(f Finding) string {
	return f.Kind.String() + "/" + p.ActualElevation(f).String()
}

// Classify returns the kind implied by the leading bytes of f.
func (p *ScriptProbe) Classify(f Finding) Kind {
	return classifyHead(f.Head)
}

func classifyHead(head []byte) Kind {
	if head == nil {
		return KindUnknown
	}
	if len(head) >= 4 && head[0] == 0x7f && head[1] == 'E' && head[2] == 'L' && head[3] == 'F' {
		return KindELF
	}
	if len(head) >= 2 && head[0] == '#' && head[1] == '!' {
		return KindScript
	}
	return KindData
}

func copyHead(head []byte) []byte {
	if head == nil {
		return nil
	}
	limit := len(head)
	if limit > scanHeadBytes {
		limit = scanHeadBytes
	}
	copied := make([]byte, limit)
	copy(copied, head[:limit])
	return copied
}

func readHead(path string, size int) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	head := make([]byte, size)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	return head[:n], nil
}

func statMode(path string) (uint32, error) {
	var stat syscall.Stat_t
	if err := syscall.Stat(path, &stat); err != nil {
		info, err := os.Stat(path)
		if err != nil {
			return 0, err
		}
		return uint32(info.Mode().Perm()), nil
	}
	return stat.Mode, nil
}

func firstToken(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func isSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	default:
		return false
	}
}
