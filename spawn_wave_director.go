package task

import (
	"errors"
	"sort"
	"strconv"
	"sync"
)

// Wave lifecycle states.
const (
	WaveQueued    = "queued"
	WaveActive    = "active"
	WaveCleared   = "cleared"
	WaveDespawned = "despawned"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidRegion   = errors.New("invalid region id")
	ErrRegionExists    = errors.New("region already registered")
	ErrRegionUnknown   = errors.New("unknown region")
	ErrInvalidWave     = errors.New("invalid wave plan")
	ErrPlanExists      = errors.New("wave plan already registered")
	ErrNoPlan          = errors.New("region has no wave plan")
	ErrInvalidPressure = errors.New("invalid pressure tier")
	ErrWaveUnknown     = errors.New("unknown wave")
	ErrOverlapLimit    = errors.New("wave overlap limit reached")
	ErrInvalidPity     = errors.New("invalid pity threshold")
	ErrDensityCap      = errors.New("region density cap exceeded")
	ErrRegionLimit     = errors.New("region limit reached")
)

// MonsterCount is one monster kind and its count in a wave.
type MonsterCount struct {
	Kind  string
	Count int
}

// WavePlan is both the registered composition of a region and one produced wave.
type WavePlan struct {
	WaveID   string
	RegionID string
	Pressure int
	Sequence int
	Monsters []MonsterCount
	Elite    bool
	State    string
}

// WaveStatus summarizes one region.
type WaveStatus struct {
	RegionID  string
	Alive     int
	Active    int
	Queued    int
	Cleared   int
	Total     int
	PityCount int
}

// RegionConfig configures one spawn region.
type RegionConfig struct {
	DensityCap int
	OverlapCap int
}

// DirectorConfig configures a WaveDirector.
type DirectorConfig struct {
	MaxRegions int
}

// RegionState is the exported state of one region.
type RegionState struct {
	RegionID  string
	Config    RegionConfig
	Plan      WavePlan
	HasPlan   bool
	Waves     []WavePlan
	PityCount int
	NextSeq   int
}

// DirectorState is the exported state of a WaveDirector.
type DirectorState struct {
	Regions []RegionState
}

// WaveDirector schedules spawn waves for regions.
type WaveDirector struct {
	mu      sync.Mutex
	cfg     DirectorConfig
	regions map[string]*region
}

type region struct {
	cfg       RegionConfig
	plan      WavePlan
	hasPlan   bool
	waves     []WavePlan
	pityCount int
	nextSeq   int
}

// NewWaveDirector builds an empty director.
func NewWaveDirector(cfg DirectorConfig) *WaveDirector {
	return &WaveDirector{cfg: cfg, regions: make(map[string]*region)}
}

// RegisterRegion adds a spawn region.
func (d *WaveDirector) RegisterRegion(regionID string, cfg RegionConfig) error {
	if regionID == "" {
		return ErrInvalidRegion
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if _, ok := d.regions[regionID]; ok {
		return ErrRegionExists
	}
	if d.cfg.MaxRegions > 0 && len(d.regions) >= d.cfg.MaxRegions {
		return ErrRegionLimit
	}
	if d.regions == nil {
		d.regions = make(map[string]*region)
	}
	d.regions[regionID] = &region{cfg: cfg, nextSeq: 1}
	return nil
}

// Register stores the wave composition of one region.
func (d *WaveDirector) Register(regionID string, plan WavePlan) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return ErrRegionUnknown
	}
	if r.hasPlan {
		return ErrPlanExists
	}
	if !validMonsters(plan.Monsters) {
		return ErrInvalidWave
	}

	r.plan = cloneWavePlan(plan)
	r.hasPlan = true
	return nil
}

// Next produces one wave for a region at the given pressure tier.
func (d *WaveDirector) Next(regionID string, pressure int) (WavePlan, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return WavePlan{}, ErrRegionUnknown
	}
	if !r.hasPlan {
		return WavePlan{}, ErrNoPlan
	}
	if pressure <= 0 {
		return WavePlan{}, ErrInvalidPressure
	}

	promoteQueued(r)

	seq := r.nextSeq
	if seq <= 0 {
		seq = 1
	}
	r.nextSeq = seq + 1

	remaining := r.cfg.DensityCap - aliveLocked(r)
	if remaining < 0 {
		remaining = 0
	}

	state := WaveActive
	if activeCountLocked(r) >= r.cfg.OverlapCap {
		state = WaveQueued
	}

	wave := WavePlan{
		WaveID:   makeWaveID(regionID, seq),
		RegionID: regionID,
		Pressure: pressure,
		Sequence: seq,
		Monsters: scaledMonsters(r.plan.Monsters, pressure, remaining),
		State:    state,
	}
	r.waves = append(r.waves, wave)
	r.pityCount++

	return cloneWavePlan(wave), nil
}

// Commit marks one wave as cleared.
func (d *WaveDirector) Commit(regionID, waveID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return ErrRegionUnknown
	}

	idx := waveIndex(r, waveID)
	if idx < 0 {
		return ErrWaveUnknown
	}

	switch r.waves[idx].State {
	case WaveCleared, WaveDespawned:
		return nil
	}
	r.waves[idx].State = WaveCleared
	promoteQueued(r)
	return nil
}

// Despawn removes one wave immediately.
func (d *WaveDirector) Despawn(regionID, waveID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return ErrRegionUnknown
	}

	idx := waveIndex(r, waveID)
	if idx < 0 {
		return ErrWaveUnknown
	}
	if r.waves[idx].State == WaveDespawned {
		return nil
	}

	r.waves[idx].State = WaveDespawned
	promoteQueued(r)
	return nil
}

// Elite reports whether the next wave must contain an elite monster.
func (d *WaveDirector) Elite(regionID string, pity int) (bool, error) {
	if pity <= 0 {
		return false, ErrInvalidPity
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return false, ErrRegionUnknown
	}
	if r.pityCount < pity {
		return false, nil
	}
	r.pityCount = 0
	return true, nil
}

// Status reports counters of one region.
func (d *WaveDirector) Status(regionID string) (WaveStatus, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return WaveStatus{}, ErrRegionUnknown
	}

	status := WaveStatus{
		RegionID:  regionID,
		Alive:     aliveLocked(r),
		Cleared:   0,
		Total:     len(r.waves),
		PityCount: r.pityCount,
	}
	for _, wave := range r.waves {
		switch wave.State {
		case WaveActive:
			status.Active++
		case WaveQueued:
			status.Queued++
		case WaveCleared:
			status.Cleared++
		}
	}
	return status, nil
}

// Alive reports the live monster count of one region.
func (d *WaveDirector) Alive(regionID string) int {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return 0
	}
	return aliveLocked(r)
}

// Pending lists the wave ids that are not cleared yet.
func (d *WaveDirector) Pending(regionID string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return nil
	}

	var pending []string
	for _, wave := range r.waves {
		if wave.State == WaveActive || wave.State == WaveQueued {
			pending = append(pending, wave.WaveID)
		}
	}
	return pending
}

// Snapshot exports the whole director state.
func (d *WaveDirector) Snapshot() (DirectorState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	regionIDs := make([]string, 0, len(d.regions))
	for regionID := range d.regions {
		regionIDs = append(regionIDs, regionID)
	}
	sort.Strings(regionIDs)

	state := DirectorState{Regions: make([]RegionState, 0, len(regionIDs))}
	for _, regionID := range regionIDs {
		r := d.regions[regionID]
		regionState := RegionState{
			RegionID:  regionID,
			Config:    r.cfg,
			HasPlan:   r.hasPlan,
			PityCount: r.pityCount,
			NextSeq:   r.nextSeq,
		}
		if r.hasPlan {
			regionState.Plan = cloneWavePlan(r.plan)
		}
		regionState.Waves = cloneWavePlans(r.waves)
		state.Regions = append(state.Regions, regionState)
	}
	return state, nil
}

// Restore replaces the director state with a snapshot.
func (d *WaveDirector) Restore(s DirectorState) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	regions := make(map[string]*region, len(s.Regions))
	for _, regionState := range s.Regions {
		if regionState.RegionID == "" {
			return ErrInvalidRegion
		}
		if _, ok := regions[regionState.RegionID]; ok {
			return ErrRegionExists
		}
		if regionState.HasPlan && !validMonsters(regionState.Plan.Monsters) {
			return ErrInvalidWave
		}

		r := &region{
			cfg:       regionState.Config,
			hasPlan:   regionState.HasPlan,
			waves:     cloneWavePlans(regionState.Waves),
			pityCount: regionState.PityCount,
			nextSeq:   regionState.NextSeq,
		}
		if regionState.HasPlan {
			r.plan = cloneWavePlan(regionState.Plan)
		}

		maxSeq := 0
		for _, wave := range r.waves {
			if wave.Sequence > maxSeq {
				maxSeq = wave.Sequence
			}
		}
		if r.nextSeq <= maxSeq {
			r.nextSeq = maxSeq + 1
		}
		if r.nextSeq <= 0 {
			r.nextSeq = 1
		}
		regions[regionState.RegionID] = r
	}

	d.regions = regions
	return nil
}

// Reset clears every wave of one region.
func (d *WaveDirector) Reset(regionID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	r, ok := d.regions[regionID]
	if !ok {
		return ErrRegionUnknown
	}
	r.waves = nil
	r.pityCount = 0
	return nil
}

func validMonsters(monsters []MonsterCount) bool {
	if len(monsters) == 0 {
		return false
	}
	for _, monster := range monsters {
		if monster.Kind == "" || monster.Count <= 0 {
			return false
		}
	}
	return true
}

func cloneWavePlan(plan WavePlan) WavePlan {
	plan.Monsters = cloneMonsters(plan.Monsters)
	return plan
}

func cloneWavePlans(waves []WavePlan) []WavePlan {
	if waves == nil {
		return nil
	}
	cloned := make([]WavePlan, len(waves))
	for i, wave := range waves {
		cloned[i] = cloneWavePlan(wave)
	}
	return cloned
}

func cloneMonsters(monsters []MonsterCount) []MonsterCount {
	if monsters == nil {
		return nil
	}
	cloned := make([]MonsterCount, len(monsters))
	copy(cloned, monsters)
	return cloned
}

func makeWaveID(regionID string, sequence int) string {
	return regionID + ":" + strconv.Itoa(sequence)
}

func waveIndex(r *region, waveID string) int {
	for i := range r.waves {
		if r.waves[i].WaveID == waveID {
			return i
		}
	}
	return -1
}

func scaledMonsters(monsters []MonsterCount, pressure, remaining int) []MonsterCount {
	if remaining <= 0 || len(monsters) == 0 {
		return nil
	}

	sorted := cloneMonsters(monsters)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Kind < sorted[j].Kind
	})

	scaled := make([]MonsterCount, 0, len(sorted))
	for _, monster := range sorted {
		if remaining <= 0 {
			break
		}
		if monster.Count <= 0 {
			continue
		}

		count := remaining
		if monster.Count <= remaining/pressure {
			count = monster.Count * pressure
			if count > remaining {
				count = remaining
			}
		}
		if count <= 0 {
			continue
		}
		scaled = append(scaled, MonsterCount{Kind: monster.Kind, Count: count})
		remaining -= count
	}
	return scaled
}

func truncateMonsters(monsters []MonsterCount, remaining int) []MonsterCount {
	if remaining <= 0 || len(monsters) == 0 {
		return nil
	}

	sorted := cloneMonsters(monsters)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Kind < sorted[j].Kind
	})

	truncated := make([]MonsterCount, 0, len(sorted))
	for _, monster := range sorted {
		if remaining <= 0 {
			break
		}
		if monster.Count <= 0 {
			continue
		}

		count := monster.Count
		if count > remaining {
			count = remaining
		}
		truncated = append(truncated, MonsterCount{Kind: monster.Kind, Count: count})
		remaining -= count
	}
	return truncated
}

func promoteQueued(r *region) {
	for activeCountLocked(r) < r.cfg.OverlapCap {
		queued := -1
		for i := range r.waves {
			if r.waves[i].State == WaveQueued {
				queued = i
				break
			}
		}
		if queued < 0 {
			return
		}

		remaining := r.cfg.DensityCap - aliveLocked(r)
		if remaining < 0 {
			remaining = 0
		}
		r.waves[queued].Monsters = truncateMonsters(r.waves[queued].Monsters, remaining)
		r.waves[queued].State = WaveActive
	}
}

func activeCountLocked(r *region) int {
	active := 0
	for _, wave := range r.waves {
		if wave.State == WaveActive {
			active++
		}
	}
	return active
}

func aliveLocked(r *region) int {
	maxInt := int(^uint(0) >> 1)
	alive := 0
	for _, wave := range r.waves {
		if wave.State != WaveActive {
			continue
		}
		for _, monster := range wave.Monsters {
			if monster.Count <= 0 {
				continue
			}
			if alive > maxInt-monster.Count {
				return maxInt
			}
			alive += monster.Count
		}
	}
	return alive
}
