package task

import "errors"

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
	ErrEncounterNotJoined = errors.New("encounter not joined")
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
	cfg ThreatConfig
}

func NewThreatBook(cfg ThreatConfig) *ThreatBook {
	return &ThreatBook{cfg: cfg}
}

func (b *ThreatBook) Register(encounterID string, members []string) error {
	return errNotImplemented
}

func (b *ThreatBook) AddThreat(encounterID, mobID, memberID string, amount int64) error {
	return errNotImplemented
}

func (b *ThreatBook) Transfer(encounterID, mobID, from, to string, ratio float64) (TransferResult, error) {
	return TransferResult{}, errNotImplemented
}

func (b *ThreatBook) Cap(encounterID, mobID string, limit int64) error {
	return errNotImplemented
}

func (b *ThreatBook) QuotaLeft(encounterID, mobID string) (int64, error) {
	return 0, errNotImplemented
}

func (b *ThreatBook) Owner(encounterID, mobID string) (string, bool) {
	return "", false
}

func (b *ThreatBook) ThreatOf(encounterID, mobID, memberID string) (int64, bool) {
	return 0, false
}

func (b *ThreatBook) Snapshot(encounterID string) ([]ThreatEntry, error) {
	return nil, errNotImplemented
}

func (b *ThreatBook) Restore(encounterID string, entries []ThreatEntry) error {
	return errNotImplemented
}

func (b *ThreatBook) AdvanceWindow(encounterID, mobID string) error {
	return errNotImplemented
}
