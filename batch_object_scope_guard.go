package task

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrInvalidEntry   = errors.New("invalid index entry")
	ErrDuplicateEntry = errors.New("duplicate index entry")
	ErrEmptyBatch     = errors.New("empty batch")
	ErrBatchTooLarge  = errors.New("batch too large")
	ErrInvalidID      = errors.New("invalid object id")
)

const (
	BatchCapacity  = 200
	SweepThreshold = 20
	EnumWindowSpan = 10 * time.Minute
)

const (
	reasonOwner     = "owner"
	reasonForbidden = "forbidden"
	reasonNotFound  = "not_found"
)

// Subject 是一次批量读取的调用主体。
type Subject struct {
	ID     string
	Tenant string
}

func (s Subject) Key() string { return s.Tenant + ":" + s.ID }

// Entry 是归属索引里的一条对象记录。
type Entry struct {
	Tenant string
	ID     string
	Owner  string
}

// ObjectGrant 是单个对象的裁决结果。
type ObjectGrant struct {
	ID      string
	Tenant  string
	Allowed bool
	Reason  string
}

func (g ObjectGrant) Visible() bool { return g.Allowed }

// Response 是对外返回的一条批量响应。
type Response struct {
	ID     string
	Status int
	Error  string
}

func (r Response) Equal(other Response) bool { return r == other }

// Signal 是枚举探测信号。
type Signal int

const (
	SignalNormal Signal = iota
	SignalSequentialSweep
)

func (s Signal) String() string { return "normal" }

// EnumWindow 是单个主体的枚举窗口视图。
type EnumWindow struct {
	Subject string
	Count   int
}

// Stats 是计数器快照。
type Stats struct {
	Batches int
	Allowed int
	Denied  int
	Uniform int
}

type objectKey struct {
	tenant string
	id     string
}

type indexSnapshot struct {
	entries map[objectKey]Entry
}

// Guard 持有归属索引快照与各主体的枚举窗口。
type Guard struct {
	index atomic.Pointer[indexSnapshot]

	stateMu sync.Mutex
	windows map[string]map[string]time.Time
	stats   Stats
}

func NewGuard() *Guard {
	guard := &Guard{windows: make(map[string]map[string]time.Time)}
	guard.index.Store(&indexSnapshot{entries: make(map[objectKey]Entry)})
	return guard
}

func (g *Guard) LoadIndex(entries []Entry) error {
	next := make(map[objectKey]Entry, len(entries))
	for _, entry := range entries {
		if entry.Tenant == "" || entry.ID == "" || entry.Owner == "" {
			return ErrInvalidEntry
		}
		key := objectKey{tenant: entry.Tenant, id: entry.ID}
		if _, exists := next[key]; exists {
			return ErrDuplicateEntry
		}
		next[key] = entry
	}
	g.index.Store(&indexSnapshot{entries: next})
	return nil
}

func (g *Guard) Authorize(subject Subject, ids []string) ([]ObjectGrant, error) {
	if len(ids) == 0 {
		return nil, ErrEmptyBatch
	}
	if len(ids) > BatchCapacity {
		return nil, ErrBatchTooLarge
	}

	unique := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return nil, ErrInvalidID
		}
		if _, duplicated := seen[id]; duplicated {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}

	snapshot := g.index.Load()
	grants := make([]ObjectGrant, 0, len(unique))
	allowed, denied := 0, 0
	for _, id := range unique {
		grant := decide(snapshot, subject, id)
		if grant.Allowed {
			allowed++
		} else {
			denied++
		}
		grants = append(grants, grant)
	}

	g.stateMu.Lock()
	g.stats.Batches++
	g.stats.Allowed += allowed
	g.stats.Denied += denied
	g.stateMu.Unlock()

	return grants, nil
}

func (g *Guard) DecideOne(subject Subject, id string) (ObjectGrant, error) {
	if strings.TrimSpace(id) == "" {
		return ObjectGrant{}, ErrInvalidID
	}
	return decide(g.index.Load(), subject, id), nil
}

func (g *Guard) Uniformize(grants []ObjectGrant) []Response {
	responses := make([]Response, len(grants))
	for i, grant := range grants {
		if grant.Allowed {
			responses[i] = Response{ID: grant.ID, Status: 200}
			continue
		}
		responses[i] = Response{ID: grant.ID, Status: 404, Error: reasonNotFound}
	}

	g.stateMu.Lock()
	g.stats.Uniform += len(responses)
	g.stateMu.Unlock()

	return responses
}

func (g *Guard) Observe(subject Subject, ids []string) (Signal, error) {
	if len(ids) == 0 {
		return SignalNormal, ErrEmptyBatch
	}

	snapshot := g.index.Load()
	candidates := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, duplicated := seen[id]; duplicated {
			continue
		}
		seen[id] = struct{}{}
		if decide(snapshot, subject, id).Allowed {
			continue
		}
		candidates = append(candidates, id)
	}

	key := subject.Key()
	now := time.Now()
	g.stateMu.Lock()
	window := g.windows[key]
	if window == nil {
		window = make(map[string]time.Time)
		g.windows[key] = window
	}
	evictExpired(window, now)
	for _, id := range candidates {
		window[id] = now
	}
	count := len(window)
	g.stateMu.Unlock()

	if count >= SweepThreshold {
		return SignalSequentialSweep, nil
	}
	return SignalNormal, nil
}

func (g *Guard) Window(subject Subject) EnumWindow {
	key := subject.Key()
	now := time.Now()

	g.stateMu.Lock()
	defer g.stateMu.Unlock()

	window := g.windows[key]
	if window != nil {
		evictExpired(window, now)
	}
	return EnumWindow{Subject: key, Count: len(window)}
}

func (g *Guard) Snapshot() Stats {
	g.stateMu.Lock()
	defer g.stateMu.Unlock()
	return g.stats
}

func (g *Guard) ResetWindows() {
	g.stateMu.Lock()
	g.windows = make(map[string]map[string]time.Time)
	g.stateMu.Unlock()
}

func (g *Guard) BatchLimit() int { return BatchCapacity }

func decide(snapshot *indexSnapshot, subject Subject, id string) ObjectGrant {
	entry, ok := snapshot.entries[objectKey{tenant: subject.Tenant, id: id}]
	if !ok {
		return ObjectGrant{ID: id, Reason: reasonNotFound}
	}
	if entry.Owner == subject.ID {
		return ObjectGrant{
			ID:      id,
			Tenant:  subject.Tenant,
			Allowed: true,
			Reason:  reasonOwner,
		}
	}
	return ObjectGrant{
		ID:     id,
		Tenant: subject.Tenant,
		Reason: reasonForbidden,
	}
}

func evictExpired(window map[string]time.Time, now time.Time) {
	cutoff := now.Add(-EnumWindowSpan)
	for id, seenAt := range window {
		if !seenAt.After(cutoff) {
			delete(window, id)
		}
	}
}
