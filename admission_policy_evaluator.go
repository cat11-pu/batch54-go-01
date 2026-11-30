package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidSpec      = errors.New("invalid rule spec")
	ErrDuplicateRuleID  = errors.New("duplicate rule id")
	ErrNoRules          = errors.New("no rules")
	ErrInvalidOperation = errors.New("invalid operation")
	ErrMissingField     = errors.New("missing field")
	ErrInvalidPolicy    = errors.New("invalid failure policy")
)

// Operation 是准入请求的操作类型。
type Operation string

const (
	OpCreate  Operation = "CREATE"
	OpUpdate  Operation = "UPDATE"
	OpDelete  Operation = "DELETE"
	OpConnect Operation = "CONNECT"
)

// FailurePolicy 决定规则条件求值出错时的处置方式。
type FailurePolicy string

const (
	FailDeny   FailurePolicy = "Deny"
	FailIgnore FailurePolicy = "Ignore"
)

// Action 是规则命中后产生的效果。
type Action string

const (
	ActionAllow Action = "allow"
	ActionDeny  Action = "deny"
	ActionWarn  Action = "warn"
)

// Object 是待检查的资源对象。
type Object struct {
	Kind      string
	Namespace string
	Name      string
	Labels    map[string]string
	Fields    map[string]string
}

// RuleSpec 描述一条准入规则。
type RuleSpec struct {
	ID         string
	Action     Action
	Ops        []Operation
	MatchExpr  string
	DenyReason string
	Order      int
}

// Decision 是一次求值产生的裁决。
type Decision struct {
	Allowed bool

	matched  []string
	reasons  []string
	warnings []string
}

// Matched 返回本次命中的规则 ID，按升序去重。
func (d Decision) Matched() []string { return nil }

// Reasons 返回拒绝理由，按规则 ID 升序去重。
func (d Decision) Reasons() []string { return nil }

// Warns 返回警告消息，按规则 ID 升序去重。
func (d Decision) Warns() []string { return nil }

// AdmissionRule 是一条已编译的准入规则。
type AdmissionRule struct {
	spec   RuleSpec
	policy FailurePolicy
}

// NewRule 校验并编译一条规则。
func NewRule(spec RuleSpec) (*AdmissionRule, error) { return nil, errNotImplemented }

// ValidateSpec 校验规则描述是否合法。
func ValidateSpec(spec RuleSpec) error { return errNotImplemented }

// NormalizeOp 规范化操作名。
func NormalizeOp(op Operation) (Operation, error) { return "", errNotImplemented }

// Matches 判断规则是否命中对象。
func (r *AdmissionRule) Matches(obj Object, op Operation) (bool, error) {
	return false, errNotImplemented
}

// ID 返回规则 ID。
func (r *AdmissionRule) ID() string { return "" }

// Action 返回规则动作。
func (r *AdmissionRule) Action() Action { return "" }

// Reason 返回规则的拒绝理由文本。
func (r *AdmissionRule) Reason() string { return "" }

// SetFailurePolicy 设置条件求值出错时的处置策略。
func (r *AdmissionRule) SetFailurePolicy(p FailurePolicy) error { return errNotImplemented }

// FailurePolicy 返回当前失败策略。
func (r *AdmissionRule) FailurePolicy() FailurePolicy { return "" }

// Evaluate 对一批对象执行规则求值并输出单一裁决。
func Evaluate(rules []*AdmissionRule, objs []Object, op Operation) (Decision, error) {
	return Decision{}, errNotImplemented
}

// Order 按 Order 字段升序、同值按 ID 升序重排规则。
func Order(rules []*AdmissionRule) error { return errNotImplemented }
