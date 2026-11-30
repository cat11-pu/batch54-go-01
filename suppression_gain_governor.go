package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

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

// GovernorSnapshot is the portable state of a SuppressionBand.
type GovernorSnapshot struct {
	Version   int
	Frame     uint64
	Preset    Preset
	GainFloor float64
	Gains     []float32
}

// SuppressionBand applies per-band suppression gains on top of externally
// supplied noise estimates and speech probabilities.
type SuppressionBand struct {
	cfg GovernorConfig
}

// NewSuppressionBand builds a governor with the given configuration.
func NewSuppressionBand(cfg GovernorConfig) *SuppressionBand {
	return &SuppressionBand{cfg: cfg}
}

// BandCount reports the number of controlled bands.
func (b *SuppressionBand) BandCount() int { return 0 }

// FrameCount reports how many blocks have been processed.
func (b *SuppressionBand) FrameCount() uint64 { return 0 }

// CurrentGains returns a copy of the current linear gain envelope.
func (b *SuppressionBand) CurrentGains() []float32 { return nil }

// SetPreset selects the preset and its default gain floor.
func (b *SuppressionBand) SetPreset(p Preset) error { return errNotImplemented }

// SetBandCount resizes the controlled band set.
func (b *SuppressionBand) SetBandCount(n int) error { return errNotImplemented }

// SetGainFloor sets the suppression floor in dB.
func (b *SuppressionBand) SetGainFloor(db float64) error { return errNotImplemented }

// SetMaxStep sets the per-block gain change limit in dB.
func (b *SuppressionBand) SetMaxStep(db float64) error { return errNotImplemented }

// SetHysteresis sets the speech presence hysteresis bounds.
func (b *SuppressionBand) SetHysteresis(low, high float64) error { return errNotImplemented }

// PushGains consumes one block of noise estimates and speech probabilities
// and returns the gains to apply for that block.
func (b *SuppressionBand) PushGains(noiseDB, speechProb []float32) ([]float32, error) {
	return nil, errNotImplemented
}

// OnTransient reports a transient with the given energy in dB.
func (b *SuppressionBand) OnTransient(energyDB float64) error { return errNotImplemented }

// Bypass enables or disables the suppression bypass.
func (b *SuppressionBand) Bypass(on bool) error { return errNotImplemented }

// Reset returns the governor to its initial envelope.
func (b *SuppressionBand) Reset() error { return errNotImplemented }

// Snapshot captures the governor state.
func (b *SuppressionBand) Snapshot() GovernorSnapshot { return GovernorSnapshot{} }

// Restore reinstates a previously captured state.
func (b *SuppressionBand) Restore(s GovernorSnapshot) error { return errNotImplemented }
