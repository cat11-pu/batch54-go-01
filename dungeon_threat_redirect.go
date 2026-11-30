package task

import (
	"errors"
	"math"
	"sort"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidAmount      = errors.New("invalid amount")
	ErrInvalidRatio       = errors.New("invalid ratio")
	ErrInvalidCap         = errors.New("invalid cap")
	ErrUnknownEncounter   = errors.New("unknown encounter")
	ErrUnknownMob         = errors.New("unknown mob")
	ErrUnknownMember      = errors.New("unknown member")
	ErrDuplicateMember    = errors.New("duplicate member")
	ErrQuotaExceeded      = errors.New("transfer quota exceeded")
	ErrRateLimited        = errors.New("transfer rate limited")
	ErrSnapshotInvalid    = errors.New("snapshot invalid")
	ErrEncounterNotJoined = ErrUnknownEncounter
)

// ThreatConfig 描述一次副本仇恨账本的运行参数。
type ThreatConfig struct {
	DefaultQuota       int64
	TransfersPerMinute int
}

// TransferResult 描述一次仇恨转移的结算结果。
type TransferResult struct {
	Moved    int64
	FromLeft int64
	ToLeft   int64
	Owner    string
}

// ThreatEntry 是快照中的一行仇恨记录。
type ThreatEntry struct {
	EncounterID string
	MobID       string
	MemberID    string
	Amount      int64
	Owner       string
	QuotaLeft   int64
	WindowCount int
}

// ThreatBook 维护副本内每只怪物的可转移仇恨账本。
type ThreatBook struct {
	mu         sync.RWMutex
	cfg        ThreatConfig
	encounters map[string]*encounterState
}

type encounterState struct {
	members map[string]struct{}
	mobs    map[string]*mobState
}

type mobState struct {
	threats     map[string]int64
	quotaLimit  int64
	quotaLeft   int64
	windowCount int
}

func NewThreatBook(cfg ThreatConfig) *ThreatBook {
	return &ThreatBook{
		cfg:        cfg,
		encounters: make(map[string]*encounterState),
	}
}

func (b *ThreatBook) Register(encounterID string, members []string) error {
	registered := make(map[string]struct{}, len(members))
	for _, memberID := range members {
		if _, exists := registered[memberID]; exists {
			return ErrDuplicateMember
		}
		registered[memberID] = struct{}{}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.encounters[encounterID] = &encounterState{
		members: registered,
		mobs:    make(map[string]*mobState),
	}
	return nil
}

func (b *ThreatBook) AddThreat(encounterID, mobID, memberID string, amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return ErrUnknownEncounter
	}
	if _, ok := enc.members[memberID]; !ok {
		return ErrUnknownMember
	}

	mob := enc.mobs[mobID]
	if mob == nil {
		mob = b.newMob()
		enc.mobs[mobID] = mob
	}
	mob.threats[memberID] += amount
	return nil
}

func (b *ThreatBook) Transfer(encounterID, mobID, from, to string, ratio float64) (TransferResult, error) {
	if !(ratio > 0 && ratio < 1) {
		return TransferResult{}, ErrInvalidRatio
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return TransferResult{}, ErrUnknownEncounter
	}
	if _, ok := enc.members[from]; !ok {
		return TransferResult{}, ErrUnknownMember
	}
	if _, ok := enc.members[to]; !ok {
		return TransferResult{}, ErrUnknownMember
	}

	mob := enc.mobs[mobID]
	if mob == nil {
		return TransferResult{}, ErrUnknownMob
	}
	if b.cfg.TransfersPerMinute > 0 && mob.windowCount >= b.cfg.TransfersPerMinute {
		return TransferResult{}, ErrRateLimited
	}

	fromAmount := mob.threats[from]
	moved := int64(math.Floor(float64(fromAmount) * ratio))
	if moved > fromAmount {
		moved = fromAmount
	}
	if moved > mob.quotaLeft {
		return TransferResult{}, ErrQuotaExceeded
	}

	mob.threats[from] = fromAmount - moved
	mob.threats[to] += moved
	mob.quotaLeft -= moved
	mob.windowCount++

	owner, _ := bestOwner(mob)
	return TransferResult{
		Moved:    moved,
		FromLeft: mob.threats[from],
		ToLeft:   mob.threats[to],
		Owner:    owner,
	}, nil
}

func (b *ThreatBook) Cap(encounterID, mobID string, limit int64) error {
	if limit < 0 {
		return ErrInvalidCap
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return ErrUnknownEncounter
	}

	mob := enc.mobs[mobID]
	if mob == nil {
		mob = b.newMob()
		enc.mobs[mobID] = mob
	}
	mob.quotaLimit = limit
	mob.quotaLeft = limit
	return nil
}

func (b *ThreatBook) QuotaLeft(encounterID, mobID string) (int64, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return 0, ErrUnknownEncounter
	}
	mob := enc.mobs[mobID]
	if mob == nil {
		return 0, ErrUnknownMob
	}
	return mob.quotaLeft, nil
}

func (b *ThreatBook) Owner(encounterID, mobID string) (string, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return "", false
	}
	mob := enc.mobs[mobID]
	if mob == nil {
		return "", false
	}
	return bestOwner(mob)
}

func (b *ThreatBook) ThreatOf(encounterID, mobID, memberID string) (int64, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return 0, false
	}
	mob := enc.mobs[mobID]
	if mob == nil {
		return 0, false
	}
	amount, ok := mob.threats[memberID]
	return amount, ok
}

func (b *ThreatBook) Snapshot(encounterID string) ([]ThreatEntry, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return nil, ErrUnknownEncounter
	}

	mobIDs := make([]string, 0, len(enc.mobs))
	for mobID := range enc.mobs {
		mobIDs = append(mobIDs, mobID)
	}
	sort.Strings(mobIDs)

	entries := make([]ThreatEntry, 0)
	for _, mobID := range mobIDs {
		mob := enc.mobs[mobID]
		owner, _ := bestOwner(mob)

		memberIDs := make([]string, 0, len(mob.threats))
		for memberID := range mob.threats {
			memberIDs = append(memberIDs, memberID)
		}
		sort.Strings(memberIDs)

		for _, memberID := range memberIDs {
			entries = append(entries, ThreatEntry{
				EncounterID: encounterID,
				MobID:       mobID,
				MemberID:    memberID,
				Amount:      mob.threats[memberID],
				Owner:       owner,
				QuotaLeft:   mob.quotaLeft,
				WindowCount: mob.windowCount,
			})
		}
	}
	return entries, nil
}

func (b *ThreatBook) Restore(encounterID string, entries []ThreatEntry) error {
	type rowKey struct {
		mobID    string
		memberID string
	}

	seen := make(map[rowKey]struct{}, len(entries))
	members := make(map[string]struct{})
	mobs := make(map[string]*mobState)
	quotaByMob := make(map[string]int64)
	windowByMob := make(map[string]int)

	for _, entry := range entries {
		if entry.EncounterID != encounterID {
			return ErrSnapshotInvalid
		}
		if entry.Amount < 0 || entry.QuotaLeft < 0 || entry.WindowCount < 0 {
			return ErrSnapshotInvalid
		}

		key := rowKey{mobID: entry.MobID, memberID: entry.MemberID}
		if _, exists := seen[key]; exists {
			return ErrSnapshotInvalid
		}
		seen[key] = struct{}{}

		if quota, exists := quotaByMob[entry.MobID]; exists {
			if quota != entry.QuotaLeft || windowByMob[entry.MobID] != entry.WindowCount {
				return ErrSnapshotInvalid
			}
		} else {
			quotaByMob[entry.MobID] = entry.QuotaLeft
			windowByMob[entry.MobID] = entry.WindowCount
		}

		members[entry.MemberID] = struct{}{}
		mob := mobs[entry.MobID]
		if mob == nil {
			mob = &mobState{
				threats:     make(map[string]int64),
				quotaLimit:  entry.QuotaLeft,
				quotaLeft:   entry.QuotaLeft,
				windowCount: entry.WindowCount,
			}
			mobs[entry.MobID] = mob
		}
		mob.threats[entry.MemberID] = entry.Amount
	}

	restored := &encounterState{
		members: members,
		mobs:    mobs,
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	b.encounters[encounterID] = restored
	return nil
}

func (b *ThreatBook) AdvanceWindow(encounterID, mobID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	enc, ok := b.encounters[encounterID]
	if !ok {
		return ErrUnknownEncounter
	}
	mob := enc.mobs[mobID]
	if mob == nil {
		return ErrUnknownMob
	}
	mob.windowCount = 0
	return nil
}

func (b *ThreatBook) newMob() *mobState {
	quota := b.cfg.DefaultQuota
	if quota < 0 {
		quota = 0
	}
	return &mobState{
		threats:    make(map[string]int64),
		quotaLimit: quota,
		quotaLeft:  quota,
	}
}

func bestOwner(mob *mobState) (string, bool) {
	var owner string
	var highest int64
	found := false
	for memberID, amount := range mob.threats {
		if !found || amount > highest || (amount == highest && memberID < owner) {
			owner = memberID
			highest = amount
			found = true
		}
	}
	return owner, found
}
