package task

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-a-18"
)

func newDirector() *impl.WaveDirector {
	return impl.NewWaveDirector(impl.DirectorConfig{MaxRegions: 8})
}

func addRegion(t *testing.T, d *impl.WaveDirector, regionID string, cap int) {
	t.Helper()
	if err := d.RegisterRegion(regionID, impl.RegionConfig{DensityCap: cap, OverlapCap: 2}); err != nil {
		t.Fatalf("register region %q: %v", regionID, err)
	}
}

func addPlan(t *testing.T, d *impl.WaveDirector, regionID string) {
	t.Helper()
	plan := impl.WavePlan{Monsters: []impl.MonsterCount{
		{Kind: "goblin", Count: 3},
		{Kind: "brute", Count: 1},
	}}
	if err := d.Register(regionID, plan); err != nil {
		t.Fatalf("register plan %q: %v", regionID, err)
	}
}

func mustNext(t *testing.T, d *impl.WaveDirector, regionID string, pressure int) impl.WavePlan {
	t.Helper()
	w, err := d.Next(regionID, pressure)
	if err != nil {
		t.Fatalf("next %q: %v", regionID, err)
	}
	return w
}

func TestRegisterRegionRejectsEmptyID(t *testing.T) {
	d := newDirector()
	err := d.RegisterRegion("", impl.RegionConfig{DensityCap: 20, OverlapCap: 2})
	if !errors.Is(err, impl.ErrInvalidRegion) {
		t.Fatalf("want ErrInvalidRegion, got %v", err)
	}
}

func TestRegisterRegionRejectsDuplicate(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 20)
	err := d.RegisterRegion("arena", impl.RegionConfig{DensityCap: 99, OverlapCap: 5})
	if !errors.Is(err, impl.ErrRegionExists) {
		t.Fatalf("want ErrRegionExists, got %v", err)
	}
}

func TestRegisterRejectsUnknownRegion(t *testing.T) {
	d := newDirector()
	plan := impl.WavePlan{Monsters: []impl.MonsterCount{{Kind: "goblin", Count: 1}}}
	err := d.Register("nowhere", plan)
	if !errors.Is(err, impl.ErrRegionUnknown) {
		t.Fatalf("want ErrRegionUnknown, got %v", err)
	}
}

func TestRegisterRejectsEmptyComposition(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 20)
	if err := d.Register("arena", impl.WavePlan{}); !errors.Is(err, impl.ErrInvalidWave) {
		t.Fatalf("nil monsters: want ErrInvalidWave, got %v", err)
	}
	if err := d.Register("arena", impl.WavePlan{Monsters: []impl.MonsterCount{}}); !errors.Is(err, impl.ErrInvalidWave) {
		t.Fatalf("empty monsters: want ErrInvalidWave, got %v", err)
	}
}

func TestRegisterRejectsInvalidCount(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 20)
	cases := [][]impl.MonsterCount{
		{{Kind: "goblin", Count: 0}},
		{{Kind: "goblin", Count: -3}},
		{{Kind: "", Count: 2}},
	}
	for _, monsters := range cases {
		if err := d.Register("arena", impl.WavePlan{Monsters: monsters}); !errors.Is(err, impl.ErrInvalidWave) {
			t.Fatalf("monsters %+v: want ErrInvalidWave, got %v", monsters, err)
		}
	}
}

func TestRegisterRejectsDuplicatePlan(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 20)
	addPlan(t, d, "arena")
	err := d.Register("arena", impl.WavePlan{Monsters: []impl.MonsterCount{{Kind: "bat", Count: 2}}})
	if !errors.Is(err, impl.ErrPlanExists) {
		t.Fatalf("want ErrPlanExists, got %v", err)
	}
}

func TestNextRequiresPlan(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 20)
	_, err := d.Next("arena", 1)
	if !errors.Is(err, impl.ErrNoPlan) {
		t.Fatalf("want ErrNoPlan, got %v", err)
	}
}

func TestNextRejectsInvalidPressure(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 20)
	addPlan(t, d, "arena")
	for _, pressure := range []int{0, -1} {
		_, err := d.Next("arena", pressure)
		if !errors.Is(err, impl.ErrInvalidPressure) {
			t.Fatalf("pressure %d: want ErrInvalidPressure, got %v", pressure, err)
		}
	}
	if got := d.Alive("arena"); got != 0 {
		t.Fatalf("want no live monsters, got %d", got)
	}
}

func TestNextScalesCompositionByPressure(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 100)
	addPlan(t, d, "arena")
	w := mustNext(t, d, "arena", 2)
	if w.RegionID != "arena" || w.WaveID == "" || w.Sequence != 1 {
		t.Fatalf("unexpected wave: %+v", w)
	}
	if w.Pressure != 2 || w.State != impl.WaveActive {
		t.Fatalf("want pressure 2 active, got %+v", w)
	}
	want := []impl.MonsterCount{{Kind: "brute", Count: 2}, {Kind: "goblin", Count: 6}}
	if !reflect.DeepEqual(w.Monsters, want) {
		t.Fatalf("want %+v, got %+v", want, w.Monsters)
	}
	if d.Alive("arena") != 8 {
		t.Fatalf("want alive 8, got %d", d.Alive("arena"))
	}
}

func TestCommitClearsWaveIdempotently(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 100)
	addPlan(t, d, "arena")
	w := mustNext(t, d, "arena", 1)
	if err := d.Commit("arena", w.WaveID); err != nil {
		t.Fatalf("commit: %v", err)
	}
	st, err := d.Status("arena")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if st.Alive != 0 || st.Cleared != 1 || st.Active != 0 {
		t.Fatalf("unexpected status after commit: %+v", st)
	}
	if err := d.Commit("arena", w.WaveID); err != nil {
		t.Fatalf("second commit must be idempotent: %v", err)
	}
	st, err = d.Status("arena")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if st.Cleared != 1 || st.Alive != 0 {
		t.Fatalf("want cleared 1 alive 0, got %+v", st)
	}
}

func TestCommitRejectsUnknownWave(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 100)
	err := d.Commit("arena", "wave-missing")
	if !errors.Is(err, impl.ErrWaveUnknown) {
		t.Fatalf("want ErrWaveUnknown, got %v", err)
	}
}

func TestDespawnReleasesWaveAndIsIdempotent(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 100)
	addPlan(t, d, "arena")
	w := mustNext(t, d, "arena", 1)
	if err := d.Despawn("arena", w.WaveID); err != nil {
		t.Fatalf("despawn: %v", err)
	}
	if got := d.Alive("arena"); got != 0 {
		t.Fatalf("want alive 0 after despawn, got %d", got)
	}
	if err := d.Despawn("arena", w.WaveID); err != nil {
		t.Fatalf("second despawn must be idempotent: %v", err)
	}
	if got := d.Alive("arena"); got != 0 {
		t.Fatalf("want alive 0, got %d", got)
	}
	if err := d.Despawn("arena", "wave-missing"); !errors.Is(err, impl.ErrWaveUnknown) {
		t.Fatalf("want ErrWaveUnknown, got %v", err)
	}
}

func TestStatusCountsWaves(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 100)
	addPlan(t, d, "arena")
	mustNext(t, d, "arena", 1)
	mustNext(t, d, "arena", 1)
	st, err := d.Status("arena")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if st.RegionID != "arena" {
		t.Fatalf("want region arena, got %q", st.RegionID)
	}
	if st.Active != 2 || st.Alive != 8 || st.Total != 2 || st.Queued != 0 || st.Cleared != 0 {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestEliteReportsReadyAtThreshold(t *testing.T) {
	d := newDirector()
	addRegion(t, d, "arena", 100)
	addPlan(t, d, "arena")
	if _, err := d.Elite("arena", 0); !errors.Is(err, impl.ErrInvalidPity) {
		t.Fatalf("want ErrInvalidPity, got %v", err)
	}
	for i := 0; i < 3; i++ {
		mustNext(t, d, "arena", 1)
	}
	ready, err := d.Elite("arena", 3)
	if err != nil {
		t.Fatalf("elite: %v", err)
	}
	if !ready {
		t.Fatalf("want elite ready after 3 waves with pity 3")
	}
}

func TestConcurrentNextYieldsUniqueWaves(t *testing.T) {
	d := impl.NewWaveDirector(impl.DirectorConfig{MaxRegions: 8})
	if err := d.RegisterRegion("arena", impl.RegionConfig{DensityCap: 1000, OverlapCap: 20}); err != nil {
		t.Fatalf("register region: %v", err)
	}
	addPlan(t, d, "arena")
	var wg sync.WaitGroup
	waves := make([]impl.WavePlan, 10)
	errs := make([]error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			waves[i], errs[i] = d.Next("arena", 1)
		}(i)
	}
	wg.Wait()
	seen := map[string]bool{}
	for i := range waves {
		if errs[i] != nil {
			t.Fatalf("next %d: %v", i, errs[i])
		}
		if waves[i].WaveID == "" || seen[waves[i].WaveID] {
			t.Fatalf("wave id %q empty or duplicated", waves[i].WaveID)
		}
		seen[waves[i].WaveID] = true
	}
	if len(seen) != 10 {
		t.Fatalf("want 10 distinct waves, got %d", len(seen))
	}
	if got := d.Alive("arena"); got != 40 {
		t.Fatalf("want alive 40, got %d", got)
	}
}
