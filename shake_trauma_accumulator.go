package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidScale   = errors.New("invalid shake scale")
	ErrInvalidAdvance = errors.New("invalid advance step")
	ErrInvalidState   = errors.New("invalid trauma state")
)

const (
	// MaxShakeTranslation caps the translation offset in world units.
	MaxShakeTranslation = 0.25
	// MaxShakeRotationDeg caps the rotation offset in degrees.
	MaxShakeRotationDeg = 3.0
	// TraumaFloor is the trauma value under which decay snaps to zero.
	TraumaFloor = 1e-4
)

// Vec2 is a two component vector.
type Vec2 struct {
	X float64
	Y float64
}

// Matrix is a 2D affine transform stored row-major as [a b c d tx ty].
type Matrix [6]float64

// ShakeOffset is the camera offset produced by the current trauma value.
type ShakeOffset struct {
	Translation Vec2
	Rotation    float64
}

// ShakeConfig configures trauma decay and noise generation.
type ShakeConfig struct {
	DecayPerSecond float64
	NoiseFrequency float64
	Seed           uint64
}

// TraumaState is the restorable state of a CameraTrauma instance.
type TraumaState struct {
	Trauma           float64
	Elapsed          float64
	Seed             uint64
	TranslationScale float64
	RotationScale    float64
}

// CameraTrauma accumulates trauma and turns it into camera shake offsets.
type CameraTrauma struct {
	mu  sync.Mutex
	cfg ShakeConfig
	st  TraumaState
}

// NewCameraTrauma builds a camera trauma accumulator from cfg.
func NewCameraTrauma(cfg ShakeConfig) *CameraTrauma {
	return &CameraTrauma{
		cfg: cfg,
		st: TraumaState{
			Seed:             cfg.Seed,
			TranslationScale: 1,
			RotationScale:    1,
		},
	}
}

// Add raises the trauma value by amount.
func (c *CameraTrauma) Add(amount float64) {}

// Decay advances trauma decay by dt seconds and returns the new trauma value.
func (c *CameraTrauma) Decay(dt float64) float64 { return 0 }

// Advance moves the accumulated game clock by dt scaled by timeScale.
func (c *CameraTrauma) Advance(dt, timeScale float64) error { return errNotImplemented }

// Offset returns the shake offset at accumulated game time t.
func (c *CameraTrauma) Offset(t float64) ShakeOffset { return ShakeOffset{} }

// SetSeed replaces the noise seed used by Offset.
func (c *CameraTrauma) SetSeed(seed uint64) {}

// Scale sets the translation and rotation amplitude scales.
func (c *CameraTrauma) Scale(translation, rotation float64) error { return errNotImplemented }

// ApplyTo composes the current shake offset onto view.
func (c *CameraTrauma) ApplyTo(view Matrix) Matrix { return Matrix{} }

// Snapshot returns a copy of the current state.
func (c *CameraTrauma) Snapshot() TraumaState { return TraumaState{} }

// Restore replaces the current state with s.
func (c *CameraTrauma) Restore(s TraumaState) error { return errNotImplemented }

// Trauma returns the current trauma value.
func (c *CameraTrauma) Trauma() float64 { return 0 }

// Elapsed returns the accumulated scaled game time.
func (c *CameraTrauma) Elapsed() float64 { return 0 }

// Reset clears trauma and accumulated time.
func (c *CameraTrauma) Reset() {}
