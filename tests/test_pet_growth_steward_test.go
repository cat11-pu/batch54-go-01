package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-02"
)

var petBase = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)

func newPetState() *impl.PetState {
	return impl.NewPetState(impl.GrowthConfig{
		GrowthPerLevel:      80,
		OfflineCapHours:     200,
		MoodDecayPerHour:    1,
		SatietyDecayPerHour: 2,
		SatietyFloor:        20,
		Now:                 func() time.Time { return petBase },
	})
}

func stageOneGate() impl.StageGate {
	return impl.StageGate{Stage: 1, Level: 1, Growth: 10, Mood: 50, Materials: map[string]int{"petal": 2}}
}

func TestHatchCreatesDefaultStats(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	v, err := st.View("p1")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.Stage != 0 || v.Level != 1 || v.Growth != 0 || v.Mood != 80 || v.Satiety != 80 {
		t.Fatalf("unexpected hatch state: %+v", v)
	}
}

func TestHatchDuplicateRejected(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if err := st.Hatch("p1", "u2"); !errors.Is(err, impl.ErrPetExists) {
		t.Fatalf("want ErrPetExists, got %v", err)
	}
}

func TestBindRejectsEmptyOwner(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if err := st.Bind("p1", ""); !errors.Is(err, impl.ErrInvalidOwner) {
		t.Fatalf("want ErrInvalidOwner, got %v", err)
	}
}

func TestBindUpdatesOwner(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if err := st.Bind("p1", "u2"); err != nil {
		t.Fatalf("bind: %v", err)
	}
	snap, err := st.Export("p1")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if snap.OwnerID != "u2" {
		t.Fatalf("want owner u2, got %q", snap.OwnerID)
	}
}

func TestFeedIsMonotonic(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if _, err := st.Feed("p1", impl.FoodSpec{ID: "berry", Growth: 10}); err != nil {
		t.Fatalf("first feed: %v", err)
	}
	if _, err := st.Feed("p1", impl.FoodSpec{ID: "berry", Growth: 15}); err != nil {
		t.Fatalf("second feed: %v", err)
	}
	v, err := st.View("p1")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.Growth != 25 || v.Level != 1 {
		t.Fatalf("want growth 25 level 1, got growth %d level %d", v.Growth, v.Level)
	}
}

func TestFeedLevelsUpOnceThresholdCrossed(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	res, err := st.Feed("p1", impl.FoodSpec{ID: "meat", Growth: 70})
	if err != nil {
		t.Fatalf("first feed: %v", err)
	}
	if res.Leveled || res.Level != 1 || res.Growth != 70 {
		t.Fatalf("unexpected first feed: %+v", res)
	}
	res, err = st.Feed("p1", impl.FoodSpec{ID: "meat", Growth: 20})
	if err != nil {
		t.Fatalf("second feed: %v", err)
	}
	if !res.Leveled || res.Level != 2 || res.Growth != 90 {
		t.Fatalf("unexpected second feed: %+v", res)
	}
}

func TestFeedRejectsNegativeFood(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if _, err := st.Feed("p1", impl.FoodSpec{ID: "ash", Growth: -1}); !errors.Is(err, impl.ErrInvalidFood) {
		t.Fatalf("want ErrInvalidFood, got %v", err)
	}
}

func TestFeedUnknownPet(t *testing.T) {
	st := newPetState()
	if _, err := st.Feed("ghost", impl.FoodSpec{ID: "berry", Growth: 5}); !errors.Is(err, impl.ErrPetNotFound) {
		t.Fatalf("want ErrPetNotFound, got %v", err)
	}
}

func TestTickDecaysMoodAndSatiety(t *testing.T) {
	now := petBase
	st := impl.NewPetState(impl.GrowthConfig{
		GrowthPerLevel:      80,
		OfflineCapHours:     200,
		MoodDecayPerHour:    1,
		SatietyDecayPerHour: 2,
		SatietyFloor:        20,
		Now:                 func() time.Time { return now },
	})
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	now = petBase.Add(5 * time.Hour)
	if err := st.Tick("p1", now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	v, err := st.View("p1")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.Mood != 75 || v.Satiety != 70 {
		t.Fatalf("want mood 75 satiety 70, got mood %d satiety %d", v.Mood, v.Satiety)
	}
}

func TestTickClampsSatietyFloorAndMoodZero(t *testing.T) {
	now := petBase
	st := impl.NewPetState(impl.GrowthConfig{
		GrowthPerLevel:      80,
		OfflineCapHours:     200,
		MoodDecayPerHour:    1,
		SatietyDecayPerHour: 2,
		SatietyFloor:        20,
		Now:                 func() time.Time { return now },
	})
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	now = petBase.Add(100 * time.Hour)
	if err := st.Tick("p1", now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	v, err := st.View("p1")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.Mood != 0 || v.Satiety != 20 {
		t.Fatalf("want mood 0 satiety 20, got mood %d satiety %d", v.Mood, v.Satiety)
	}
}

func TestEvolveRequiresNextStage(t *testing.T) {
	st := newPetState()
	if err := st.SetGate(stageOneGate()); err != nil {
		t.Fatalf("set gate: %v", err)
	}
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if _, err := st.Evolve("p1", 2); !errors.Is(err, impl.ErrStageInvalid) {
		t.Fatalf("want ErrStageInvalid, got %v", err)
	}
}

func TestEvolveRejectsMaterialShortage(t *testing.T) {
	st := newPetState()
	if err := st.SetGate(stageOneGate()); err != nil {
		t.Fatalf("set gate: %v", err)
	}
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if _, err := st.Feed("p1", impl.FoodSpec{ID: "meat", Growth: 20}); err != nil {
		t.Fatalf("feed: %v", err)
	}
	if err := st.GrantMaterial("p1", "petal", 1); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if _, err := st.Evolve("p1", 1); !errors.Is(err, impl.ErrMaterialShort) {
		t.Fatalf("want ErrMaterialShort, got %v", err)
	}
}

func TestEvolveAdvancesStageAndConsumesMaterials(t *testing.T) {
	st := newPetState()
	if err := st.SetGate(stageOneGate()); err != nil {
		t.Fatalf("set gate: %v", err)
	}
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if _, err := st.Feed("p1", impl.FoodSpec{ID: "meat", Growth: 20}); err != nil {
		t.Fatalf("feed: %v", err)
	}
	if err := st.GrantMaterial("p1", "petal", 2); err != nil {
		t.Fatalf("grant: %v", err)
	}
	res, err := st.Evolve("p1", 1)
	if err != nil {
		t.Fatalf("evolve: %v", err)
	}
	if res.Stage != 1 || res.Consumed["petal"] != 2 {
		t.Fatalf("unexpected evolve result: %+v", res)
	}
	v, err := st.View("p1")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.Stage != 1 {
		t.Fatalf("want stage 1, got %d", v.Stage)
	}
	snap, err := st.Export("p1")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if snap.Materials["petal"] != 0 {
		t.Fatalf("want petal consumed, got %d", snap.Materials["petal"])
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	now := petBase
	cfg := impl.GrowthConfig{
		GrowthPerLevel:      80,
		OfflineCapHours:     200,
		MoodDecayPerHour:    1,
		SatietyDecayPerHour: 2,
		SatietyFloor:        20,
		Now:                 func() time.Time { return now },
	}
	src := impl.NewPetState(cfg)
	if err := src.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	if _, err := src.Feed("p1", impl.FoodSpec{ID: "meat", Growth: 20}); err != nil {
		t.Fatalf("feed: %v", err)
	}
	now = petBase.Add(3 * time.Hour)
	if err := src.Tick("p1", now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	snap, err := src.Export("p1")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	dst := impl.NewPetState(cfg)
	if err := dst.Import(snap); err != nil {
		t.Fatalf("import: %v", err)
	}
	v, err := dst.View("p1")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if v.Level != 1 || v.Growth != 20 || v.Mood != 77 || v.Satiety != 74 || v.Stage != 0 {
		t.Fatalf("unexpected restored view: %+v", v)
	}
}

func TestImportRejectsExistingPet(t *testing.T) {
	st := newPetState()
	if err := st.Hatch("p1", "u1"); err != nil {
		t.Fatalf("hatch: %v", err)
	}
	snap := impl.PetSnapshot{PetID: "p1", OwnerID: "u1", Level: 1, Mood: 80, Satiety: 80, Materials: map[string]int{}}
	if err := st.Import(snap); !errors.Is(err, impl.ErrPetExists) {
		t.Fatalf("want ErrPetExists, got %v", err)
	}
}
