package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrRoomSpec        = errors.New("room spec invalid")
	ErrTapCount        = errors.New("tap count out of range")
	ErrSampleRate      = errors.New("sample rate out of range")
	ErrSendRange       = errors.New("send level out of range")
	ErrInvalidSourceID = errors.New("source id is empty")
	ErrDuplicateSource = errors.New("duplicate source")
	ErrUnknownSource   = errors.New("unknown source")
	ErrNotConfigured   = errors.New("topology not configured")
	ErrBlockMismatch   = errors.New("block length mismatch")
	ErrSnapshotVersion = errors.New("snapshot version mismatch")
)

const (
	// SpeedOfSound is the propagation speed used for tap delay mapping, in m/s.
	SpeedOfSound = 343.0
	// MaxTapDelayMS is the longest delay a single tap may carry.
	MaxTapDelayMS = 200.0
	// MaxTaps is the hard ceiling of the tap network.
	MaxTaps = 64
)

// RoomSpec describes the room geometry and the tap network request.
type RoomSpec struct {
	Width      float64
	Height     float64
	Depth      float64
	Taps       int
	PredelayMS float64
	Absorption float64
}

// TapSnapshot is the portable state of a ReflectionTap network.
type TapSnapshot struct {
	Version int
	Taps    int
	Sources int
}

// ReflectionTap renders an early reflection tap network on top of the dry
// signal, one block at a time.
type ReflectionTap struct {
	room  RoomSpec
	rate  int
	ready bool
}

// NewReflectionTap creates an unconfigured tap network.
func NewReflectionTap() *ReflectionTap { return &ReflectionTap{} }

// SetRoom installs a room description; it takes effect at a block boundary.
func (t *ReflectionTap) SetRoom(spec RoomSpec) error { return errNotImplemented }

// SetSampleRate installs the rendering sample rate.
func (t *ReflectionTap) SetSampleRate(rate int) error { return errNotImplemented }

// AddSource registers a source with its send level.
func (t *ReflectionTap) AddSource(id string, send float64) error { return errNotImplemented }

// RemoveSource drops a previously registered source.
func (t *ReflectionTap) RemoveSource(id string) error { return errNotImplemented }

// Render produces one output block from one input block.
func (t *ReflectionTap) Render(in, out []float32) error { return errNotImplemented }

// TapCount reports how many taps are active in the current topology.
func (t *ReflectionTap) TapCount() int { return 0 }

// SourceCount reports how many sources are registered.
func (t *ReflectionTap) SourceCount() int { return 0 }

// Sources lists the registered source ids in registration order.
func (t *ReflectionTap) Sources() []string { return nil }

// Reset clears delay lines and registered sources.
func (t *ReflectionTap) Reset() error { return errNotImplemented }

// Snapshot captures the network state.
func (t *ReflectionTap) Snapshot() TapSnapshot { return TapSnapshot{} }

// Restore reinstates a previously captured state.
func (t *ReflectionTap) Restore(s TapSnapshot) error { return errNotImplemented }
