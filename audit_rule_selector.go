package task

import (
	"bufio"
	"bytes"
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
	ErrBucketFull  = errors.New("rule bucket full")
	ErrUnknownRule = errors.New("unknown rule")
	ErrInvalidRule = errors.New("invalid rule")
	ErrInvalidSpec = errors.New("invalid spec")
	ErrCrossBucket = errors.New("cross bucket order")
	ErrInvalidRec  = errors.New("invalid record")
)

const maxRulesPerBucket = 128

// RuleID identifies one audit rule for its whole lifetime.
type RuleID uint64

// FilterRule is one audit rule inside a syscall bucket.
type FilterRule struct {
	Syscall  string
	Arch     string
	Keys     []string
	Never    bool
	Disabled bool
}

// AuditRecord is one record delivered by the audit stream.
type AuditRecord struct {
	Arch    string
	Syscall string
	PID     int
	UID     uint32
}

// MatchResult is the outcome of evaluating one record.
type MatchResult struct {
	Keys     []string
	Matched  []RuleID
	Excluded bool
}

// FilterStats is a snapshot of the filter counters.
type FilterStats struct {
	Buckets  int
	Rules    int
	Created  uint64
	Matches  uint64
	Excluded uint64
}

type ruleEntry struct {
	id   RuleID
	rule FilterRule
}

// AuditFilter evaluates audit records against ordered per-syscall rules.
type AuditFilter struct {
	mu sync.Mutex

	buckets map[string][]*ruleEntry
	byID    map[RuleID]*ruleEntry

	nextID   RuleID
	created  uint64
	matches  uint64
	excluded uint64
}

// NewAuditFilter returns an empty filter.
func NewAuditFilter() *AuditFilter {
	return &AuditFilter{
		buckets: make(map[string][]*ruleEntry),
		byID:    make(map[RuleID]*ruleEntry),
		nextID:  1,
	}
}

func (f *AuditFilter) initLocked() {
	if f.buckets == nil {
		f.buckets = make(map[string][]*ruleEntry)
	}
	if f.byID == nil {
		f.byID = make(map[RuleID]*ruleEntry)
	}
	if f.nextID == 0 {
		f.nextID = 1
	}
}

func cloneRule(r FilterRule) FilterRule {
	out := r
	if r.Keys == nil {
		out.Keys = nil
	} else {
		out.Keys = append([]string(nil), r.Keys...)
	}
	return out
}

// AddRule appends one rule to its syscall bucket.
func (f *AuditFilter) AddRule(r FilterRule) (RuleID, error) {
	if r.Syscall == "" {
		return 0, ErrInvalidRule
	}
	for _, key := range r.Keys {
		if key == "" {
			return 0, ErrInvalidRule
		}
	}
	if r.Arch == "" {
		r.Arch = "b64"
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.initLocked()
	if len(f.buckets[r.Syscall]) >= maxRulesPerBucket {
		return 0, ErrBucketFull
	}

	id := f.nextID
	f.nextID++
	entry := &ruleEntry{id: id, rule: cloneRule(r)}
	f.byID[id] = entry
	f.buckets[r.Syscall] = append(f.buckets[r.Syscall], entry)
	f.created++
	return id, nil
}

// Delete removes the rule with the given id.
func (f *AuditFilter) Delete(id RuleID) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	entry, ok := f.byID[id]
	if !ok {
		return ErrUnknownRule
	}
	delete(f.byID, id)

	bucket := f.buckets[entry.rule.Syscall]
	for i, candidate := range bucket {
		if candidate == entry {
			bucket = append(bucket[:i], bucket[i+1:]...)
			break
		}
	}
	if len(bucket) == 0 {
		delete(f.buckets, entry.rule.Syscall)
	} else {
		f.buckets[entry.rule.Syscall] = bucket
	}
	return nil
}

// SetEnabled toggles whether the rule participates in matching.
func (f *AuditFilter) SetEnabled(id RuleID, enabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	entry, ok := f.byID[id]
	if !ok {
		return ErrUnknownRule
	}
	entry.rule.Disabled = !enabled
	return nil
}

// Rule returns a copy of the stored rule.
func (f *AuditFilter) Rule(id RuleID) (FilterRule, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	entry, ok := f.byID[id]
	if !ok {
		return FilterRule{}, false
	}
	return cloneRule(entry.rule), true
}

// Match evaluates rec against the rules of its syscall bucket.
func (f *AuditFilter) Match(rec AuditRecord) (MatchResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.matches++
	if rec.Syscall == "" {
		return MatchResult{}, ErrInvalidRec
	}

	bucket := f.buckets[rec.Syscall]
	keySet := make(map[string]struct{})
	matched := make([]RuleID, 0, len(bucket))
	excluded := false

	for _, entry := range bucket {
		rule := entry.rule
		if rule.Disabled {
			continue
		}
		if rule.Arch != "" && rule.Arch != rec.Arch {
			continue
		}

		matched = append(matched, entry.id)
		if rule.Never {
			f.excluded++
			excluded = true
			break
		}
		for _, key := range rule.Keys {
			keySet[key] = struct{}{}
		}
	}

	keys := make([]string, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return MatchResult{Keys: keys, Matched: matched, Excluded: excluded}, nil
}

// Reload replaces the whole rule set from a text spec.
func (f *AuditFilter) Reload(spec []byte) error {
	parsed, err := parseSpec(spec)
	if err != nil {
		return err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.initLocked()

	counts := make(map[string]int)
	for _, rule := range parsed {
		counts[rule.Syscall]++
		if counts[rule.Syscall] > maxRulesPerBucket {
			return ErrBucketFull
		}
	}

	newBuckets := make(map[string][]*ruleEntry)
	newByID := make(map[RuleID]*ruleEntry, len(parsed))
	nextID := f.nextID
	for _, rule := range parsed {
		id := nextID
		nextID++
		entry := &ruleEntry{id: id, rule: cloneRule(rule)}
		newByID[id] = entry
		newBuckets[rule.Syscall] = append(newBuckets[rule.Syscall], entry)
	}

	f.buckets = newBuckets
	f.byID = newByID
	f.nextID = nextID
	f.created += uint64(len(parsed))
	return nil
}

func parseSpec(spec []byte) ([]FilterRule, error) {
	scanner := bufio.NewScanner(bytes.NewReader(spec))
	rules := make([]FilterRule, 0)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Fields(line)
		rule := FilterRule{}
		hasSyscall := false
		seen := make(map[string]bool)

		for _, field := range fields {
			eq := strings.IndexByte(field, '=')
			if eq < 0 {
				return nil, ErrInvalidSpec
			}

			name, value := field[:eq], field[eq+1:]
			if seen[name] {
				return nil, ErrInvalidSpec
			}
			seen[name] = true

			switch name {
			case "syscall":
				if value == "" {
					return nil, ErrInvalidSpec
				}
				rule.Syscall = value
				hasSyscall = true
			case "arch":
				rule.Arch = value
			case "keys":
				if value != "" {
					keys := strings.Split(value, ",")
					for _, key := range keys {
						if key == "" {
							return nil, ErrInvalidSpec
						}
					}
					rule.Keys = keys
				}
			case "never":
				switch value {
				case "true":
					rule.Never = true
				case "false":
					rule.Never = false
				default:
					return nil, ErrInvalidSpec
				}
			default:
				return nil, ErrInvalidSpec
			}
		}

		if !hasSyscall || rule.Syscall == "" {
			return nil, ErrInvalidSpec
		}
		rules = append(rules, rule)
	}

	if err := scanner.Err(); err != nil {
		return nil, ErrInvalidSpec
	}
	return rules, nil
}

// Order moves the given rules to the front of their bucket.
func (f *AuditFilter) Order(ids []RuleID) error {
	if len(ids) == 0 {
		return nil
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	entries := make([]*ruleEntry, 0, len(ids))
	seen := make(map[RuleID]bool, len(ids))
	for _, id := range ids {
		entry, ok := f.byID[id]
		if !ok {
			return ErrUnknownRule
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		entries = append(entries, entry)
	}

	bucketName := entries[0].rule.Syscall
	for _, entry := range entries {
		if entry.rule.Syscall != bucketName {
			return ErrCrossBucket
		}
	}

	bucket := f.buckets[bucketName]
	ordered := make([]*ruleEntry, 0, len(bucket))
	ordered = append(ordered, entries...)
	for _, entry := range bucket {
		if !seen[entry.id] {
			ordered = append(ordered, entry)
		}
	}
	f.buckets[bucketName] = ordered
	return nil
}

// Stats returns the current counters.
func (f *AuditFilter) Stats() FilterStats {
	f.mu.Lock()
	defer f.mu.Unlock()

	return FilterStats{
		Buckets:  len(f.buckets),
		Rules:    len(f.byID),
		Created:  f.created,
		Matches:  f.matches,
		Excluded: f.excluded,
	}
}

// Disabled returns the disabled rule ids in ascending order.
func (f *AuditFilter) Disabled() []RuleID {
	f.mu.Lock()
	defer f.mu.Unlock()

	ids := make([]RuleID, 0)
	for id, entry := range f.byID {
		if entry.rule.Disabled {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// Len returns the number of live rules.
func (f *AuditFilter) Len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.byID)
}
