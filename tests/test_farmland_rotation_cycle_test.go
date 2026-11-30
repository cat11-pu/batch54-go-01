package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-17"
)

var baseTime = time.Unix(1700000000, 0).UTC()

func newField(cfg impl.FieldConfig) *impl.RotationPlot {
	if cfg.MaxFertility == 0 {
		cfg.MaxFertility = 100
	}
	if cfg.FallowPeriod == 0 {
		cfg.FallowPeriod = time.Minute
	}
	if cfg.MaxFertilize == 0 {
		cfg.MaxFertilize = 3
	}
	return impl.NewRotationPlot(cfg)
}

func registerCrop(t *testing.T, r *impl.RotationPlot, def impl.CropDef) {
	t.Helper()
	if err := r.RegisterCrop(def); err != nil {
		t.Fatalf("register %q: %v", def.ID, err)
	}
}

func plant(t *testing.T, r *impl.RotationPlot, plotID, cropID string, at time.Time) impl.PlantResult {
	t.Helper()
	res, err := r.Plant(plotID, cropID, at)
	if err != nil {
		t.Fatalf("plant %q on %q: %v", cropID, plotID, err)
	}
	return res
}

func addSeeds(t *testing.T, r *impl.RotationPlot, cropID string, n int) {
	t.Helper()
	if err := r.AddSeeds(cropID, n); err != nil {
		t.Fatalf("add seeds %q: %v", cropID, err)
	}
}

func wheatDef() impl.CropDef {
	return impl.CropDef{ID: "wheat", Family: "grain", BaseYield: 100, GrowPeriod: 10 * time.Second}
}

func TestNewPlotFertilityFromConfig(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	if got := r.Fertility("field-1"); got != 100 {
		t.Fatalf("want fertility 100, got %d", got)
	}
	if got := r.Fertility("field-2"); got != 100 {
		t.Fatalf("want fertility 100 on new plot, got %d", got)
	}
}

func TestRegisterCropRejectsEmptyID(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	err := r.RegisterCrop(impl.CropDef{ID: "", Family: "grain", BaseYield: 50, GrowPeriod: time.Second})
	if !errors.Is(err, impl.ErrInvalidCrop) {
		t.Fatalf("want ErrInvalidCrop, got %v", err)
	}
}

func TestRegisterCropRejectsDuplicate(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	registerCrop(t, r, wheatDef())
	err := r.RegisterCrop(impl.CropDef{ID: "wheat", Family: "legume", BaseYield: 30, GrowPeriod: time.Second})
	if !errors.Is(err, impl.ErrCropExists) {
		t.Fatalf("want ErrCropExists, got %v", err)
	}
}

func TestRegisterCropRejectsZeroYield(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	cases := []impl.CropDef{
		{ID: "bean", Family: "", BaseYield: 30, GrowPeriod: time.Second},
		{ID: "bean", Family: "legume", BaseYield: 0, GrowPeriod: time.Second},
		{ID: "bean", Family: "legume", BaseYield: -5, GrowPeriod: time.Second},
	}
	for _, def := range cases {
		if err := r.RegisterCrop(def); !errors.Is(err, impl.ErrInvalidCrop) {
			t.Fatalf("def %+v: want ErrInvalidCrop, got %v", def, err)
		}
	}
}

func TestAddSeedsRejectsUnknownCrop(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	if err := r.AddSeeds("rye", 5); !errors.Is(err, impl.ErrUnknownCrop) {
		t.Fatalf("want ErrUnknownCrop, got %v", err)
	}
}

func TestPlantRejectsUnknownCrop(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	_, err := r.Plant("field-1", "rye", baseTime)
	if !errors.Is(err, impl.ErrUnknownCrop) {
		t.Fatalf("want ErrUnknownCrop, got %v", err)
	}
}

func TestPlantRejectsNoSeeds(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	registerCrop(t, r, wheatDef())
	_, err := r.Plant("field-1", "wheat", baseTime)
	if !errors.Is(err, impl.ErrNoSeeds) {
		t.Fatalf("want ErrNoSeeds, got %v", err)
	}
	if _, ok := r.Crop("field-1"); ok {
		t.Fatalf("plot must stay empty after rejected plant")
	}
	st, err := r.State("field-1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Stage != impl.StageEmpty {
		t.Fatalf("want stage %q, got %q", impl.StageEmpty, st.Stage)
	}
}

func TestPlantConsumesSeed(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	registerCrop(t, r, wheatDef())
	addSeeds(t, r, "wheat", 3)
	res := plant(t, r, "field-1", "wheat", baseTime)
	if res.CropID != "wheat" || res.PlotID != "field-1" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Seeds != 2 || r.Seeds("wheat") != 2 {
		t.Fatalf("want 2 seeds left, got result %d stock %d", res.Seeds, r.Seeds("wheat"))
	}
	if id, ok := r.Crop("field-1"); !ok || id != "wheat" {
		t.Fatalf("want wheat growing, got %q ok=%v", id, ok)
	}
	if !res.PlantedAt.Equal(baseTime) {
		t.Fatalf("want planted at %v, got %v", baseTime, res.PlantedAt)
	}
}

func TestPlantRejectsOccupiedPlot(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	registerCrop(t, r, wheatDef())
	addSeeds(t, r, "wheat", 2)
	plant(t, r, "field-1", "wheat", baseTime)
	_, err := r.Plant("field-1", "wheat", baseTime.Add(time.Second))
	if !errors.Is(err, impl.ErrPlotOccupied) {
		t.Fatalf("want ErrPlotOccupied, got %v", err)
	}
	if r.Seeds("wheat") != 1 {
		t.Fatalf("want 1 seed left, got %d", r.Seeds("wheat"))
	}
}

func TestHarvestRejectsImmatureCrop(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	registerCrop(t, r, wheatDef())
	addSeeds(t, r, "wheat", 1)
	plant(t, r, "field-1", "wheat", baseTime)
	_, err := r.Harvest("field-1", baseTime.Add(time.Second))
	if !errors.Is(err, impl.ErrNotMature) {
		t.Fatalf("want ErrNotMature, got %v", err)
	}
	if id, ok := r.Crop("field-1"); !ok || id != "wheat" {
		t.Fatalf("crop must stay on plot, got %q ok=%v", id, ok)
	}
}

func TestHarvestRejectsEmptyPlot(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	_, err := r.Harvest("field-1", baseTime)
	if !errors.Is(err, impl.ErrNoCrop) {
		t.Fatalf("want ErrNoCrop, got %v", err)
	}
}

func TestHarvestPaysFullFertilityYield(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100, MaxFertility: 100})
	registerCrop(t, r, wheatDef())
	addSeeds(t, r, "wheat", 1)
	plant(t, r, "field-1", "wheat", baseTime)
	out, err := r.Harvest("field-1", baseTime.Add(10*time.Second))
	if err != nil {
		t.Fatalf("harvest: %v", err)
	}
	if out.Amount != 100 {
		t.Fatalf("want yield 100, got %d", out.Amount)
	}
	if out.Fertility != 100 || out.CropID != "wheat" {
		t.Fatalf("unexpected harvest report: %+v", out)
	}
	if _, ok := r.Crop("field-1"); ok {
		t.Fatalf("plot must be free of crop after harvest")
	}
}

func TestFertilizeRejectsEmptyKind(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 60})
	for _, kind := range []string{"", "sand"} {
		if err := r.Fertilize("field-1", kind); !errors.Is(err, impl.ErrInvalidFertilizer) {
			t.Fatalf("kind %q: want ErrInvalidFertilizer, got %v", kind, err)
		}
	}
	if got := r.Fertility("field-1"); got != 60 {
		t.Fatalf("want fertility unchanged 60, got %d", got)
	}
}

func TestFertilizeRaisesFertilityUpToLimit(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 70, MaxFertility: 100, MaxFertilize: 2})
	if err := r.Fertilize("field-1", impl.FertilizerCompost); err != nil {
		t.Fatalf("first fertilize: %v", err)
	}
	if got := r.Fertility("field-1"); got != 80 {
		t.Fatalf("want fertility 80, got %d", got)
	}
	if err := r.Fertilize("field-1", impl.FertilizerAsh); err != nil {
		t.Fatalf("second fertilize: %v", err)
	}
	if got := r.Fertility("field-1"); got != 90 {
		t.Fatalf("want fertility 90, got %d", got)
	}
	err := r.Fertilize("field-1", impl.FertilizerCompost)
	if !errors.Is(err, impl.ErrFertilizeLimit) {
		t.Fatalf("want ErrFertilizeLimit, got %v", err)
	}
	if got := r.Fertility("field-1"); got != 90 {
		t.Fatalf("want fertility 90 after rejected fertilize, got %d", got)
	}
}

func TestConcurrentPlantSingleWinner(t *testing.T) {
	r := newField(impl.FieldConfig{InitialFertility: 100})
	registerCrop(t, r, wheatDef())
	addSeeds(t, r, "wheat", 5)
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = r.Plant("field-1", "wheat", baseTime)
		}(i)
	}
	wg.Wait()
	wins := 0
	occupied := 0
	for _, err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, impl.ErrPlotOccupied):
			occupied++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wins != 1 || occupied != 7 {
		t.Fatalf("want 1 winner and 7 occupied, got %d/%d", wins, occupied)
	}
	if r.Seeds("wheat") != 4 {
		t.Fatalf("want 4 seeds left, got %d", r.Seeds("wheat"))
	}
}
