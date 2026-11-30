package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrReplay            = errors.New("replay detected")
	ErrInvalidSeq        = errors.New("invalid sequence")
	ErrStaleSequence     = errors.New("stale sequence")
	ErrInvalidWindowSize = errors.New("invalid window size")
	ErrInvalidBytes      = errors.New("invalid byte count")
	ErrSaLifetimeExpired = errors.New("sa lifetime expired")
	ErrInvalidState      = errors.New("invalid window state")
)

// WindowConfig holds replay window and SA lifetime limits.
type WindowConfig struct {
	Size         int
	SoftBytes    int64
	HardBytes    int64
	SoftLifetime time.Duration
	HardLifetime time.Duration
}

// EsnWindow implements the extended sequence number replay window.
type EsnWindow struct {
	cfg WindowConfig
}

// WindowState is the serializable form of an EsnWindow.
type WindowState struct {
	SAID      string
	Size      int
	Highest   uint64
	Bitmap    []uint64
	Bytes     int64
	StartedAt time.Time
	UpdatedAt time.Time
}

// LifetimeState reports the SA lifetime flags.
type LifetimeState struct {
	SAID        string
	Bytes       int64
	SoftExpired bool
	HardExpired bool
	NeedRekey   bool
}

// NewWindow builds an EsnWindow with the supplied configuration.
func NewWindow(cfg WindowConfig) *EsnWindow {
	return &EsnWindow{cfg: cfg}
}

// Check rebuilds and tests one 32-bit wire sequence number.
func (w *EsnWindow) Check(seq uint32, now time.Time) (uint64, error) {
	return 0, errNotImplemented
}

// Advance moves the window to an already reconstructed sequence number.
func (w *EsnWindow) Advance(seq64 uint64) error {
	return errNotImplemented
}

// Snapshot returns a serializable copy of the window state.
func (w *EsnWindow) Snapshot() (WindowState, error) {
	return WindowState{}, errNotImplemented
}

// Restore replaces the window state with a snapshot.
func (w *EsnWindow) Restore(state WindowState) error {
	return errNotImplemented
}

// Lifetime returns the current SA lifetime flags.
func (w *EsnWindow) Lifetime() (LifetimeState, error) {
	return LifetimeState{}, errNotImplemented
}

// AddBytes accounts for bytes processed by the SA.
func (w *EsnWindow) AddBytes(n int) error {
	return errNotImplemented
}

// Reset starts a fresh window for a new SA identifier.
func (w *EsnWindow) Reset(saID string) error {
	return errNotImplemented
}

// SetWindowSize changes the replay window size.
func (w *EsnWindow) SetWindowSize(size int) error {
	return errNotImplemented
}

// Highest reports the highest accepted sequence number.
func (w *EsnWindow) Highest() uint64 {
	return 0
}

// ReplayCount reports how many packets were rejected as replays.
func (w *EsnWindow) ReplayCount() uint64 {
	return 0
}
