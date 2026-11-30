package task

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
	// ErrInvalidSession 表示登录会话请求参数非法。
	ErrInvalidSession = errors.New("invalid session request")
	// ErrQuotaExceeded 表示该用户的并发会话配额已经占满。
	ErrQuotaExceeded = errors.New("session quota exceeded")
	// ErrSlotNotFound 表示会话槽位不存在或已经失效。
	ErrSlotNotFound = errors.New("session slot not found")
	// ErrInvalidQuota 表示配额设置参数非法。
	ErrInvalidQuota = errors.New("invalid quota")
	// ErrCorruptSnapshot 表示快照数据无法解析或缺少必需字段。
	ErrCorruptSnapshot = errors.New("corrupt snapshot")
)

// SessionQuotaPolicy 是会话配额服务的静态策略。
type SessionQuotaPolicy struct {
	DefaultQuota int
	IdleTimeout  time.Duration
}

// SessionSlot 是一个在线登录会话占用的槽位。
type SessionSlot struct {
	ID       string
	UserID   string
	DeviceID string
	IssuedAt time.Time
	LastSeen time.Time
}

// SessionStats 是会话配额服务的累计统计。
type SessionStats struct {
	Acquired   int
	Released   int
	Reclaimed  int
	Heartbeats int
	Active     int
}

type sessionRecord struct {
	slot SessionSlot
	seq  uint64
}

// SessionQuotaGuard 负责账号并发会话配额、登录幂等与残留会话收割。
type SessionQuotaGuard struct {
	mu      sync.RWMutex
	cfg     SessionQuotaPolicy
	nextSeq uint64

	byID      map[string]*sessionRecord
	byUser    map[string]map[string]*sessionRecord
	overrides map[string]int
	stats     SessionStats
}

// NewSessionQuotaGuard 创建会话配额服务。
func NewSessionQuotaGuard(cfg SessionQuotaPolicy) *SessionQuotaGuard {
	return &SessionQuotaGuard{
		cfg:       cfg,
		nextSeq:   1,
		byID:      make(map[string]*sessionRecord),
		byUser:    make(map[string]map[string]*sessionRecord),
		overrides: make(map[string]int),
	}
}

// Acquire 为 userID 在 deviceID 上申请一个并发登录会话槽位。
func (g *SessionQuotaGuard) Acquire(userID, deviceID string) (SessionSlot, error) {
	if userID == "" || deviceID == "" {
		return SessionSlot{}, ErrInvalidSession
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	g.ensureInitializedLocked()

	if devices := g.byUser[userID]; devices != nil {
		if existing := devices[deviceID]; existing != nil {
			return existing.slot, nil
		}
	}

	if len(g.byUser[userID]) >= g.effectiveQuotaLocked(userID) {
		return SessionSlot{}, ErrQuotaExceeded
	}

	seq := g.nextSeq
	if seq == 0 {
		seq = 1
	}
	var id string
	for {
		id = slotID(seq)
		if _, exists := g.byID[id]; !exists {
			break
		}
		seq++
	}
	g.nextSeq = seq + 1

	now := time.Now()
	slot := SessionSlot{
		ID:       id,
		UserID:   userID,
		DeviceID: deviceID,
		IssuedAt: now,
		LastSeen: now,
	}
	record := &sessionRecord{slot: slot, seq: seq}

	g.byID[id] = record
	if g.byUser[userID] == nil {
		g.byUser[userID] = make(map[string]*sessionRecord)
	}
	g.byUser[userID][deviceID] = record
	g.stats.Acquired++
	g.stats.Active++

	return slot, nil
}

// Release 释放一个在线会话槽位。
func (g *SessionQuotaGuard) Release(slot SessionSlot) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	record := g.byID[slot.ID]
	if record == nil ||
		record.slot.UserID != slot.UserID ||
		record.slot.DeviceID != slot.DeviceID {
		return ErrSlotNotFound
	}

	g.removeRecordLocked(record)
	g.stats.Released++
	if g.stats.Active > 0 {
		g.stats.Active--
	}
	return nil
}

// Heartbeat 更新一个在线会话槽位的最近活跃时刻。
func (g *SessionQuotaGuard) Heartbeat(slot SessionSlot, now time.Time) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	record := g.byID[slot.ID]
	if record == nil ||
		record.slot.UserID != slot.UserID ||
		record.slot.DeviceID != slot.DeviceID {
		return ErrSlotNotFound
	}

	record.slot.LastSeen = now
	g.stats.Heartbeats++
	return nil
}

// Sweep 回收 now 时刻已经空闲超时的会话槽位，返回被回收的槽位 ID。
func (g *SessionQuotaGuard) Sweep(now time.Time) []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	expired := make([]*sessionRecord, 0)
	for _, record := range g.byID {
		if now.Sub(record.slot.LastSeen) > g.cfg.IdleTimeout {
			expired = append(expired, record)
		}
	}

	sort.Slice(expired, func(i, j int) bool {
		return expired[i].seq < expired[j].seq
	})

	reclaimed := make([]string, 0, len(expired))
	for _, record := range expired {
		g.removeRecordLocked(record)
		reclaimed = append(reclaimed, record.slot.ID)
	}
	g.stats.Reclaimed += len(expired)
	g.stats.Active -= len(expired)
	if g.stats.Active < 0 {
		g.stats.Active = 0
	}
	return reclaimed
}

// SetQuota 设置指定用户的并发会话配额。
func (g *SessionQuotaGuard) SetQuota(userID string, limit int) error {
	if userID == "" || limit <= 0 {
		return ErrInvalidQuota
	}

	g.mu.Lock()
	g.ensureInitializedLocked()
	g.overrides[userID] = limit
	g.mu.Unlock()
	return nil
}

// Quota 查询指定用户生效中的并发会话配额。
func (g *SessionQuotaGuard) Quota(userID string) (int, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if limit, ok := g.overrides[userID]; ok {
		return limit, true
	}
	return g.cfg.DefaultQuota, false
}

// Used 返回指定用户当前占用的会话槽位数量。
func (g *SessionQuotaGuard) Used(userID string) int {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return len(g.byUser[userID])
}

// List 返回指定用户当前在线的会话槽位。
func (g *SessionQuotaGuard) List(userID string) []SessionSlot {
	g.mu.RLock()
	defer g.mu.RUnlock()

	records := make([]*sessionRecord, 0, len(g.byUser[userID]))
	for _, record := range g.byUser[userID] {
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].seq < records[j].seq
	})

	slots := make([]SessionSlot, 0, len(records))
	for _, record := range records {
		slots = append(slots, record.slot)
	}
	return slots
}

type snapshotSlot struct {
	ID       string    `json:"ID"`
	UserID   string    `json:"UserID"`
	DeviceID string    `json:"DeviceID"`
	IssuedAt time.Time `json:"IssuedAt"`
	LastSeen time.Time `json:"LastSeen"`
	Seq      uint64    `json:"Seq"`
}

type snapshotDocument struct {
	Slots   []snapshotSlot `json:"slots"`
	Quotas  map[string]int `json:"quotas"`
	Stats   SessionStats   `json:"stats"`
	NextSeq uint64         `json:"NextSeq"`
}

type restoreSlot struct {
	ID       string     `json:"ID"`
	UserID   string     `json:"UserID"`
	DeviceID string     `json:"DeviceID"`
	IssuedAt *time.Time `json:"IssuedAt"`
	LastSeen *time.Time `json:"LastSeen"`
	Seq      *uint64    `json:"Seq"`
}

type restoreStats struct {
	Acquired   *int `json:"Acquired"`
	Released   *int `json:"Released"`
	Reclaimed  *int `json:"Reclaimed"`
	Heartbeats *int `json:"Heartbeats"`
	Active     *int `json:"Active"`
}

type restoreDocument struct {
	Slots   *[]restoreSlot  `json:"slots"`
	Quotas  *map[string]int `json:"quotas"`
	Stats   *restoreStats   `json:"stats"`
	NextSeq *uint64         `json:"NextSeq"`
}

// Snapshot 导出可恢复的状态快照。
func (g *SessionQuotaGuard) Snapshot() ([]byte, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	records := make([]*sessionRecord, 0, len(g.byID))
	for _, record := range g.byID {
		records = append(records, record)
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].seq < records[j].seq
	})

	slots := make([]snapshotSlot, 0, len(records))
	for _, record := range records {
		slots = append(slots, snapshotSlot{
			ID:       record.slot.ID,
			UserID:   record.slot.UserID,
			DeviceID: record.slot.DeviceID,
			IssuedAt: record.slot.IssuedAt,
			LastSeen: record.slot.LastSeen,
			Seq:      record.seq,
		})
	}

	quotas := make(map[string]int, len(g.overrides))
	for userID, limit := range g.overrides {
		quotas[userID] = limit
	}

	stats := g.stats
	stats.Active = len(g.byID)

	return json.Marshal(snapshotDocument{
		Slots:   slots,
		Quotas:  quotas,
		Stats:   stats,
		NextSeq: g.nextSeq,
	})
}

// Restore 从快照恢复状态。
func (g *SessionQuotaGuard) Restore(data []byte) error {
	var document restoreDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return ErrCorruptSnapshot
	}
	if document.Slots == nil || document.Quotas == nil ||
		document.Stats == nil || document.NextSeq == nil {
		return ErrCorruptSnapshot
	}

	stats, ok := decodeStats(document.Stats)
	if !ok {
		return ErrCorruptSnapshot
	}

	overrides := make(map[string]int, len(*document.Quotas))
	for userID, limit := range *document.Quotas {
		if userID == "" || limit <= 0 {
			return ErrCorruptSnapshot
		}
		overrides[userID] = limit
	}

	byID := make(map[string]*sessionRecord, len(*document.Slots))
	byUser := make(map[string]map[string]*sessionRecord)
	seenSeq := make(map[uint64]bool, len(*document.Slots))
	var maxSeq uint64

	for index, input := range *document.Slots {
		if input.ID == "" || input.UserID == "" || input.DeviceID == "" ||
			input.IssuedAt == nil || input.LastSeen == nil {
			return ErrCorruptSnapshot
		}
		if _, exists := byID[input.ID]; exists {
			return ErrCorruptSnapshot
		}

		seq := uint64(index + 1)
		if input.Seq != nil {
			seq = *input.Seq
		}
		if seq == 0 || seenSeq[seq] {
			return ErrCorruptSnapshot
		}
		seenSeq[seq] = true
		if seq > maxSeq {
			maxSeq = seq
		}

		if byUser[input.UserID] == nil {
			byUser[input.UserID] = make(map[string]*sessionRecord)
		}
		if _, exists := byUser[input.UserID][input.DeviceID]; exists {
			return ErrCorruptSnapshot
		}

		record := &sessionRecord{
			slot: SessionSlot{
				ID:       input.ID,
				UserID:   input.UserID,
				DeviceID: input.DeviceID,
				IssuedAt: *input.IssuedAt,
				LastSeen: *input.LastSeen,
			},
			seq: seq,
		}
		byID[input.ID] = record
		byUser[input.UserID][input.DeviceID] = record
	}

	nextSeq := *document.NextSeq
	if nextSeq <= maxSeq {
		nextSeq = maxSeq + 1
	}
	if nextSeq == 0 {
		nextSeq = 1
	}
	stats.Active = len(byID)

	g.mu.Lock()
	g.byID = byID
	g.byUser = byUser
	g.overrides = overrides
	g.stats = stats
	g.nextSeq = nextSeq
	g.mu.Unlock()
	return nil
}

// Stats 返回累计统计。
func (g *SessionQuotaGuard) Stats() SessionStats {
	g.mu.RLock()
	defer g.mu.RUnlock()

	stats := g.stats
	stats.Active = len(g.byID)
	return stats
}

func (g *SessionQuotaGuard) effectiveQuotaLocked(userID string) int {
	if limit, ok := g.overrides[userID]; ok {
		return limit
	}
	return g.cfg.DefaultQuota
}

func (g *SessionQuotaGuard) ensureInitializedLocked() {
	if g.byID == nil {
		g.byID = make(map[string]*sessionRecord)
	}
	if g.byUser == nil {
		g.byUser = make(map[string]map[string]*sessionRecord)
	}
	if g.overrides == nil {
		g.overrides = make(map[string]int)
	}
}

func (g *SessionQuotaGuard) removeRecordLocked(record *sessionRecord) {
	delete(g.byID, record.slot.ID)
	if devices := g.byUser[record.slot.UserID]; devices != nil {
		delete(devices, record.slot.DeviceID)
		if len(devices) == 0 {
			delete(g.byUser, record.slot.UserID)
		}
	}
}

func decodeStats(input *restoreStats) (SessionStats, bool) {
	if input.Acquired == nil || input.Released == nil || input.Reclaimed == nil ||
		input.Heartbeats == nil || input.Active == nil {
		return SessionStats{}, false
	}
	values := []int{
		*input.Acquired,
		*input.Released,
		*input.Reclaimed,
		*input.Heartbeats,
		*input.Active,
	}
	for _, value := range values {
		if value < 0 {
			return SessionStats{}, false
		}
	}
	return SessionStats{
		Acquired:   *input.Acquired,
		Released:   *input.Released,
		Reclaimed:  *input.Reclaimed,
		Heartbeats: *input.Heartbeats,
		Active:     *input.Active,
	}, true
}

func slotID(seq uint64) string {
	return "slot-" + strconv.FormatUint(seq, 10)
}
