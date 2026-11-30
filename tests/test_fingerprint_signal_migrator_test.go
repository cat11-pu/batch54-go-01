package task

import (
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-10"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func fullSignals() map[string]string {
	return map[string]string{
		impl.SignalUA:       "ua-chrome-120",
		impl.SignalCanvas:   "c-1",
		impl.SignalWebGL:    "w-1",
		impl.SignalTimezone: "Asia/Shanghai",
		impl.SignalScreen:   "1920x1080",
		impl.SignalFonts:    "f-1",
	}
}

func mustBind(t *testing.T, m *impl.SignalMigrator, sessionID, userID string, signals map[string]string) impl.SignalProfile {
	t.Helper()
	p, err := m.Bind(sessionID, userID, signals)
	if err != nil {
		t.Fatalf("Bind(%s,%s): %v", sessionID, userID, err)
	}
	return p
}

func mustObserve(t *testing.T, m *impl.SignalMigrator, sessionID string, signals map[string]string) impl.MatchResult {
	t.Helper()
	r, err := m.Observe(sessionID, signals)
	if err != nil {
		t.Fatalf("Observe(%s): %v", sessionID, err)
	}
	return r
}

func TestBindCreatesProvisionalProfile(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	p := mustBind(t, m, "sess-1", "alice", fullSignals())
	if p.ID == "" {
		t.Fatalf("empty profile ID")
	}
	if p.State != impl.ProfileStateProvisional {
		t.Fatalf("state = %q, want %q", p.State, impl.ProfileStateProvisional)
	}
	if p.Version != impl.SchemaV1 {
		t.Fatalf("version = %d, want %d", p.Version, impl.SchemaV1)
	}
	if got := m.Profiles("alice"); got != 1 {
		t.Fatalf("profiles = %d, want 1", got)
	}
}

func TestBindRejectsEmptyUser(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	if _, err := m.Bind("sess-1", "", fullSignals()); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("empty user: got %v, want ErrInvalidInput", err)
	}
	if _, err := m.Bind("", "alice", fullSignals()); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("empty session: got %v, want ErrInvalidInput", err)
	}
}

func TestBindRejectsDuplicateSession(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	mustBind(t, m, "sess-1", "alice", fullSignals())
	if _, err := m.Bind("sess-1", "alice", fullSignals()); !errors.Is(err, impl.ErrSessionExists) {
		t.Fatalf("duplicate session: got %v, want ErrSessionExists", err)
	}
}

func TestObserveUnknownSessionReportsNew(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	r := mustObserve(t, m, "sess-missing", fullSignals())
	if r.Decision != impl.DecisionNew {
		t.Fatalf("decision = %q, want %q", r.Decision, impl.DecisionNew)
	}
}

func TestFirstConsistentObservationStaysProvisional(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	mustBind(t, m, "sess-1", "alice", fullSignals())
	r := mustObserve(t, m, "sess-1", fullSignals())
	if r.Decision != impl.DecisionProvisional {
		t.Fatalf("decision = %q, want %q", r.Decision, impl.DecisionProvisional)
	}
	if math.Abs(r.Score-1.0) > 1e-9 {
		t.Fatalf("score = %v, want 1.0", r.Score)
	}
	if r.Matched != 6 || r.Missing != 0 {
		t.Fatalf("matched=%d missing=%d, want 6/0", r.Matched, r.Missing)
	}
}

func TestSecondConsistentObservationBinds(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	p := mustBind(t, m, "sess-1", "alice", fullSignals())
	mustObserve(t, m, "sess-1", fullSignals())
	r := mustObserve(t, m, "sess-1", fullSignals())
	if r.Decision != impl.DecisionBound {
		t.Fatalf("decision = %q, want %q", r.Decision, impl.DecisionBound)
	}
	got, ok := m.Profile(p.ID)
	if !ok {
		t.Fatalf("profile %s missing", p.ID)
	}
	if got.State != impl.ProfileStateBound {
		t.Fatalf("state = %q, want %q", got.State, impl.ProfileStateBound)
	}
}

func TestStrongSignalMismatchChallenges(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	p := mustBind(t, m, "sess-1", "alice", fullSignals())
	changed := fullSignals()
	changed[impl.SignalUA] = "ua-firefox-1"
	r := mustObserve(t, m, "sess-1", changed)
	if r.Decision != impl.DecisionChallenge {
		t.Fatalf("decision = %q, want %q", r.Decision, impl.DecisionChallenge)
	}
	got, ok := m.Profile(p.ID)
	if !ok || got.State != impl.ProfileStateChallenged {
		t.Fatalf("profile state = %+v, want challenged", got)
	}
}

func TestSingleMissingWeakSignalStaysConsistent(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	mustBind(t, m, "sess-1", "alice", fullSignals())
	partial := fullSignals()
	delete(partial, impl.SignalFonts)
	r := mustObserve(t, m, "sess-1", partial)
	if r.Missing != 1 {
		t.Fatalf("missing = %d, want 1", r.Missing)
	}
	if math.Abs(r.Score-11.0/12.0) > 1e-9 {
		t.Fatalf("score = %v, want %v", r.Score, 11.0/12.0)
	}
	if r.Decision != impl.DecisionProvisional {
		t.Fatalf("decision = %q, want %q", r.Decision, impl.DecisionProvisional)
	}
}

func TestMediumSignalMismatchKeepsScoreConsistent(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	mustBind(t, m, "sess-1", "alice", fullSignals())
	changed := fullSignals()
	changed[impl.SignalWebGL] = "w-9"
	r := mustObserve(t, m, "sess-1", changed)
	if math.Abs(r.Score-10.0/12.0) > 1e-9 {
		t.Fatalf("score = %v, want %v", r.Score, 10.0/12.0)
	}
	if r.Missing != 0 || r.Matched != 5 {
		t.Fatalf("matched=%d missing=%d, want 5/0", r.Matched, r.Missing)
	}
	if r.Decision != impl.DecisionProvisional {
		t.Fatalf("decision = %q, want %q", r.Decision, impl.DecisionProvisional)
	}
}

func TestObserveAfterChallengeStaysChallenge(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	mustBind(t, m, "sess-1", "alice", fullSignals())
	if err := m.Challenge("sess-1"); err != nil {
		t.Fatalf("Challenge: %v", err)
	}
	r := mustObserve(t, m, "sess-1", fullSignals())
	if r.Decision != impl.DecisionChallenge {
		t.Fatalf("decision = %q, want %q", r.Decision, impl.DecisionChallenge)
	}
}

func TestChallengeUnknownSessionFails(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	if err := m.Challenge("sess-missing"); !errors.Is(err, impl.ErrSessionNotFound) {
		t.Fatalf("challenge unknown: got %v, want ErrSessionNotFound", err)
	}
}

func TestMigrateV1ToV2(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	p1 := mustBind(t, m, "sess-1", "alice", fullSignals())
	p2 := mustBind(t, m, "sess-2", "alice", fullSignals())
	n, err := m.Migrate("alice", impl.SchemaV2)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if n != 2 {
		t.Fatalf("migrated = %d, want 2", n)
	}
	for _, id := range []string{p1.ID, p2.ID} {
		got, ok := m.Profile(id)
		if !ok {
			t.Fatalf("profile %s missing", id)
		}
		if got.Version != impl.SchemaV2 {
			t.Fatalf("profile %s version = %d, want %d", id, got.Version, impl.SchemaV2)
		}
	}
}

func TestMigrateRejectsInvalidVersion(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	mustBind(t, m, "sess-1", "alice", fullSignals())
	if _, err := m.Migrate("alice", 3); !errors.Is(err, impl.ErrInvalidMigration) {
		t.Fatalf("migrate to v3: got %v, want ErrInvalidMigration", err)
	}
}

func TestResetRemovesProfile(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	p1 := mustBind(t, m, "sess-1", "alice", fullSignals())
	mustBind(t, m, "sess-2", "alice", fullSignals())
	if err := m.Reset("alice", p1.ID); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if got := m.Profiles("alice"); got != 1 {
		t.Fatalf("profiles = %d, want 1", got)
	}
	r := mustObserve(t, m, "sess-1", fullSignals())
	if r.Decision != impl.DecisionNew {
		t.Fatalf("observe after reset = %q, want %q", r.Decision, impl.DecisionNew)
	}
	if err := m.Reset("alice", p1.ID); !errors.Is(err, impl.ErrProfileNotFound) {
		t.Fatalf("second reset: got %v, want ErrProfileNotFound", err)
	}
}

func TestSnapshotRestorePreservesConsecutiveCount(t *testing.T) {
	c := newFakeClock()
	m := impl.NewSignalMigrator(c.Now)
	p := mustBind(t, m, "sess-1", "alice", fullSignals())
	if r := mustObserve(t, m, "sess-1", fullSignals()); r.Decision != impl.DecisionProvisional {
		t.Fatalf("first observe = %q, want provisional", r.Decision)
	}
	state, err := m.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored := impl.NewSignalMigrator(c.Now)
	if err := restored.Restore(state); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got, ok := restored.Profile(p.ID)
	if !ok {
		t.Fatalf("restored profile %s missing", p.ID)
	}
	if got.Version != impl.SchemaV1 {
		t.Fatalf("restored version = %d, want %d", got.Version, impl.SchemaV1)
	}
	r := mustObserve(t, restored, "sess-1", fullSignals())
	if r.Decision != impl.DecisionBound {
		t.Fatalf("observe after restore = %q, want %q", r.Decision, impl.DecisionBound)
	}
}
