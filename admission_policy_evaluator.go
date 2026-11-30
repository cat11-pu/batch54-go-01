package task

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

var (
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
func (d Decision) Matched() []string { return d.matched }

// Reasons 返回拒绝理由，按规则 ID 升序去重。
func (d Decision) Reasons() []string { return d.reasons }

// Warns 返回警告消息，按规则 ID 升序去重。
func (d Decision) Warns() []string { return d.warnings }

// matchTerm 是编译后的单个匹配条件。
type matchTerm struct {
	isField bool
	key     string
	value   string
}

// AdmissionRule 是一条已编译的准入规则。
type AdmissionRule struct {
	spec   RuleSpec
	ops    []Operation
	terms  []matchTerm
	policy FailurePolicy
	mu     sync.RWMutex
}

// parseMatchTerms 把逗号分隔的表达式编译成只读条件序列。
func parseMatchTerms(expr string) ([]matchTerm, error) {
	var terms []matchTerm
	for _, raw := range strings.Split(expr, ",") {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			return nil, ErrInvalidSpec
		}
		left := strings.TrimSpace(parts[0])
		term := matchTerm{value: parts[1]}
		if strings.HasPrefix(left, "field:") {
			term.isField = true
			term.key = strings.TrimSpace(strings.TrimPrefix(left, "field:"))
		} else {
			term.key = left
		}
		if term.key == "" {
			return nil, ErrInvalidSpec
		}
		terms = append(terms, term)
	}
	return terms, nil
}

// NewRule 校验并编译一条规则。
func NewRule(spec RuleSpec) (*AdmissionRule, error) {
	if err := ValidateSpec(spec); err != nil {
		return nil, err
	}
	terms, err := parseMatchTerms(spec.MatchExpr)
	if err != nil {
		return nil, err
	}
	ops := make([]Operation, 0, len(spec.Ops))
	for _, op := range spec.Ops {
		normalized, err := NormalizeOp(op)
		if err != nil {
			return nil, err
		}
		ops = append(ops, normalized)
	}
	return &AdmissionRule{
		spec:   spec,
		ops:    ops,
		terms:  terms,
		policy: FailDeny,
	}, nil
}

// ValidateSpec 校验规则描述是否合法。
func ValidateSpec(spec RuleSpec) error {
	if strings.TrimSpace(spec.ID) == "" {
		return ErrInvalidSpec
	}
	switch spec.Action {
	case ActionAllow, ActionDeny, ActionWarn:
	default:
		return ErrInvalidSpec
	}
	if _, err := parseMatchTerms(spec.MatchExpr); err != nil {
		return err
	}
	return nil
}

// NormalizeOp 规范化操作名。
func NormalizeOp(op Operation) (Operation, error) {
	switch Operation(strings.ToUpper(strings.TrimSpace(string(op)))) {
	case OpCreate:
		return OpCreate, nil
	case OpUpdate:
		return OpUpdate, nil
	case OpDelete:
		return OpDelete, nil
	case OpConnect:
		return OpConnect, nil
	default:
		return "", ErrInvalidOperation
	}
}

// Matches 判断规则是否命中对象。
func (r *AdmissionRule) Matches(obj Object, op Operation) (bool, error) {
	normalized, err := NormalizeOp(op)
	if err != nil {
		return false, err
	}
	if len(r.ops) > 0 {
		applies := false
		for _, candidate := range r.ops {
			if candidate == normalized {
				applies = true
				break
			}
		}
		if !applies {
			return false, nil
		}
	}
	for _, term := range r.terms {
		if term.isField {
			value, ok := obj.Fields[term.key]
			if !ok {
				return false, ErrMissingField
			}
			if value != term.value {
				return false, nil
			}
			continue
		}
		value, ok := obj.Labels[term.key]
		if !ok || value != term.value {
			return false, nil
		}
	}
	return true, nil
}

// ID 返回规则 ID。
func (r *AdmissionRule) ID() string { return r.spec.ID }

// Action 返回规则动作。
func (r *AdmissionRule) Action() Action { return r.spec.Action }

// Reason 返回规则的拒绝理由文本。
func (r *AdmissionRule) Reason() string { return r.spec.DenyReason }

// SetFailurePolicy 设置条件求值出错时的处置策略。
func (r *AdmissionRule) SetFailurePolicy(p FailurePolicy) error {
	if p != FailDeny && p != FailIgnore {
		return ErrInvalidPolicy
	}
	r.mu.Lock()
	r.policy = p
	r.mu.Unlock()
	return nil
}

// FailurePolicy 返回当前失败策略。
func (r *AdmissionRule) FailurePolicy() FailurePolicy {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.policy
}

// ruleLess 报告规则 a 是否应排在规则 b 之前。
func ruleLess(a, b *AdmissionRule) bool {
	if a.spec.Order != b.spec.Order {
		return a.spec.Order < b.spec.Order
	}
	return a.spec.ID < b.spec.ID
}

// Evaluate 对一批对象执行规则求值并输出单一裁决。
func Evaluate(rules []*AdmissionRule, objs []Object, op Operation) (Decision, error) {
	if len(rules) == 0 {
		return Decision{}, ErrNoRules
	}
	normalized, err := NormalizeOp(op)
	if err != nil {
		return Decision{}, err
	}

	ordered := make([]*AdmissionRule, len(rules))
	copy(ordered, rules)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ruleLess(ordered[i], ordered[j])
	})

	allowed := true
	denied := make([]bool, len(objs))
	reasonByID := make(map[string]string)
	warnByID := make(map[string]string)
	matchedSet := make(map[string]struct{})

	for _, rule := range ordered {
		for i := range objs {
			if denied[i] {
				continue
			}
			matched, matchErr := rule.Matches(objs[i], normalized)
			if matchErr != nil {
				if rule.FailurePolicy() == FailIgnore {
					continue
				}
				allowed = false
				denied[i] = true
				id := rule.ID()
				if _, exists := reasonByID[id]; !exists {
					reasonByID[id] = id + ": evaluation error"
				}
				continue
			}
			if !matched {
				continue
			}
			id := rule.ID()
			matchedSet[id] = struct{}{}
			switch rule.Action() {
			case ActionDeny:
				allowed = false
				denied[i] = true
				if _, exists := reasonByID[id]; !exists {
					reasonByID[id] = rule.Reason()
				}
			case ActionWarn:
				if _, exists := warnByID[id]; !exists {
					warnByID[id] = rule.Reason()
				}
			}
		}
	}

	return Decision{
		Allowed:  allowed,
		matched:  sortedIDSet(matchedSet),
		reasons:  sortedIDTexts(reasonByID),
		warnings: sortedIDTexts(warnByID),
	}, nil
}

// sortedIDSet 按规则 ID 升序输出去重后的 ID。
func sortedIDSet(set map[string]struct{}) []string {
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id)
	}
	return out
}

// sortedIDTexts 按规则 ID 升序输出去重后的文本。
func sortedIDTexts(byID map[string]string) []string {
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, byID[id])
	}
	return out
}

// Order 按 Order 字段升序、同值按 ID 升序重排规则。
func Order(rules []*AdmissionRule) error {
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		id := rule.ID()
		if _, exists := seen[id]; exists {
			return ErrDuplicateRuleID
		}
		seen[id] = struct{}{}
	}
	sort.SliceStable(rules, func(i, j int) bool {
		return ruleLess(rules[i], rules[j])
	})
	return nil
}
