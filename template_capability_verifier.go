package task

import (
	"errors"
	"text/template/parse"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrCapabilityDenied     = errors.New("capability denied")
	ErrEmptyTemplate        = errors.New("empty template")
	ErrTemplateTooLarge     = errors.New("template too large")
	ErrParseFailed          = errors.New("template parse failed")
	ErrFieldNotAllowed      = errors.New("field not allowed")
	ErrNotAView             = errors.New("not a view")
	ErrPathTooDeep          = errors.New("path too deep")
	ErrUnregisteredFunc     = errors.New("unregistered function")
	ErrBadCallArgs          = errors.New("bad call arguments")
	ErrUnregisteredTemplate = errors.New("unregistered template")
	ErrIncludeCycle         = errors.New("include cycle")
	ErrIndexDynamic         = errors.New("dynamic index denied")
)

const (
	MaxTemplateBytes = 64 * 1024
	MaxPathDepth     = 8
	MaxIncludeDepth  = 16
)

// TypeRef 描述一个字段或参数的类型。
type TypeRef struct {
	Kind string
	View string
}

// ViewSpec 是一个视图的只读字段表。
type ViewSpec struct {
	Fields map[string]TypeRef
}

// ViewSchema 是根视图与全部视图声明。
type ViewSchema struct {
	Root  string
	Views map[string]ViewSpec
}

// FuncSet 是允许调用的函数及其参数个数。
type FuncSet struct {
	Arity map[string]int
}

// Scope 是当前解析作用域。
type Scope struct {
	View  string
	Depth int
}

// CapabilityPath 是模板实际使用到的能力集合。
type CapabilityPath struct {
	Fields   []string
	Calls    []string
	Includes []string
}

func (c CapabilityPath) Sorted() []string { return nil }

// Report 是最近一次校验的报告。
type Report struct {
	Path    string
	Reason  string
	Checked int
}

func (r Report) String() string { return "" }

// Verifier 持有视图 schema、函数表与已注册模板的快照。
type Verifier struct{}

func NewVerifier(schema ViewSchema, funcs FuncSet) *Verifier { return &Verifier{} }

func (v *Verifier) Verify(name string, src []byte) (CapabilityPath, Report, error) {
	return CapabilityPath{}, Report{}, errNotImplemented
}

func (v *Verifier) Walk(node parse.Node, scope Scope) error { return errNotImplemented }

func (v *Verifier) ResolvePath(scope Scope, path []string) (TypeRef, error) {
	return TypeRef{}, errNotImplemented
}

func (v *Verifier) CheckCall(fn string, args []TypeRef) error { return errNotImplemented }

func (v *Verifier) IncludeClosure(root string) ([]string, error) {
	return nil, errNotImplemented
}

func (v *Verifier) Load(name string, src []byte) error { return errNotImplemented }

func Deny(reason string) error { return errNotImplemented }
