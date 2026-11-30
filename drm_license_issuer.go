package task

import (
	"errors"
	"time"
)

const (
	// UnlimitedPlays 表示许可不带播放次数限制。
	UnlimitedPlays = -1
	// MaxPlays 是单条策略允许登记的最大播放次数。
	MaxPlays = 10000

	RankSD  = 0
	RankHD  = 1
	RankUHD = 2
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidContent    = errors.New("invalid content id")
	ErrInvalidPolicy     = errors.New("invalid content policy")
	ErrContentExists     = errors.New("content already registered")
	ErrUnknownContent    = errors.New("unknown content")
	ErrInvalidRequest    = errors.New("invalid license request")
	ErrHDCPRequired      = errors.New("hdcp required by policy")
	ErrResolutionExceeds = errors.New("resolution exceeds policy")
	ErrOfflineNotAllowed = errors.New("offline lease not allowed")
	ErrOfflineLeaseLong  = errors.New("offline lease exceeds limit")
	ErrNoPlayRight       = errors.New("content has no play right")
	ErrGrantNotFound     = errors.New("grant not found")
	ErrDeviceMismatch    = errors.New("device mismatch")
	ErrGrantRevoked      = errors.New("grant revoked")
	ErrNoPlayRemaining   = errors.New("no play remaining")
	ErrLeaseExpired      = errors.New("lease expired")
	ErrSnapshotCorrupt   = errors.New("snapshot corrupt")
)

// ContentPolicy 是内容方登记的播放策略。
type ContentPolicy struct {
	PlayCount     int
	RentDuration  time.Duration
	HDCPRequired  bool
	MaxResolution string
	AllowOffline  bool
}

// LicenseRequest 是一次许可签发请求。
type LicenseRequest struct {
	RequestID  string
	ContentID  string
	DeviceID   string
	Resolution string
	HDCP       bool
	Offline    bool
	Now        time.Time
}

// LicenseGrant 是一条已签发的许可。
type LicenseGrant struct {
	GrantID        string
	RequestID      string
	ContentID      string
	DeviceID       string
	RemainingPlays int
	NotBefore      time.Time
	NotAfter       time.Time
	MaxResolution  string
	HDCPRequired   bool
	Offline        bool
	Revoked        bool
	IssuedAt       time.Time
}

// PlaybackRight 是一次成功兑换后返回的播放权限。
type PlaybackRight struct {
	GrantID        string
	ContentID      string
	DeviceID       string
	ResolutionCap  string
	RemainingPlays int
	ExpiresAt      time.Time
}

// IssuerConfig 是签发服务的构造参数，Clock 为空时使用 time.Now。
type IssuerConfig struct {
	DefaultRent time.Duration
	GraceWindow time.Duration
	MaxOffline  time.Duration
	Clock       func() time.Time
}

// ContentEntry 是快照中一条内容策略。
type ContentEntry struct {
	ID     string
	Policy ContentPolicy
}

// IssuerSnapshot 是签发服务的完整可恢复状态。
type IssuerSnapshot struct {
	Contents    []ContentEntry
	Grants      []LicenseGrant
	Revoked     []string
	MaxOffline  time.Duration
	GraceWindow time.Duration
}

// LicenseIssuer 负责内容登记、许可签发、兑换、续期与撤销。
type LicenseIssuer struct {
	cfg IssuerConfig
}

// NewLicenseIssuer 构造一个许可签发服务。
func NewLicenseIssuer(cfg IssuerConfig) *LicenseIssuer {
	return &LicenseIssuer{cfg: cfg}
}

// RegisterContent 登记内容及其播放策略。
func (i *LicenseIssuer) RegisterContent(id string, pol ContentPolicy) error {
	return errNotImplemented
}

// Issue 按策略与请求上下文签发一条许可。
func (i *LicenseIssuer) Issue(req LicenseRequest) (LicenseGrant, error) {
	return LicenseGrant{}, errNotImplemented
}

// Redeem 为指定设备兑换一次播放权限。
func (i *LicenseIssuer) Redeem(grantID, deviceID string) (PlaybackRight, error) {
	return PlaybackRight{}, errNotImplemented
}

// Renew 在租期内为许可续期。
func (i *LicenseIssuer) Renew(grantID string, now time.Time) (LicenseGrant, error) {
	return LicenseGrant{}, errNotImplemented
}

// Revoke 撤销某内容下全部未过期许可，返回撤销数量。
func (i *LicenseIssuer) Revoke(contentID string) int {
	return 0
}

// SetMaxOffline 设置离线租约上限。
func (i *LicenseIssuer) SetMaxOffline(d time.Duration) error {
	return errNotImplemented
}

// Snapshot 导出可恢复的签发状态。
func (i *LicenseIssuer) Snapshot() IssuerSnapshot {
	return IssuerSnapshot{}
}

// Restore 从快照恢复签发状态。
func (i *LicenseIssuer) Restore(s IssuerSnapshot) error {
	return errNotImplemented
}

// GrantState 返回一条许可的当前状态。
func (i *LicenseIssuer) GrantState(grantID string) (LicenseGrant, bool) {
	return LicenseGrant{}, false
}

// GrantCount 返回已签发的许可数量。
func (i *LicenseIssuer) GrantCount() int {
	return 0
}

// ContentCount 返回已登记的内容数量。
func (i *LicenseIssuer) ContentCount() int {
	return 0
}

// RevokedCount 返回处于撤销状态的许可数量。
func (i *LicenseIssuer) RevokedCount() int {
	return 0
}

// RemainingPlaysFor 返回一条许可的剩余播放次数。
func (i *LicenseIssuer) RemainingPlaysFor(grantID string) (int, bool) {
	return 0, false
}

// ResolutionRank 返回清晰度档位，未知档位返回 false。
func (i *LicenseIssuer) ResolutionRank(r string) (int, bool) {
	return 0, false
}
