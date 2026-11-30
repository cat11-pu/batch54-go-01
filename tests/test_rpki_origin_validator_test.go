package task

import (
	"errors"
	"net/netip"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-c-18"
)

func validatorCfg() impl.ValidatorConfig {
	return impl.ValidatorConfig{MaxPrefixes: 16, MaxPerAnchor: 8}
}

func vrpEntry(prefix string, maxLen uint8, as uint32) impl.VrpEntry {
	return impl.VrpEntry{Prefix: netip.MustParsePrefix(prefix), MaxLength: maxLen, OriginAS: as}
}

func mustLoad(t *testing.T, v *impl.Validator, anchor string, vrps []impl.VrpEntry, version uint64) {
	t.Helper()
	if err := v.LoadVRPs(anchor, vrps, version); err != nil {
		t.Fatalf("load %s v%d: %v", anchor, version, err)
	}
}

func TestLoadVRPsStoresEntries(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{
		vrpEntry("203.0.113.0/24", 24, 64496),
		vrpEntry("198.51.100.0/22", 24, 64497),
	}, 7)
	st := v.Stats()
	if st.VRPs != 2 || st.Anchors != 1 {
		t.Fatalf("stats = %+v, want 2 vrps from 1 anchor", st)
	}
	if got := v.Anchors(); len(got) != 1 || got[0] != "ta-a" {
		t.Fatalf("anchors = %v, want [ta-a]", got)
	}
}

func TestLoadVRPsRejectsBadMaxLength(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	cases := []impl.VrpEntry{
		vrpEntry("203.0.113.0/24", 23, 64496),
		vrpEntry("203.0.113.0/24", 33, 64496),
	}
	for _, entry := range cases {
		if err := v.LoadVRPs("ta-a", []impl.VrpEntry{entry}, 1); !errors.Is(err, impl.ErrBadVRP) {
			t.Fatalf("maxlength %d: want ErrBadVRP, got %v", entry.MaxLength, err)
		}
	}
	if st := v.Stats(); st.VRPs != 0 || st.Anchors != 0 {
		t.Fatalf("rejected load changed the set: %+v", st)
	}
}

func TestLoadVRPsRejectsBadPrefixAndAnchor(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	hostBits := impl.VrpEntry{Prefix: netip.MustParsePrefix("10.1.2.3/24"), MaxLength: 24, OriginAS: 64500}
	if err := v.LoadVRPs("ta-a", []impl.VrpEntry{hostBits}, 1); !errors.Is(err, impl.ErrBadPrefix) {
		t.Fatalf("host bits: want ErrBadPrefix, got %v", err)
	}
	zero := impl.VrpEntry{Prefix: netip.Prefix{}, MaxLength: 24, OriginAS: 64500}
	if err := v.LoadVRPs("ta-a", []impl.VrpEntry{zero}, 1); !errors.Is(err, impl.ErrBadPrefix) {
		t.Fatalf("zero prefix: want ErrBadPrefix, got %v", err)
	}
	if err := v.LoadVRPs("", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 8, 64500)}, 1); !errors.Is(err, impl.ErrBadAnchor) {
		t.Fatalf("empty anchor: want ErrBadAnchor, got %v", err)
	}
	if err := v.LoadVRPs("ta-a", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 8, 64500)}, 0); !errors.Is(err, impl.ErrBadVersion) {
		t.Fatalf("version zero: want ErrBadVersion, got %v", err)
	}
}

func TestLoadVRPsRejectsPerAnchorLimit(t *testing.T) {
	cfg := validatorCfg()
	cfg.MaxPerAnchor = 1
	v := impl.NewValidator(cfg)
	err := v.LoadVRPs("ta-a", []impl.VrpEntry{
		vrpEntry("203.0.113.0/24", 24, 64496),
		vrpEntry("198.51.100.0/22", 24, 64497),
	}, 1)
	if !errors.Is(err, impl.ErrPerAnchorFull) {
		t.Fatalf("want ErrPerAnchorFull, got %v", err)
	}
	if st := v.Stats(); st.VRPs != 0 {
		t.Fatalf("partial load left %d vrps, want 0", st.VRPs)
	}
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("203.0.113.0/24", 24, 64496)}, 2)
	if st := v.Stats(); st.VRPs != 1 {
		t.Fatalf("vrps = %d, want 1", st.VRPs)
	}
}

func TestLoadVRPsRejectsGlobalLimit(t *testing.T) {
	cfg := validatorCfg()
	cfg.MaxPrefixes = 2
	cfg.MaxPerAnchor = 4
	v := impl.NewValidator(cfg)
	mustLoad(t, v, "ta-a", []impl.VrpEntry{
		vrpEntry("10.0.0.0/8", 16, 64500),
		vrpEntry("172.16.0.0/12", 16, 64501),
	}, 1)
	err := v.LoadVRPs("ta-b", []impl.VrpEntry{vrpEntry("192.0.2.0/24", 24, 64502)}, 2)
	if !errors.Is(err, impl.ErrPrefixLimit) {
		t.Fatalf("want ErrPrefixLimit, got %v", err)
	}
	st := v.Stats()
	if st.VRPs != 2 || st.Anchors != 1 {
		t.Fatalf("stats = %+v, want 2 vrps from 1 anchor", st)
	}
}

func TestValidateExactMatchValid(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("203.0.113.0/24", 24, 64496)}, 1)
	verdict, err := v.Validate(netip.MustParsePrefix("203.0.113.0/24"), 64496)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if verdict.Status != impl.VerdictValid {
		t.Fatalf("status = %q, want valid", verdict.Status)
	}
	if len(verdict.Matched) != 1 || verdict.Matched[0].OriginAS != 64496 {
		t.Fatalf("matched = %+v, want the single 64496 vrp", verdict.Matched)
	}
}

func TestValidateWithinMaxLengthValid(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("198.51.100.0/22", 24, 64500)}, 1)
	verdict, err := v.Validate(netip.MustParsePrefix("198.51.100.0/24"), 64500)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if verdict.Status != impl.VerdictValid {
		t.Fatalf("status = %q, want valid for a /24 inside maxLength 24", verdict.Status)
	}
}

func TestValidateOriginMismatchInvalid(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("198.51.100.0/22", 24, 64500)}, 1)
	verdict, err := v.Validate(netip.MustParsePrefix("198.51.100.0/24"), 64501)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if verdict.Status != impl.VerdictInvalid {
		t.Fatalf("status = %q, want invalid for a different origin", verdict.Status)
	}
	if len(verdict.Matched) != 1 {
		t.Fatalf("matched = %+v, want the covering vrp recorded", verdict.Matched)
	}
}

func TestValidateBeyondMaxLengthInvalid(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("192.0.2.0/24", 26, 64499)}, 1)
	inside, err := v.Validate(netip.MustParsePrefix("192.0.2.0/25"), 64499)
	if err != nil {
		t.Fatalf("validate /25: %v", err)
	}
	if inside.Status != impl.VerdictValid {
		t.Fatalf("/25 status = %q, want valid", inside.Status)
	}
	outside, err := v.Validate(netip.MustParsePrefix("192.0.2.128/27"), 64499)
	if err != nil {
		t.Fatalf("validate /27: %v", err)
	}
	if outside.Status != impl.VerdictInvalid {
		t.Fatalf("/27 status = %q, want invalid past maxLength 26", outside.Status)
	}
}

func TestValidateNoCoveringNotFound(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("198.51.100.0/22", 24, 64500)}, 1)
	verdict, err := v.Validate(netip.MustParsePrefix("203.0.113.0/24"), 64500)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if verdict.Status != impl.VerdictNotFound {
		t.Fatalf("status = %q, want notfound", verdict.Status)
	}
	if len(verdict.Matched) != 0 {
		t.Fatalf("matched = %+v, want none", verdict.Matched)
	}
}

func TestValidateRejectsUnusablePrefix(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 16, 64500)}, 1)
	if _, err := v.Validate(netip.Prefix{}, 64500); !errors.Is(err, impl.ErrBadPrefix) {
		t.Fatalf("zero prefix: want ErrBadPrefix, got %v", err)
	}
	if _, err := v.Validate(netip.MustParsePrefix("10.1.2.3/24"), 64500); !errors.Is(err, impl.ErrBadPrefix) {
		t.Fatalf("host bits: want ErrBadPrefix, got %v", err)
	}
}

func TestLookupCoveringFiltersByCover(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 16, 64500)}, 1)
	mustLoad(t, v, "ta-b", []impl.VrpEntry{vrpEntry("192.0.2.0/24", 24, 64501)}, 2)
	got := v.LookupCovering(netip.MustParsePrefix("10.1.0.0/16"))
	if len(got) != 1 {
		t.Fatalf("covering = %+v, want exactly one vrp", got)
	}
	if got[0].Prefix != netip.MustParsePrefix("10.0.0.0/8") || got[0].OriginAS != 64500 {
		t.Fatalf("covering[0] = %+v, want 10.0.0.0/8 as64500", got[0])
	}
	if none := v.LookupCovering(netip.MustParsePrefix("203.0.113.0/24")); len(none) != 0 {
		t.Fatalf("covering = %+v, want none", none)
	}
}

func TestRemoveAnchorDropsEntries(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 16, 64500)}, 1)
	mustLoad(t, v, "ta-b", []impl.VrpEntry{vrpEntry("192.0.2.0/24", 24, 64501)}, 2)
	removed, err := v.RemoveAnchor("ta-a")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	verdict, err := v.Validate(netip.MustParsePrefix("10.1.1.0/24"), 64500)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if verdict.Status != impl.VerdictNotFound {
		t.Fatalf("status = %q, want notfound after removal", verdict.Status)
	}
	if st := v.Stats(); st.VRPs != 1 || st.Anchors != 1 {
		t.Fatalf("stats = %+v, want 1 vrp from 1 anchor", st)
	}
	if _, err := v.RemoveAnchor("ta-zz"); !errors.Is(err, impl.ErrUnknownAnchor) {
		t.Fatalf("unknown anchor: want ErrUnknownAnchor, got %v", err)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	v := impl.NewValidator(validatorCfg())
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 16, 64500)}, 3)
	mustLoad(t, v, "ta-b", []impl.VrpEntry{vrpEntry("192.0.2.0/24", 24, 64501)}, 4)
	state, err := v.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(state.Anchors) != 2 {
		t.Fatalf("snapshot anchors = %+v, want 2", state.Anchors)
	}
	restored := impl.NewValidator(validatorCfg())
	if err := restored.Restore(state); err != nil {
		t.Fatalf("restore: %v", err)
	}
	verdict, err := restored.Validate(netip.MustParsePrefix("10.1.2.0/24"), 64500)
	if err != nil {
		t.Fatalf("validate after restore: %v", err)
	}
	if verdict.Status != impl.VerdictValid {
		t.Fatalf("status = %q, want valid after restore", verdict.Status)
	}
	if st := restored.Stats(); st.VRPs != 2 || st.Anchors != 2 {
		t.Fatalf("restored stats = %+v, want 2 vrps from 2 anchors", st)
	}
	if err := restored.Restore(impl.VrpState{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty state: want ErrBadSnapshot, got %v", err)
	}
	if st := restored.Stats(); st.VRPs != 2 {
		t.Fatalf("rejected restore changed the set: %+v", st)
	}
}

func TestConcurrentValidateDuringReload(t *testing.T) {
	v := impl.NewValidator(impl.ValidatorConfig{MaxPrefixes: 32, MaxPerAnchor: 8})
	mustLoad(t, v, "ta-a", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 16, 65001)}, 1)
	var wg sync.WaitGroup
	var mu sync.Mutex
	errCount := 0
	badStatus := 0
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 50; n++ {
				verdict, err := v.Validate(netip.MustParsePrefix("10.1.2.0/24"), 65001)
				mu.Lock()
				if err != nil {
					errCount++
				} else if verdict.Status != impl.VerdictValid && verdict.Status != impl.VerdictInvalid {
					badStatus++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for n := 1; n <= 50; n++ {
			_ = v.LoadVRPs("ta-a", []impl.VrpEntry{vrpEntry("10.0.0.0/8", 16, 65002)}, uint64(n+1))
		}
	}()
	wg.Wait()
	if errCount != 0 || badStatus != 0 {
		t.Fatalf("validate errors = %d, unexpected statuses = %d", errCount, badStatus)
	}
	if st := v.Stats(); st.VRPs != 1 || st.Anchors != 1 {
		t.Fatalf("stats = %+v, want a single vrp after reloads", st)
	}
}
