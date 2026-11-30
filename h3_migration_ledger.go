package task

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidInput  = errors.New("invalid input")
	ErrDuplicate     = errors.New("duplicate request")
	ErrLimitExceeded = errors.New("limit exceeded")
	ErrWouldBlock    = errors.New("amplification limited")
	ErrUnknownHandle = errors.New("unknown handle")
	ErrNotFound      = errors.New("not found")
	ErrCompleted     = errors.New("request completed")
)

// PathID identifies a network path of one migrated connection.
type PathID string

// Handle is the opaque identifier of one in-flight request.
type Handle string

// ResumeState reports the lifecycle state of a request handle.
type ResumeState int

const (
	ResumeUnknown ResumeState = iota
	ResumePending
	ResumeRunning
	ResumeCompleted
)

// LedgerConfig bounds the ledger resources.
type LedgerConfig struct {
	MaxInFlight         int
	MaxHandles          int
	MaxPathPending      int
	MaxCachedPrefix     int
	AmplificationFactor int
	HandleTTL           time.Duration
}

// LedgerStats is a point-in-time view of the ledger.
type LedgerStats struct {
	InFlight  int
	Pending   int
	Completed int
	Paths     int
}

type requestRecord struct {
	handle      Handle
	path        PathID
	streamID    uint64
	reqID       string
	state       ResumeState
	cached      []byte
	lastActive  time.Time
	ampEnforced bool
}

type pathRecord struct {
	received  int64
	sent      int64
	validated bool
}

type resumeKey struct {
	streamID uint64
	reqID    string
}

// Ledger tracks in-flight requests across connection migration.
type Ledger struct {
	mu sync.Mutex

	cfg LedgerConfig

	handles    map[Handle]*requestRecord
	byReqID    map[string]Handle
	byResume   map[resumeKey]Handle
	paths      map[PathID]*pathRecord
	inFlight   int
	nextHandle uint64
}

type snapshotLedger struct {
	Version    int              `json:"version"`
	NextHandle uint64           `json:"next_handle"`
	Handles    []snapshotHandle `json:"handles,omitempty"`
	Paths      []snapshotPath   `json:"paths,omitempty"`
}

type snapshotHandle struct {
	Handle      Handle      `json:"handle"`
	Path        PathID      `json:"path"`
	StreamID    uint64      `json:"stream_id"`
	ReqID       string      `json:"req_id"`
	State       ResumeState `json:"state"`
	Cached      []byte      `json:"cached,omitempty"`
	LastActive  time.Time   `json:"last_active"`
	AmpEnforced bool        `json:"amp_enforced,omitempty"`
}

type snapshotPath struct {
	Path      PathID `json:"path"`
	Received  int64  `json:"received"`
	Sent      int64  `json:"sent"`
	Validated bool   `json:"validated,omitempty"`
}

// NewLedger builds an empty ledger with the given bounds.
func NewLedger(cfg LedgerConfig) *Ledger {
	if cfg.AmplificationFactor <= 0 {
		cfg.AmplificationFactor = 3
	}
	return &Ledger{
		cfg:        cfg,
		handles:    make(map[Handle]*requestRecord),
		byReqID:    make(map[string]Handle),
		byResume:   make(map[resumeKey]Handle),
		paths:      make(map[PathID]*pathRecord),
		nextHandle: 1,
	}
}

// BeginRequest registers an in-flight request on the given path.
func (l *Ledger) BeginRequest(path PathID, streamID uint64, reqID string) (Handle, error) {
	if path == "" || streamID == 0 || reqID == "" {
		return "", ErrInvalidInput
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if _, ok := l.byReqID[reqID]; ok {
		return "", ErrDuplicate
	}
	if l.cfg.MaxInFlight <= 0 || l.inFlight >= l.cfg.MaxInFlight {
		return "", ErrLimitExceeded
	}
	if l.cfg.MaxHandles <= 0 || len(l.handles) >= l.cfg.MaxHandles {
		return "", ErrLimitExceeded
	}

	handle := Handle("h-" + strconv.FormatUint(l.nextHandle, 10))
	l.nextHandle++
	record := &requestRecord{
		handle:     handle,
		path:       path,
		streamID:   streamID,
		reqID:      reqID,
		state:      ResumePending,
		lastActive: time.Now(),
	}
	l.ensurePathLocked(path)
	l.handles[handle] = record
	l.byReqID[reqID] = handle
	l.byResume[resumeKey{streamID: streamID, reqID: reqID}] = handle
	l.inFlight++
	return handle, nil
}

// BindPath rebinds an existing handle to a new path.
func (l *Ledger) BindPath(h Handle, newPath PathID, validated bool, now time.Time) error {
	if newPath == "" {
		return ErrInvalidInput
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.handles[h]
	if !ok {
		return ErrUnknownHandle
	}
	if record.state == ResumeCompleted {
		return ErrCompleted
	}

	path := l.ensurePathLocked(newPath)
	if validated {
		path.validated = true
	}
	record.path = newPath
	record.ampEnforced = !path.validated
	record.lastActive = now
	return nil
}

// NoteResponse records bytes already written for a request.
func (l *Ledger) NoteResponse(h Handle, n int) error {
	if n <= 0 {
		return ErrInvalidInput
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.handles[h]
	if !ok {
		return ErrUnknownHandle
	}
	if record.state == ResumeCompleted {
		return ErrCompleted
	}

	path := l.ensurePathLocked(record.path)
	if record.ampEnforced && !path.validated {
		if int64(n) > l.amplificationAllowanceLocked(record.path) {
			return ErrWouldBlock
		}
	}

	path.sent = saturatingAddInt64(path.sent, int64(n))
	cacheLimit := maxInt(l.cfg.MaxCachedPrefix, 0)
	if room := cacheLimit - len(record.cached); room > 0 {
		add := n
		if add > room {
			add = room
		}
		record.cached = append(record.cached, make([]byte, add)...)
	}
	record.lastActive = time.Now()
	return nil
}

// Complete marks a request as finished.
func (l *Ledger) Complete(h Handle) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.handles[h]
	if !ok {
		return ErrUnknownHandle
	}
	if record.state == ResumeCompleted {
		return nil
	}

	record.state = ResumeCompleted
	record.lastActive = time.Now()
	l.inFlight--
	return nil
}

// Resume looks a request up by stream and request identifier.
func (l *Ledger) Resume(streamID uint64, reqID string) (Handle, ResumeState, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	handle, ok := l.byResume[resumeKey{streamID: streamID, reqID: reqID}]
	if !ok {
		return "", ResumeUnknown, ErrNotFound
	}
	record, ok := l.handles[handle]
	if !ok {
		return "", ResumeUnknown, ErrNotFound
	}
	record.lastActive = time.Now()
	return handle, record.state, nil
}

// AmplificationAllowance reports the remaining bytes a path may send.
func (l *Ledger) AmplificationAllowance(path PathID) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	allowance := l.amplificationAllowanceLocked(path)
	if allowance > int64(maxIntValue()) {
		return maxIntValue()
	}
	return int(allowance)
}

// NotePathReceived records bytes received on a path.
func (l *Ledger) NotePathReceived(path PathID, n int) error {
	if path == "" || n <= 0 {
		return ErrInvalidInput
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	record := l.ensurePathLocked(path)
	if !record.validated {
		limit := maxInt(l.cfg.MaxPathPending, 0)
		if int64(n) > int64(limit)-record.received {
			return ErrLimitExceeded
		}
	}
	record.received = saturatingAddInt64(record.received, int64(n))
	return nil
}

// PathOf reports the path currently bound to a handle.
func (l *Ledger) PathOf(h Handle) (PathID, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.handles[h]
	if !ok {
		return "", false
	}
	return record.path, true
}

// CachedPrefix returns the response bytes cached for a handle.
func (l *Ledger) CachedPrefix(h Handle) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()

	record, ok := l.handles[h]
	if !ok {
		return nil
	}
	cached := make([]byte, len(record.cached))
	copy(cached, record.cached)
	return cached
}

// InFlight reports the number of unfinished requests.
func (l *Ledger) InFlight() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inFlight
}

// Sweep evicts handles idle beyond the configured TTL.
func (l *Ledger) Sweep(now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	ttl := l.cfg.HandleTTL
	if ttl < 0 {
		ttl = 0
	}
	evicted := 0
	for handle, record := range l.handles {
		if record.state == ResumeCompleted {
			continue
		}
		if now.Sub(record.lastActive) <= ttl {
			continue
		}
		delete(l.handles, handle)
		delete(l.byReqID, record.reqID)
		delete(l.byResume, resumeKey{streamID: record.streamID, reqID: record.reqID})
		l.inFlight--
		evicted++
	}
	return evicted
}

// Stats returns a point-in-time ledger view.
func (l *Ledger) Stats() LedgerStats {
	l.mu.Lock()
	defer l.mu.Unlock()

	stats := LedgerStats{InFlight: l.inFlight, Paths: len(l.paths)}
	for _, record := range l.handles {
		switch record.state {
		case ResumePending, ResumeRunning:
			stats.Pending++
		case ResumeCompleted:
			stats.Completed++
		}
	}
	return stats
}

// Snapshot serializes the ledger state.
func (l *Ledger) Snapshot() ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	snapshot := snapshotLedger{
		Version:    1,
		NextHandle: l.nextHandle,
		Handles:    make([]snapshotHandle, 0, len(l.handles)),
		Paths:      make([]snapshotPath, 0, len(l.paths)),
	}
	for _, record := range l.handles {
		snapshot.Handles = append(snapshot.Handles, snapshotHandle{
			Handle:      record.handle,
			Path:        record.path,
			StreamID:    record.streamID,
			ReqID:       record.reqID,
			State:       record.state,
			Cached:      append([]byte(nil), record.cached...),
			LastActive:  record.lastActive,
			AmpEnforced: record.ampEnforced,
		})
	}
	for path, record := range l.paths {
		snapshot.Paths = append(snapshot.Paths, snapshotPath{
			Path:      path,
			Received:  record.received,
			Sent:      record.sent,
			Validated: record.validated,
		})
	}
	sort.Slice(snapshot.Handles, func(i, j int) bool {
		return snapshot.Handles[i].Handle < snapshot.Handles[j].Handle
	})
	sort.Slice(snapshot.Paths, func(i, j int) bool {
		return snapshot.Paths[i].Path < snapshot.Paths[j].Path
	})
	return json.Marshal(snapshot)
}

// Restore loads a previously serialized ledger state.
func (l *Ledger) Restore(data []byte) error {
	var snapshot snapshotLedger
	if err := json.Unmarshal(data, &snapshot); err != nil || snapshot.Version != 1 {
		return ErrInvalidInput
	}

	handles := make(map[Handle]*requestRecord, len(snapshot.Handles))
	byReqID := make(map[string]Handle, len(snapshot.Handles))
	byResume := make(map[resumeKey]Handle, len(snapshot.Handles))
	paths := make(map[PathID]*pathRecord, len(snapshot.Paths))
	inFlight := 0
	nextHandle := snapshot.NextHandle
	if nextHandle == 0 {
		nextHandle = 1
	}

	for _, path := range snapshot.Paths {
		if path.Path == "" || path.Received < 0 || path.Sent < 0 {
			return ErrInvalidInput
		}
		if _, exists := paths[path.Path]; exists {
			return ErrInvalidInput
		}
		paths[path.Path] = &pathRecord{
			received:  path.Received,
			sent:      path.Sent,
			validated: path.Validated,
		}
	}

	cacheLimit := maxInt(l.cfg.MaxCachedPrefix, 0)
	for _, stored := range snapshot.Handles {
		if stored.Handle == "" || stored.Path == "" || stored.StreamID == 0 || stored.ReqID == "" {
			return ErrInvalidInput
		}
		if stored.State < ResumePending || stored.State > ResumeCompleted {
			return ErrInvalidInput
		}
		if len(stored.Cached) > cacheLimit {
			return ErrInvalidInput
		}
		if _, exists := handles[stored.Handle]; exists {
			return ErrInvalidInput
		}
		if _, exists := byReqID[stored.ReqID]; exists {
			return ErrInvalidInput
		}
		path, exists := paths[stored.Path]
		if !exists {
			return ErrInvalidInput
		}
		if !path.validated && path.received > int64(maxInt(l.cfg.MaxPathPending, 0)) {
			return ErrInvalidInput
		}

		record := &requestRecord{
			handle:      stored.Handle,
			path:        stored.Path,
			streamID:    stored.StreamID,
			reqID:       stored.ReqID,
			state:       stored.State,
			cached:      append([]byte(nil), stored.Cached...),
			lastActive:  stored.LastActive,
			ampEnforced: stored.AmpEnforced,
		}
		handles[record.handle] = record
		byReqID[record.reqID] = record.handle
		byResume[resumeKey{streamID: record.streamID, reqID: record.reqID}] = record.handle
		if record.state != ResumeCompleted {
			inFlight++
		}

		if strings.HasPrefix(string(record.handle), "h-") {
			if sequence, err := strconv.ParseUint(strings.TrimPrefix(string(record.handle), "h-"), 10, 64); err == nil {
				if sequence >= nextHandle {
					nextHandle = sequence + 1
				}
			}
		}
	}

	if len(handles) > maxInt(l.cfg.MaxHandles, 0) {
		return ErrLimitExceeded
	}
	if inFlight > maxInt(l.cfg.MaxInFlight, 0) {
		return ErrLimitExceeded
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.handles = handles
	l.byReqID = byReqID
	l.byResume = byResume
	l.paths = paths
	l.inFlight = inFlight
	l.nextHandle = nextHandle
	return nil
}

func (l *Ledger) ensurePathLocked(path PathID) *pathRecord {
	record := l.paths[path]
	if record == nil {
		record = &pathRecord{}
		l.paths[path] = record
	}
	return record
}

func (l *Ledger) amplificationAllowanceLocked(path PathID) int64 {
	record := l.paths[path]
	if record == nil {
		return 0
	}
	factor := int64(l.cfg.AmplificationFactor)
	var allowed int64
	if record.received > 0 && factor > maxInt64Value()/record.received {
		allowed = maxInt64Value()
	} else {
		allowed = record.received * factor
	}
	if record.sent >= allowed {
		return 0
	}
	return allowed - record.sent
}

func saturatingAddInt64(a, b int64) int64 {
	if b > 0 && a > maxInt64Value()-b {
		return maxInt64Value()
	}
	if b < 0 && a < minInt64Value()-b {
		return minInt64Value()
	}
	return a + b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func maxIntValue() int {
	return int(^uint(0) >> 1)
}

func maxInt64Value() int64 {
	return int64(^uint64(0) >> 1)
}

func minInt64Value() int64 {
	return -maxInt64Value() - 1
}
