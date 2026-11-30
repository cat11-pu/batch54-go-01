package task

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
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

const (
	maxValueLen = 1024
	maxNodes    = 64
)

var allowedOps = map[string]struct{}{
	"=":  {},
	">=": {},
	"<=": {},
	"~=": {},
}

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
func NewFilterEscape(attrs []string) *FilterEscape {
	allow := make([]string, len(attrs))
	copy(allow, attrs)
	sort.Strings(allow)
	return &FilterEscape{allow: allow}
}

// Attrs 返回排序后的白名单副本。
func (f *FilterEscape) Attrs() []string {
	if f == nil {
		return []string{}
	}
	out := make([]string, len(f.allow))
	copy(out, f.allow)
	return out
}

// EscapeFilter 按 RFC 4515 转义过滤器里的值。
func (f *FilterEscape) EscapeFilter(v string) string {
	var b strings.Builder
	b.Grow(len(v))
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case 0:
			b.WriteString(`\00`)
		case '*':
			b.WriteString(`\2a`)
		case '(':
			b.WriteString(`\28`)
		case ')':
			b.WriteString(`\29`)
		case '\\':
			b.WriteString(`\5c`)
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// EscapeDN 按 RFC 4514 转义 DN 里的值。
func (f *FilterEscape) EscapeDN(v string) string {
	var b strings.Builder
	b.Grow(len(v))
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch c {
		case 0:
			b.WriteString(`\00`)
		case '\\':
			b.WriteString(`\\`)
		case ',':
			b.WriteString(`\,`)
		case '+':
			b.WriteString(`\+`)
		case '"':
			b.WriteString(`\"`)
		case '<':
			b.WriteString(`\<`)
		case '>':
			b.WriteString(`\>`)
		case ';':
			b.WriteString(`\;`)
		case ' ':
			if i == 0 || i == len(v)-1 {
				b.WriteString(`\ `)
			} else {
				b.WriteByte(' ')
			}
		case '#':
			if i == 0 {
				b.WriteString(`\#`)
			} else {
				b.WriteByte('#')
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Build 由属性名、操作符与值生成单节点过滤器。
func (f *FilterEscape) Build(attr, op string, value any) (LdapFilter, error) {
	if err := f.AllowAttr(attr); err != nil {
		return LdapFilter{}, ErrBadAttr
	}
	if _, ok := allowedOps[op]; !ok {
		return LdapFilter{}, ErrBadOp
	}

	var raw string
	switch v := value.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		return LdapFilter{}, ErrBadValue
	}

	if len(raw) > maxValueLen {
		return LdapFilter{}, ErrValueTooLong
	}
	escaped := f.EscapeFilter(raw)
	if len(escaped) > maxValueLen {
		return LdapFilter{}, ErrValueTooLong
	}
	return LdapFilter{
		Kind:  KindSimple,
		Attr:  attr,
		Op:    op,
		Value: escaped,
	}, nil
}

// MatchInMemory 在内存属性表上对过滤器求值。
func (f *FilterEscape) MatchInMemory(filter LdapFilter, attrs map[string][]string) (bool, error) {
	if err := f.validateMatchTree(filter, new(int)); err != nil {
		return false, err
	}
	return matchFilter(filter, attrs), nil
}

// AllowAttr 检查属性名是否命中白名单。
func (f *FilterEscape) AllowAttr(attr string) error {
	if f == nil || attr == "" {
		return ErrBadAttr
	}
	for _, allowed := range f.allow {
		if attr == allowed {
			return nil
		}
	}
	return ErrBadAttr
}

// Explain 返回生成器的规则说明。
func (f *FilterEscape) Explain() string {
	attrs := "[]"
	if f != nil {
		attrs = "[" + strings.Join(f.Attrs(), ",") + "]"
	}
	return fmt.Sprintf("attribute whitelist %s; operators =, >=, <=, ~=; filter node limit %d; RFC 4515 filter escaping; RFC 4514 DN escaping", attrs, maxNodes)
}

// And 把若干过滤器合成与节点。
func And(filters ...LdapFilter) (LdapFilter, error) {
	return combine(KindAnd, filters)
}

// Or 把若干过滤器合成或节点。
func Or(filters ...LdapFilter) (LdapFilter, error) {
	return combine(KindOr, filters)
}

// String 返回 (attr=value) 形式的过滤器文本。
func (l LdapFilter) String() string {
	switch l.Kind {
	case KindSimple:
		return "(" + l.Attr + l.Op + l.Value + ")"
	case KindAnd, KindOr:
		prefix := "&"
		if l.Kind == KindOr {
			prefix = "|"
		}
		var b strings.Builder
		b.WriteByte('(')
		b.WriteString(prefix)
		for _, child := range l.Children {
			b.WriteString(child.String())
		}
		b.WriteByte(')')
		return b.String()
	default:
		return ""
	}
}

// Nodes 返回过滤器树的节点总数。
func (l LdapFilter) Nodes() int {
	n := 0
	pending := []LdapFilter{l}
	for len(pending) > 0 {
		last := len(pending) - 1
		node := pending[last]
		pending = pending[:last]
		n++
		if node.Kind == KindAnd || node.Kind == KindOr {
			pending = append(pending, node.Children...)
		}
	}
	return n
}

func combine(kind FilterKind, filters []LdapFilter) (LdapFilter, error) {
	if len(filters) == 0 {
		return LdapFilter{}, ErrBadFilter
	}

	total := 1
	for _, child := range filters {
		n, ok := nodeCountWithin(child, maxNodes-total)
		if !ok {
			return LdapFilter{}, ErrNodeLimit
		}
		total += n
	}

	for _, child := range filters {
		if err := validateStructure(child); err != nil {
			return LdapFilter{}, err
		}
	}

	children := make([]LdapFilter, len(filters))
	for i := range filters {
		children[i] = cloneFilter(filters[i])
	}
	return LdapFilter{Kind: kind, Children: children}, nil
}

func nodeCountWithin(filter LdapFilter, limit int) (int, bool) {
	if limit < 0 {
		return 0, false
	}
	n := 0
	var walk func(LdapFilter) bool
	walk = func(node LdapFilter) bool {
		n++
		if n > limit {
			return false
		}
		if node.Kind == KindAnd || node.Kind == KindOr {
			for _, child := range node.Children {
				if !walk(child) {
					return false
				}
			}
		}
		return true
	}
	if !walk(filter) {
		return 0, false
	}
	return n, true
}

func validateStructure(filter LdapFilter) error {
	switch filter.Kind {
	case KindSimple:
		if filter.Attr == "" {
			return ErrBadFilter
		}
		if _, ok := allowedOps[filter.Op]; !ok {
			return ErrBadFilter
		}
	case KindAnd, KindOr:
		if len(filter.Children) == 0 {
			return ErrBadFilter
		}
		for _, child := range filter.Children {
			if err := validateStructure(child); err != nil {
				return err
			}
		}
	default:
		return ErrBadFilter
	}
	return nil
}

func (f *FilterEscape) validateMatchTree(filter LdapFilter, count *int) error {
	(*count)++
	if *count > maxNodes {
		return ErrNodeLimit
	}

	switch filter.Kind {
	case KindSimple:
		if filter.Attr == "" || filter.Op == "" {
			return ErrBadFilter
		}
		if _, ok := allowedOps[filter.Op]; !ok {
			return ErrBadFilter
		}
		if err := f.AllowAttr(filter.Attr); err != nil {
			return ErrBadAttr
		}
	case KindAnd, KindOr:
		if len(filter.Children) == 0 {
			return ErrBadFilter
		}
		for _, child := range filter.Children {
			if err := f.validateMatchTree(child, count); err != nil {
				return err
			}
		}
	default:
		return ErrBadFilter
	}
	return nil
}

func matchFilter(filter LdapFilter, attrs map[string][]string) bool {
	switch filter.Kind {
	case KindSimple:
		values, ok := attrs[filter.Attr]
		if !ok {
			return false
		}
		wanted := unescapeFilterValue(filter.Value)
		for _, value := range values {
			switch filter.Op {
			case "=":
				if value == wanted {
					return true
				}
			case "~=":
				if strings.EqualFold(value, wanted) {
					return true
				}
			case ">=":
				if value >= wanted {
					return true
				}
			case "<=":
				if value <= wanted {
					return true
				}
			}
		}
		return false
	case KindAnd:
		for _, child := range filter.Children {
			if !matchFilter(child, attrs) {
				return false
			}
		}
		return true
	case KindOr:
		for _, child := range filter.Children {
			if matchFilter(child, attrs) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func cloneFilter(filter LdapFilter) LdapFilter {
	out := filter
	if filter.Children != nil {
		out.Children = make([]LdapFilter, len(filter.Children))
		for i := range filter.Children {
			out.Children[i] = cloneFilter(filter.Children[i])
		}
	}
	return out
}

func unescapeFilterValue(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			i++
			continue
		}
		if i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(hexByte(s[i+1])<<4 | hexByte(s[i+2]))
			i += 3
			continue
		}
		if i+1 < len(s) {
			b.WriteByte(s[i+1])
			i += 2
			continue
		}
		b.WriteByte('\\')
		i++
	}
	return b.String()
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func hexByte(c byte) byte {
	switch {
	case '0' <= c && c <= '9':
		return c - '0'
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10
	default:
		return c - 'A' + 10
	}
}
