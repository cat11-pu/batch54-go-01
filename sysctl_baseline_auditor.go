package task

import (
	"errors"
	"io"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidBaseline = errors.New("invalid baseline")
	ErrInvalidSeverity = errors.New("invalid severity")
	ErrUnknownKey      = errors.New("unknown key")
	ErrKeyNotFound     = errors.New("key not found")
)

// Severity ranks a drift inside an audit report.
type Severity int

const (
	SeverityInfo Severity = iota
	SeverityWarn
	SeverityCritical
)

// TunableEntry is one declared sysctl expectation.
type TunableEntry struct {
	Key      string
	Value    string
	Severity Severity
}

// DriftKind classifies one drift.
type DriftKind int

const (
	DriftMissing DriftKind = iota
	DriftMismatch
)

// Drift is one difference between the baseline and the runtime state.
type Drift struct {
	Key       string
	Expected  string
	Actual    string
	Severity  Severity
	Kind      DriftKind
	Namespace string
}

// ProcFS reads runtime sysctl values and lists network namespaces.
type ProcFS interface {
	ReadValue(ns, key string) (string, error)
	Namespaces() ([]string, error)
}

// Baseline is the loaded expectation table plus audit state.
type Baseline struct {
	mu         sync.Mutex
	entries    []TunableEntry
	severities map[string]Severity
	drifts     []Drift
	missing    []string
}

// LoadBaseline parses an expectation table.
func LoadBaseline(r io.Reader) (*Baseline, error) { return nil, errNotImplemented }

// ReadRuntime reads one key from the main namespace.
func ReadRuntime(fs ProcFS, key string) (string, error) { return "", errNotImplemented }

// Normalize folds a runtime value into the comparable form for key.
func Normalize(key, raw string) (string, error) { return "", errNotImplemented }

// Lookup returns the declared entry for key.
func (b *Baseline) Lookup(key string) (TunableEntry, bool) { return TunableEntry{}, false }

// Diff compares the baseline with the runtime values.
func (b *Baseline) Diff(fs ProcFS) ([]Drift, error) { return nil, errNotImplemented }

// SetSeverity overrides the declared severity of key.
func (b *Baseline) SetSeverity(key string, s Severity) error { return errNotImplemented }

// Report writes the last audit result.
func (b *Baseline) Report(w io.Writer) error { return errNotImplemented }

// Missing returns the keys absent from the last audit.
func (b *Baseline) Missing() []string { return nil }

// String renders the entry as key=value.
func (e TunableEntry) String() string { return "" }

// String names the severity.
func (s Severity) String() string { return "" }

// String renders one drift line.
func (d Drift) String() string { return "" }
