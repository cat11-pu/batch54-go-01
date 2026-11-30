package task

import (
	"errors"
	"sort"
	"sync"
)

var (
	// ErrUnknownPlayer 表示该玩家没有出现在任何邮件里。
	ErrUnknownPlayer = errors.New("unknown player")
	// ErrUnknownBatch 表示批次编号不存在。
	ErrUnknownBatch = errors.New("unknown batch")
	// ErrBatchExists 表示同一批次编号已经存在。
	ErrBatchExists = errors.New("batch already exists")
	// ErrBatchCancelled 表示批次已被取消。
	ErrBatchCancelled = errors.New("batch cancelled")
	// ErrDuplicateMail 表示邮件编号重复登记。
	ErrDuplicateMail = errors.New("duplicate mail")
	// ErrInvalidMail 表示邮件内容不完整。
	ErrInvalidMail = errors.New("invalid mail")
	// ErrEmptySelection 表示批次没有任何待处理邮件。
	ErrEmptySelection = errors.New("empty selection")
	// ErrMixedPlayers 表示批次里混入了不同玩家的邮件。
	ErrMixedPlayers = errors.New("mixed players")
	// ErrUnknownMail 表示邮件编号不存在。
	ErrUnknownMail = errors.New("unknown mail")
)

const (
	reasonLocked           = "mail attachments are locked"
	reasonCapacityExceeded = "not enough mailbox capacity"
)

// ItemRef 是邮件附件里的一个物品。
type ItemRef struct {
	ItemID string
	Name   string
	Count  int
}

// Mail 是一封带附件的邮件。
type Mail struct {
	MailID      string
	PlayerID    string
	Category    string
	Attachments []ItemRef
	Locked      bool
}

// Filter 是挑选邮件的条件。
type Filter struct {
	Category string
	MinItems int
}

// MailFailure 记录一封邮件没能领取的原因。
type MailFailure struct {
	MailID string
	Reason string
}

// RunReport 是一次批量领取的结果。
type RunReport struct {
	BatchID  string
	PlayerID string
	Selected int
	Claimed  int
	Skipped  int
	Cursor   int
	Complete bool
	Failures []MailFailure
}

// CapacityInfo 描述玩家背包占用情况。
type CapacityInfo struct {
	Used      int
	Total     int
	Remaining int
}

// BatchConfig 是构造 ClaimBatch 时携带的容量配置。
type BatchConfig struct {
	TotalSlots int
}

// ClaimBatch 负责邮件的挑选、批量领取、续跑与背包容量核算。
type ClaimBatch struct {
	cfg     BatchConfig
	mu      sync.Mutex
	mails   map[string]Mail
	players map[string]struct{}
	batches map[string]*batchState
	boxes   map[string][]ItemRef
}

// batchState 保存一个批次的处理进度。
type batchState struct {
	batchID   string
	playerID  string
	mailIDs   []string
	claimed   map[string]bool
	cursor    int
	cancelled bool
	failures  []MailFailure
	failureAt map[string]int
}

// NewClaimBatch 构造一个 ClaimBatch。
func NewClaimBatch(cfg BatchConfig) *ClaimBatch {
	return &ClaimBatch{
		cfg:     cfg,
		mails:   make(map[string]Mail),
		players: make(map[string]struct{}),
		batches: make(map[string]*batchState),
		boxes:   make(map[string][]ItemRef),
	}
}

// AddMail 登记一封邮件。
func (b *ClaimBatch) AddMail(m Mail) error {
	if m.MailID == "" || m.PlayerID == "" || len(m.Attachments) == 0 {
		return ErrInvalidMail
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if _, exists := b.mails[m.MailID]; exists {
		return ErrDuplicateMail
	}

	registered := m
	registered.Attachments = append([]ItemRef(nil), m.Attachments...)
	b.mails[m.MailID] = registered
	b.players[m.PlayerID] = struct{}{}
	return nil
}

// Select 按条件挑选玩家可领取的邮件编号。
func (b *ClaimBatch) Select(playerID string, filter Filter) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, known := b.players[playerID]; !known {
		return nil, ErrUnknownPlayer
	}

	ids := make([]string, 0)
	for id, m := range b.mails {
		if m.PlayerID != playerID {
			continue
		}
		if filter.Category != "" && m.Category != filter.Category {
			continue
		}
		if len(m.Attachments) < filter.MinItems {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

// Run 建立批次并领取给定邮件。
func (b *ClaimBatch) Run(batchID string, mailIDs []string) (RunReport, error) {
	if len(mailIDs) == 0 {
		return RunReport{}, ErrEmptySelection
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if _, exists := b.batches[batchID]; exists {
		return RunReport{}, ErrBatchExists
	}

	ordered := make([]string, 0, len(mailIDs))
	seen := make(map[string]bool, len(mailIDs))
	var playerID string
	for _, id := range mailIDs {
		m, ok := b.mails[id]
		if !ok {
			return RunReport{}, ErrUnknownMail
		}
		if playerID == "" {
			playerID = m.PlayerID
		} else if m.PlayerID != playerID {
			return RunReport{}, ErrMixedPlayers
		}
		if !seen[id] {
			seen[id] = true
			ordered = append(ordered, id)
		}
	}

	state := &batchState{
		batchID:   batchID,
		playerID:  playerID,
		mailIDs:   ordered,
		claimed:   make(map[string]bool),
		failureAt: make(map[string]int),
	}
	b.batches[batchID] = state

	b.processLocked(state)
	return b.snapshotLocked(state), nil
}

// Resume 从失败游标继续领取。
func (b *ClaimBatch) Resume(batchID string) (RunReport, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	state, ok := b.batches[batchID]
	if !ok {
		return RunReport{}, ErrUnknownBatch
	}
	if state.cancelled {
		return RunReport{}, ErrBatchCancelled
	}

	b.processLocked(state)
	return b.snapshotLocked(state), nil
}

// Cancel 作废一个批次。
func (b *ClaimBatch) Cancel(batchID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	state, ok := b.batches[batchID]
	if !ok {
		return ErrUnknownBatch
	}
	state.cancelled = true
	return nil
}

// Report 返回批次当前结果。
func (b *ClaimBatch) Report(batchID string) (RunReport, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	state, ok := b.batches[batchID]
	if !ok {
		return RunReport{}, ErrUnknownBatch
	}
	return b.snapshotLocked(state), nil
}

// Capacity 返回玩家背包占用情况。
func (b *ClaimBatch) Capacity(playerID string) (CapacityInfo, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, known := b.players[playerID]; !known {
		return CapacityInfo{}, ErrUnknownPlayer
	}

	used := len(b.mailboxLocked(playerID))
	total := b.cfg.TotalSlots
	remaining := total - used
	return CapacityInfo{Used: used, Total: total, Remaining: remaining}, nil
}

// Mailbox 按入包顺序返回玩家背包内容副本。
func (b *ClaimBatch) Mailbox(playerID string) ([]ItemRef, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, known := b.players[playerID]; !known {
		return nil, ErrUnknownPlayer
	}

	return append([]ItemRef(nil), b.mailboxLocked(playerID)...), nil
}

// Pending 返回批次里尚未成功领取的邮件编号。
func (b *ClaimBatch) Pending(batchID string) ([]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	state, ok := b.batches[batchID]
	if !ok {
		return nil, ErrUnknownBatch
	}

	pending := make([]string, 0)
	for _, id := range state.mailIDs {
		if !state.claimed[id] {
			pending = append(pending, id)
		}
	}
	return pending, nil
}

// processLocked 从游标开始处理尚未成功领取的邮件，调用方必须持有 b.mu。
// 单封失败只记录并跳过，不阻塞后续邮件；处理完后游标落在第一封未成功的邮件上。
func (b *ClaimBatch) processLocked(state *batchState) {
	firstFailure := -1
	for idx := state.cursor; idx < len(state.mailIDs); idx++ {
		id := state.mailIDs[idx]
		if state.claimed[id] {
			continue
		}
		m := b.mails[id]
		if reason, ok := b.claimOneLocked(state.playerID, m); !ok {
			b.recordFailureLocked(state, id, reason)
			if firstFailure == -1 {
				firstFailure = idx
			}
			continue
		}

		state.claimed[id] = true
		b.clearFailureLocked(state, id)
	}

	if firstFailure >= 0 {
		state.cursor = firstFailure
	} else {
		state.cursor = len(state.mailIDs)
	}
}

// claimOneLocked 尝试把一封邮件的全部附件原子地放入背包；
// 任何一件无法放入都整封保留，背包保持不变。
func (b *ClaimBatch) claimOneLocked(playerID string, m Mail) (string, bool) {
	if m.Locked {
		return reasonLocked, false
	}

	used := len(b.mailboxLocked(playerID))
	if used+len(m.Attachments) > b.cfg.TotalSlots {
		return reasonCapacityExceeded, false
	}

	b.boxes[playerID] = append(b.boxes[playerID], m.Attachments...)
	return "", true
}

// recordFailureLocked 记录或覆盖一封邮件的失败原因，保持失败清单按处理顺序排列。
func (b *ClaimBatch) recordFailureLocked(state *batchState, mailID, reason string) {
	if idx, ok := state.failureAt[mailID]; ok {
		state.failures[idx].Reason = reason
		return
	}
	state.failureAt[mailID] = len(state.failures)
	state.failures = append(state.failures, MailFailure{MailID: mailID, Reason: reason})
}

// clearFailureLocked 在邮件领取成功后移除其失败记录。
func (b *ClaimBatch) clearFailureLocked(state *batchState, mailID string) {
	idx, ok := state.failureAt[mailID]
	if !ok {
		return
	}
	state.failures = append(state.failures[:idx], state.failures[idx+1:]...)
	delete(state.failureAt, mailID)
	for i := idx; i < len(state.failures); i++ {
		state.failureAt[state.failures[i].MailID] = i
	}
}

// snapshotLocked 生成批次当前报告的副本。
func (b *ClaimBatch) snapshotLocked(state *batchState) RunReport {
	failures := append([]MailFailure(nil), state.failures...)

	complete := len(state.claimed) == len(state.mailIDs)

	return RunReport{
		BatchID:  state.batchID,
		PlayerID: state.playerID,
		Selected: len(state.mailIDs),
		Claimed:  len(state.claimed),
		Skipped:  len(state.mailIDs) - len(state.claimed),
		Cursor:   state.cursor,
		Complete: complete,
		Failures: failures,
	}
}

// mailboxLocked 按入包顺序读取玩家背包。
func (b *ClaimBatch) mailboxLocked(playerID string) []ItemRef {
	return b.boxes[playerID]
}
