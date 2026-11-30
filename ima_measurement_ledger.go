package task

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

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
	seen     map[string]struct{}
	seq      uint64
	stats    MeasurementStats
	mu       sync.Mutex
}

const (
	defaultCapacity = 4096
	digestSize      = 32
	maxPCR          = 23
)

// NewMeasurementLedger builds a ledger with the given policy and capacity.
func NewMeasurementLedger(policy PolicyMode, capacity int) *MeasurementLedger {
	if capacity <= 0 {
		capacity = defaultCapacity
	}
	return &MeasurementLedger{
		policy:   policy,
		capacity: capacity,
		pcr10:    make([]byte, digestSize),
		baseline: make(map[string][]byte),
		seen:     make(map[string]struct{}),
	}
}

// ParseTemplate parses one ascii measurement list line.
func (l *MeasurementLedger) ParseTemplate(line []byte) (MeasurementEntry, error) {
	fields := strings.Fields(string(line))
	if len(fields) != 3 {
		return MeasurementEntry{}, ErrBadTemplate
	}
	if len(fields[1]) != digestSize*2 {
		return MeasurementEntry{}, ErrBadTemplate
	}
	digest, err := hex.DecodeString(fields[1])
	if err != nil {
		return MeasurementEntry{}, ErrBadTemplate
	}
	pcr, err := strconv.ParseUint(fields[0], 10, 32)
	if err != nil || pcr > maxPCR {
		return MeasurementEntry{}, ErrBadPCR
	}
	if !strings.HasPrefix(fields[2], "/") {
		return MeasurementEntry{}, ErrBadPath
	}
	return MeasurementEntry{
		PCR:      uint32(pcr),
		Template: "sha256",
		Digest:   digest,
		Path:     fields[2],
	}, nil
}

// Append stores e unless the same (path, digest) pair is already present.
func (l *MeasurementLedger) Append(e MeasurementEntry) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(e.Digest) != digestSize {
		return false, ErrBadEntry
	}
	key := e.Path + "\x00" + string(e.Digest)
	if _, dup := l.seen[key]; dup {
		l.stats.Duplicates++
		return false, nil
	}
	if len(l.entries) >= l.capacity {
		return false, ErrListFull
	}

	l.seq++
	e.Seq = l.seq
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	e.Digest = append([]byte(nil), e.Digest...)
	if e.FileHash != nil {
		e.FileHash = append([]byte(nil), e.FileHash...)
	}
	l.extendLocked(e.Digest)
	l.entries = append(l.entries, e)
	l.seen[key] = struct{}{}
	l.stats.Total++
	return true, nil
}

// ExtendPCR10 folds the template hash of e into pcr10.
func (l *MeasurementLedger) ExtendPCR10(e MeasurementEntry) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(e.Digest) != digestSize {
		return ErrBadEntry
	}
	l.extendLocked(e.Digest)
	return nil
}

// extendLocked folds digest into pcr10; caller must hold l.mu.
func (l *MeasurementLedger) extendLocked(digest []byte) {
	buf := make([]byte, 0, len(l.pcr10)+len(digest))
	buf = append(buf, l.pcr10...)
	buf = append(buf, digest...)
	sum := sha256.Sum256(buf)
	l.pcr10 = sum[:]
	l.stats.Extended++
}

// ReplayPCR10 rebuilds pcr10 from entries without touching live state.
func (l *MeasurementLedger) ReplayPCR10(entries []MeasurementEntry) ([]byte, error) {
	acc := make([]byte, digestSize)
	for _, e := range entries {
		if len(e.Digest) != digestSize {
			return nil, ErrBadEntry
		}
		buf := make([]byte, 0, len(acc)+len(e.Digest))
		buf = append(buf, acc...)
		buf = append(buf, e.Digest...)
		sum := sha256.Sum256(buf)
		acc = sum[:]
	}
	return acc, nil
}

// Appraise compares digest against the baseline of path.
func (l *MeasurementLedger) Appraise(path string, digest []byte, euid uint32) (Verdict, error) {
	if !strings.HasPrefix(path, "/") {
		return VerdictDeny, ErrBadPath
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.policy == PolicyDontAppraise {
		return VerdictAllow, nil
	}
	want, ok := l.baseline[path]
	if !ok {
		return VerdictDeny, ErrNoBaseline
	}
	if !bytes.Equal(want, digest) {
		l.stats.Denied++
		return VerdictDeny, nil
	}
	return VerdictAllow, nil
}

// Stats returns the current counters.
func (l *MeasurementLedger) Stats() MeasurementStats {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stats
}

// Since returns a copy of the entries measured at or after at.
func (l *MeasurementLedger) Since(at time.Time) []MeasurementEntry {
	l.mu.Lock()
	defer l.mu.Unlock()

	var out []MeasurementEntry
	for _, e := range l.entries {
		if e.Time.Before(at) {
			continue
		}
		dup := e
		dup.Digest = append([]byte(nil), e.Digest...)
		if e.FileHash != nil {
			dup.FileHash = append([]byte(nil), e.FileHash...)
		}
		out = append(out, dup)
	}
	return out
}

// PCR10 returns a copy of the current pcr10 digest.
func (l *MeasurementLedger) PCR10() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.pcr10...)
}

// SetBaseline records the expected digest of path.
func (l *MeasurementLedger) SetBaseline(path string, digest []byte) error {
	if !strings.HasPrefix(path, "/") {
		return ErrBadPath
	}
	if len(digest) != digestSize {
		return ErrBadEntry
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.baseline[path] = append([]byte(nil), digest...)
	return nil
}

// EntryCount reports how many entries the list holds.
func (l *MeasurementLedger) EntryCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}
