package task

import (
	"errors"
	"sync"
	"time"
)

// Plot stages reported by State.
const (
	StageEmpty   = "empty"
	StageGrowing = "growing"
	StageFallow  = "fallow"
)

// Fertilizer kinds accepted by Fertilize.
const (
	FertilizerCompost = "compost"
	FertilizerAsh     = "ash"
)

// Fixed tuning values of the rotation cycle.
const (
	FertilizeGain   = 10
	RotationRecover = 5
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidPlot       = errors.New("invalid plot id")
	ErrUnknownPlot       = errors.New("unknown plot")
	ErrUnknownCrop       = errors.New("unknown crop")
	ErrInvalidCrop       = errors.New("invalid crop definition")
	ErrCropExists        = errors.New("crop already registered")
	ErrNoSeeds           = errors.New("no seeds in stock")
	ErrPlotOccupied      = errors.New("plot already planted")
	ErrNoCrop            = errors.New("plot has no crop")
	ErrNotMature         = errors.New("crop not mature")
	ErrFallow            = errors.New("plot is fallow")
	ErrInvalidFertilizer = errors.New("invalid fertilizer kind")
	ErrFertilizeLimit    = errors.New("fertilize limit reached")
	ErrInvalidWindow     = errors.New("invalid rotation window")
	ErrTimeWarp          = errors.New("timestamp precedes last harvest")
)

// CropDef describes one crop that may be planted.
type CropDef struct {
	ID         string
	Family     string
	BaseYield  int
	GrowPeriod time.Duration
}

// PlantResult reports one successful planting.
type PlantResult struct {
	PlotID    string
	CropID    string
	PlantedAt time.Time
	Seeds     int
}

// Yield reports one harvest.
type Yield struct {
	PlotID    string
	CropID    string
	Amount    int
	Fertility int
}

// PlotState is the exported state of one field plot.
type PlotState struct {
	PlotID      string
	Stage       string
	CropID      string
	Fertility   int
	Fertilized  int
	Streak      int
	PlantedAt   time.Time
	HarvestedAt time.Time
	FallowUntil time.Time
	History     []string
}

// FieldConfig configures a RotationPlot.
type FieldConfig struct {
	InitialFertility int
	MaxFertility     int
	MinFertility     int
	FallowPeriod     time.Duration
	MaxFertilize     int
}

// RotationPlot owns crop rotation on field plots.
type RotationPlot struct {
	mu    sync.Mutex
	cfg   FieldConfig
	crops map[string]CropDef
	seeds map[string]int
	plots map[string]PlotState
}

// NewRotationPlot builds an empty rotation manager.
func NewRotationPlot(cfg FieldConfig) *RotationPlot {
	return &RotationPlot{cfg: cfg}
}

// RegisterCrop adds a crop definition to the catalog.
func (r *RotationPlot) RegisterCrop(def CropDef) error { return errNotImplemented }

// AddSeeds puts seeds into the shared stock.
func (r *RotationPlot) AddSeeds(cropID string, n int) error { return errNotImplemented }

// Seeds reports the seeds currently in stock for one crop.
func (r *RotationPlot) Seeds(cropID string) int { return 0 }

// Plant sows one crop on a plot.
func (r *RotationPlot) Plant(plotID, cropID string, at time.Time) (PlantResult, error) {
	return PlantResult{}, errNotImplemented
}

// Harvest collects the crop of one plot.
func (r *RotationPlot) Harvest(plotID string, at time.Time) (Yield, error) {
	return Yield{}, errNotImplemented
}

// Fertilize applies one fertilizer kind to a plot.
func (r *RotationPlot) Fertilize(plotID string, kind string) error { return errNotImplemented }

// Rotation lists the most recent seasons of one plot.
func (r *RotationPlot) Rotation(plotID string, window int) ([]string, error) {
	return nil, errNotImplemented
}

// Fertility reports the fertility of one plot.
func (r *RotationPlot) Fertility(plotID string) int { return 0 }

// Crop reports the crop currently growing on one plot.
func (r *RotationPlot) Crop(plotID string) (string, bool) { return "", false }

// State returns the exported state of one plot.
func (r *RotationPlot) State(plotID string) (PlotState, error) {
	return PlotState{}, errNotImplemented
}

// Reset clears one plot back to its initial state.
func (r *RotationPlot) Reset(plotID string) error { return errNotImplemented }

// Snapshot exports every plot state.
func (r *RotationPlot) Snapshot() (map[string]PlotState, error) {
	return nil, errNotImplemented
}

// Restore replaces every plot state with a snapshot.
func (r *RotationPlot) Restore(s map[string]PlotState) error { return errNotImplemented }
