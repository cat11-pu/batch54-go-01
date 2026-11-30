package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidDocument    = errors.New("invalid document")
	ErrUnknownField       = errors.New("unknown field")
	ErrOperatorNotAllowed = errors.New("operator not allowed")
	ErrTypeConfusion      = errors.New("type confusion")
	ErrNodeBudget         = errors.New("node budget exceeded")
	ErrDepthExceeded      = errors.New("depth exceeded")
	ErrDottedConflict     = errors.New("dotted key conflict")
)

const (
	DefaultNodeBudget = 256
	DefaultMaxDepth   = 8
)

// FieldSpec 是 schema 里一个字段的声明。
type FieldSpec struct {
	Kind string
	Ops  []string
}

func (f FieldSpec) Allows(op string) bool { return false }

// Schema 是只读字段表。
type Schema struct {
	Fields map[string]FieldSpec
}

// Clause 是一条归一化后的过滤条件。
type Clause struct {
	Path  string
	Op    string
	Value string
}

func (c Clause) String() string { return "" }

// QueryField 是筛查通过的过滤条件集合。
type QueryField struct {
	Clauses []Clause
}

func (q QueryField) Paths() []string { return nil }

func (q QueryField) String() string { return "" }

// ScreenConfig 持有预算与深度上限。
type ScreenConfig struct {
	NodeBudget int
	MaxDepth   int
}

// Option 修改筛查配置。
type Option func(*ScreenConfig)

func Budget(n int) Option {
	return func(cfg *ScreenConfig) {}
}

func MaxDepth(n int) Option {
	return func(cfg *ScreenConfig) {}
}

// Screener 持有 schema 快照与最近一次检查记录。
type Screener struct{}

func NewScreener(schema Schema, opts ...Option) *Screener { return &Screener{} }

func (s *Screener) Screen(doc map[string]any) (QueryField, error) {
	return QueryField{}, errNotImplemented
}

func (s *Screener) AllowedOp(field, op string) bool { return false }

func (s *Screener) CheckType(field string, v any) error { return errNotImplemented }

func (s *Screener) ExpandDotted(doc map[string]any) (map[string]any, error) {
	return nil, errNotImplemented
}

func (s *Screener) Explain() []string { return nil }

func (s *Screener) Reset() {}
