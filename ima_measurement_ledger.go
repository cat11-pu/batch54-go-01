package task

import (
	"errors"
	"sync"
	"time"
)

// errNotImplemented marks behaviour that is still to be provided.
var errNotImplemented = errors.New("not implemented")

var (
	ErrBadTemplate = errors.New("measurement template line malformed")
	ErrBadPCR      = errors.New("pcr index out of range")
	ErrBadPath     = errors.New("path must be absolute")
	ErrBadEntry    = errors.New("measurement entry invalid")
	ErrListFull    = errors.New("measurement list full")
	ErrNoBaseline  = errors.New("no appraisal baseline")
)

// MeasurementEntry is one record of the integrity measurement list.
type MeasurementEntry struct {
	PCR      uint32
	Template string
	Digest   []byte
	Path     string
	FileHash []byte
	Seq      uint64
	Time     time.Time
}

// Verdict is the outcome of an appraisal.
type Verdict uint8

const (
	VerdictAllow Verdict = 1
	VerdictDeny  Verdict = 2
)

// PolicyMode selects how appraisal mismatches are treated.
type PolicyMode uint8

const (
	PolicyAppraise     PolicyMode = 1
	PolicyDontAppraise PolicyMode = 2
)

// MeasurementStats reports list counters.
type MeasurementStats struct {
	Total      int
	Extended   int
	Duplicates int
	Denied     int
}

// MeasurementLedger keeps the measurement list, the pcr10 accumulator and the
// appraisal baselines.
type MeasurementLedger struct {
	policy   PolicyMode
	capacity int
	entries  []MeasurementEntry
	pcr10    []byte
	baseline map[string][]byte
	mu       sync.Mutex
}

// NewMeasurementLedger builds a ledger with the given policy and capacity.
func NewMeasurementLedger(policy PolicyMode, capacity int) *MeasurementLedger {
	return &MeasurementLedger{}
}

// ParseTemplate parses one ascii measurement list line.
func (l *MeasurementLedger) ParseTemplate(line []byte) (MeasurementEntry, error) {
	return MeasurementEntry{}, errNotImplemented
}

// Append stores e unless the same (path, digest) pair is already present.
func (l *MeasurementLedger) Append(e MeasurementEntry) (bool, error) {
	return false, errNotImplemented
}

// ExtendPCR10 folds the template hash of e into pcr10.
func (l *MeasurementLedger) ExtendPCR10(e MeasurementEntry) error {
	return errNotImplemented
}

// ReplayPCR10 rebuilds pcr10 from entries without touching live state.
func (l *MeasurementLedger) ReplayPCR10(entries []MeasurementEntry) ([]byte, error) {
	return nil, errNotImplemented
}

// Appraise compares digest against the baseline of path.
func (l *MeasurementLedger) Appraise(path string, digest []byte, euid uint32) (Verdict, error) {
	return VerdictDeny, errNotImplemented
}

// Stats returns the current counters.
func (l *MeasurementLedger) Stats() MeasurementStats {
	return MeasurementStats{}
}

// Since returns a copy of the entries measured at or after at.
func (l *MeasurementLedger) Since(at time.Time) []MeasurementEntry {
	return nil
}

// PCR10 returns a copy of the current pcr10 digest.
func (l *MeasurementLedger) PCR10() []byte {
	return nil
}

// SetBaseline records the expected digest of path.
func (l *MeasurementLedger) SetBaseline(path string, digest []byte) error {
	return errNotImplemented
}

// EntryCount reports how many entries the list holds.
func (l *MeasurementLedger) EntryCount() int {
	return 0
}
