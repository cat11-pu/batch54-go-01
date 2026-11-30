package task

import (
	"errors"
	"sync"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidInput     = errors.New("invalid input")
	ErrSessionExists    = errors.New("session already bound")
	ErrSessionNotFound  = errors.New("session not found")
	ErrProfileCapacity  = errors.New("profile capacity reached")
	ErrProfileNotFound  = errors.New("profile not found")
	ErrInvalidMigration = errors.New("invalid migration version")
)

// 画像 schema 版本。
const (
	SchemaV1 = 1
	SchemaV2 = 2
)

// 画像状态机的取值。
const (
	ProfileStateUnbound     = "unbound"
	ProfileStateProvisional = "provisional"
	ProfileStateBound       = "bound"
	ProfileStateChallenged  = "challenged"
)

// 观测裁决的取值。
const (
	DecisionNew         = "new"
	DecisionProvisional = "provisional"
	DecisionBound       = "bound"
	DecisionChallenge   = "challenge"
)

// 画像采集的信号键。
const (
	SignalUA       = "ua"
	SignalCanvas   = "canvas"
	SignalWebGL    = "webgl"
	SignalTimezone = "timezone"
	SignalScreen   = "screen"
	SignalFonts    = "fonts"
)

const (
	maxProfilesPerUser = 10
	maxMissingSignals  = 2
	consistentFloor    = 0.8
	requiredConsistent = 2
)

// SignalProfile 是一份会话设备指纹画像。
type SignalProfile struct {
	ID          string
	UserID      string
	SessionID   string
	Version     int
	State       string
	Signals     map[string]string
	Consecutive int
	CreatedAt   time.Time
}

// MatchResult 是一次观测的裁决结果。
type MatchResult struct {
	Decision  string
	Score     float64
	ProfileID string
	UserID    string
	Matched   int
	Missing   int
	Version   int
}

// ProfileState 是画像与会话绑定的完整可持久化视图。
type ProfileState struct {
	Profiles []SignalProfile
	Sessions map[string]string
	NextSeq  int
}

// SignalMigrator 维护设备指纹画像、观测裁决与 schema 迁移。
type SignalMigrator struct {
	mu       sync.Mutex
	clock    func() time.Time
	seq      int
	profiles map[string]*SignalProfile
	sessions map[string]string
}

// NewSignalMigrator 创建画像管理器，clock 为 nil 时使用系统时钟。
func NewSignalMigrator(clock func() time.Time) *SignalMigrator {
	if clock == nil {
		clock = time.Now
	}
	return &SignalMigrator{
		clock:    clock,
		profiles: make(map[string]*SignalProfile),
		sessions: make(map[string]string),
	}
}

// Bind 为会话建立一份新的设备指纹画像。
func (m *SignalMigrator) Bind(sessionID, userID string, signals map[string]string) (SignalProfile, error) {
	return SignalProfile{}, errNotImplemented
}

// Observe 用一次采集结果比对会话画像并给出裁决。
func (m *SignalMigrator) Observe(sessionID string, signals map[string]string) (MatchResult, error) {
	return MatchResult{}, errNotImplemented
}

// Migrate 把用户的画像迁移到目标 schema 版本。
func (m *SignalMigrator) Migrate(userID string, toVersion int) (int, error) {
	return 0, errNotImplemented
}

// Challenge 把会话画像置为待重新认证。
func (m *SignalMigrator) Challenge(sessionID string) error {
	return errNotImplemented
}

// Reset 删除用户的指定画像及其会话绑定。
func (m *SignalMigrator) Reset(userID, profileID string) error {
	return errNotImplemented
}

// Profiles 返回用户的画像数量。
func (m *SignalMigrator) Profiles(userID string) int {
	return 0
}

// Profile 按 ID 查询画像。
func (m *SignalMigrator) Profile(profileID string) (SignalProfile, bool) {
	return SignalProfile{}, false
}

// Snapshot 导出画像与会话绑定。
func (m *SignalMigrator) Snapshot() (ProfileState, error) {
	return ProfileState{}, errNotImplemented
}

// Restore 用给定视图覆盖内部状态。
func (m *SignalMigrator) Restore(state ProfileState) error {
	return errNotImplemented
}
