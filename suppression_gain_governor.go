package task

import (
	"errors"
	"math"
	"sync"
)

var (
	ErrBandCount       = errors.New("band count out of range")
	ErrInvalidPreset   = errors.New("invalid preset")
	ErrInvalidFloor    = errors.New("gain floor out of range")
	ErrLengthMismatch  = errors.New("slice length mismatch")
	ErrInvalidProb     = errors.New("speech probability out of range")
	ErrInvalidStep     = errors.New("max step out of range")
	ErrHysteresisOrder = errors.New("hysteresis lower bound must be below upper bound")
	ErrInvalidEnergy   = errors.New("transient energy invalid")
	ErrSnapshotVersion = errors.New("snapshot version mismatch")
)

// Preset selects the base gain floor of the governor.
type Preset int

const (
	PresetLow Preset = iota
	PresetMid
	PresetHigh
)

// GovernorConfig carries the construction parameters of a SuppressionBand.
type GovernorConfig struct {
	BandCount int
	Preset    Preset
}

const (
	snapshotVersion = 1

	minBands      = 8
	maxBands      = 64
	defaultBands  = 16
	minFloorDB    = -60.0
	maxFloorDB    = 0.0
	minStepDB     = 0.1
	maxStepDB     = 24.0
	defaultStepDB = 3.0

	defaultHysteresisLow  = 0.4
	defaultHysteresisHigh = 0.6
)

var presetFloors = map[Preset]float64{
	PresetLow:  -6,
	PresetMid:  -12,
	PresetHigh: -18,
}

// GovernorSnapshot is the portable state of a SuppressionBand.
type GovernorSnapshot struct {
	Version          int
	Frame            uint64
	Preset           Preset
	GainFloor        float64
	Gains            []float32
	MaxStep          float64
	HysteresisLow    float64
	HysteresisHigh   float64
	SpeechActive     []bool
	TransientPending bool
	Bypassed         bool
}

// SuppressionBand applies per-band suppression gains on top of externally
// supplied noise estimates and speech probabilities.
type SuppressionBand struct {
	mu sync.RWMutex

	bandCount        int
	preset           Preset
	gainFloor        float64
	maxStep          float64
	hysteresisLow    float64
	hysteresisHigh   float64
	gains            []float32
	speechActive     []bool
	transientPending bool
	bypassed         bool
	frame            uint64
}

// NewSuppressionBand builds a governor with the given configuration.
func NewSuppressionBand(cfg GovernorConfig) *SuppressionBand {
	bands := cfg.BandCount
	if bands == 0 {
		bands = defaultBands
	}
	if bands < minBands || bands > maxBands {
		bands = defaultBands
	}

	preset := cfg.Preset
	floor, ok := presetFloors[preset]
	if !ok {
		preset = PresetMid
		floor = presetFloors[PresetMid]
	}

	b := &SuppressionBand{
		bandCount:      bands,
		preset:         preset,
		gainFloor:      floor,
		maxStep:        defaultStepDB,
		hysteresisLow:  defaultHysteresisLow,
		hysteresisHigh: defaultHysteresisHigh,
		gains:          make([]float32, bands),
		speechActive:   make([]bool, bands),
	}
	b.resetEnvelopeLocked()
	return b
}

// BandCount reports the number of controlled bands.
func (b *SuppressionBand) BandCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.bandCount
}

// FrameCount reports how many blocks have been processed.
func (b *SuppressionBand) FrameCount() uint64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.frame
}

// CurrentGains returns a copy of the current gain envelope in dB.
func (b *SuppressionBand) CurrentGains() []float32 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return cloneFloats(b.gains)
}

// SetPreset selects the preset and its default gain floor.
func (b *SuppressionBand) SetPreset(p Preset) error {
	floor, ok := presetFloors[p]
	if !ok {
		return ErrInvalidPreset
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.preset = p
	b.gainFloor = floor
	b.resetEnvelopeLocked()
	return nil
}

// SetBandCount resizes the controlled band set.
func (b *SuppressionBand) SetBandCount(n int) error {
	if n < minBands || n > maxBands {
		return ErrBandCount
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bandCount = n
	b.gains = make([]float32, n)
	b.speechActive = make([]bool, n)
	b.resetEnvelopeLocked()
	return nil
}

// SetGainFloor sets the suppression floor in dB.
func (b *SuppressionBand) SetGainFloor(db float64) error {
	if math.IsNaN(db) || db < minFloorDB || db > maxFloorDB {
		return ErrInvalidFloor
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.gainFloor = db
	b.resetEnvelopeLocked()
	return nil
}

// SetMaxStep sets the per-block gain change limit in dB.
func (b *SuppressionBand) SetMaxStep(db float64) error {
	if math.IsNaN(db) || db < minStepDB || db > maxStepDB {
		return ErrInvalidStep
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.maxStep = db
	return nil
}

// SetHysteresis sets the speech presence hysteresis bounds.
func (b *SuppressionBand) SetHysteresis(low, high float64) error {
	if math.IsNaN(low) || math.IsNaN(high) || low >= high {
		return ErrHysteresisOrder
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.hysteresisLow = low
	b.hysteresisHigh = high
	return nil
}

// PushGains consumes one block of noise estimates and speech probabilities
// and returns the gains to apply for that block.
func (b *SuppressionBand) PushGains(noiseDB, speechProb []float32) ([]float32, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(noiseDB) != b.bandCount || len(speechProb) != b.bandCount {
		return nil, ErrLengthMismatch
	}
	for _, prob := range speechProb {
		if math.IsNaN(float64(prob)) || prob < 0 || prob > 1 {
			return nil, ErrInvalidProb
		}
	}

	transient := b.transientPending
	b.transientPending = false
	b.frame++

	if b.bypassed {
		out := make([]float32, b.bandCount)
		for i := range out {
			out[i] = 1.0
		}
		return out, nil
	}

	if transient {
		for i := range b.gains {
			b.gains[i] = 0
			b.speechActive[i] = true
		}
		return cloneFloats(b.gains), nil
	}

	for i, prob := range speechProb {
		target := b.speechTargetLocked(float64(prob), i)
		current := float64(b.gains[i])
		b.gains[i] = float32(stepToward(current, target, b.maxStep))
	}
	return cloneFloats(b.gains), nil
}

// OnTransient reports a transient with the given energy in dB.
func (b *SuppressionBand) OnTransient(energyDB float64) error {
	if math.IsNaN(energyDB) || math.IsInf(energyDB, 0) {
		return ErrInvalidEnergy
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.transientPending = true
	return nil
}

// Bypass enables or disables the suppression bypass.
func (b *SuppressionBand) Bypass(on bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bypassed = on
	return nil
}

// Reset returns the governor to its initial envelope.
func (b *SuppressionBand) Reset() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.frame = 0
	b.transientPending = false
	for i := range b.speechActive {
		b.speechActive[i] = false
	}
	b.resetEnvelopeLocked()
	return nil
}

// Snapshot captures the governor state.
func (b *SuppressionBand) Snapshot() GovernorSnapshot {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return GovernorSnapshot{
		Version:          snapshotVersion,
		Frame:            b.frame,
		Preset:           b.preset,
		GainFloor:        b.gainFloor,
		Gains:            cloneFloats(b.gains),
		MaxStep:          b.maxStep,
		HysteresisLow:    b.hysteresisLow,
		HysteresisHigh:   b.hysteresisHigh,
		SpeechActive:     cloneBools(b.speechActive),
		TransientPending: b.transientPending,
		Bypassed:         b.bypassed,
	}
}

// Restore reinstates a previously captured state.
func (b *SuppressionBand) Restore(s GovernorSnapshot) error {
	if s.Version != snapshotVersion {
		return ErrSnapshotVersion
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	bands := len(s.Gains)
	if bands < minBands || bands > maxBands {
		return ErrBandCount
	}

	active := s.SpeechActive
	if len(active) != bands {
		active = make([]bool, bands)
	}

	b.bandCount = bands
	b.frame = s.Frame
	b.preset = s.Preset
	b.gainFloor = s.GainFloor
	b.maxStep = s.MaxStep
	b.hysteresisLow = s.HysteresisLow
	b.hysteresisHigh = s.HysteresisHigh
	b.gains = cloneFloats(s.Gains)
	b.speechActive = cloneBools(active)
	b.transientPending = s.TransientPending
	b.bypassed = s.Bypassed
	return nil
}

// speechTargetLocked applies the hysteresis rule and reports the dB target for
// one band. Equality with either bound preserves the previous state.
func (b *SuppressionBand) speechTargetLocked(prob float64, band int) float64 {
	switch {
	case prob > b.hysteresisHigh:
		b.speechActive[band] = true
	case prob < b.hysteresisLow:
		b.speechActive[band] = false
	}
	if b.speechActive[band] {
		return 0
	}
	return b.gainFloor
}

func (b *SuppressionBand) resetEnvelopeLocked() {
	for i := range b.gains {
		b.gains[i] = float32(b.gainFloor)
	}
}

func stepToward(current, target, maxStep float64) float64 {
	delta := target - current
	switch {
	case delta > maxStep:
		return current + maxStep
	case delta < -maxStep:
		return current - maxStep
	default:
		return target
	}
}

func cloneFloats(in []float32) []float32 {
	out := make([]float32, len(in))
	copy(out, in)
	return out
}

func cloneBools(in []bool) []bool {
	out := make([]bool, len(in))
	copy(out, in)
	return out
}
