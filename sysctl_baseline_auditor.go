package task

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

var (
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
	index      map[string]int
	severities map[string]Severity
	drifts     []Drift
	missing    []string
}

// LoadBaseline parses an expectation table.
func LoadBaseline(r io.Reader) (*Baseline, error) {
	b := &Baseline{
		entries:    make([]TunableEntry, 0),
		index:      make(map[string]int),
		severities: make(map[string]Severity),
		drifts:     make([]Drift, 0),
		missing:    make([]string, 0),
	}

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return nil, ErrInvalidBaseline
		}

		key := strings.TrimSpace(line[:eq])
		value := strings.TrimSpace(line[eq+1:])
		if key == "" || value == "" {
			return nil, ErrInvalidBaseline
		}

		severity := SeverityInfo
		fields := strings.Fields(value)
		if len(fields) > 1 {
			if parsed, ok := parseSeverity(fields[len(fields)-1]); ok {
				severity = parsed
				value = strings.TrimSpace(value[:strings.LastIndex(value, fields[len(fields)-1])])
				if value == "" {
					return nil, ErrInvalidBaseline
				}
			}
		}

		if _, exists := b.index[key]; exists {
			return nil, ErrInvalidBaseline
		}

		entry := TunableEntry{Key: key, Value: value, Severity: severity}
		b.index[key] = len(b.entries)
		b.entries = append(b.entries, entry)
		b.severities[key] = severity
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return b, nil
}

// ReadRuntime reads one key from the main namespace.
func ReadRuntime(fs ProcFS, key string) (string, error) {
	value, err := fs.ReadValue("", key)
	if err != nil {
		return "", ErrKeyNotFound
	}
	return value, nil
}

// Normalize folds a runtime value into the comparable form for key.
func Normalize(key, raw string) (string, error) {
	value := strings.TrimSpace(raw)

	switch strings.ToLower(value) {
	case "yes", "on", "1", "y":
		return "1", nil
	case "no", "off", "0", "n":
		return "0", nil
	}

	if normalized, ok := normalizeInteger(value); ok {
		return normalized, nil
	}

	if len(strings.Fields(value)) > 1 {
		parts := strings.Fields(value)
		sort.Strings(parts)
		return strings.Join(parts, " "), nil
	}

	return value, nil
}

// Lookup returns the declared entry for key.
func (b *Baseline) Lookup(key string) (TunableEntry, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	idx, ok := b.index[key]
	if !ok {
		return TunableEntry{}, false
	}

	entry := b.entries[idx]
	entry.Severity = b.severities[key]
	return entry, true
}

// Diff compares the baseline with the runtime values.
func (b *Baseline) Diff(fs ProcFS) ([]Drift, error) {
	b.mu.Lock()
	entries := append([]TunableEntry(nil), b.entries...)
	severities := make(map[string]Severity, len(b.severities))
	for key, severity := range b.severities {
		severities[key] = severity
	}
	b.mu.Unlock()

	for i := range entries {
		if severity, ok := severities[entries[i].Key]; ok {
			entries[i].Severity = severity
		}
	}

	hasNetKeys := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Key, "net.") {
			hasNetKeys = true
			break
		}
	}

	namespaces := make([]string, 0)
	if hasNetKeys {
		var err error
		namespaces, err = fs.Namespaces()
		if err != nil {
			return nil, err
		}
	}

	drifts := make([]Drift, 0)
	missing := make([]string, 0)

	for _, entry := range entries {
		actual, err := fs.ReadValue("", entry.Key)
		if err != nil {
			severity := entry.Severity
			if strings.HasPrefix(entry.Key, "net.") {
				severity = SeverityCritical
			}
			drifts = append(drifts, Drift{
				Key:      entry.Key,
				Expected: entry.Value,
				Actual:   "",
				Severity: severity,
				Kind:     DriftMissing,
			})
			missing = append(missing, entry.Key)
		} else if !valuesEqual(entry.Key, entry.Value, actual) {
			drifts = append(drifts, Drift{
				Key:      entry.Key,
				Expected: entry.Value,
				Actual:   actual,
				Severity: entry.Severity,
				Kind:     DriftMismatch,
			})
		}

		if !strings.HasPrefix(entry.Key, "net.") {
			continue
		}

		for _, namespace := range namespaces {
			if namespace == "" {
				continue
			}

			nsActual, nsErr := fs.ReadValue(namespace, entry.Key)
			if nsErr != nil {
				drifts = append(drifts, Drift{
					Key:       entry.Key,
					Expected:  entry.Value,
					Actual:    "",
					Severity:  entry.Severity,
					Kind:      DriftMissing,
					Namespace: namespace,
				})
				missing = appendUnique(missing, entry.Key)
				continue
			}

			if !valuesEqual(entry.Key, entry.Value, nsActual) {
				drifts = append(drifts, Drift{
					Key:       entry.Key,
					Expected:  entry.Value,
					Actual:    nsActual,
					Severity:  entry.Severity,
					Kind:      DriftMismatch,
					Namespace: namespace,
				})
			}
		}
	}

	b.mu.Lock()
	b.drifts = cloneDrifts(drifts)
	b.missing = cloneStrings(missing)
	b.mu.Unlock()

	return drifts, nil
}

// SetSeverity overrides the declared severity of key.
func (b *Baseline) SetSeverity(key string, s Severity) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.index[key]; !ok {
		return ErrUnknownKey
	}
	if s < SeverityInfo || s > SeverityCritical {
		return ErrInvalidSeverity
	}

	b.severities[key] = s
	return nil
}

// Report writes the last audit result.
func (b *Baseline) Report(w io.Writer) error {
	b.mu.Lock()
	drifts := cloneDrifts(b.drifts)
	b.mu.Unlock()

	if len(drifts) == 0 {
		return nil
	}

	var report strings.Builder
	for _, drift := range drifts {
		report.WriteString(drift.String())
		report.WriteByte('\n')
	}

	_, err := io.WriteString(w, report.String())
	return err
}

// Missing returns the keys absent from the last audit.
func (b *Baseline) Missing() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return cloneStrings(b.missing)
}

// String renders the entry as key=value.
func (e TunableEntry) String() string {
	return fmt.Sprintf("%s=%s", e.Key, e.Value)
}

// String names the severity.
func (s Severity) String() string {
	switch s {
	case SeverityInfo:
		return "info"
	case SeverityWarn:
		return "warn"
	case SeverityCritical:
		return "critical"
	default:
		return "unknown"
	}
}

// String renders one drift line.
func (d Drift) String() string {
	namespace := ""
	if d.Namespace != "" {
		namespace = "ns=" + d.Namespace + " "
	}

	return fmt.Sprintf("%skey=%s expected=%s actual=%s severity=%s kind=%s",
		namespace, d.Key, d.Expected, d.Actual, d.Severity, driftKindString(d.Kind))
}

func parseSeverity(raw string) (Severity, bool) {
	switch strings.ToLower(raw) {
	case "info":
		return SeverityInfo, true
	case "warn":
		return SeverityWarn, true
	case "critical":
		return SeverityCritical, true
	default:
		return SeverityInfo, false
	}
}

func normalizeInteger(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}

	sign := ""
	digits := raw
	if digits[0] == '+' || digits[0] == '-' {
		sign = digits[:1]
		digits = digits[1:]
	}
	if digits == "" {
		return "", false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return "", false
		}
	}

	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		digits = "0"
	}
	return sign + digits, true
}

func valuesEqual(key, expected, actual string) bool {
	normalizedExpected, expectedErr := Normalize(key, expected)
	normalizedActual, actualErr := Normalize(key, actual)
	return expectedErr == nil && actualErr == nil && normalizedExpected == normalizedActual
}

func cloneDrifts(drifts []Drift) []Drift {
	out := make([]Drift, len(drifts))
	copy(out, drifts)
	return out
}

func cloneStrings(values []string) []string {
	out := make([]string, len(values))
	copy(out, values)
	return out
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func driftKindString(kind DriftKind) string {
	switch kind {
	case DriftMissing:
		return "missing"
	case DriftMismatch:
		return "mismatch"
	default:
		return "unknown"
	}
}
