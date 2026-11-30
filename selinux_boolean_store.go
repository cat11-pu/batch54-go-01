package task

import (
	"bytes"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"
)

var (
	ErrUnknownBoolean   = errors.New("unknown boolean")
	ErrUnknownRule      = errors.New("unknown rule")
	ErrUnknownReference = errors.New("unknown reference")
	ErrDuplicateBoolean = errors.New("duplicate boolean")
	ErrDuplicateRule    = errors.New("duplicate rule")
	ErrRuleCycle        = errors.New("rule dependency cycle")
	ErrNoPending        = errors.New("no pending change")
	ErrInvalidLocal     = errors.New("invalid local settings")
	ErrInvalidName      = errors.New("invalid boolean name")
)

// BooleanDef is one SELinux boolean together with its build time default.
type BooleanDef struct {
	Name    string
	Default bool
}

// Term is one condition of a rule: a boolean or another rule, optionally
// negated.
type Term struct {
	Ref string
	Neg bool
}

// RuleDef is one conditional rule. It holds when every term holds.
type RuleDef struct {
	ID    string
	Terms []Term
}

// ChangeSet reports what one commit changed.
type ChangeSet struct {
	Booleans []string
	Rules    []string
}

// BooleanState keeps the default value, the active value and the pending
// value of every boolean, together with the conditional rules that read them.
type BooleanState struct {
	mu sync.RWMutex

	names    []string
	defaults map[string]bool
	active   map[string]bool
	pending  map[string]bool

	rules            map[string]RuleDef
	ruleOrder        []string
	directDependents map[string][]string
}

// NewBooleanState builds a state from boolean definitions and rules.
func NewBooleanState(defs []BooleanDef, rules []RuleDef) (*BooleanState, error) {
	st := &BooleanState{
		names:            make([]string, 0, len(defs)),
		defaults:         make(map[string]bool, len(defs)),
		active:           make(map[string]bool, len(defs)),
		pending:          make(map[string]bool),
		rules:            make(map[string]RuleDef, len(rules)),
		directDependents: make(map[string][]string),
	}

	for _, def := range defs {
		if !validIdentifier(def.Name) {
			return nil, ErrInvalidName
		}
		if _, exists := st.defaults[def.Name]; exists {
			return nil, ErrDuplicateBoolean
		}
		st.names = append(st.names, def.Name)
		st.defaults[def.Name] = def.Default
		st.active[def.Name] = def.Default
	}
	sort.Strings(st.names)

	for _, rule := range rules {
		if !validIdentifier(rule.ID) {
			return nil, ErrInvalidName
		}
		if _, exists := st.rules[rule.ID]; exists {
			return nil, ErrDuplicateRule
		}
		st.rules[rule.ID] = copyRule(rule)
	}

	dependencies := make(map[string]map[string]struct{}, len(st.rules))
	children := make(map[string][]string, len(st.rules))
	for _, rule := range st.rules {
		dependencies[rule.ID] = make(map[string]struct{})
		direct := make(map[string]struct{})
		for _, term := range rule.Terms {
			if _, isBoolean := st.defaults[term.Ref]; isBoolean {
				if _, seen := direct[term.Ref]; !seen {
					direct[term.Ref] = struct{}{}
					st.directDependents[term.Ref] = append(st.directDependents[term.Ref], rule.ID)
				}
				continue
			}

			if _, isRule := st.rules[term.Ref]; isRule {
				if _, seen := dependencies[rule.ID][term.Ref]; !seen {
					dependencies[rule.ID][term.Ref] = struct{}{}
					children[term.Ref] = append(children[term.Ref], rule.ID)
				}
				continue
			}

			return nil, ErrUnknownReference
		}
	}
	for name := range st.directDependents {
		sort.Strings(st.directDependents[name])
	}

	order, ok := topologicalRuleOrder(st.rules, dependencies, children)
	if !ok {
		return nil, ErrRuleCycle
	}
	st.ruleOrder = order

	return st, nil
}

func copyRule(rule RuleDef) RuleDef {
	terms := make([]Term, len(rule.Terms))
	copy(terms, rule.Terms)
	rule.Terms = terms
	return rule
}

func validIdentifier(value string) bool {
	if value == "" || value[0] < 'a' || value[0] > 'z' {
		return false
	}
	for i := 1; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return false
	}
	return true
}

func topologicalRuleOrder(
	rules map[string]RuleDef,
	dependencies map[string]map[string]struct{},
	children map[string][]string,
) ([]string, bool) {
	indegree := make(map[string]int, len(rules))
	ready := make([]string, 0, len(rules))
	for id := range rules {
		indegree[id] = len(dependencies[id])
		if indegree[id] == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(rules))
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		order = append(order, id)

		for _, child := range children[id] {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
				sort.Strings(ready)
			}
		}
	}

	return order, len(order) == len(rules)
}

// SetPending stages v for name without touching the active value.
func (s *BooleanState) SetPending(name string, v bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, exists := s.active[name]
	if !exists {
		return ErrUnknownBoolean
	}
	if v == active {
		delete(s.pending, name)
		return nil
	}
	s.pending[name] = v
	return nil
}

// Commit applies every staged value at once.
func (s *BooleanState) Commit() (ChangeSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.pending) == 0 {
		return ChangeSet{}, ErrNoPending
	}

	before := make(map[string]bool, len(s.rules))
	for _, id := range s.ruleOrder {
		before[id] = s.evaluateRuleLocked(id)
	}

	changedBooleans := make([]string, 0, len(s.pending))
	for name, value := range s.pending {
		if s.active[name] == value {
			continue
		}
		changedBooleans = append(changedBooleans, name)
		s.active[name] = value
	}
	sort.Strings(changedBooleans)

	changedRules := make([]string, 0)
	for _, id := range s.ruleOrder {
		if s.evaluateRuleLocked(id) != before[id] {
			changedRules = append(changedRules, id)
		}
	}

	s.pending = make(map[string]bool)
	return ChangeSet{Booleans: changedBooleans, Rules: changedRules}, nil
}

// Rollback drops every staged value.
func (s *BooleanState) Rollback() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pending = make(map[string]bool)
	return nil
}

// Active returns the committed value of name.
func (s *BooleanState) Active(name string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	value, exists := s.active[name]
	if !exists {
		return false, ErrUnknownBoolean
	}
	return value, nil
}

// Default returns the build time default of name.
func (s *BooleanState) Default(name string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	value, exists := s.defaults[name]
	if !exists {
		return false, ErrUnknownBoolean
	}
	return value, nil
}

// Dependents returns the rules that read name directly.
func (s *BooleanState) Dependents(name string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	dependents, exists := s.directDependents[name]
	if !exists {
		return []string{}
	}
	result := make([]string, len(dependents))
	copy(result, dependents)
	return result
}

// RuleVerdict evaluates one rule against the committed values.
func (s *BooleanState) RuleVerdict(id string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, exists := s.rules[id]; !exists {
		return false, ErrUnknownRule
	}
	return s.evaluateRuleLocked(id), nil
}

func (s *BooleanState) evaluateRuleLocked(id string) bool {
	rule := s.rules[id]
	for _, term := range rule.Terms {
		var value bool
		if active, isBoolean := s.active[term.Ref]; isBoolean {
			value = active
		} else {
			value = s.evaluateRuleLocked(term.Ref)
		}
		if term.Neg {
			value = !value
		}
		if !value {
			return false
		}
	}
	return true
}

// Reload applies a booleans.local style document.
func (s *BooleanState) Reload(local []byte) error {
	overrides := make(map[string]bool)
	for _, rawLine := range strings.Split(string(local), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return ErrInvalidLocal
		}
		name := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if value != "0" && value != "1" {
			return ErrInvalidLocal
		}
		if _, exists := s.defaults[name]; !exists {
			return ErrInvalidLocal
		}
		overrides[name] = value == "1"
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for name, value := range s.defaults {
		s.active[name] = value
	}
	for name, value := range overrides {
		s.active[name] = value
	}
	s.pending = make(map[string]bool)
	return nil
}

// Persist writes the committed state in booleans.local form.
func (s *BooleanState) Persist(w io.Writer) error {
	s.mu.RLock()
	var buffer bytes.Buffer
	for _, name := range s.names {
		value := s.active[name]
		if value == s.defaults[name] {
			continue
		}
		buffer.WriteString(name)
		if value {
			buffer.WriteString("=1\n")
		} else {
			buffer.WriteString("=0\n")
		}
	}
	s.mu.RUnlock()

	data := buffer.Bytes()
	if len(data) == 0 {
		return nil
	}
	written, err := w.Write(data)
	if err != nil {
		return err
	}
	if written != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

// Names returns every boolean name in ascending order.
func (s *BooleanState) Names() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]string, len(s.names))
	copy(result, s.names)
	return result
}

// PendingCount returns the number of staged values.
func (s *BooleanState) PendingCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.pending)
}
