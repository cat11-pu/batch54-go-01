package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrBadAttr 属性名不在白名单内。
	ErrBadAttr = errors.New("bad attribute")
	// ErrBadOp 操作符不受支持。
	ErrBadOp = errors.New("bad operator")
	// ErrBadValue 值类型不受支持。
	ErrBadValue = errors.New("bad value")
	// ErrValueTooLong 转义后的值超过长度上限。
	ErrValueTooLong = errors.New("value too long")
	// ErrNodeLimit 过滤器节点数超过上限。
	ErrNodeLimit = errors.New("filter node limit")
	// ErrBadFilter 过滤器结构不合法。
	ErrBadFilter = errors.New("bad filter")
)

// FilterKind 是过滤器节点类别。
type FilterKind string

const (
	KindSimple FilterKind = "simple"
	KindAnd    FilterKind = "and"
	KindOr     FilterKind = "or"
)

// LdapFilter 是已转义的单节点或组合过滤器。
type LdapFilter struct {
	Kind     FilterKind
	Attr     string
	Op       string
	Value    string
	Children []LdapFilter
}

// FilterEscape 持有属性白名单快照，负责生成过滤器与 DN。
type FilterEscape struct {
	allow []string
}

// NewFilterEscape 用给定的属性名建立白名单快照。
func NewFilterEscape(attrs []string) *FilterEscape { return &FilterEscape{} }

// Attrs 返回排序后的白名单副本。
func (f *FilterEscape) Attrs() []string { return nil }

// EscapeFilter 按 RFC 4515 转义过滤器里的值。
func (f *FilterEscape) EscapeFilter(v string) string { return "" }

// EscapeDN 按 RFC 4514 转义 DN 里的值。
func (f *FilterEscape) EscapeDN(v string) string { return "" }

// Build 由属性名、操作符与值生成单节点过滤器。
func (f *FilterEscape) Build(attr, op string, value any) (LdapFilter, error) {
	return LdapFilter{}, errNotImplemented
}

// MatchInMemory 在内存属性表上对过滤器求值。
func (f *FilterEscape) MatchInMemory(filter LdapFilter, attrs map[string][]string) (bool, error) {
	return false, errNotImplemented
}

// AllowAttr 检查属性名是否命中白名单。
func (f *FilterEscape) AllowAttr(attr string) error { return errNotImplemented }

// Explain 返回生成器的规则说明。
func (f *FilterEscape) Explain() string { return "" }

// And 把若干过滤器合成与节点。
func And(filters ...LdapFilter) (LdapFilter, error) { return LdapFilter{}, errNotImplemented }

// Or 把若干过滤器合成或节点。
func Or(filters ...LdapFilter) (LdapFilter, error) { return LdapFilter{}, errNotImplemented }

// String 返回 (attr=value) 形式的过滤器文本。
func (l LdapFilter) String() string { return "" }

// Nodes 返回过滤器树的节点总数。
func (l LdapFilter) Nodes() int { return 0 }
