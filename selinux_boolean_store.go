package task

import (
	"errors"
	"io"
)

var (
	errNotImplemented = errors.New("not implemented")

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
	defs  []BooleanDef
	rules []RuleDef
}

// NewBooleanState builds a state from boolean definitions and rules.
func NewBooleanState(defs []BooleanDef, rules []RuleDef) (*BooleanState, error) {
	return &BooleanState{defs: defs, rules: rules}, nil
}

// SetPending stages v for name without touching the active value.
func (s *BooleanState) SetPending(name string, v bool) error { return errNotImplemented }

// Commit applies every staged value at once.
func (s *BooleanState) Commit() (ChangeSet, error) { return ChangeSet{}, errNotImplemented }

// Rollback drops every staged value.
func (s *BooleanState) Rollback() error { return errNotImplemented }

// Active returns the committed value of name.
func (s *BooleanState) Active(name string) (bool, error) { return false, errNotImplemented }

// Default returns the build time default of name.
func (s *BooleanState) Default(name string) (bool, error) { return false, errNotImplemented }

// Dependents returns the rules that read name directly.
func (s *BooleanState) Dependents(name string) []string { return nil }

// RuleVerdict evaluates one rule against the committed values.
func (s *BooleanState) RuleVerdict(id string) (bool, error) { return false, errNotImplemented }

// Reload applies a booleans.local style document.
func (s *BooleanState) Reload(local []byte) error { return errNotImplemented }

// Persist writes the committed state in booleans.local form.
func (s *BooleanState) Persist(w io.Writer) error { return errNotImplemented }

// Names returns every boolean name in ascending order.
func (s *BooleanState) Names() []string { return nil }

// PendingCount returns the number of staged values.
func (s *BooleanState) PendingCount() int { return 0 }
