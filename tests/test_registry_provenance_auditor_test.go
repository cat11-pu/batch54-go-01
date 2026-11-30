package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-b-20"
)

func auditorConfig() impl.ResolverConfig {
	return impl.ResolverConfig{
		PrivateScopes: map[string]string{"corp.example": "private.corp"},
		PublicProxy:   "proxy.example.com",
		MaxDeps:       10,
	}
}

func newAuditor() *impl.ProvenanceAuditor {
	return impl.NewProvenanceAuditor(auditorConfig(), []impl.IndexEntry{
		{Name: "github.com/pkg/errors", Version: "0.9.1", Sum: "h1:AAA", Source: "proxy.example.com"},
		{Name: "corp.example/util", Version: "1.2.0", Sum: "h1:CCC", Source: "private.corp"},
	})
}

func TestCompareVersionOrdersNumericSegments(t *testing.T) {
	p := newAuditor()
	if got, err := p.CompareVersion("1.2.3", "1.10.0"); err != nil || got != -1 {
		t.Fatalf("compare=%d err=%v, want -1", got, err)
	}
	if got, err := p.CompareVersion("2.0.0", "2.0.0"); err != nil || got != 0 {
		t.Fatalf("compare=%d err=%v, want 0", got, err)
	}
	if got, err := p.CompareVersion("2.1.0", "2.0.9"); err != nil || got != 1 {
		t.Fatalf("compare=%d err=%v, want 1", got, err)
	}
}

func TestCompareVersionTreatsPrereleaseLower(t *testing.T) {
	p := newAuditor()
	if got, err := p.CompareVersion("1.0.0-alpha", "1.0.0"); err != nil || got != -1 {
		t.Fatalf("compare=%d err=%v, want -1", got, err)
	}
	if got, err := p.CompareVersion("1.0.0", "1.0.0-rc.1"); err != nil || got != 1 {
		t.Fatalf("compare=%d err=%v, want 1", got, err)
	}
}

func TestCompareVersionRejectsMalformed(t *testing.T) {
	p := newAuditor()
	if _, err := p.CompareVersion("1.2.x", "1.2.3"); !errors.Is(err, impl.ErrInvalidVersion) {
		t.Fatalf("want ErrInvalidVersion, got %v", err)
	}
}

func TestScopeOwnedMatchesConfiguredPrefix(t *testing.T) {
	p := newAuditor()
	if !p.ScopeOwned("corp.example") {
		t.Fatal("configured private scope must be owned")
	}
}

func TestScopeOwnedRejectsEmptyAndUnknown(t *testing.T) {
	p := newAuditor()
	if !p.ScopeOwned("corp.example") {
		t.Fatal("configured private scope must be owned")
	}
	if p.ScopeOwned("") {
		t.Fatal("empty scope must not be owned")
	}
	if p.ScopeOwned("other.io") {
		t.Fatal("undeclared scope must not be owned")
	}
}

func TestScopesSortedUnique(t *testing.T) {
	p := impl.NewProvenanceAuditor(impl.ResolverConfig{PrivateScopes: map[string]string{
		"corp.internal": "private.corp",
		"corp.example":  "private.corp",
	}}, nil)
	scopes := p.Scopes()
	if len(scopes) != 2 || scopes[0] != "corp.example" || scopes[1] != "corp.internal" {
		t.Fatalf("scopes=%v, want [corp.example corp.internal]", scopes)
	}
}

func TestResolveSourceReturnsIndexedProxy(t *testing.T) {
	p := newAuditor()
	origin, err := p.ResolveSource("github.com/pkg/errors")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if origin.Source != "proxy.example.com" || !origin.Public {
		t.Fatalf("origin=%+v, want public proxy", origin)
	}
	if origin.Version != "0.9.1" || origin.Sum != "h1:AAA" {
		t.Fatalf("origin=%+v, want indexed version and sum", origin)
	}
}

func TestResolveSourceUnknownModuleError(t *testing.T) {
	p := newAuditor()
	if _, err := p.ResolveSource("unknown.example/missing"); !errors.Is(err, impl.ErrUnknownModule) {
		t.Fatalf("want ErrUnknownModule, got %v", err)
	}
}

func TestAuditCleanLockfileNoFindings(t *testing.T) {
	p := newAuditor()
	lock := impl.Lockfile{Dependencies: []impl.LockEntry{
		{Name: "github.com/pkg/errors", Version: "0.9.1", Sum: "h1:AAA"},
	}}
	findings, err := p.Audit(lock, auditorConfig())
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("findings=%v, want none", findings)
	}
}

func TestAuditMissingSumReported(t *testing.T) {
	p := newAuditor()
	lock := impl.Lockfile{Dependencies: []impl.LockEntry{
		{Name: "github.com/pkg/errors", Version: "0.9.1"},
	}}
	findings, err := p.Audit(lock, auditorConfig())
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("findings=%v, want one", findings)
	}
	if findings[0].Rule != impl.RuleMissingSum || findings[0].Level != impl.LevelLow {
		t.Fatalf("finding=%+v, want missing_sum low", findings[0])
	}
	if findings[0].Name != "github.com/pkg/errors" || findings[0].Version != "0.9.1" {
		t.Fatalf("finding identity=%+v", findings[0])
	}
}

func TestAuditDedupesIdenticalFindings(t *testing.T) {
	p := newAuditor()
	dup := impl.LockEntry{Name: "github.com/pkg/errors", Version: "0.9.1"}
	lock := impl.Lockfile{Dependencies: []impl.LockEntry{dup, dup}}
	findings, err := p.Audit(lock, auditorConfig())
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("findings=%v, want deduped single finding", findings)
	}
	if findings[0].Rule != impl.RuleMissingSum {
		t.Fatalf("rule=%q, want %q", findings[0].Rule, impl.RuleMissingSum)
	}
}

func TestAuditRejectsOversizedLockfile(t *testing.T) {
	p := newAuditor()
	lock := impl.Lockfile{Dependencies: []impl.LockEntry{
		{Name: "a.example.com/x", Version: "1.0.0", Sum: "h1:A"},
		{Name: "b.example.com/y", Version: "1.0.0", Sum: "h1:B"},
		{Name: "c.example.com/z", Version: "1.0.0", Sum: "h1:C"},
	}}
	cfg := auditorConfig()
	cfg.MaxDeps = 2
	if _, err := p.Audit(lock, cfg); !errors.Is(err, impl.ErrTooManyDependencies) {
		t.Fatalf("want ErrTooManyDependencies, got %v", err)
	}
}

func TestPinStoresEntryAndListsIt(t *testing.T) {
	p := newAuditor()
	if err := p.Pin("github.com/pkg/errors", "0.9.1", "h1:AAA"); err != nil {
		t.Fatalf("pin: %v", err)
	}
	pins := p.Pins()
	if got := pins["github.com/pkg/errors"]; got != "0.9.1" {
		t.Fatalf("pins=%v, want version 0.9.1", pins)
	}
}

func TestPinRejectsMalformedSum(t *testing.T) {
	p := newAuditor()
	if err := p.Pin("github.com/pkg/errors", "0.9.1", "AAA"); !errors.Is(err, impl.ErrInvalidSum) {
		t.Fatalf("want ErrInvalidSum, got %v", err)
	}
	if err := p.Pin("github.com/pkg/errors", "0.9.1", "h1:AAA"); err != nil {
		t.Fatalf("valid pin: %v", err)
	}
}

func TestPinConflictOnVersionChange(t *testing.T) {
	p := newAuditor()
	if err := p.Pin("github.com/pkg/errors", "0.9.1", "h1:AAA"); err != nil {
		t.Fatalf("first pin: %v", err)
	}
	if err := p.Pin("github.com/pkg/errors", "0.10.0", "h1:AAA"); !errors.Is(err, impl.ErrPinConflict) {
		t.Fatalf("want ErrPinConflict, got %v", err)
	}
	if got := p.Pins()["github.com/pkg/errors"]; got != "0.9.1" {
		t.Fatalf("pin after conflict=%q, want 0.9.1", got)
	}
}
