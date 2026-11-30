package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrBadConfig reports discipline parameters that cannot be used.
	ErrBadConfig = errors.New("bad discipline config")
	// ErrBadSample reports a sample with a negative network delay.
	ErrBadSample = errors.New("bad sample")
	// ErrPanic reports an offset beyond the panic threshold.
	ErrPanic = errors.New("offset beyond panic threshold")
	// ErrBadRate reports a slew rate that cannot be applied.
	ErrBadRate = errors.New("bad slew rate")
	// ErrHoldover reports a transition into a holdover already in progress.
	ErrHoldover = errors.New("already in holdover")
	// ErrNotHoldover reports an exit attempt while not in holdover.
	ErrNotHoldover = errors.New("not in holdover")
)

// DisciplineConfig tunes thresholds, slew limits and holdover drift.
type DisciplineConfig struct {
	PanicThreshold   time.Duration
	StepThreshold    time.Duration
	MaxSlewPPM       float64
	HoldoverDriftPPM float64
	SlewWindow       time.Duration
}

// Action is the correction chosen for one sample.
type Action int

const (
	// ActionNone means the sample was ignored.
	ActionNone Action = iota
	// ActionStep means the clock jumped to the corrected time.
	ActionStep
	// ActionSlew means the clock is corrected gradually.
	ActionSlew
	// ActionHoldover means the clock is running without a reference.
	ActionHoldover
)

// ClockSnapshot is the persisted form of the disciplined clock.
type ClockSnapshot struct {
	Base      time.Time
	Offset    time.Duration
	RatePPM   float64
	SlewUntil time.Time
	Holdover  bool
	DriftPPM  float64
}

// ClockStep is a local clock disciplined by NTP samples.
type ClockStep struct {
	cfg DisciplineConfig
}

// NewDiscipline builds a clock with the given discipline parameters.
func NewDiscipline(cfg DisciplineConfig) *ClockStep {
	return &ClockStep{cfg: cfg}
}

// Validate checks that the configured thresholds and limits are usable.
func (c *ClockStep) Validate() error {
	return errNotImplemented
}

// Sample decides between step, slew and panic for one measured offset.
func (c *ClockStep) Sample(offset, delay time.Duration, now time.Time) (Action, error) {
	return ActionNone, errNotImplemented
}

// Step moves the clock to an absolute target time.
func (c *ClockStep) Step(target time.Time) error {
	return errNotImplemented
}

// Slew applies a rate limited correction until the given deadline.
func (c *ClockStep) Slew(rate float64, until time.Time) error {
	return errNotImplemented
}

// SlewRate reports the correction rate currently applied in parts per million.
func (c *ClockStep) SlewRate() float64 {
	return 0
}

// Now reports the disciplined wall clock time.
func (c *ClockStep) Now() time.Time {
	return time.Time{}
}

// Drift reports the holdover drift in parts per million.
func (c *ClockStep) Drift() float64 {
	return 0
}

// InHoldover reports whether the clock is free running without a reference.
func (c *ClockStep) InHoldover() bool {
	return false
}

// EnterHoldover switches the clock into free running mode.
func (c *ClockStep) EnterHoldover(now time.Time) error {
	return errNotImplemented
}

// ExitHoldover ends free running mode if the measured offset is acceptable.
func (c *ClockStep) ExitHoldover(offset time.Duration) error {
	return errNotImplemented
}

// Snapshot exports the clock base, correction state and holdover state.
func (c *ClockStep) Snapshot() ClockSnapshot {
	return ClockSnapshot{}
}

// Restore imports a previously exported snapshot.
func (c *ClockStep) Restore(s ClockSnapshot) error {
	return errNotImplemented
}
