package task

import (
	"errors"
	"math"
	"sync"
)

var (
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
	mu             sync.Mutex
	cfg            ShakeConfig
	st             TraumaState
	lastSampleTime float64
	hasLastSample  bool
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
func (c *CameraTrauma) Add(amount float64) {
	if math.IsNaN(amount) || amount <= 0 {
		return
	}

	c.mu.Lock()
	c.st.Trauma += amount
	if c.st.Trauma > 1 {
		c.st.Trauma = 1
	}
	c.mu.Unlock()
}

// Decay advances trauma decay by dt seconds and returns the new trauma value.
func (c *CameraTrauma) Decay(dt float64) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !(dt > 0) {
		return c.st.Trauma
	}

	factor := math.Exp(-c.cfg.DecayPerSecond * dt)
	if math.IsNaN(factor) {
		return c.st.Trauma
	}

	next := c.st.Trauma * factor
	if math.IsNaN(next) {
		return c.st.Trauma
	}
	if next < TraumaFloor {
		next = 0
	} else if next > 1 {
		next = 1
	}
	c.st.Trauma = next
	return next
}

// Advance moves the accumulated game clock by dt scaled by timeScale.
func (c *CameraTrauma) Advance(dt, timeScale float64) error {
	if !(dt > 0) || !(timeScale > 0) ||
		math.IsInf(dt, 0) || math.IsInf(timeScale, 0) {
		return ErrInvalidAdvance
	}

	delta := dt * timeScale
	if math.IsNaN(delta) || math.IsInf(delta, 0) {
		return ErrInvalidAdvance
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	next := c.st.Elapsed + delta
	if math.IsInf(next, 0) {
		return ErrInvalidAdvance
	}
	c.st.Elapsed = next
	return nil
}

// Offset returns the shake offset at accumulated game time t.
func (c *CameraTrauma) Offset(t float64) ShakeOffset {
	c.mu.Lock()
	st := c.st
	frequency := c.cfg.NoiseFrequency
	if !math.IsNaN(t) && !math.IsInf(t, 0) {
		c.lastSampleTime = t
		c.hasLastSample = true
	}
	c.mu.Unlock()

	return shakeOffsetAt(st, frequency, t)
}

// SetSeed replaces the noise seed used by Offset.
func (c *CameraTrauma) SetSeed(seed uint64) {
	c.mu.Lock()
	c.st.Seed = seed
	c.mu.Unlock()
}

// Scale sets the translation and rotation amplitude scales.
func (c *CameraTrauma) Scale(translation, rotation float64) error {
	if !validUnitScale(translation) || !validUnitScale(rotation) {
		return ErrInvalidScale
	}

	c.mu.Lock()
	c.st.TranslationScale = translation
	c.st.RotationScale = rotation
	c.mu.Unlock()
	return nil
}

// ApplyTo composes the current shake offset onto view.
func (c *CameraTrauma) ApplyTo(view Matrix) Matrix {
	c.mu.Lock()
	st := c.st
	frequency := c.cfg.NoiseFrequency
	t := st.Elapsed
	if t == 0 && c.hasLastSample {
		t = c.lastSampleTime
	}
	c.mu.Unlock()

	off := shakeOffsetAt(st, frequency, t)
	if off == (ShakeOffset{}) {
		return view
	}

	rad := off.Rotation * math.Pi / 180
	co, si := math.Cos(rad), math.Sin(rad)
	tx, ty := off.Translation.X, off.Translation.Y

	return Matrix{
		co*view[0] - si*view[1],
		si*view[0] + co*view[1],
		co*view[2] - si*view[3],
		si*view[2] + co*view[3],
		co*view[4] - si*view[5] + tx,
		si*view[4] + co*view[5] + ty,
	}
}

// Snapshot returns a copy of the current state.
func (c *CameraTrauma) Snapshot() TraumaState {
	c.mu.Lock()
	st := c.st
	c.mu.Unlock()
	return st
}

// Restore replaces the current state with s.
func (c *CameraTrauma) Restore(s TraumaState) error {
	if math.IsNaN(s.Trauma) || s.Trauma < 0 || s.Trauma > 1 ||
		math.IsNaN(s.Elapsed) || math.IsInf(s.Elapsed, 0) || s.Elapsed < 0 ||
		!validUnitScale(s.TranslationScale) ||
		!validUnitScale(s.RotationScale) {
		return ErrInvalidState
	}

	c.mu.Lock()
	c.st = s
	c.cfg.Seed = s.Seed
	c.lastSampleTime = 0
	c.hasLastSample = false
	c.mu.Unlock()
	return nil
}

// Trauma returns the current trauma value.
func (c *CameraTrauma) Trauma() float64 {
	c.mu.Lock()
	trauma := c.st.Trauma
	c.mu.Unlock()
	return trauma
}

// Elapsed returns the accumulated scaled game time.
func (c *CameraTrauma) Elapsed() float64 {
	c.mu.Lock()
	elapsed := c.st.Elapsed
	c.mu.Unlock()
	return elapsed
}

// Reset clears trauma and accumulated time.
func (c *CameraTrauma) Reset() {
	c.mu.Lock()
	c.st.Trauma = 0
	c.st.Elapsed = 0
	c.lastSampleTime = 0
	c.hasLastSample = false
	c.mu.Unlock()
}

func validUnitScale(v float64) bool {
	return !math.IsNaN(v) && v >= 0 && v <= 1
}

func shakeOffsetAt(st TraumaState, frequency, t float64) ShakeOffset {
	if st.Trauma == 0 {
		return ShakeOffset{}
	}
	if math.IsNaN(t) || math.IsInf(t, 0) ||
		math.IsNaN(frequency) || math.IsInf(frequency, 0) {
		return ShakeOffset{}
	}

	trauma := st.Trauma
	if trauma > 1 {
		trauma = 1
	}

	translationAmplitude := MaxShakeTranslation * trauma * st.TranslationScale / math.Sqrt2
	rotationAmplitude := MaxShakeRotationDeg * trauma * st.RotationScale

	return ShakeOffset{
		Translation: Vec2{
			X: valueNoise(st.Seed, t*frequency, 1) * translationAmplitude,
			Y: valueNoise(st.Seed, t*frequency, 2) * translationAmplitude,
		},
		Rotation: valueNoise(st.Seed, t*frequency, 3) * rotationAmplitude,
	}
}

func valueNoise(seed uint64, x float64, channel uint64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}

	cell := math.Floor(x)
	frac := x - cell
	a := latticeValue(seed, cell, channel)
	b := latticeValue(seed, cell+1, channel)
	smooth := frac * frac * (3 - 2*frac)
	return a + (b-a)*smooth
}

func latticeValue(seed uint64, cell float64, channel uint64) float64 {
	mixed := seed ^ (channel+1)*0x9e3779b97f4a7c15
	mixed ^= math.Float64bits(cell)
	h := mix64(mixed)
	return float64(h>>11)*(2.0/9007199254740992.0) - 1
}

func mix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}
