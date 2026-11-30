package task

import (
	"errors"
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
	return &WaveDirector{cfg: cfg}
}

// RegisterRegion adds a spawn region.
func (d *WaveDirector) RegisterRegion(regionID string, cfg RegionConfig) error {
	return errNotImplemented
}

// Register stores the wave composition of one region.
func (d *WaveDirector) Register(regionID string, plan WavePlan) error { return errNotImplemented }

// Next produces one wave for a region at the given pressure tier.
func (d *WaveDirector) Next(regionID string, pressure int) (WavePlan, error) {
	return WavePlan{}, errNotImplemented
}

// Commit marks one wave as cleared.
func (d *WaveDirector) Commit(regionID, waveID string) error { return errNotImplemented }

// Despawn removes one wave immediately.
func (d *WaveDirector) Despawn(regionID, waveID string) error { return errNotImplemented }

// Elite reports whether the next wave must contain an elite monster.
func (d *WaveDirector) Elite(regionID string, pity int) (bool, error) {
	return false, errNotImplemented
}

// Status reports counters of one region.
func (d *WaveDirector) Status(regionID string) (WaveStatus, error) {
	return WaveStatus{}, errNotImplemented
}

// Alive reports the live monster count of one region.
func (d *WaveDirector) Alive(regionID string) int { return 0 }

// Pending lists the wave ids that are not cleared yet.
func (d *WaveDirector) Pending(regionID string) []string { return nil }

// Snapshot exports the whole director state.
func (d *WaveDirector) Snapshot() (DirectorState, error) { return DirectorState{}, errNotImplemented }

// Restore replaces the director state with a snapshot.
func (d *WaveDirector) Restore(s DirectorState) error { return errNotImplemented }

// Reset clears every wave of one region.
func (d *WaveDirector) Reset(regionID string) error { return errNotImplemented }
