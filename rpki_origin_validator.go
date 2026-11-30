// Package task implements RPKI origin validation over versioned VRP sets
// published by several trust anchors.
package task

import (
	"errors"
	"net/netip"
)

// errNotImplemented marks behaviour that is still missing.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the validator.
var (
	ErrBadPrefix        = errors.New("prefix is not usable")
	ErrBadVRP           = errors.New("vrp is not usable")
	ErrBadAnchor        = errors.New("anchor name is empty")
	ErrBadVersion       = errors.New("version must be positive")
	ErrVersionRegressed = errors.New("version is older than the loaded one")
	ErrPerAnchorFull    = errors.New("anchor vrp limit reached")
	ErrPrefixLimit      = errors.New("global vrp limit reached")
	ErrUnknownAnchor    = errors.New("unknown anchor")
	ErrBadSnapshot      = errors.New("vrp snapshot is not usable")
)

// VerdictStatus is the origin validation outcome for one announcement.
type VerdictStatus string

// Origin validation outcomes.
const (
	VerdictValid    VerdictStatus = "valid"
	VerdictInvalid  VerdictStatus = "invalid"
	VerdictNotFound VerdictStatus = "notfound"
)

// VrpEntry is one validated ROA payload: a prefix, the longest prefix length
// it covers and its origin AS, tagged with the anchor that published it.
type VrpEntry struct {
	Prefix    netip.Prefix
	MaxLength uint8
	OriginAS  uint32
	Anchor    string
}

// ValidatorConfig bounds the VRP set held by one validator.
type ValidatorConfig struct {
	MaxPrefixes  int
	MaxPerAnchor int
}

// Verdict is the outcome of validating one announcement.
type Verdict struct {
	Status  VerdictStatus
	Matched []VrpEntry
	Stale   bool
	Version uint64
}

// AnchorVRPs is one anchor's VRP set at one version.
type AnchorVRPs struct {
	Anchor  string
	Version uint64
	Stale   bool
	VRPs    []VrpEntry
}

// VrpState is a full snapshot of the validator VRP sets.
type VrpState struct {
	Version uint64
	Anchors []AnchorVRPs
}

// ValidatorStats reports the size and the lookup counters of one validator.
type ValidatorStats struct {
	VRPs         int
	Anchors      int
	StaleAnchors int
	Hits         uint64
	Misses       uint64
	Version      uint64
}

// Validator holds the merged VRP sets of all trust anchors.
type Validator struct {
	cfg ValidatorConfig
}

// NewValidator builds an empty validator with the given limits.
func NewValidator(cfg ValidatorConfig) *Validator {
	return &Validator{cfg: cfg}
}

// LoadVRPs replaces the VRP set of one anchor at the given version.
func (v *Validator) LoadVRPs(anchor string, vrps []VrpEntry, version uint64) error {
	return errNotImplemented
}

// Validate judges one announcement against the loaded VRP sets.
func (v *Validator) Validate(prefix netip.Prefix, originAS uint32) (Verdict, error) {
	return Verdict{}, errNotImplemented
}

// LookupCovering lists the VRPs whose prefix covers the given prefix.
func (v *Validator) LookupCovering(prefix netip.Prefix) []VrpEntry {
	return nil
}

// Refresh bumps the version of one anchor after a successful re-fetch.
func (v *Validator) Refresh(anchor string, version uint64) error {
	return errNotImplemented
}

// MarkStale flags one anchor as stale without dropping its VRPs.
func (v *Validator) MarkStale(anchor string) error {
	return errNotImplemented
}

// RemoveAnchor drops one anchor and its VRPs.
func (v *Validator) RemoveAnchor(anchor string) (int, error) {
	return 0, errNotImplemented
}

// Anchors lists the anchors currently loaded, sorted by name.
func (v *Validator) Anchors() []string {
	return nil
}

// Version returns the newest loaded version across all anchors.
func (v *Validator) Version() uint64 {
	return 0
}

// Snapshot copies the current VRP sets for persistence.
func (v *Validator) Snapshot() (VrpState, error) {
	return VrpState{}, errNotImplemented
}

// Restore replaces the current VRP sets with a persisted snapshot.
func (v *Validator) Restore(state VrpState) error {
	return errNotImplemented
}

// Stats returns the current set size and lookup counters.
func (v *Validator) Stats() ValidatorStats {
	return ValidatorStats{}
}
