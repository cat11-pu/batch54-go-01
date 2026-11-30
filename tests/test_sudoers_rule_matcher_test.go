package task

import (
	"errors"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-d-27"
)

func parseRuleset(t *testing.T, text string) *impl.Ruleset {
	t.Helper()
	rs, err := impl.Parse(text)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rs == nil {
		t.Fatalf("parse returned nil ruleset")
	}
	return rs
}

func TestParsePreservesRuleOrder(t *testing.T) {
	rs := parseRuleset(t, "alice ALL=(ALL) /usr/bin/ls\nbob web1=(ALL) NOPASSWD: /usr/bin/id\n")
	rules := rs.Rules()
	if rs.Len() != 2 || len(rules) != 2 {
		t.Fatalf("len = %d/%d, want 2/2", rs.Len(), len(rules))
	}
	if len(rules[0].UserSpec) != 1 || rules[0].UserSpec[0] != "alice" {
		t.Fatalf("rule 0 user = %v", rules[0].UserSpec)
	}
	if len(rules[1].HostSpec) != 1 || rules[1].HostSpec[0] != "web1" {
		t.Fatalf("rule 1 host = %v", rules[1].HostSpec)
	}
	if rules[0].Index != 0 || rules[1].Index != 1 {
		t.Fatalf("indexes = %d,%d", rules[0].Index, rules[1].Index)
	}
}

func TestParseIgnoresCommentsAndBlankLines(t *testing.T) {
	rs := parseRuleset(t, "# 运维备注\n\n# 第二条注释\nalice ALL=(ALL) /usr/bin/ls\n\n")
	if rs.Len() != 1 {
		t.Fatalf("len = %d, want 1", rs.Len())
	}
}

func TestParseRejectsMalformedRule(t *testing.T) {
	if _, err := impl.Parse("alice\n"); !errors.Is(err, impl.ErrSyntax) {
		t.Fatalf("want ErrSyntax, got %v", err)
	}
	if _, err := impl.Parse("alice ALL=(ALL)\n"); !errors.Is(err, impl.ErrSyntax) {
		t.Fatalf("missing command: want ErrSyntax, got %v", err)
	}
}

func TestMatchAllowsLiteralUserHostCommand(t *testing.T) {
	rs := parseRuleset(t, "alice ALL=(ALL) /usr/bin/ls\n")
	v, err := rs.Match("alice", "web1", "/usr/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if !v.Allowed() || v.Decision != impl.DecisionAllow {
		t.Fatalf("verdict = %+v, want allow", v)
	}
	if v.Index != 0 {
		t.Fatalf("index = %d, want 0", v.Index)
	}
}

func TestMatchDeniesUnknownUser(t *testing.T) {
	rs := parseRuleset(t, "alice ALL=(ALL) /usr/bin/ls\n")
	v, err := rs.Match("bob", "web1", "/usr/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if v.Allowed() || v.Decision != impl.DecisionDeny {
		t.Fatalf("verdict = %+v, want deny", v)
	}
	if v.Index != -1 {
		t.Fatalf("index = %d, want -1", v.Index)
	}
}

func TestMatchDeniesWrongHost(t *testing.T) {
	rs := parseRuleset(t, "alice web1=(ALL) /usr/bin/ls\n")
	v, err := rs.Match("alice", "db2", "/usr/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if v.Allowed() || v.Index != -1 {
		t.Fatalf("verdict = %+v, want deny at -1", v)
	}
}

func TestMatchDeniesWrongCommandPath(t *testing.T) {
	rs := parseRuleset(t, "alice ALL=(ALL) /usr/bin/ls\n")
	v, err := rs.Match("alice", "web1", "/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if v.Allowed() || v.Index != -1 {
		t.Fatalf("verdict = %+v, want deny at -1", v)
	}
}

func TestMatchExpandsUserAlias(t *testing.T) {
	rs := parseRuleset(t, "User_Alias OPS = alice, bob\nOPS ALL=(ALL) /usr/bin/ls\n")
	v, err := rs.Match("bob", "web1", "/usr/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if !v.Allowed() || v.Index != 0 {
		t.Fatalf("verdict = %+v, want allow at 0", v)
	}
}

func TestMatchExpandsHostAlias(t *testing.T) {
	rs := parseRuleset(t, "Host_Alias WEBS = web1, web2\nalice WEBS=(ALL) /usr/bin/ls\n")
	v, err := rs.Match("alice", "web2", "/usr/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if !v.Allowed() || v.Index != 0 {
		t.Fatalf("verdict = %+v, want allow at 0", v)
	}
}

func TestMatchExpandsCmndAlias(t *testing.T) {
	rs := parseRuleset(t, "Cmnd_Alias TOOLS = /usr/bin/ls, /usr/bin/id\nalice ALL=(ALL) TOOLS\n")
	v, err := rs.Match("alice", "web1", "/usr/bin/id", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if !v.Allowed() || v.Index != 0 {
		t.Fatalf("verdict = %+v, want allow at 0", v)
	}
}

func TestAliasesListsDeclaredMembers(t *testing.T) {
	rs := parseRuleset(t, "User_Alias OPS = alice, bob\nHost_Alias WEBS = web1\nalice ALL=(ALL) /usr/bin/ls\n")
	aliases := rs.Aliases()
	members, ok := aliases["OPS"]
	if !ok {
		t.Fatalf("OPS missing from %v", aliases)
	}
	if len(members) != 2 || members[0] != "alice" || members[1] != "bob" {
		t.Fatalf("OPS = %v, want [alice bob]", members)
	}
	if got := aliases["WEBS"]; len(got) != 1 || got[0] != "web1" {
		t.Fatalf("WEBS = %v, want [web1]", got)
	}
}

func TestResolveRejectsUnknownAlias(t *testing.T) {
	rs := parseRuleset(t, "alice ALL=(ALL) /usr/bin/ls\n")
	if err := rs.Resolve([]string{"MISSING"}); !errors.Is(err, impl.ErrUnknownAlias) {
		t.Fatalf("want ErrUnknownAlias, got %v", err)
	}
}

func TestResolveExpandsNestedAlias(t *testing.T) {
	rs := parseRuleset(t, "Cmnd_Alias INNER = /bin/ls\nCmnd_Alias OUTER = INNER\nalice ALL=(ALL) OUTER\n")
	if err := rs.Resolve([]string{"OUTER"}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	expanded, ok := rs.Alias("OUTER")
	if !ok {
		t.Fatalf("alias OUTER not found")
	}
	if len(expanded) != 1 || expanded[0] != "/bin/ls" {
		t.Fatalf("expanded = %v, want [/bin/ls]", expanded)
	}
}

func TestTagsCarryNoPasswd(t *testing.T) {
	rs := parseRuleset(t, "alice ALL=(ALL) NOPASSWD: /usr/bin/ls\n")
	v, err := rs.Match("alice", "web1", "/usr/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	tags := rs.Tags(v)
	if !tags.Has("NOPASSWD") {
		t.Fatalf("tags = %v, want NOPASSWD", tags)
	}
	if tags.Has("PASSWD") {
		t.Fatalf("tags = %v, must not carry PASSWD", tags)
	}
}

func TestExplainMentionsMatchedCommand(t *testing.T) {
	rs := parseRuleset(t, "alice ALL=(ALL) /usr/bin/ls\n")
	v, err := rs.Match("alice", "web1", "/usr/bin/ls", nil)
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	text := rs.Explain(v)
	if !strings.Contains(text, "/usr/bin/ls") {
		t.Fatalf("explain %q missing command", text)
	}
	if !strings.Contains(strings.ToLower(text), "allow") {
		t.Fatalf("explain %q missing allow", text)
	}
}
