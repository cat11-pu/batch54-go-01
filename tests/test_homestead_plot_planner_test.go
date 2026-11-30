package task

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-a-16"
)

func newPlan(maxCells int) *impl.PlotPlan {
	return impl.NewPlotPlan(impl.PlanConfig{
		Width:           8,
		Height:          8,
		MaxCells:        maxCells,
		DepreciationPct: impl.DefaultDepreciationPct,
	})
}

func registerKinds(t *testing.T, p *impl.PlotPlan, defs ...impl.BuildingDef) {
	t.Helper()
	for _, def := range defs {
		if err := p.RegisterKind(def); err != nil {
			t.Fatalf("register %q: %v", def.Kind, err)
		}
	}
}

func placeBuilding(t *testing.T, p *impl.PlotPlan, plotID, buildingID string, at impl.Coord) impl.PlaceResult {
	t.Helper()
	res, err := p.Place(plotID, buildingID, at, impl.RotationNone)
	if err != nil {
		t.Fatalf("place %q: %v", buildingID, err)
	}
	return res
}

func TestCapacityStartsEmpty(t *testing.T) {
	p := newPlan(20)
	used, max := p.Capacity("yard")
	if used != 0 {
		t.Fatalf("want used 0, got %d", used)
	}
	if max != 20 {
		t.Fatalf("want max 20 from config, got %d", max)
	}
}

func TestRegisterKindRejectsEmptyKind(t *testing.T) {
	p := newPlan(20)
	err := p.RegisterKind(impl.BuildingDef{Kind: "", Size: impl.Size{W: 1, H: 1}, BaseCost: 10})
	if !errors.Is(err, impl.ErrInvalidBuilding) {
		t.Fatalf("want ErrInvalidBuilding, got %v", err)
	}
	if len(p.Kinds()) != 0 {
		t.Fatalf("want empty catalog, got %v", p.Kinds())
	}
}

func TestRegisterKindRejectsDuplicate(t *testing.T) {
	p := newPlan(20)
	registerKinds(t, p, impl.BuildingDef{Kind: "mill", Size: impl.Size{W: 1, H: 1}, BaseCost: 30, MaxLevel: 3})
	err := p.RegisterKind(impl.BuildingDef{Kind: "mill", Size: impl.Size{W: 2, H: 2}, BaseCost: 90, MaxLevel: 5})
	if !errors.Is(err, impl.ErrBuildingExists) {
		t.Fatalf("want ErrBuildingExists, got %v", err)
	}
	if got := len(p.Kinds()); got != 1 {
		t.Fatalf("want 1 registered kind, got %d", got)
	}
}

func TestRegisterKindRejectsZeroSize(t *testing.T) {
	p := newPlan(20)
	for _, size := range []impl.Size{{W: 0, H: 2}, {W: 3, H: 0}, {W: -1, H: 1}} {
		err := p.RegisterKind(impl.BuildingDef{Kind: "barn", Size: size, BaseCost: 50, MaxLevel: 2})
		if !errors.Is(err, impl.ErrInvalidBuilding) {
			t.Fatalf("size %+v: want ErrInvalidBuilding, got %v", size, err)
		}
	}
}

func TestPlaceRejectsUnknownKind(t *testing.T) {
	p := newPlan(20)
	_, err := p.Place("yard", "b1", impl.Coord{X: 0, Y: 0}, impl.RotationNone)
	if !errors.Is(err, impl.ErrUnknownBuilding) {
		t.Fatalf("want ErrUnknownBuilding, got %v", err)
	}
}

func TestPlaceRejectsEmptyPlotID(t *testing.T) {
	p := newPlan(20)
	registerKinds(t, p, impl.BuildingDef{Kind: "mill", Size: impl.Size{W: 1, H: 1}, BaseCost: 30, MaxLevel: 3})
	_, err := p.Place("", "b1", impl.Coord{X: 0, Y: 0}, impl.RotationNone)
	if !errors.Is(err, impl.ErrInvalidPlot) {
		t.Fatalf("want ErrInvalidPlot, got %v", err)
	}
}

func TestPlaceRejectsDuplicateBuildingID(t *testing.T) {
	p := newPlan(20)
	registerKinds(t, p, impl.BuildingDef{Kind: "mill", Size: impl.Size{W: 1, H: 1}, BaseCost: 30, MaxLevel: 3})
	placeBuilding(t, p, "yard", "b1", impl.Coord{X: 0, Y: 0})
	_, err := p.Place("yard", "b1", impl.Coord{X: 5, Y: 5}, impl.RotationNone)
	if !errors.Is(err, impl.ErrBuildingExists) {
		t.Fatalf("want ErrBuildingExists, got %v", err)
	}
}

func TestPlaceRejectsUnknownRotationValue(t *testing.T) {
	p := newPlan(20)
	registerKinds(t, p, impl.BuildingDef{Kind: "mill", Size: impl.Size{W: 1, H: 1}, BaseCost: 30, MaxLevel: 3})
	for _, rot := range []int{45, -90, 360} {
		_, err := p.Place("yard", "b1", impl.Coord{X: 1, Y: 1}, rot)
		if !errors.Is(err, impl.ErrInvalidRotation) {
			t.Fatalf("rot %d: want ErrInvalidRotation, got %v", rot, err)
		}
	}
}

func TestPlaceReportsFootprintAndUsage(t *testing.T) {
	p := newPlan(40)
	registerKinds(t, p, impl.BuildingDef{Kind: "cottage", Size: impl.Size{W: 2, H: 2}, BaseCost: 40, UpgradeCost: 25, MaxLevel: 4})
	res := placeBuilding(t, p, "yard", "cottage-1", impl.Coord{X: 2, Y: 3})
	if res.Kind != "cottage" || res.Level != 1 || res.Invested != 40 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.Footprint) != 4 {
		t.Fatalf("want 4 cells, got %d", len(res.Footprint))
	}
	want := map[impl.Coord]bool{
		{X: 2, Y: 3}: true, {X: 3, Y: 3}: true,
		{X: 2, Y: 4}: true, {X: 3, Y: 4}: true,
	}
	for _, c := range res.Footprint {
		if !want[c] {
			t.Fatalf("unexpected cell %+v", c)
		}
		delete(want, c)
	}
	if len(want) != 0 {
		t.Fatalf("missing cells %v", want)
	}
	used, max := p.Capacity("yard")
	if used != 4 || max != 40 {
		t.Fatalf("want used 4 max 40, got %d/%d", used, max)
	}
	if p.Invested("cottage-1") != 40 {
		t.Fatalf("want invested 40, got %d", p.Invested("cottage-1"))
	}
	if id, ok := p.At("yard", impl.Coord{X: 3, Y: 4}); !ok || id != "cottage-1" {
		t.Fatalf("want cottage-1 at cell, got %q ok=%v", id, ok)
	}
}

func TestCapacityRejectsOversizedFootprint(t *testing.T) {
	p := newPlan(3)
	registerKinds(t, p, impl.BuildingDef{Kind: "cottage", Size: impl.Size{W: 2, H: 2}, BaseCost: 40, MaxLevel: 4})
	_, err := p.Place("yard", "cottage-1", impl.Coord{X: 0, Y: 0}, impl.RotationNone)
	if !errors.Is(err, impl.ErrCapacityExceeded) {
		t.Fatalf("want ErrCapacityExceeded, got %v", err)
	}
	used, max := p.Capacity("yard")
	if used != 0 || max != 3 {
		t.Fatalf("want used 0 max 3, got %d/%d", used, max)
	}
}

func TestUpgradeRequiresNextLevel(t *testing.T) {
	p := newPlan(20)
	registerKinds(t, p, impl.BuildingDef{Kind: "mill", Size: impl.Size{W: 1, H: 1}, BaseCost: 30, UpgradeCost: 20, MaxLevel: 4})
	placeBuilding(t, p, "yard", "mill-1", impl.Coord{X: 0, Y: 0})
	err := p.Upgrade("mill-1", 3)
	if !errors.Is(err, impl.ErrInvalidLevel) {
		t.Fatalf("want ErrInvalidLevel, got %v", err)
	}
	if p.Level("mill-1") != 1 {
		t.Fatalf("want level 1, got %d", p.Level("mill-1"))
	}
	if err := p.Upgrade("mill-1", 2); err != nil {
		t.Fatalf("upgrade to 2: %v", err)
	}
	if p.Level("mill-1") != 2 || p.Invested("mill-1") != 70 {
		t.Fatalf("want level 2 invested 70, got %d/%d", p.Level("mill-1"), p.Invested("mill-1"))
	}
}

func TestUpgradeRejectsUnknownBuilding(t *testing.T) {
	p := newPlan(20)
	err := p.Upgrade("ghost", 2)
	if !errors.Is(err, impl.ErrUnknownBuilding) {
		t.Fatalf("want ErrUnknownBuilding, got %v", err)
	}
}

func TestAdjacencyListsKindPairOnce(t *testing.T) {
	p := newPlan(40)
	registerKinds(t, p,
		impl.BuildingDef{Kind: "bakery", Size: impl.Size{W: 1, H: 1}, BaseCost: 30, MaxLevel: 2},
		impl.BuildingDef{Kind: "mill", Size: impl.Size{W: 1, H: 1}, BaseCost: 30, MaxLevel: 2},
	)
	placeBuilding(t, p, "yard", "mill-1", impl.Coord{X: 1, Y: 0})
	placeBuilding(t, p, "yard", "bakery-1", impl.Coord{X: 0, Y: 0})
	bonuses, err := p.Adjacency("yard")
	if err != nil {
		t.Fatalf("adjacency: %v", err)
	}
	if len(bonuses) != 1 {
		t.Fatalf("want exactly 1 bonus, got %d (%+v)", len(bonuses), bonuses)
	}
	got := bonuses[0]
	if got.From != "bakery-1" || got.To != "mill-1" {
		t.Fatalf("want from bakery-1 to mill-1, got %+v", got)
	}
	if got.Kind != "bakery&mill" || got.Amount != 1 {
		t.Fatalf("want kind bakery&mill amount 1, got %+v", got)
	}
}

func TestExportSortedDeepCopy(t *testing.T) {
	p := newPlan(40)
	registerKinds(t, p, impl.BuildingDef{Kind: "shed", Size: impl.Size{W: 1, H: 1}, BaseCost: 15, MaxLevel: 2})
	placeBuilding(t, p, "yard", "z-shed", impl.Coord{X: 0, Y: 0})
	placeBuilding(t, p, "yard", "a-shed", impl.Coord{X: 2, Y: 0})
	layout, err := p.Export("yard")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(layout.Buildings) != 2 {
		t.Fatalf("want 2 buildings, got %d", len(layout.Buildings))
	}
	if layout.Buildings[0].BuildingID != "a-shed" || layout.Buildings[1].BuildingID != "z-shed" {
		t.Fatalf("want id order [a-shed z-shed], got [%s %s]", layout.Buildings[0].BuildingID, layout.Buildings[1].BuildingID)
	}
	layout.Buildings[0].Level = 9
	layout.Buildings[0].Footprint[0] = impl.Coord{X: 7, Y: 7}
	again, err := p.Export("yard")
	if err != nil {
		t.Fatalf("export again: %v", err)
	}
	if again.Buildings[0].Level != 1 {
		t.Fatalf("want level 1 after external mutation, got %d", again.Buildings[0].Level)
	}
	if again.Buildings[0].Footprint[0] != (impl.Coord{X: 2, Y: 0}) {
		t.Fatalf("want footprint preserved, got %+v", again.Buildings[0].Footprint[0])
	}
}

func TestConcurrentPlaceDistinctCells(t *testing.T) {
	p := impl.NewPlotPlan(impl.PlanConfig{Width: 16, Height: 16, MaxCells: 256})
	registerKinds(t, p, impl.BuildingDef{Kind: "well", Size: impl.Size{W: 1, H: 1}, BaseCost: 5, MaxLevel: 1})
	var wg sync.WaitGroup
	errs := make([]error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			at := impl.Coord{X: i % 4, Y: i / 4}
			_, errs[i] = p.Place("row", "well-"+strconv.Itoa(i), at, impl.RotationNone)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("place %d: %v", i, err)
		}
	}
	used, _ := p.Capacity("row")
	if used != 12 {
		t.Fatalf("want used 12, got %d", used)
	}
}
