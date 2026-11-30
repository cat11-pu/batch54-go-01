package task

import (
	"encoding/binary"
	"errors"
	"hash/fnv"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
	// ErrUnknownPlayer 表示玩家还没有建立进度档案。
	ErrUnknownPlayer = errors.New("unknown player")
	// ErrUnknownSnapshot 表示快照编号不存在。
	ErrUnknownSnapshot = errors.New("unknown snapshot")
	// ErrVersionConflict 表示差量版本低于玩家当前版本。
	ErrVersionConflict = errors.New("version conflict")
	// ErrAlreadyClaimed 表示该成就奖励已经领取。
	ErrAlreadyClaimed = errors.New("already claimed")
	// ErrInvalidKeep 表示保留份数不合法。
	ErrInvalidKeep = errors.New("invalid keep count")
	// ErrInvalidDelta 表示差量内容不合法。
	ErrInvalidDelta = errors.New("invalid delta")
	// ErrSnapshotCorrupt 表示快照校验失败。
	ErrSnapshotCorrupt = errors.New("snapshot corrupt")
)

// CounterChange 记录一个成就计数的变化。
type CounterChange struct {
	Key  string
	From int
	To   int
}

// SnapshotDiff 描述两份快照之间的变化集合。
type SnapshotDiff struct {
	BaseID  string
	NextID  string
	Version uint64
	Changes []CounterChange
}

// SnapshotView 是交给调用方的一份快照内容。
type SnapshotView struct {
	SnapshotID string
	PlayerID   string
	At         time.Time
	Version    uint64
	Counters   map[string]int
	Claimed    map[string]bool
}

type snapshotRecord struct {
	view    SnapshotView
	digest  uint64
	keepExp bool
}

type playerProgress struct {
	gen      uint64
	counters map[string]int
	claimed  map[string]bool
	snaps    []string
}

// ProgressSnapshot 维护玩家成就进度的周期快照、差量合并与回档。
type ProgressSnapshot struct {
	storeID string

	mu             sync.Mutex
	players        map[string]*playerProgress
	records        map[string]*snapshotRecord
	links          map[string][]string
	nextSnapshotID uint64
}

// NewProgressSnapshot 构造一个 ProgressSnapshot。
func NewProgressSnapshot(storeID string) *ProgressSnapshot {
	return &ProgressSnapshot{
		storeID: storeID,
		players: make(map[string]*playerProgress),
		records: make(map[string]*snapshotRecord),
		links:   make(map[string][]string),
	}
}

// Ensure 建立玩家进度档案，重复调用保持幂等。
func (p *ProgressSnapshot) Ensure(playerID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.initLocked()
	if _, ok := p.players[playerID]; ok {
		return nil
	}
	p.players[playerID] = &playerProgress{
		counters: make(map[string]int),
		claimed:  make(map[string]bool),
	}
	return nil
}

// Increment 给指定成就计数器累加差值并返回新值。
func (p *ProgressSnapshot) Increment(playerID, key string, delta int) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return 0, ErrUnknownPlayer
	}
	if delta == 0 {
		return 0, ErrInvalidDelta
	}

	next, ok := safeAdd(pp.counters[key], delta)
	if !ok || next < 0 {
		return 0, ErrInvalidDelta
	}
	pp.counters[key] = next
	return next, nil
}

// Take 为玩家生成一份快照。
func (p *ProgressSnapshot) Take(playerID string, at time.Time) (SnapshotView, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return SnapshotView{}, ErrUnknownPlayer
	}

	p.nextSnapshotID++
	snapshotID := p.storeID + "-" + strconv.FormatUint(p.nextSnapshotID, 10)
	pp.gen++

	view := SnapshotView{
		SnapshotID: snapshotID,
		PlayerID:   playerID,
		At:         at,
		Version:    pp.gen,
		Counters:   cloneCounters(pp.counters),
		Claimed:    cloneClaimed(pp.claimed),
	}
	p.records[snapshotID] = &snapshotRecord{
		view:   view,
		digest: snapshotDigest(view),
	}
	pp.snaps = append(pp.snaps, snapshotID)

	return cloneView(view), nil
}

// Diff 计算两份快照之间发生变化的键。
func (p *ProgressSnapshot) Diff(baseID, nextID string) (SnapshotDiff, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	base, err := p.snapshotLocked(baseID)
	if err != nil {
		return SnapshotDiff{}, err
	}
	next, err := p.snapshotLocked(nextID)
	if err != nil {
		return SnapshotDiff{}, err
	}
	if base.view.PlayerID != next.view.PlayerID {
		return SnapshotDiff{}, ErrInvalidDelta
	}

	keys := make(map[string]struct{}, len(base.view.Counters)+len(next.view.Counters))
	for key := range base.view.Counters {
		keys[key] = struct{}{}
	}
	for key := range next.view.Counters {
		keys[key] = struct{}{}
	}

	sortedKeys := make([]string, 0, len(keys))
	for key := range keys {
		sortedKeys = append(sortedKeys, key)
	}
	sort.Strings(sortedKeys)

	changes := make([]CounterChange, 0)
	for _, key := range sortedKeys {
		from := base.view.Counters[key]
		to := next.view.Counters[key]
		if from == to {
			continue
		}
		changes = append(changes, CounterChange{Key: key, From: from, To: to})
	}

	version := next.view.Version
	if base.view.Version > version {
		version = base.view.Version
	}
	return SnapshotDiff{
		BaseID:  baseID,
		NextID:  nextID,
		Version: version,
		Changes: changes,
	}, nil
}

// Merge 把差量合并到目标玩家的当前进度。
func (p *ProgressSnapshot) Merge(playerID string, delta SnapshotDiff) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return ErrUnknownPlayer
	}
	if delta.Version < pp.gen {
		return ErrVersionConflict
	}

	nextCounters := cloneCounters(pp.counters)
	for _, change := range delta.Changes {
		amount, ok := safeSub(change.To, change.From)
		if !ok {
			return ErrInvalidDelta
		}
		next, ok := safeAdd(nextCounters[change.Key], amount)
		if !ok || next < 0 {
			return ErrInvalidDelta
		}
		nextCounters[change.Key] = next
	}

	pp.counters = nextCounters
	pp.gen = delta.Version
	return nil
}

// Restore 把玩家进度回退到指定快照。
func (p *ProgressSnapshot) Restore(playerID, snapshotID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return ErrUnknownPlayer
	}
	record, err := p.snapshotLocked(snapshotID)
	if err != nil {
		return err
	}
	if record.view.PlayerID != playerID {
		return ErrUnknownSnapshot
	}

	nextCounters := cloneCounters(record.view.Counters)
	nextClaimed := cloneClaimed(pp.claimed)
	for key, claimed := range record.view.Claimed {
		if claimed {
			nextClaimed[key] = true
		}
	}

	pp.counters = nextCounters
	pp.claimed = nextClaimed
	return nil
}

// Prune 删除过旧快照并返回删除份数。
func (p *ProgressSnapshot) Prune(keep int) (int, error) {
	if keep < 1 {
		return 0, ErrInvalidKeep
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	removed := 0
	for _, pp := range p.players {
		if len(pp.snaps) <= keep {
			continue
		}
		sort.Slice(pp.snaps, func(i, j int) bool {
			left := p.records[pp.snaps[i]]
			right := p.records[pp.snaps[j]]
			if left == nil || right == nil {
				return pp.snaps[i] < pp.snaps[j]
			}
			if left.view.Version == right.view.Version {
				return pp.snaps[i] < pp.snaps[j]
			}
			return left.view.Version < right.view.Version
		})

		cutoff := len(pp.snaps) - keep
		kept := make([]string, 0, len(pp.snaps))
		for index, snapshotID := range pp.snaps {
			record := p.records[snapshotID]
			if index < cutoff && (record == nil || !record.keepExp) {
				delete(p.records, snapshotID)
				removed++
				continue
			}
			kept = append(kept, snapshotID)
		}
		pp.snaps = kept
	}
	return removed, nil
}

// Verify 校验快照是否存在且完整。
func (p *ProgressSnapshot) Verify(snapshotID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	_, err := p.snapshotLocked(snapshotID)
	return err
}

// Claim 标记某个成就奖励已领取。
func (p *ProgressSnapshot) Claim(playerID, key string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return ErrUnknownPlayer
	}
	if pp.claimed[key] {
		return ErrAlreadyClaimed
	}
	pp.claimed[key] = true
	return nil
}

// Counters 返回玩家当前计数器副本。
func (p *ProgressSnapshot) Counters(playerID string) (map[string]int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return nil, ErrUnknownPlayer
	}
	return cloneCounters(pp.counters), nil
}

// Version 返回玩家当前版本号。
func (p *ProgressSnapshot) Version(playerID string) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return 0
	}
	return pp.gen
}

// SnapshotIDs 按版本升序返回玩家的快照编号。
func (p *ProgressSnapshot) SnapshotIDs(playerID string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()

	pp, ok := p.players[playerID]
	if !ok {
		return nil
	}

	ids := append([]string(nil), pp.snaps...)
	sort.Slice(ids, func(i, j int) bool {
		left := p.records[ids[i]]
		right := p.records[ids[j]]
		if left == nil || right == nil {
			return ids[i] < ids[j]
		}
		if left.view.Version == right.view.Version {
			return ids[i] < ids[j]
		}
		return left.view.Version < right.view.Version
	})
	return ids
}

// Link 登记回档链上父快照与子快照的引用关系。
func (p *ProgressSnapshot) Link(parentID, childID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	parent, err := p.snapshotLocked(parentID)
	if err != nil {
		return err
	}
	child, err := p.snapshotLocked(childID)
	if err != nil {
		return err
	}
	if child.view.Version <= parent.view.Version {
		return ErrInvalidDelta
	}

	for _, existing := range p.links[parentID] {
		if existing == childID {
			parent.keepExp = true
			child.keepExp = true
			return nil
		}
	}
	p.links[parentID] = append(p.links[parentID], childID)
	parent.keepExp = true
	child.keepExp = true
	return nil
}

func (p *ProgressSnapshot) initLocked() {
	if p.players == nil {
		p.players = make(map[string]*playerProgress)
	}
	if p.records == nil {
		p.records = make(map[string]*snapshotRecord)
	}
	if p.links == nil {
		p.links = make(map[string][]string)
	}
}

func (p *ProgressSnapshot) snapshotLocked(snapshotID string) (*snapshotRecord, error) {
	record, ok := p.records[snapshotID]
	if !ok {
		return nil, ErrUnknownSnapshot
	}
	if record == nil ||
		record.view.SnapshotID != snapshotID ||
		record.view.Counters == nil ||
		record.view.Claimed == nil ||
		record.digest != snapshotDigest(record.view) {
		return nil, ErrSnapshotCorrupt
	}
	return record, nil
}

func cloneCounters(source map[string]int) map[string]int {
	cloned := make(map[string]int, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func cloneClaimed(source map[string]bool) map[string]bool {
	cloned := make(map[string]bool, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func cloneView(view SnapshotView) SnapshotView {
	view.Counters = cloneCounters(view.Counters)
	view.Claimed = cloneClaimed(view.Claimed)
	return view
}

func snapshotDigest(view SnapshotView) uint64 {
	digest := fnv.New64a()
	writeString := func(value string) {
		digest.Write([]byte(strconv.Itoa(len(value))))
		digest.Write([]byte{':'})
		digest.Write([]byte(value))
	}
	writeUint := func(value uint64) {
		var buf [8]byte
		binary.LittleEndian.PutUint64(buf[:], value)
		digest.Write(buf[:])
	}

	writeString("snapshot")
	writeString(view.SnapshotID)
	writeString("player")
	writeString(view.PlayerID)
	writeString("at")
	writeUint(uint64(view.At.UnixNano()))
	writeString("version")
	writeUint(view.Version)

	counterKeys := make([]string, 0, len(view.Counters))
	for key := range view.Counters {
		counterKeys = append(counterKeys, key)
	}
	sort.Strings(counterKeys)
	writeString("counters")
	writeUint(uint64(len(counterKeys)))
	for _, key := range counterKeys {
		writeString(key)
		writeUint(uint64(int64(view.Counters[key])))
	}

	claimedKeys := make([]string, 0, len(view.Claimed))
	for key := range view.Claimed {
		claimedKeys = append(claimedKeys, key)
	}
	sort.Strings(claimedKeys)
	writeString("claimed")
	writeUint(uint64(len(claimedKeys)))
	for _, key := range claimedKeys {
		writeString(key)
		if view.Claimed[key] {
			digest.Write([]byte{1})
		} else {
			digest.Write([]byte{0})
		}
	}
	return digest.Sum64()
}

func safeAdd(left, right int) (int, bool) {
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	if right > 0 && left > maxInt-right {
		return 0, false
	}
	if right < 0 && left < minInt-right {
		return 0, false
	}
	return left + right, true
}

func safeSub(left, right int) (int, bool) {
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	if right > 0 && left < minInt+right {
		return 0, false
	}
	if right < 0 && left > maxInt+right {
		return 0, false
	}
	return left - right, true
}
