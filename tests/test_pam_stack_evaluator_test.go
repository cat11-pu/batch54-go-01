package task

import (
	"errors"
	"fmt"
	"testing"

	impl "gsb/batch54-go-safety-d-28"
)

func parseStack(t *testing.T, text string) *impl.Stack {
	t.Helper()
	s, err := impl.ParseStack(text)
	if err != nil {
		t.Fatalf("parse stack: %v", err)
	}
	if s == nil {
		t.Fatalf("parse returned nil stack")
	}
	return s
}

func TestParseStackRejectsEmpty(t *testing.T) {
	if _, err := impl.ParseStack(""); !errors.Is(err, impl.ErrEmptyStack) {
		t.Fatalf("want ErrEmptyStack, got %v", err)
	}
	if _, err := impl.ParseStack("\n   \n# 只有注释\n"); !errors.Is(err, impl.ErrEmptyStack) {
		t.Fatalf("comment only: want ErrEmptyStack, got %v", err)
	}
}

func TestParseStackKeepsRuleOrder(t *testing.T) {
	s := parseStack(t, "auth required pam_unix.so\nsufficient pam_sss.so\nrequired pam_deny.so\n")
	rules := s.Rules()
	if s.Len() != 3 || len(rules) != 3 {
		t.Fatalf("len = %d/%d, want 3/3", s.Len(), len(rules))
	}
	if rules[0].Control != impl.ControlRequired || rules[0].Module != "pam_unix.so" {
		t.Fatalf("rule 0 = %+v", rules[0])
	}
	if rules[1].Control != impl.ControlSufficient || rules[1].Module != "pam_sss.so" {
		t.Fatalf("rule 1 = %+v", rules[1])
	}
	if rules[2].Module != "pam_deny.so" {
		t.Fatalf("rule 2 = %+v", rules[2])
	}
}

func TestParseStackRejectsUnknownControl(t *testing.T) {
	if _, err := impl.ParseStack("auth bogus pam_x.so\n"); !errors.Is(err, impl.ErrUnknownControl) {
		t.Fatalf("want ErrUnknownControl, got %v", err)
	}
}

func TestParseStackIgnoresComments(t *testing.T) {
	s := parseStack(t, "# 认证配置\n\n[auth]\nrequired pam_unix.so\n# 结尾注释\n")
	if s.Len() != 1 {
		t.Fatalf("len = %d, want 1", s.Len())
	}
	if s.Rules()[0].Module != "pam_unix.so" {
		t.Fatalf("rule = %+v", s.Rules()[0])
	}
}

func TestRunAllRequiredSuccess(t *testing.T) {
	s := parseStack(t, "auth required pam_a.so\nrequired pam_b.so\nrequired pam_c.so\n")
	mods := impl.ModuleSet{
		"pam_a.so": func(ctx impl.AuthCtx) error { return nil },
		"pam_b.so": func(ctx impl.AuthCtx) error { return nil },
		"pam_c.so": func(ctx impl.AuthCtx) error { return nil },
	}
	res, err := s.Run(impl.AuthCtx{User: "alice", Service: "sshd"}, mods)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !res.Passed() || res.Status != impl.ResultOK {
		t.Fatalf("result = %+v, want ok", res)
	}
	trace := s.Trace()
	if len(trace) != 3 {
		t.Fatalf("trace len = %d, want 3", len(trace))
	}
	for i, st := range trace {
		if st.Status != "ok" {
			t.Fatalf("trace[%d] status = %q, want ok", i, st.Status)
		}
	}
	if trace[0].Module != "pam_a.so" || trace[2].Module != "pam_c.so" {
		t.Fatalf("trace order = %+v", trace)
	}
}

func TestRunRequisiteFailureShortCircuits(t *testing.T) {
	s := parseStack(t, "auth requisite pam_a.so\nrequired pam_b.so\n")
	mods := impl.ModuleSet{
		"pam_a.so": func(ctx impl.AuthCtx) error { return errors.New("denied") },
		"pam_b.so": func(ctx impl.AuthCtx) error { return nil },
	}
	res, err := s.Run(impl.AuthCtx{User: "alice"}, mods)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Passed() || res.Status != impl.ResultFail {
		t.Fatalf("result = %+v, want fail", res)
	}
	if res.FailedModule != "pam_a.so" {
		t.Fatalf("failed module = %q, want pam_a.so", res.FailedModule)
	}
	if trace := s.Trace(); len(trace) != 1 {
		t.Fatalf("trace len = %d, want 1 after requisite failure", len(trace))
	}
}

func TestRunSufficientShortCircuits(t *testing.T) {
	s := parseStack(t, "auth sufficient pam_a.so\nrequired pam_b.so\n")
	mods := impl.ModuleSet{
		"pam_a.so": func(ctx impl.AuthCtx) error { return nil },
		"pam_b.so": func(ctx impl.AuthCtx) error { return nil },
	}
	res, err := s.Run(impl.AuthCtx{User: "alice"}, mods)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("result = %+v, want ok", res)
	}
	trace := s.Trace()
	if len(trace) != 1 || trace[0].Module != "pam_a.so" {
		t.Fatalf("trace = %+v, want only pam_a.so", trace)
	}
}

func TestRunOptionalFailureIgnored(t *testing.T) {
	s := parseStack(t, "auth optional pam_a.so\nrequired pam_b.so\n")
	mods := impl.ModuleSet{
		"pam_a.so": func(ctx impl.AuthCtx) error { return errors.New("unavailable") },
		"pam_b.so": func(ctx impl.AuthCtx) error { return nil },
	}
	res, err := s.Run(impl.AuthCtx{User: "alice"}, mods)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("result = %+v, want ok", res)
	}
	trace := s.Trace()
	if len(trace) != 2 {
		t.Fatalf("trace len = %d, want 2", len(trace))
	}
	if trace[0].Status != "fail" || trace[1].Status != "ok" {
		t.Fatalf("trace statuses = %q,%q", trace[0].Status, trace[1].Status)
	}
}

func TestRunUnknownModuleReturnsErrUnknownModule(t *testing.T) {
	s := parseStack(t, "auth required pam_ghost.so\n")
	_, err := s.Run(impl.AuthCtx{User: "alice"}, impl.ModuleSet{})
	if !errors.Is(err, impl.ErrUnknownModule) {
		t.Fatalf("want ErrUnknownModule, got %v", err)
	}
}

func TestControlReturnsCanonicalKind(t *testing.T) {
	s := parseStack(t, "auth required pam_a.so\n")
	c, err := s.Control(impl.ControlRequired)
	if err != nil {
		t.Fatalf("control: %v", err)
	}
	if c.Kind != impl.ControlRequired {
		t.Fatalf("kind = %q, want required", c.Kind)
	}
	if _, err := s.Control(impl.ControlKind("bogus")); !errors.Is(err, impl.ErrUnknownControl) {
		t.Fatalf("want ErrUnknownControl, got %v", err)
	}
}

func TestResetClearsTrace(t *testing.T) {
	s := parseStack(t, "auth required pam_a.so\n")
	mods := impl.ModuleSet{"pam_a.so": func(ctx impl.AuthCtx) error { return nil }}
	if _, err := s.Run(impl.AuthCtx{User: "alice"}, mods); err != nil {
		t.Fatalf("run: %v", err)
	}
	if err := s.Reset(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if n := len(s.Trace()); n != 0 {
		t.Fatalf("trace len after reset = %d, want 0", n)
	}
	if d := s.Depth(); d != 0 {
		t.Fatalf("depth after reset = %d, want 0", d)
	}
}

func TestJumpUnknownSectionReturnsErrUnknownSection(t *testing.T) {
	s := parseStack(t, "auth required pam_a.so\n")
	if err := s.Jump("nope"); !errors.Is(err, impl.ErrUnknownSection) {
		t.Fatalf("want ErrUnknownSection, got %v", err)
	}
}

func TestJumpRedirectsNextRun(t *testing.T) {
	s := parseStack(t, "[auth]\nrequired pam_a.so\n[account]\nrequired pam_b.so\n")
	if err := s.Jump("account"); err != nil {
		t.Fatalf("jump: %v", err)
	}
	mods := impl.ModuleSet{
		"pam_a.so": func(ctx impl.AuthCtx) error { return nil },
		"pam_b.so": func(ctx impl.AuthCtx) error { return errors.New("locked") },
	}
	res, err := s.Run(impl.AuthCtx{User: "alice"}, mods)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Passed() || res.FailedModule != "pam_b.so" {
		t.Fatalf("result = %+v, want fail at pam_b.so", res)
	}
	trace := s.Trace()
	if len(trace) != 1 || trace[0].Section != "account" {
		t.Fatalf("trace = %+v, want single account step", trace)
	}
}

func TestIncludeDepthLimit(t *testing.T) {
	text := "[auth]\nsubstack sub1\n"
	for i := 1; i < 9; i++ {
		text += fmt.Sprintf("[sub%d]\nsubstack sub%d\n", i, i+1)
	}
	text += "[sub9]\nrequired pam_end.so\n"
	s := parseStack(t, text)
	mods := impl.ModuleSet{"pam_end.so": func(ctx impl.AuthCtx) error { return nil }}
	_, err := s.Run(impl.AuthCtx{User: "alice"}, mods)
	if !errors.Is(err, impl.ErrIncludeTooDeep) {
		t.Fatalf("want ErrIncludeTooDeep, got %v", err)
	}
}

func TestRunFailsOnModuleError(t *testing.T) {
	s := parseStack(t, "auth required pam_a.so\n")
	mods := impl.ModuleSet{"pam_a.so": func(ctx impl.AuthCtx) error { return errors.New("bad password") }}
	res, err := s.Run(impl.AuthCtx{User: "alice"}, mods)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Passed() || res.FailedModule != "pam_a.so" {
		t.Fatalf("result = %+v, want fail at pam_a.so", res)
	}
	trace := s.Trace()
	if len(trace) != 1 || trace[0].Status != "fail" {
		t.Fatalf("trace = %+v", trace)
	}
}
