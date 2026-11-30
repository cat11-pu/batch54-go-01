package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-14"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newMapper() (*impl.ClaimMapper, *testClock) {
	clk := &testClock{now: time.Date(2026, 11, 2, 14, 0, 0, 0, time.UTC)}
	return impl.NewClaimMapper(clk.Now), clk
}

func activate(t *testing.T, m *impl.ClaimMapper, rules []impl.ClaimRule) int {
	t.Helper()
	version, err := m.Stage(rules)
	if err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := m.Activate(version); err != nil {
		t.Fatalf("activate %d: %v", version, err)
	}
	return version
}

func TestApplyRequiresActiveVersion(t *testing.T) {
	m, _ := newMapper()
	_, err := m.Apply(map[string]any{"sub": "alice"})
	if !errors.Is(err, impl.ErrNoActiveMapping) {
		t.Fatalf("want ErrNoActiveMapping, got %v", err)
	}
}

func TestStageAssignsIncreasingVersions(t *testing.T) {
	m, _ := newMapper()
	first, err := m.Stage([]impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	if err != nil {
		t.Fatalf("stage first: %v", err)
	}
	second, err := m.Stage([]impl.ClaimRule{{ID: "r2", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "owner", Effect: "allow"}})
	if err != nil {
		t.Fatalf("stage second: %v", err)
	}
	if first != 1 || second != 2 {
		t.Fatalf("want versions 1 and 2, got %d and %d", first, second)
	}
}

func TestActivateUnknownVersionRejected(t *testing.T) {
	m, _ := newMapper()
	if _, err := m.Stage([]impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}}); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := m.Activate(9); !errors.Is(err, impl.ErrVersionNotFound) {
		t.Fatalf("want ErrVersionNotFound, got %v", err)
	}
}

func TestActivateSetsCurrentVersion(t *testing.T) {
	m, _ := newMapper()
	version := activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	if version != 1 {
		t.Fatalf("want version 1, got %d", version)
	}
	if got := m.Version(); got != 1 {
		t.Fatalf("want current version 1, got %d", got)
	}
	rules, err := m.Rules(1)
	if err != nil {
		t.Fatalf("rules: %v", err)
	}
	if len(rules) != 1 || rules[0].Value != "admin" {
		t.Fatalf("unexpected rules: %+v", rules)
	}
}

func TestApplyEqRuleProducesRole(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	identity, err := m.Apply(map[string]any{"sub": "alice", "realm": "staff"})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if identity.Subject != "alice" {
		t.Fatalf("want subject alice, got %q", identity.Subject)
	}
	if len(identity.Roles) != 1 || identity.Roles[0] != "admin" {
		t.Fatalf("want roles [admin], got %v", identity.Roles)
	}
}

func TestApplyEqRuleNoMatchKeepsEmptyIdentity(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	identity, err := m.Apply(map[string]any{"sub": "alice", "realm": "guest"})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if identity.Subject != "alice" {
		t.Fatalf("want subject alice, got %q", identity.Subject)
	}
	if len(identity.Roles) != 0 || len(identity.Attrs) != 0 {
		t.Fatalf("want empty roles and attrs, got %+v", identity)
	}
}

func TestApplyOneOfRuleProducesAttribute(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "dept", Op: "oneOf", Match: []string{"eng", "ops"}, Target: "tier", Value: "staff", Effect: "allow"}})
	identity, err := m.Apply(map[string]any{"sub": "alice", "dept": "eng"})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	got := identity.Attrs["tier"]
	if len(got) != 1 || got[0] != "staff" {
		t.Fatalf("want tier [staff], got %v", got)
	}
}

func TestApplyContainsRuleProducesMatch(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "groups", Op: "contains", Match: []string{"eng"}, Target: "groups", Effect: "allow"}})
	identity, err := m.Apply(map[string]any{"sub": "alice", "groups": []any{"eng"}})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	got := identity.Attrs["groups"]
	if len(got) != 1 || got[0] != "eng" {
		t.Fatalf("want groups [eng], got %v", got)
	}
}

func TestApplyNestedClaimPath(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm_access.roles", Op: "contains", Match: []string{"eng"}, Target: "roles", Effect: "allow"}})
	claims := map[string]any{
		"sub": "alice",
		"realm_access": map[string]any{
			"roles": []any{"eng"},
		},
	}
	identity, err := m.Apply(claims)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	got := identity.Attrs["roles"]
	if len(got) != 1 || got[0] != "eng" {
		t.Fatalf("want roles [eng], got %v", got)
	}
}

func TestApplyMissingOptionalPathIgnored(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "missing", Op: "eq", Match: []string{"x"}, Target: "role", Value: "admin", Effect: "allow"}})
	identity, err := m.Apply(map[string]any{"sub": "alice"})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if identity.Subject != "alice" || len(identity.Roles) != 0 {
		t.Fatalf("unexpected identity: %+v", identity)
	}
}

func TestApplyRequiredClaimMissing(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "email", Op: "required", Effect: "allow"}})
	_, err := m.Apply(map[string]any{"sub": "alice"})
	if !errors.Is(err, impl.ErrRequiredClaimMissing) {
		t.Fatalf("want ErrRequiredClaimMissing, got %v", err)
	}
}

func TestPinIsIdempotent(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	if got := m.Pin("s1"); got != 1 {
		t.Fatalf("want pinned version 1, got %d", got)
	}
	if got := m.Pin("s1"); got != 1 {
		t.Fatalf("want pinned version 1 again, got %d", got)
	}
	if got := m.Pin("s2"); got != 1 {
		t.Fatalf("want new session pinned to 1, got %d", got)
	}
}

func TestMapForSessionPinsActiveVersion(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	identity, err := m.MapForSession("s3", map[string]any{"sub": "alice", "realm": "staff"})
	if err != nil {
		t.Fatalf("map for session: %v", err)
	}
	if len(identity.Roles) != 1 || identity.Roles[0] != "admin" {
		t.Fatalf("want roles [admin], got %v", identity.Roles)
	}
	if got := m.Pin("s3"); got != 1 {
		t.Fatalf("want session pinned to 1, got %d", got)
	}
}

func TestSnapshotRestoreKeepsActiveVersion(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	snap, err := m.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	activate(t, m, []impl.ClaimRule{{ID: "r2", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "owner", Effect: "allow"}})
	if got := m.Version(); got != 2 {
		t.Fatalf("want version 2 before restore, got %d", got)
	}
	if err := m.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := m.Version(); got != 1 {
		t.Fatalf("want version 1 after restore, got %d", got)
	}
	identity, err := m.Apply(map[string]any{"sub": "alice", "realm": "staff"})
	if err != nil {
		t.Fatalf("apply after restore: %v", err)
	}
	if len(identity.Roles) != 1 || identity.Roles[0] != "admin" {
		t.Fatalf("want roles [admin], got %v", identity.Roles)
	}
}

func TestRestoreRejectsUnknownActiveVersion(t *testing.T) {
	m, _ := newMapper()
	activate(t, m, []impl.ClaimRule{{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}})
	bad := impl.MapperState{
		ActiveVersion: 7,
		Versions: map[int][]impl.ClaimRule{
			1: {{ID: "r1", ClaimPath: "realm", Op: "eq", Match: []string{"staff"}, Target: "role", Value: "admin", Effect: "allow"}},
		},
		Pins: map[string]int{},
	}
	if err := m.Restore(bad); !errors.Is(err, impl.ErrVersionNotFound) {
		t.Fatalf("want ErrVersionNotFound, got %v", err)
	}
	if got := m.Version(); got != 1 {
		t.Fatalf("want version 1 preserved, got %d", got)
	}
}
