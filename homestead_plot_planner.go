package task

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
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
	BuildingID  string
	Kind        string
	Origin      Coord
	Rot         int
	Level       int
	Invested    int
	Footprint   []Coord
	LastUpgrade time.Time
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

type plotState struct {
	width     int
	height    int
	buildings map[string]PlacedBuilding
	occupied  map[Coord]string
}

// PlotPlan owns building placement on homestead plots.
type PlotPlan struct {
	mu    sync.Mutex
	cfg   PlanConfig
	kinds map[string]BuildingDef
	plots map[string]*plotState
	index map[string]string
}

// NewPlotPlan builds an empty planner.
func NewPlotPlan(cfg PlanConfig) *PlotPlan {
	return &PlotPlan{
		cfg:   cfg,
		kinds: make(map[string]BuildingDef),
		plots: make(map[string]*plotState),
		index: make(map[string]string),
	}
}

// RegisterKind adds a building definition to the catalog.
func (p *PlotPlan) RegisterKind(def BuildingDef) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if def.Kind == "" || def.Size.W <= 0 || def.Size.H <= 0 || def.BaseCost < 0 {
		return ErrInvalidBuilding
	}
	if p.kinds == nil {
		p.kinds = make(map[string]BuildingDef)
	}
	if _, exists := p.kinds[def.Kind]; exists {
		return ErrBuildingExists
	}
	p.kinds[def.Kind] = def
	return nil
}

// Place puts a building on a plot.
func (p *PlotPlan) Place(plotID, buildingID string, at Coord, rot int) (PlaceResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if buildingID == "" {
		return PlaceResult{}, ErrInvalidBuilding
	}
	kind, ok := p.resolveKindLocked(buildingID)
	if !ok {
		return PlaceResult{}, ErrUnknownBuilding
	}
	def := p.kinds[kind]

	if plotID == "" {
		return PlaceResult{}, ErrInvalidPlot
	}
	if _, exists := p.index[buildingID]; exists {
		return PlaceResult{}, ErrBuildingExists
	}
	if !validRotation(rot) {
		return PlaceResult{}, ErrInvalidRotation
	}

	if p.plots == nil {
		p.plots = make(map[string]*plotState)
	}
	plot, exists := p.plots[plotID]
	if !exists {
		plot = &plotState{
			width:     p.cfg.Width,
			height:    p.cfg.Height,
			buildings: make(map[string]PlacedBuilding),
			occupied:  make(map[Coord]string),
		}
	}

	footprint, err := footprintAt(def.Size, at, rot, plot.width, plot.height)
	if err != nil {
		return PlaceResult{}, err
	}
	for _, cell := range footprint {
		if _, occupied := plot.occupied[cell]; occupied {
			return PlaceResult{}, ErrOverlap
		}
	}
	if len(plot.occupied)+len(footprint) > p.cfg.MaxCells {
		return PlaceResult{}, ErrCapacityExceeded
	}

	placed := PlacedBuilding{
		BuildingID: buildingID,
		Kind:       kind,
		Origin:     at,
		Rot:        rot,
		Level:      1,
		Invested:   def.BaseCost,
		Footprint:  cloneCoords(footprint),
	}
	if !exists {
		p.plots[plotID] = plot
	}
	for _, cell := range footprint {
		plot.occupied[cell] = buildingID
	}
	plot.buildings[buildingID] = placed
	if p.index == nil {
		p.index = make(map[string]string)
	}
	p.index[buildingID] = plotID

	return PlaceResult{
		PlotID:     plotID,
		BuildingID: buildingID,
		Kind:       kind,
		Rot:        rot,
		Footprint:  cloneCoords(footprint),
		Level:      1,
		Invested:   def.BaseCost,
	}, nil
}

// Remove tears a building down and reports the refund.
func (p *PlotPlan) Remove(plotID, buildingID string) (Refund, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if plotID == "" {
		return Refund{}, ErrInvalidPlot
	}
	plot, ok := p.plots[plotID]
	if !ok {
		return Refund{}, ErrUnknownPlot
	}
	placed, ok := plot.buildings[buildingID]
	if !ok {
		return Refund{}, ErrUnknownBuilding
	}

	depreciation := placed.Invested * p.cfg.DepreciationPct * placed.Level / 100
	if depreciation < 0 {
		depreciation = 0
	}
	if depreciation > placed.Invested {
		depreciation = placed.Invested
	}
	refund := placed.Invested - depreciation

	for _, cell := range placed.Footprint {
		if occupant, exists := plot.occupied[cell]; exists && occupant == buildingID {
			delete(plot.occupied, cell)
		}
	}
	delete(plot.buildings, buildingID)
	delete(p.index, buildingID)

	return Refund{
		PlotID:       plotID,
		BuildingID:   buildingID,
		Amount:       refund,
		Depreciation: depreciation,
	}, nil
}

// Upgrade raises one building to the given level.
func (p *PlotPlan) Upgrade(buildingID string, toLevel int) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	plotID, ok := p.index[buildingID]
	if !ok {
		return ErrUnknownBuilding
	}
	plot := p.plots[plotID]
	placed := plot.buildings[buildingID]
	if toLevel != placed.Level+1 {
		return ErrInvalidLevel
	}
	def, ok := p.kinds[placed.Kind]
	if !ok {
		return ErrUnknownBuilding
	}
	if toLevel > def.MaxLevel {
		return ErrLevelCap
	}
	if p.cfg.UpgradeCooldown > 0 && !placed.LastUpgrade.IsZero() &&
		time.Since(placed.LastUpgrade) < p.cfg.UpgradeCooldown {
		return ErrCooldown
	}

	placed.Invested += def.UpgradeCost * toLevel
	placed.Level = toLevel
	placed.LastUpgrade = time.Now()
	plot.buildings[buildingID] = placed
	return nil
}

// Adjacency lists the adjacency bonuses of one plot.
func (p *PlotPlan) Adjacency(plotID string) ([]Bonus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if plotID == "" {
		return nil, ErrInvalidPlot
	}
	plot, ok := p.plots[plotID]
	if !ok {
		return nil, ErrUnknownPlot
	}

	type pair struct {
		from string
		to   string
	}
	counts := make(map[pair]int)
	for cell, buildingID := range plot.occupied {
		for _, next := range []Coord{{X: cell.X + 1, Y: cell.Y}, {X: cell.X, Y: cell.Y + 1}} {
			otherID, occupied := plot.occupied[next]
			if !occupied || otherID == buildingID {
				continue
			}
			from, to := buildingID, otherID
			if from > to {
				from, to = to, from
			}
			counts[pair{from: from, to: to}]++
		}
	}

	bonuses := make([]Bonus, 0, len(counts))
	for ids, amount := range counts {
		from := plot.buildings[ids.from]
		to := plot.buildings[ids.to]
		if from.Kind == to.Kind {
			continue
		}
		kindFrom, kindTo := from.Kind, to.Kind
		if kindFrom > kindTo {
			kindFrom, kindTo = kindTo, kindFrom
		}
		bonuses = append(bonuses, Bonus{
			From:   ids.from,
			To:     ids.to,
			Kind:   kindFrom + "&" + kindTo,
			Amount: amount,
		})
	}
	sort.Slice(bonuses, func(i, j int) bool {
		if bonuses[i].From != bonuses[j].From {
			return bonuses[i].From < bonuses[j].From
		}
		return bonuses[i].To < bonuses[j].To
	})
	return bonuses, nil
}

// Capacity reports used and maximum cells of one plot.
func (p *PlotPlan) Capacity(plotID string) (Used, Max int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	plot, ok := p.plots[plotID]
	if !ok {
		return 0, p.cfg.MaxCells
	}
	return len(plot.occupied), p.cfg.MaxCells
}

// Export returns a deep copy of one plot layout.
func (p *PlotPlan) Export(plotID string) (PlotLayout, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if plotID == "" {
		return PlotLayout{}, ErrInvalidPlot
	}
	plot, ok := p.plots[plotID]
	if !ok {
		return PlotLayout{}, ErrUnknownPlot
	}
	return p.exportLocked(plotID, plot), nil
}

// At reports which building occupies one cell.
func (p *PlotPlan) At(plotID string, c Coord) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	plot, ok := p.plots[plotID]
	if !ok {
		return "", false
	}
	buildingID, ok := plot.occupied[c]
	return buildingID, ok
}

// Invested returns the accumulated investment of one building.
func (p *PlotPlan) Invested(buildingID string) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	plotID, ok := p.index[buildingID]
	if !ok {
		return 0
	}
	return p.plots[plotID].buildings[buildingID].Invested
}

// Level returns the current level of one building.
func (p *PlotPlan) Level(buildingID string) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	plotID, ok := p.index[buildingID]
	if !ok {
		return 0
	}
	return p.plots[plotID].buildings[buildingID].Level
}

// Kinds lists the registered building kinds in order.
func (p *PlotPlan) Kinds() []string {
	p.mu.Lock()
	defer p.mu.Unlock()

	kinds := make([]string, 0, len(p.kinds))
	for kind := range p.kinds {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	return kinds
}

// Snapshot exports the whole planner state.
func (p *PlotPlan) Snapshot() (PlanState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	state := PlanState{Plots: make(map[string]PlotLayout, len(p.plots))}
	for plotID, plot := range p.plots {
		state.Plots[plotID] = p.exportLocked(plotID, plot)
	}
	return state, nil
}

// Restore replaces the planner state with a snapshot.
func (p *PlotPlan) Restore(s PlanState) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	newPlots := make(map[string]*plotState, len(s.Plots))
	newIndex := make(map[string]string)

	for plotID, layout := range s.Plots {
		if plotID == "" {
			return ErrInvalidPlot
		}
		width, height := layout.Width, layout.Height
		if width == 0 {
			width = p.cfg.Width
		}
		if height == 0 {
			height = p.cfg.Height
		}
		if width < 0 || height < 0 {
			return ErrInvalidPlot
		}

		plot := &plotState{
			width:     width,
			height:    height,
			buildings: make(map[string]PlacedBuilding, len(layout.Buildings)),
			occupied:  make(map[Coord]string),
		}
		for _, placed := range layout.Buildings {
			if placed.BuildingID == "" {
				return ErrInvalidBuilding
			}
			if placed.Kind == "" {
				return ErrInvalidBuilding
			}
			if _, exists := newIndex[placed.BuildingID]; exists {
				return ErrBuildingExists
			}
			if !validRotation(placed.Rot) {
				return ErrInvalidRotation
			}

			footprint := cloneCoords(placed.Footprint)
			if len(footprint) == 0 {
				if def, ok := p.kinds[placed.Kind]; ok {
					var err error
					footprint, err = footprintAt(def.Size, placed.Origin, placed.Rot, width, height)
					if err != nil {
						return err
					}
				}
			}
			if len(footprint) == 0 {
				return ErrInvalidBuilding
			}

			for _, cell := range footprint {
				if cell.X < 0 || cell.Y < 0 || cell.X >= width || cell.Y >= height {
					return ErrOutOfBounds
				}
				if _, exists := plot.occupied[cell]; exists {
					return ErrOverlap
				}
				plot.occupied[cell] = placed.BuildingID
			}
			if len(plot.occupied) > p.cfg.MaxCells {
				return ErrCapacityExceeded
			}

			placed.Footprint = footprint
			plot.buildings[placed.BuildingID] = placed
			newIndex[placed.BuildingID] = plotID
		}
		newPlots[plotID] = plot
	}

	p.plots = newPlots
	p.index = newIndex
	return nil
}

func (p *PlotPlan) resolveKindLocked(buildingID string) (string, bool) {
	if plotID, exists := p.index[buildingID]; exists {
		return p.plots[plotID].buildings[buildingID].Kind, true
	}
	if _, ok := p.kinds[buildingID]; ok {
		return buildingID, true
	}

	bestKind := ""
	for kind := range p.kinds {
		if kindMentionedInID(buildingID, kind) && len(kind) > len(bestKind) {
			bestKind = kind
		}
	}
	if bestKind != "" {
		return bestKind, true
	}
	if len(p.kinds) == 1 {
		for kind := range p.kinds {
			return kind, true
		}
	}
	return "", false
}

func kindMentionedInID(buildingID, kind string) bool {
	if kind == "" {
		return false
	}
	if buildingID == kind {
		return true
	}

	for start := 0; start <= len(buildingID)-len(kind); {
		offset := strings.Index(buildingID[start:], kind)
		if offset < 0 {
			return false
		}
		index := start + offset
		end := index + len(kind)

		leftBoundary := index == 0 || !isIDWordByte(buildingID[index-1])
		rightBoundary := end == len(buildingID) || !isIDWordByte(buildingID[end])
		if leftBoundary && rightBoundary {
			return true
		}

		if index == 0 && onlyDigits(buildingID[end:]) {
			return true
		}
		if end == len(buildingID) && onlyDigits(buildingID[:index]) {
			return true
		}
		start = index + 1
	}
	return false
}

func isIDWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func onlyDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func validRotation(rot int) bool {
	switch rot {
	case RotationNone, RotationCW, RotationFlip, RotationCCW:
		return true
	default:
		return false
	}
}

func footprintAt(size Size, at Coord, rot, width, height int) ([]Coord, error) {
	if !validRotation(rot) {
		return nil, ErrInvalidRotation
	}
	w, h := size.W, size.H
	if rot == RotationCW || rot == RotationCCW {
		w, h = h, w
	}
	if at.X < 0 || at.Y < 0 || w <= 0 || h <= 0 || width < 0 || height < 0 ||
		w > width || h > height || at.X > width-w || at.Y > height-h {
		return nil, ErrOutOfBounds
	}

	footprint := make([]Coord, 0, w*h)
	for y := at.Y; y < at.Y+h; y++ {
		for x := at.X; x < at.X+w; x++ {
			footprint = append(footprint, Coord{X: x, Y: y})
		}
	}
	return footprint, nil
}

func cloneCoords(coords []Coord) []Coord {
	if coords == nil {
		return nil
	}
	cloned := make([]Coord, len(coords))
	copy(cloned, coords)
	return cloned
}

func (p *PlotPlan) exportLocked(plotID string, plot *plotState) PlotLayout {
	buildings := make([]PlacedBuilding, 0, len(plot.buildings))
	for _, placed := range plot.buildings {
		placed.Footprint = cloneCoords(placed.Footprint)
		buildings = append(buildings, placed)
	}
	sort.Slice(buildings, func(i, j int) bool {
		return buildings[i].BuildingID < buildings[j].BuildingID
	})
	return PlotLayout{
		PlotID:    plotID,
		Width:     plot.width,
		Height:    plot.height,
		Buildings: buildings,
	}
}
