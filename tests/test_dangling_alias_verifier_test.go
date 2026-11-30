package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-b-19"
)

func healthyProbe() impl.ProbeResult {
	return impl.ProbeResult{StatusCode: 200, Body: "ok"}
}

func TestObserveRejectsEmptyHost(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	if _, err := d.Observe("", []string{""}, healthyProbe()); !errors.Is(err, impl.ErrInvalidHost) {
		t.Fatalf("want ErrInvalidHost, got %v", err)
	}
}

func TestObserveRejectsEmptyChain(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	if _, err := d.Observe("a.example.com", nil, healthyProbe()); !errors.Is(err, impl.ErrInvalidChain) {
		t.Fatalf("want ErrInvalidChain, got %v", err)
	}
}

func TestObserveRejectsChainNotStartingWithHost(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	if _, err := d.Observe("a.example.com", []string{"b.example.com", "c.example.com"}, healthyProbe()); !errors.Is(err, impl.ErrChainMismatch) {
		t.Fatalf("want ErrChainMismatch, got %v", err)
	}
}

func TestObserveRejectsBlankHop(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	if _, err := d.Observe("a.example.com", []string{"a.example.com", ""}, healthyProbe()); !errors.Is(err, impl.ErrInvalidChain) {
		t.Fatalf("want ErrInvalidChain, got %v", err)
	}
}

func TestProbeQuotaEnforced(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{MaxProbes: 2})
	for i := 0; i < 2; i++ {
		if _, err := d.Observe("a.example.com", []string{"a.example.com", "bucket.example.net"}, healthyProbe()); err != nil {
			t.Fatalf("observe %d: %v", i, err)
		}
	}
	if _, err := d.Observe("a.example.com", []string{"a.example.com", "bucket.example.net"}, healthyProbe()); !errors.Is(err, impl.ErrProbeQuota) {
		t.Fatalf("want ErrProbeQuota, got %v", err)
	}
	if got := d.Probes("a.example.com"); got != 2 {
		t.Fatalf("probes=%d, want 2", got)
	}
}

func TestProbeQuotaPerHostIsolated(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{MaxProbes: 1})
	if _, err := d.Observe("a.example.com", []string{"a.example.com"}, healthyProbe()); err != nil {
		t.Fatalf("observe a: %v", err)
	}
	if _, err := d.Observe("b.example.com", []string{"b.example.com"}, healthyProbe()); err != nil {
		t.Fatalf("observe b: %v", err)
	}
	if _, err := d.Observe("a.example.com", []string{"a.example.com"}, healthyProbe()); !errors.Is(err, impl.ErrProbeQuota) {
		t.Fatalf("want ErrProbeQuota for a, got %v", err)
	}
	if a, b := d.Probes("a.example.com"), d.Probes("b.example.com"); a != 1 || b != 1 {
		t.Fatalf("probes a=%d b=%d, want 1/1", a, b)
	}
}

func TestStateUnknownBeforeObservation(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	if got := d.State("never.example.com"); got != impl.StateUnknown {
		t.Fatalf("state=%q, want %q", got, impl.StateUnknown)
	}
}

func TestStateObservedAfterNeutralProbe(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	alias, err := d.Observe("a.example.com", []string{"a.example.com", "bucket.example.net"}, healthyProbe())
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if alias.Status != impl.StateObserved {
		t.Fatalf("alias state=%q, want %q", alias.Status, impl.StateObserved)
	}
	if alias.Level != impl.LevelNone {
		t.Fatalf("alias level=%q, want %q", alias.Level, impl.LevelNone)
	}
	if got := d.State("a.example.com"); got != impl.StateObserved {
		t.Fatalf("stored state=%q, want %q", got, impl.StateObserved)
	}
}

func TestObserveSnapshotIsDetached(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	chain := []string{"a.example.com", "bucket.example.net"}
	alias, err := d.Observe("a.example.com", chain, healthyProbe())
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	chain[1] = "evil.example.net"
	if len(alias.Chain) != 2 || alias.Chain[1] != "bucket.example.net" {
		t.Fatalf("snapshot chain=%v, want detached copy", alias.Chain)
	}
}

func TestObserveEvidenceNotEmpty(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	alias, err := d.Observe("a.example.com", []string{"a.example.com"}, healthyProbe())
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if len(alias.Evidence) == 0 {
		t.Fatal("snapshot must carry observation evidence")
	}
}

func TestScoreObservedAliasIsNone(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	alias, err := d.Observe("a.example.com", []string{"a.example.com"}, healthyProbe())
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if got := d.Score(alias); got != impl.LevelNone {
		t.Fatalf("score=%q, want %q", got, impl.LevelNone)
	}
}

func TestProvidersSortedAndUnique(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	providers := d.Providers()
	if len(providers) < 3 {
		t.Fatalf("providers=%v, want at least 3", providers)
	}
	for i := 1; i < len(providers); i++ {
		if providers[i-1] >= providers[i] {
			t.Fatalf("providers not strictly sorted: %v", providers)
		}
	}
}

func TestEveryProviderHasFingerprint(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	providers := d.Providers()
	if len(providers) < 3 {
		t.Fatalf("providers=%v, want at least 3", providers)
	}
	for _, provider := range providers {
		if len(d.Fingerprint(provider)) == 0 {
			t.Fatalf("provider %q has no fingerprint matcher", provider)
		}
	}
}

func TestChainDepthCountsHops(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{})
	if got := d.ChainDepth([]string{"a.example.com", "b.example.net", "c.example.org"}); got != 2 {
		t.Fatalf("depth=%d, want 2", got)
	}
	if got := d.ChainDepth([]string{"a.example.com"}); got != 0 {
		t.Fatalf("single hop depth=%d, want 0", got)
	}
}

func TestResetClearsStateAndProbeCount(t *testing.T) {
	d := impl.NewDanglingAlias(impl.AliasConfig{MaxProbes: 4})
	if _, err := d.Observe("a.example.com", []string{"a.example.com"}, healthyProbe()); err != nil {
		t.Fatalf("observe: %v", err)
	}
	d.Reset()
	if got := d.State("a.example.com"); got != impl.StateUnknown {
		t.Fatalf("state after reset=%q, want %q", got, impl.StateUnknown)
	}
	if got := d.Probes("a.example.com"); got != 0 {
		t.Fatalf("probes after reset=%d, want 0", got)
	}
	if got := len(d.Providers()); got < 3 {
		t.Fatalf("providers after reset=%d, want at least 3", got)
	}
}
