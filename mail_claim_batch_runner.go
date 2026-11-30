package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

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
	cfg BatchConfig
	mu  sync.Mutex
}

// NewClaimBatch 构造一个 ClaimBatch。
func NewClaimBatch(cfg BatchConfig) *ClaimBatch {
	return &ClaimBatch{cfg: cfg}
}

// AddMail 登记一封邮件。
func (b *ClaimBatch) AddMail(m Mail) error {
	return errNotImplemented
}

// Select 按条件挑选玩家可领取的邮件编号。
func (b *ClaimBatch) Select(playerID string, filter Filter) ([]string, error) {
	return nil, errNotImplemented
}

// Run 建立批次并领取给定邮件。
func (b *ClaimBatch) Run(batchID string, mailIDs []string) (RunReport, error) {
	return RunReport{}, errNotImplemented
}

// Resume 从失败游标继续领取。
func (b *ClaimBatch) Resume(batchID string) (RunReport, error) {
	return RunReport{}, errNotImplemented
}

// Cancel 作废一个批次。
func (b *ClaimBatch) Cancel(batchID string) error {
	return errNotImplemented
}

// Report 返回批次当前结果。
func (b *ClaimBatch) Report(batchID string) (RunReport, error) {
	return RunReport{}, errNotImplemented
}

// Capacity 返回玩家背包占用情况。
func (b *ClaimBatch) Capacity(playerID string) (CapacityInfo, error) {
	return CapacityInfo{}, errNotImplemented
}

// Mailbox 按入包顺序返回玩家背包内容副本。
func (b *ClaimBatch) Mailbox(playerID string) ([]ItemRef, error) {
	return nil, errNotImplemented
}

// Pending 返回批次里尚未成功领取的邮件编号。
func (b *ClaimBatch) Pending(batchID string) ([]string, error) {
	return nil, errNotImplemented
}
