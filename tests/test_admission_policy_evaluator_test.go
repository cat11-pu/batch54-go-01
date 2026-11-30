package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-16"
)

func mustRule(t *testing.T, spec impl.RuleSpec) *impl.AdmissionRule {
	t.Helper()
	r, err := impl.NewRule(spec)
	if err != nil {
		t.Fatalf("NewRule(%s): %v", spec.ID, err)
	}
	return r
}

func TestNewRuleRejectsEmptyID(t *testing.T) {
	_, err := impl.NewRule(impl.RuleSpec{Action: impl.ActionDeny, MatchExpr: "env=prod"})
	if !errors.Is(err, impl.ErrInvalidSpec) {
		t.Fatalf("want ErrInvalidSpec, got %v", err)
	}
}

func TestNewRuleRejectsUnknownAction(t *testing.T) {
	_, err := impl.NewRule(impl.RuleSpec{ID: "r1", Action: impl.Action("audit"), MatchExpr: "env=prod"})
	if !errors.Is(err, impl.ErrInvalidSpec) {
		t.Fatalf("want ErrInvalidSpec, got %v", err)
	}
}

func TestNewRuleStoresSpecAndDefaultsToDeny(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{
		ID:         "r1",
		Action:     impl.ActionDeny,
		MatchExpr:  "env=prod",
		DenyReason: "blocked",
		Order:      7,
	})
	if r.ID() != "r1" || r.Action() != impl.ActionDeny || r.Reason() != "blocked" {
		t.Fatalf("unexpected rule meta id=%q action=%q reason=%q", r.ID(), r.Action(), r.Reason())
	}
	if r.FailurePolicy() != impl.FailDeny {
		t.Fatalf("want default FailDeny, got %q", r.FailurePolicy())
	}
}

func TestNormalizeOpAcceptsLowercaseAndRejectsUnknown(t *testing.T) {
	got, err := impl.NormalizeOp("create")
	if err != nil || got != impl.OpCreate {
		t.Fatalf("want CREATE, got %q err=%v", got, err)
	}
	if _, err := impl.NormalizeOp("PATCH"); !errors.Is(err, impl.ErrInvalidOperation) {
		t.Fatalf("want ErrInvalidOperation, got %v", err)
	}
}

func TestMatchesRejectsMissingFieldReference(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{ID: "r1", Action: impl.ActionDeny, MatchExpr: "field:team=sec"})
	obj := impl.Object{Kind: "Pod", Labels: map[string]string{"env": "prod"}}
	if _, err := r.Matches(obj, impl.OpUpdate); !errors.Is(err, impl.ErrMissingField) {
		t.Fatalf("want ErrMissingField, got %v", err)
	}
}

func TestMatchesRespectsOperationFilter(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{
		ID:        "r1",
		Action:    impl.ActionDeny,
		Ops:       []impl.Operation{impl.OpCreate},
		MatchExpr: "env=prod",
	})
	obj := impl.Object{Kind: "Pod", Labels: map[string]string{"env": "prod"}}
	got, err := r.Matches(obj, impl.OpUpdate)
	if err != nil || got {
		t.Fatalf("want false/nil for UPDATE, got %v/%v", got, err)
	}
	got, err = r.Matches(obj, impl.OpCreate)
	if err != nil || !got {
		t.Fatalf("want true/nil for CREATE, got %v/%v", got, err)
	}
}

func TestMatchesRequiresEveryLabel(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{ID: "r1", Action: impl.ActionDeny, MatchExpr: "env=prod,tier=web"})
	ok, err := r.Matches(impl.Object{Labels: map[string]string{"env": "prod", "tier": "web"}}, impl.OpCreate)
	if err != nil || !ok {
		t.Fatalf("want true/nil for full labels, got %v/%v", ok, err)
	}
	ok, err = r.Matches(impl.Object{Labels: map[string]string{"env": "prod"}}, impl.OpCreate)
	if err != nil || ok {
		t.Fatalf("want false/nil for missing tier, got %v/%v", ok, err)
	}
}

func TestEvaluateDeniesOnMatchedDeny(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{
		ID:         "deny-1",
		Action:     impl.ActionDeny,
		MatchExpr:  "env=prod",
		DenyReason: "no prod writes",
		Order:      1,
	})
	d, err := impl.Evaluate([]*impl.AdmissionRule{r}, []impl.Object{{Labels: map[string]string{"env": "prod"}}}, impl.OpCreate)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatalf("want deny, got allow")
	}
	reasons := d.Reasons()
	if len(reasons) != 1 || reasons[0] != "no prod writes" {
		t.Fatalf("want reasons [no prod writes], got %v", reasons)
	}
	matched := d.Matched()
	if len(matched) != 1 || matched[0] != "deny-1" {
		t.Fatalf("want matched [deny-1], got %v", matched)
	}
}

func TestEvaluateAllowsWhenNothingMatches(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{ID: "deny-1", Action: impl.ActionDeny, MatchExpr: "env=prod", DenyReason: "no prod writes"})
	d, err := impl.Evaluate([]*impl.AdmissionRule{r}, []impl.Object{{Labels: map[string]string{"env": "dev"}}}, impl.OpCreate)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !d.Allowed {
		t.Fatalf("want allow, got deny")
	}
	if len(d.Reasons()) != 0 || len(d.Matched()) != 0 {
		t.Fatalf("want empty reasons/matched, got %v/%v", d.Reasons(), d.Matched())
	}
}

func TestEvaluateRejectsEmptyRuleList(t *testing.T) {
	_, err := impl.Evaluate(nil, []impl.Object{{Kind: "Pod"}}, impl.OpCreate)
	if !errors.Is(err, impl.ErrNoRules) {
		t.Fatalf("want ErrNoRules, got %v", err)
	}
}

func TestSetFailurePolicyRejectsUnknown(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{ID: "r1", Action: impl.ActionDeny, MatchExpr: "env=prod"})
	if err := r.SetFailurePolicy(impl.FailurePolicy("Retry")); !errors.Is(err, impl.ErrInvalidPolicy) {
		t.Fatalf("want ErrInvalidPolicy, got %v", err)
	}
	if err := r.SetFailurePolicy(impl.FailIgnore); err != nil {
		t.Fatalf("set FailIgnore: %v", err)
	}
	if r.FailurePolicy() != impl.FailIgnore {
		t.Fatalf("want FailIgnore, got %q", r.FailurePolicy())
	}
}

func TestEvaluateDenyPolicyOnEvalError(t *testing.T) {
	r := mustRule(t, impl.RuleSpec{ID: "deny-err", Action: impl.ActionDeny, MatchExpr: "field:team=sec", DenyReason: "x", Order: 1})
	d, err := impl.Evaluate([]*impl.AdmissionRule{r}, []impl.Object{{Kind: "Pod"}}, impl.OpCreate)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatalf("want deny under default policy")
	}
	reasons := d.Reasons()
	if len(reasons) != 1 || reasons[0] != "deny-err: evaluation error" {
		t.Fatalf("want [deny-err: evaluation error], got %v", reasons)
	}
}

func TestOrderSortsByOrderThenID(t *testing.T) {
	rules := []*impl.AdmissionRule{
		mustRule(t, impl.RuleSpec{ID: "b", Action: impl.ActionDeny, MatchExpr: "", Order: 20}),
		mustRule(t, impl.RuleSpec{ID: "c", Action: impl.ActionDeny, MatchExpr: "", Order: 10}),
		mustRule(t, impl.RuleSpec{ID: "a", Action: impl.ActionDeny, MatchExpr: "", Order: 10}),
	}
	if err := impl.Order(rules); err != nil {
		t.Fatalf("Order: %v", err)
	}
	got := []string{rules[0].ID(), rules[1].ID(), rules[2].ID()}
	if got[0] != "a" || got[1] != "c" || got[2] != "b" {
		t.Fatalf("want [a c b], got %v", got)
	}
}

func TestOrderRejectsDuplicateID(t *testing.T) {
	rules := []*impl.AdmissionRule{
		mustRule(t, impl.RuleSpec{ID: "dup", Action: impl.ActionDeny, MatchExpr: "", Order: 1}),
		mustRule(t, impl.RuleSpec{ID: "dup", Action: impl.ActionAllow, MatchExpr: "", Order: 2}),
	}
	if err := impl.Order(rules); !errors.Is(err, impl.ErrDuplicateRuleID) {
		t.Fatalf("want ErrDuplicateRuleID, got %v", err)
	}
}

func TestEvaluateMergesReasonsAcrossObjects(t *testing.T) {
	ruleA := mustRule(t, impl.RuleSpec{ID: "rule-a", Action: impl.ActionDeny, MatchExpr: "env=one", DenyReason: "reason-a", Order: 2})
	ruleB := mustRule(t, impl.RuleSpec{ID: "rule-b", Action: impl.ActionDeny, MatchExpr: "env=two", DenyReason: "reason-b", Order: 1})
	objs := []impl.Object{
		{Labels: map[string]string{"env": "one"}},
		{Labels: map[string]string{"env": "two"}},
	}
	d, err := impl.Evaluate([]*impl.AdmissionRule{ruleB, ruleA}, objs, impl.OpUpdate)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if d.Allowed {
		t.Fatalf("want deny, got allow")
	}
	reasons := d.Reasons()
	if len(reasons) != 2 || reasons[0] != "reason-a" || reasons[1] != "reason-b" {
		t.Fatalf("want [reason-a reason-b], got %v", reasons)
	}
	matched := d.Matched()
	if len(matched) != 2 || matched[0] != "rule-a" || matched[1] != "rule-b" {
		t.Fatalf("want [rule-a rule-b], got %v", matched)
	}
}
