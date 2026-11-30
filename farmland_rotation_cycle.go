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
	ErrFertilityCap      = errors.New("fertility would exceed maximum")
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
	return &RotationPlot{
		cfg:   cfg,
		crops: make(map[string]CropDef),
		seeds: make(map[string]int),
		plots: make(map[string]PlotState),
	}
}

// RegisterCrop adds a crop definition to the catalog.
func (r *RotationPlot) RegisterCrop(def CropDef) error {
	if def.ID == "" || def.Family == "" || def.BaseYield <= 0 {
		return ErrInvalidCrop
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.crops[def.ID]; ok {
		return ErrCropExists
	}
	r.crops[def.ID] = def
	return nil
}

// AddSeeds puts seeds into the shared stock.
func (r *RotationPlot) AddSeeds(cropID string, n int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.crops[cropID]; !ok {
		return ErrUnknownCrop
	}
	if n <= 0 {
		return ErrInvalidCrop
	}
	r.seeds[cropID] += n
	return nil
}

// Seeds reports the seeds currently in stock for one crop.
func (r *RotationPlot) Seeds(cropID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.seeds[cropID]
}

// plotLocked returns the state of one plot, materializing a fresh
// empty plot on first use. Caller must hold r.mu.
func (r *RotationPlot) plotLocked(plotID string) PlotState {
	if st, ok := r.plots[plotID]; ok {
		return st
	}
	return PlotState{
		PlotID:    plotID,
		Stage:     StageEmpty,
		Fertility: r.cfg.InitialFertility,
	}
}

// Plant sows one crop on a plot.
func (r *RotationPlot) Plant(plotID, cropID string, at time.Time) (PlantResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.crops[cropID]; !ok {
		return PlantResult{}, ErrUnknownCrop
	}
	if r.seeds[cropID] <= 0 {
		return PlantResult{}, ErrNoSeeds
	}
	st := r.plotLocked(plotID)
	if st.Stage == StageGrowing {
		return PlantResult{}, ErrPlotOccupied
	}
	if st.Stage == StageFallow && at.Before(st.FallowUntil) {
		return PlantResult{}, ErrFallow
	}
	r.seeds[cropID]--
	st.Stage = StageGrowing
	st.CropID = cropID
	st.PlantedAt = at
	r.plots[plotID] = st
	return PlantResult{
		PlotID:    plotID,
		CropID:    cropID,
		PlantedAt: at,
		Seeds:     r.seeds[cropID],
	}, nil
}

// Harvest collects the crop of one plot.
func (r *RotationPlot) Harvest(plotID string, at time.Time) (Yield, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.plotLocked(plotID)
	if st.Stage != StageGrowing {
		return Yield{}, ErrNoCrop
	}
	if at.Before(st.PlantedAt) {
		return Yield{}, ErrTimeWarp
	}
	def := r.crops[st.CropID]
	if at.Sub(st.PlantedAt) < def.GrowPeriod {
		return Yield{}, ErrNotMature
	}
	amount := def.BaseYield * st.Fertility / 100
	if len(st.History) > 0 {
		prev := r.crops[st.History[len(st.History)-1]]
		if prev.Family == def.Family {
			st.Streak++
			st.Fertility -= 10
			if st.Fertility < r.cfg.MinFertility {
				st.Fertility = r.cfg.MinFertility
			}
		} else {
			st.Streak = 1
			st.Fertility += RotationRecover
			if st.Fertility > r.cfg.MaxFertility {
				st.Fertility = r.cfg.MaxFertility
			}
		}
	} else {
		st.Streak = 1
	}
	st.Stage = StageFallow
	st.HarvestedAt = at
	st.FallowUntil = at.Add(r.cfg.FallowPeriod)
	st.History = append(st.History, st.CropID)
	y := Yield{
		PlotID:    plotID,
		CropID:    st.CropID,
		Amount:    amount,
		Fertility: st.Fertility,
	}
	st.CropID = ""
	st.PlantedAt = time.Time{}
	r.plots[plotID] = st
	return y, nil
}

// Fertilize applies one fertilizer kind to a plot.
func (r *RotationPlot) Fertilize(plotID string, kind string) error {
	if kind != FertilizerCompost && kind != FertilizerAsh {
		return ErrInvalidFertilizer
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.plotLocked(plotID)
	if st.Fertilized >= r.cfg.MaxFertilize {
		return ErrFertilizeLimit
	}
	if st.Fertility+FertilizeGain > r.cfg.MaxFertility {
		return ErrFertilityCap
	}
	st.Fertility += FertilizeGain
	st.Fertilized++
	r.plots[plotID] = st
	return nil
}

// Rotation lists the most recent seasons of one plot.
func (r *RotationPlot) Rotation(plotID string, window int) ([]string, error) {
	if window <= 0 {
		return nil, ErrInvalidWindow
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.plotLocked(plotID)
	n := window
	if len(st.History) < n {
		n = len(st.History)
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, st.History[len(st.History)-1-i])
	}
	return out, nil
}

// Fertility reports the fertility of one plot.
func (r *RotationPlot) Fertility(plotID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.plotLocked(plotID).Fertility
}

// Crop reports the crop currently growing on one plot.
func (r *RotationPlot) Crop(plotID string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.plotLocked(plotID)
	if st.Stage != StageGrowing {
		return "", false
	}
	return st.CropID, true
}

// State returns the exported state of one plot.
func (r *RotationPlot) State(plotID string) (PlotState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := r.plotLocked(plotID)
	st.History = append([]string(nil), st.History...)
	return st, nil
}

// Reset clears one plot back to its initial state.
func (r *RotationPlot) Reset(plotID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.plots, plotID)
	return nil
}

// Snapshot exports every plot state.
func (r *RotationPlot) Snapshot() (map[string]PlotState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]PlotState, len(r.plots))
	for id, st := range r.plots {
		st.History = append([]string(nil), st.History...)
		out[id] = st
	}
	return out, nil
}

// Restore replaces every plot state with a snapshot.
func (r *RotationPlot) Restore(s map[string]PlotState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	plots := make(map[string]PlotState, len(s))
	for id, st := range s {
		st.History = append([]string(nil), st.History...)
		plots[id] = st
	}
	r.plots = plots
	return nil
}
