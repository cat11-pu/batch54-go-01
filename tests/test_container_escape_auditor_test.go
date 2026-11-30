package task

import (
	"errors"
	"fmt"
	"testing"

	impl "gsb/batch54-go-safety-b-21"
)

func cleanSpec(name string) impl.ContainerSpec {
	return impl.ContainerSpec{
		Name:            name,
		SeccompProfile:  "runtime/default",
		AppArmorProfile: "runtime/default",
	}
}

func TestAuditRejectsTooManyMounts(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("web")
	spec.Mounts = make([]impl.Mount, 257)
	for i := range spec.Mounts {
		spec.Mounts[i] = impl.Mount{Kind: "emptyDir"}
	}
	if _, err := a.Audit(spec); !errors.Is(err, impl.ErrTooManyMounts) {
		t.Fatalf("want ErrTooManyMounts, got %v", err)
	}
}

func TestAuditAcceptsMountCountAtLimit(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("web")
	spec.Mounts = make([]impl.Mount, 256)
	for i := range spec.Mounts {
		spec.Mounts[i] = impl.Mount{Kind: "emptyDir"}
	}
	if _, err := a.Audit(spec); err != nil {
		t.Fatalf("mount count at limit must be accepted, got %v", err)
	}
}

func TestNewAuditorCustomMountLimit(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{MaxMounts: 2})
	spec := cleanSpec("web")
	spec.Mounts = []impl.Mount{
		{Kind: "emptyDir"},
		{Kind: "emptyDir"},
		{Kind: "emptyDir"},
	}
	if _, err := a.Audit(spec); !errors.Is(err, impl.ErrTooManyMounts) {
		t.Fatalf("want ErrTooManyMounts with custom limit, got %v", err)
	}
}

func TestAuditRejectsTooManyCapabilities(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("web")
	spec.Capabilities = make([]string, 65)
	for i := range spec.Capabilities {
		spec.Capabilities[i] = fmt.Sprintf("CAP_EXTRA_%d", i)
	}
	if _, err := a.Audit(spec); !errors.Is(err, impl.ErrTooManyCapabilities) {
		t.Fatalf("want ErrTooManyCapabilities, got %v", err)
	}
}

func TestAuditRejectsEmptySpecName(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("   ")
	if _, err := a.Audit(spec); !errors.Is(err, impl.ErrInvalidSpec) {
		t.Fatalf("want ErrInvalidSpec for blank name, got %v", err)
	}
}

func TestAuditCleanSpecNoFindings(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	rep, err := a.Audit(cleanSpec("web"))
	if err != nil {
		t.Fatalf("clean spec: %v", err)
	}
	if len(rep.Findings) != 0 {
		t.Fatalf("want 0 findings, got %d", len(rep.Findings))
	}
	if rep.Level != impl.LevelNone {
		t.Fatalf("want LevelNone, got %v", rep.Level)
	}
}

func TestAuditReportsAppArmorMissing(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("web")
	spec.AppArmorProfile = ""
	rep, err := a.Audit(spec)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(rep.Findings) != 1 {
		t.Fatalf("want 1 finding, got %d", len(rep.Findings))
	}
	f := rep.Findings[0]
	if f.RuleID != impl.RuleAppArmorMissing || f.Level != impl.LevelMedium {
		t.Fatalf("want APPARMOR_MISSING/medium, got %s/%v", f.RuleID, f.Level)
	}
	if rep.Level != impl.LevelMedium {
		t.Fatalf("report level want medium, got %v", rep.Level)
	}
}

func TestAuditMergesNamespaceSignals(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("web")
	spec.HostNetwork = true
	spec.HostIPC = true
	rep, err := a.Audit(spec)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	count := 0
	for _, f := range rep.Findings {
		if f.RuleID == impl.RuleHostNamespace {
			count++
			if f.Level != impl.LevelMedium {
				t.Fatalf("HOST_NAMESPACE level want medium, got %v", f.Level)
			}
		}
	}
	if count != 1 {
		t.Fatalf("want exactly 1 HOST_NAMESPACE finding, got %d", count)
	}
}

func TestAuditFindingsOrdered(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("web")
	spec.AppArmorProfile = ""
	spec.AllowPrivilegeEscalation = true
	spec.Capabilities = []string{"SYS_ADMIN"}
	spec.HostNetwork = true
	rep, err := a.Audit(spec)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	want := []string{
		impl.RuleCapDangerous,
		impl.RulePrivescAllowed,
		impl.RuleAppArmorMissing,
		impl.RuleHostNamespace,
	}
	if len(rep.Findings) != len(want) {
		t.Fatalf("want %d findings, got %d", len(want), len(rep.Findings))
	}
	for i, id := range want {
		if rep.Findings[i].RuleID != id {
			t.Fatalf("finding %d want %s, got %s", i, id, rep.Findings[i].RuleID)
		}
	}
}

func TestScoreTakesHighestNotSum(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	got := a.Score([]impl.EscapeFinding{
		{Level: impl.LevelLow},
		{Level: impl.LevelLow},
		{Level: impl.LevelMedium},
	})
	if got != impl.LevelMedium {
		t.Fatalf("want medium, got %v", got)
	}
	if a.Score(nil) != impl.LevelNone {
		t.Fatalf("empty findings want LevelNone, got %v", a.Score(nil))
	}
}

func TestRulesOrderedAndCopied(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	rules := a.Rules()
	if len(rules) != 10 {
		t.Fatalf("want 10 rules, got %d", len(rules))
	}
	for i := 1; i < len(rules); i++ {
		if rules[i-1].ID >= rules[i].ID {
			t.Fatalf("rules not ordered: %s before %s", rules[i-1].ID, rules[i].ID)
		}
	}
	if rules[0].ID != impl.RuleAppArmorMissing {
		t.Fatalf("first rule want %s, got %s", impl.RuleAppArmorMissing, rules[0].ID)
	}
	rules[0].ID = "TAMPERED"
	if a.Rules()[0].ID == "TAMPERED" {
		t.Fatalf("Rules() must return an immutable copy")
	}
}

func TestRemediateKnownAndUnknown(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	got := a.Remediate(impl.EscapeFinding{RuleID: impl.RuleAppArmorMissing, Level: impl.LevelMedium})
	if got.RuleID != impl.RuleAppArmorMissing || got.Level != impl.LevelMedium {
		t.Fatalf("suggestion echo mismatch: %+v", got)
	}
	if len(got.Steps) < 2 {
		t.Fatalf("want at least 2 remediation steps, got %d", len(got.Steps))
	}
	for i, s := range got.Steps {
		if s == "" {
			t.Fatalf("step %d must not be empty", i)
		}
	}
	if unk := a.Remediate(impl.EscapeFinding{RuleID: "NO_SUCH_RULE"}); unk.RuleID != "" || len(unk.Steps) != 0 {
		t.Fatalf("unknown rule want empty suggestion, got %+v", unk)
	}
}

func TestDiffAddedFixed(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	prev := impl.Report{Findings: []impl.EscapeFinding{
		{RuleID: impl.RuleAppArmorMissing, Level: impl.LevelMedium},
		{RuleID: impl.RuleHostNamespace, Level: impl.LevelMedium},
	}}
	next := impl.Report{Findings: []impl.EscapeFinding{
		{RuleID: impl.RuleHostNamespace, Level: impl.LevelMedium},
		{RuleID: impl.RuleCapDangerous, Level: impl.LevelHigh, Path: "SYS_ADMIN"},
	}}
	added, fixed := a.Diff(prev, next)
	if len(added) != 1 || added[0].RuleID != impl.RuleCapDangerous {
		t.Fatalf("want added=[CAP_DANGEROUS], got %+v", added)
	}
	if len(fixed) != 1 || fixed[0].RuleID != impl.RuleAppArmorMissing {
		t.Fatalf("want fixed=[APPARMOR_MISSING], got %+v", fixed)
	}
}

func TestAllowUsesAllowedRules(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{AllowedRules: []string{impl.RuleAppArmorMissing}})
	if !a.Allow(impl.EscapeFinding{RuleID: impl.RuleAppArmorMissing}) {
		t.Fatalf("allowed rule must be accepted")
	}
	if a.Allow(impl.EscapeFinding{RuleID: impl.RuleHostNamespace}) {
		t.Fatalf("non-allowed rule must not be accepted")
	}
}

func TestAuditDroppedCapabilityNotReported(t *testing.T) {
	a := impl.NewAuditor(impl.AuditorConfig{})
	spec := cleanSpec("web")
	spec.Capabilities = []string{"SYS_ADMIN"}
	spec.CapDrop = []string{"SYS_ADMIN"}
	rep, err := a.Audit(spec)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(rep.Findings) != 0 {
		t.Fatalf("dropped capability must not be reported, got %+v", rep.Findings)
	}
}
