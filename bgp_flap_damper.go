package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrBadKey reports an empty prefix or neighbor.
	ErrBadKey = errors.New("bad prefix or neighbor")
	// ErrBadThreshold reports a suppress and reuse pair that cannot be used.
	ErrBadThreshold = errors.New("bad threshold pair")
)

// DamperConfig tunes penalty accrual, decay, thresholds and retention.
type DamperConfig struct {
	HalfLife          time.Duration
	PenaltyPerFlap    float64
	SuppressThreshold float64
	ReuseThreshold    float64
	MaxSuppress       time.Duration
	MaxEntries        int
}

// DampState is the observable damping state of one prefix and neighbor pair.
type DampState struct {
	Prefix     string
	Neighbor   string
	Penalty    float64
	Suppressed bool
	Since      time.Time
	ReuseAt    time.Time
}

// DamperStats is a point in time summary of the damper.
type DamperStats struct {
	Entries    int
	Suppressed int
	Penalties  int
	Evicted    int
}

// DamperSnapshot is the persisted form of every tracked entry.
type DamperSnapshot struct {
	States []DampState
}

// Damper is a route flap damper keyed by prefix and neighbor.
type Damper struct {
	cfg DamperConfig
}

// NewDamper builds an empty damper with the given limits.
func NewDamper(cfg DamperConfig) *Damper {
	return &Damper{cfg: cfg}
}

// Penalize adds one flap penalty and returns the new penalty.
func (d *Damper) Penalize(prefix string, neighbor string, now time.Time) (float64, error) {
	return 0, errNotImplemented
}

// Decay reports the penalty of one entry after continuous time decay.
func (d *Damper) Decay(prefix string, neighbor string, now time.Time) float64 {
	return 0
}

// State reports the damping state of one entry.
func (d *Damper) State(prefix string, neighbor string, now time.Time) (DampState, error) {
	return DampState{}, errNotImplemented
}

// SetThresholds replaces the suppress and reuse thresholds.
func (d *Damper) SetThresholds(suppress float64, reuse float64) error {
	return errNotImplemented
}

// Reusable reports whether a neighbor may be used again.
func (d *Damper) Reusable(prefix string, neighbor string, now time.Time) bool {
	return false
}

// MaxSuppressUntil reports the latest suppression deadline of a prefix.
func (d *Damper) MaxSuppressUntil(prefix string, now time.Time) time.Time {
	return time.Time{}
}

// Reset drops one entry from the damper.
func (d *Damper) Reset(prefix string, neighbor string) bool {
	return false
}

// Dashboard returns one aggregated state per prefix.
func (d *Damper) Dashboard() []DampState {
	return nil
}

// Stats reports a snapshot of the damper counters.
func (d *Damper) Stats() DamperStats {
	return DamperStats{}
}

// Snapshot exports every tracked entry with its penalty and suppression state.
func (d *Damper) Snapshot() DamperSnapshot {
	return DamperSnapshot{}
}

// Restore imports a previously exported snapshot.
func (d *Damper) Restore(s DamperSnapshot) error {
	return errNotImplemented
}
