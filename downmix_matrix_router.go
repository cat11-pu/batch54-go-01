package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrUnknownChannel   = errors.New("unknown channel name")
	ErrDuplicateChannel = errors.New("duplicate channel name")
	ErrChannelCount     = errors.New("channel count out of range")
	ErrCoefficientRange = errors.New("coefficient out of range")
	ErrLfeGainRange     = errors.New("lfe gain out of range")
	ErrDialnormRange    = errors.New("dialnorm out of range")
	ErrNotConfigured    = errors.New("layout not configured")
	ErrBlockShape       = errors.New("block shape mismatch")
	ErrSnapshotVersion  = errors.New("snapshot version mismatch")
)

// Layout is an ordered channel list, for example L, R, C, LFE, Ls, Rs.
type Layout struct {
	Channels []string
}

// DownmixSnapshot is the portable state of a DownmixMatrix.
type DownmixSnapshot struct {
	Version      int
	Inputs       []string
	Outputs      []string
	LfeGainDB    float64
	Dialnorm     int
	DialnormSet  bool
	Coefficients map[string]float64
}

// DownmixMatrix routes a multichannel block into a smaller output layout with
// a coefficient matrix, LFE attenuation, surround phase shift and dialnorm
// normalisation.
type DownmixMatrix struct {
	in  []string
	out []string
}

// NewDownmixMatrix creates an unconfigured router.
func NewDownmixMatrix() *DownmixMatrix { return &DownmixMatrix{} }

// ConfigureLayout installs the input and output layouts.
func (m *DownmixMatrix) ConfigureLayout(in, out Layout) error { return errNotImplemented }

// SetCoefficient overrides one entry of the routing matrix.
func (m *DownmixMatrix) SetCoefficient(inCh, outCh string, v float64) error {
	return errNotImplemented
}

// SetLfeGain sets the LFE attenuation in dB.
func (m *DownmixMatrix) SetLfeGain(db float64) error { return errNotImplemented }

// SetDialnorm sets the programme loudness in LKFS.
func (m *DownmixMatrix) SetDialnorm(lkfs int) error { return errNotImplemented }

// ProcessBlock renders one block through the routing matrix.
func (m *DownmixMatrix) ProcessBlock(in, out [][]float32) error { return errNotImplemented }

// LatencySamples reports the output latency introduced by the surround phase shift.
func (m *DownmixMatrix) LatencySamples() int { return 0 }

// RowGains reports the effective coefficient sum of every output row.
func (m *DownmixMatrix) RowGains() []float64 { return nil }

// InputChannels lists the configured input channels.
func (m *DownmixMatrix) InputChannels() []string { return nil }

// OutputChannels lists the configured output channels.
func (m *DownmixMatrix) OutputChannels() []string { return nil }

// Snapshot captures the router state.
func (m *DownmixMatrix) Snapshot() DownmixSnapshot { return DownmixSnapshot{} }

// Restore reinstates a previously captured state.
func (m *DownmixMatrix) Restore(s DownmixSnapshot) error { return errNotImplemented }
