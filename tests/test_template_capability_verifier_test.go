package task

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-b-05"
)

func testSchema() impl.ViewSchema {
	return impl.ViewSchema{
		Root: "User",
		Views: map[string]impl.ViewSpec{
			"User": {Fields: map[string]impl.TypeRef{
				"Name":    {Kind: "string"},
				"Age":     {Kind: "int"},
				"Active":  {Kind: "bool"},
				"Profile": {Kind: "view", View: "Profile"},
			}},
			"Profile": {Fields: map[string]impl.TypeRef{
				"City": {Kind: "string"},
			}},
		},
	}
}

func testFuncs() impl.FuncSet {
	return impl.FuncSet{Arity: map[string]int{"upper": 1}}
}

func TestVerifyRejectsEmptyTemplate(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	for _, src := range []string{"", "  \n\t", "plain text without actions"} {
		if _, _, err := v.Verify("main", []byte(src)); !errors.Is(err, impl.ErrEmptyTemplate) {
			t.Fatalf("src %q: want ErrEmptyTemplate, got %v", src, err)
		}
	}
}

func TestVerifyRejectsOversizedTemplate(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	src := []byte(strings.Repeat("a", impl.MaxTemplateBytes+1))
	if _, _, err := v.Verify("main", src); !errors.Is(err, impl.ErrTemplateTooLarge) {
		t.Fatalf("want ErrTemplateTooLarge, got %v", err)
	}
}

func TestVerifyRejectsMalformedTemplate(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	if _, _, err := v.Verify("main", []byte("{{.Name")); !errors.Is(err, impl.ErrParseFailed) {
		t.Fatalf("want ErrParseFailed, got %v", err)
	}
}

func TestVerifyAllowsDeclaredField(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	caps, report, err := v.Verify("main", []byte("{{.Name}}"))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(caps.Fields) != 1 || caps.Fields[0] != "Name" {
		t.Fatalf("fields = %v, want [Name]", caps.Fields)
	}
	if len(caps.Calls) != 0 {
		t.Fatalf("calls = %v, want empty", caps.Calls)
	}
	if report.Checked != 1 {
		t.Fatalf("checked = %d, want 1", report.Checked)
	}
	if report.Reason != "" {
		t.Fatalf("reason = %q, want empty", report.Reason)
	}
}

func TestVerifyRejectsUndeclaredField(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	_, report, err := v.Verify("main", []byte("{{.Password}}"))
	if !errors.Is(err, impl.ErrFieldNotAllowed) {
		t.Fatalf("want ErrFieldNotAllowed, got %v", err)
	}
	if report.Path != "Password" {
		t.Fatalf("report.Path = %q, want Password", report.Path)
	}
	if report.Reason != "field_not_allowed" {
		t.Fatalf("report.Reason = %q, want field_not_allowed", report.Reason)
	}
}

func TestVerifyRejectsUnregisteredFunction(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	_, report, err := v.Verify("main", []byte("{{evil .Name}}"))
	if !errors.Is(err, impl.ErrUnregisteredFunc) {
		t.Fatalf("want ErrUnregisteredFunc, got %v", err)
	}
	if report.Path != "evil" || report.Reason != "unregistered_func" {
		t.Fatalf("report = %+v, want path evil reason unregistered_func", report)
	}
}

func TestVerifyAllowsRegisteredFunction(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	caps, _, err := v.Verify("main", []byte("{{upper .Name}}"))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(caps.Fields) != 1 || caps.Fields[0] != "Name" {
		t.Fatalf("fields = %v, want [Name]", caps.Fields)
	}
	if len(caps.Calls) != 1 || caps.Calls[0] != "upper" {
		t.Fatalf("calls = %v, want [upper]", caps.Calls)
	}
}

func TestVerifyRejectsBadCallArity(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	_, report, err := v.Verify("main", []byte("{{upper}}"))
	if !errors.Is(err, impl.ErrBadCallArgs) {
		t.Fatalf("want ErrBadCallArgs, got %v", err)
	}
	if report.Path != "upper" || report.Reason != "bad_call_args" {
		t.Fatalf("report = %+v, want path upper reason bad_call_args", report)
	}
}

func TestVerifyResolvesNestedViewPath(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	caps, _, err := v.Verify("main", []byte("{{.Profile.City}}"))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(caps.Fields) != 1 || caps.Fields[0] != "Profile.City" {
		t.Fatalf("fields = %v, want [Profile.City]", caps.Fields)
	}
}

func TestVerifyRejectsFieldOnScalar(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	_, report, err := v.Verify("main", []byte("{{.Name.Length}}"))
	if !errors.Is(err, impl.ErrNotAView) {
		t.Fatalf("want ErrNotAView, got %v", err)
	}
	if report.Path != "Name.Length" {
		t.Fatalf("report.Path = %q, want Name.Length", report.Path)
	}
}

func TestVerifyRejectsDeepPath(t *testing.T) {
	views := make(map[string]impl.ViewSpec)
	const chain = 10
	for i := 0; i < chain; i++ {
		fields := make(map[string]impl.TypeRef)
		if i < chain-1 {
			fields["Next"] = impl.TypeRef{Kind: "view", View: fmt.Sprintf("V%d", i+1)}
		} else {
			fields["Leaf"] = impl.TypeRef{Kind: "string"}
		}
		views[fmt.Sprintf("V%d", i)] = impl.ViewSpec{Fields: fields}
	}
	v := impl.NewVerifier(impl.ViewSchema{Root: "V0", Views: views}, impl.FuncSet{})
	src := "{{" + strings.Repeat(".Next", impl.MaxPathDepth+1) + "}}"
	if _, _, err := v.Verify("main", []byte(src)); !errors.Is(err, impl.ErrPathTooDeep) {
		t.Fatalf("want ErrPathTooDeep, got %v", err)
	}
}

func TestVerifyIfKeepsRootScope(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	caps, _, err := v.Verify("main", []byte("{{if .Active}}{{.Name}}{{end}}"))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(caps.Fields) != 2 || caps.Fields[0] != "Active" || caps.Fields[1] != "Name" {
		t.Fatalf("fields = %v, want [Active Name]", caps.Fields)
	}
}

func TestVerifyCollectsSortedCapabilities(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	caps, report, err := v.Verify("main", []byte("{{.Name}}{{.Profile.City}}{{.Age}}"))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	want := []string{"Age", "Name", "Profile.City"}
	if len(caps.Fields) != len(want) {
		t.Fatalf("fields = %v, want %v", caps.Fields, want)
	}
	for i := range want {
		if caps.Fields[i] != want[i] {
			t.Fatalf("fields = %v, want %v", caps.Fields, want)
		}
	}
	if report.Checked != 3 {
		t.Fatalf("checked = %d, want 3", report.Checked)
	}
}

func TestDenyWrapsCapabilityDenied(t *testing.T) {
	err := impl.Deny("path=Password")
	if !errors.Is(err, impl.ErrCapabilityDenied) {
		t.Fatalf("want ErrCapabilityDenied, got %v", err)
	}
	if !strings.Contains(err.Error(), "path=Password") {
		t.Fatalf("error %q does not carry the denial reason", err.Error())
	}
}

func TestVerifyDeduplicatesCapabilities(t *testing.T) {
	v := impl.NewVerifier(testSchema(), testFuncs())
	caps, report, err := v.Verify("main", []byte("{{.Name}} {{.Name}}"))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if len(caps.Fields) != 1 || caps.Fields[0] != "Name" {
		t.Fatalf("fields = %v, want [Name]", caps.Fields)
	}
	if report.Checked != 2 {
		t.Fatalf("checked = %d, want 2", report.Checked)
	}
}
