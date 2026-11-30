package task

import (
	"errors"
	"sync"
	"time"
)

// Rotation values accepted by Place.
const (
	RotationNone = 0
	RotationCW   = 90
	RotationFlip = 180
	RotationCCW  = 270
)

// DefaultDepreciationPct is the per-level depreciation applied on removal.
const DefaultDepreciationPct = 20

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidPlot      = errors.New("invalid plot id")
	ErrInvalidBuilding  = errors.New("invalid building id")
	ErrUnknownBuilding  = errors.New("unknown building kind")
	ErrBuildingExists   = errors.New("building id already placed")
	ErrOutOfBounds      = errors.New("footprint out of plot bounds")
	ErrOverlap          = errors.New("footprint overlaps another building")
	ErrInvalidRotation  = errors.New("invalid rotation")
	ErrCapacityExceeded = errors.New("plot cell capacity exceeded")
	ErrInvalidLevel     = errors.New("invalid target level")
	ErrLevelCap         = errors.New("building level cap reached")
	ErrCooldown         = errors.New("upgrade cooldown active")
	ErrUnknownPlot      = errors.New("unknown plot")
)

// Coord is one grid cell of a homestead plot.
type Coord struct {
	X int
	Y int
}

// Size is the axis aligned extent of a building before rotation.
type Size struct {
	W int
	H int
}

// BuildingDef describes one kind of building that may be placed.
type BuildingDef struct {
	Kind        string
	Size        Size
	BaseCost    int
	UpgradeCost int
	MaxLevel    int
}

// PlaceResult reports one successful placement.
type PlaceResult struct {
	PlotID     string
	BuildingID string
	Kind       string
	Rot        int
	Footprint  []Coord
	Level      int
	Invested   int
}

// Refund reports the outcome of removing one building.
type Refund struct {
	PlotID       string
	BuildingID   string
	Amount       int
	Depreciation int
}

// Bonus is one adjacency bonus between two placed buildings.
type Bonus struct {
	From   string
	To     string
	Kind   string
	Amount int
}

// PlacedBuilding is the exported view of one placed building.
type PlacedBuilding struct {
	BuildingID string
	Kind       string
	Origin     Coord
	Rot        int
	Level      int
	Invested   int
	Footprint  []Coord
}

// PlotLayout is the exported snapshot of one plot.
type PlotLayout struct {
	PlotID    string
	Width     int
	Height    int
	Buildings []PlacedBuilding
}

// PlanConfig configures a PlotPlan.
type PlanConfig struct {
	Width           int
	Height          int
	MaxCells        int
	DepreciationPct int
	UpgradeCooldown time.Duration
}

// PlanState is the full exported state of a PlotPlan.
type PlanState struct {
	Plots map[string]PlotLayout
}

// PlotPlan owns building placement on homestead plots.
type PlotPlan struct {
	mu    sync.Mutex
	cfg   PlanConfig
	kinds map[string]BuildingDef
	plots map[string]PlotLayout
}

// NewPlotPlan builds an empty planner.
func NewPlotPlan(cfg PlanConfig) *PlotPlan {
	return &PlotPlan{cfg: cfg}
}

// RegisterKind adds a building definition to the catalog.
func (p *PlotPlan) RegisterKind(def BuildingDef) error { return errNotImplemented }

// Place puts a building on a plot.
func (p *PlotPlan) Place(plotID, buildingID string, at Coord, rot int) (PlaceResult, error) {
	return PlaceResult{}, errNotImplemented
}

// Remove tears a building down and reports the refund.
func (p *PlotPlan) Remove(plotID, buildingID string) (Refund, error) {
	return Refund{}, errNotImplemented
}

// Upgrade raises one building to the given level.
func (p *PlotPlan) Upgrade(buildingID string, toLevel int) error { return errNotImplemented }

// Adjacency lists the adjacency bonuses of one plot.
func (p *PlotPlan) Adjacency(plotID string) ([]Bonus, error) { return nil, errNotImplemented }

// Capacity reports used and maximum cells of one plot.
func (p *PlotPlan) Capacity(plotID string) (Used, Max int) { return 0, 0 }

// Export returns a deep copy of one plot layout.
func (p *PlotPlan) Export(plotID string) (PlotLayout, error) {
	return PlotLayout{}, errNotImplemented
}

// At reports which building occupies one cell.
func (p *PlotPlan) At(plotID string, c Coord) (string, bool) { return "", false }

// Invested returns the accumulated investment of one building.
func (p *PlotPlan) Invested(buildingID string) int { return 0 }

// Level returns the current level of one building.
func (p *PlotPlan) Level(buildingID string) int { return 0 }

// Kinds lists the registered building kinds in order.
func (p *PlotPlan) Kinds() []string { return nil }

// Snapshot exports the whole planner state.
func (p *PlotPlan) Snapshot() (PlanState, error) { return PlanState{}, errNotImplemented }

// Restore replaces the planner state with a snapshot.
func (p *PlotPlan) Restore(s PlanState) error { return errNotImplemented }
