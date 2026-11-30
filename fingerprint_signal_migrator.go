package task

import (
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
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
	migratedUnknown    = "unknown"
)

var signalWeights = map[string]int{
	SignalUA:       3,
	SignalCanvas:   3,
	SignalWebGL:    2,
	SignalTimezone: 2,
	SignalScreen:   1,
	SignalFonts:    1,
}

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
	if sessionID == "" || userID == "" {
		return SignalProfile{}, ErrInvalidInput
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.sessions[sessionID]; ok {
		return SignalProfile{}, ErrSessionExists
	}
	if m.profileCount(userID) >= maxProfilesPerUser {
		return SignalProfile{}, ErrProfileCapacity
	}

	var id string
	for {
		m.seq++
		id = "profile-" + strconv.Itoa(m.seq)
		if _, exists := m.profiles[id]; !exists {
			break
		}
	}

	profile := &SignalProfile{
		ID:          id,
		UserID:      userID,
		SessionID:   sessionID,
		Version:     SchemaV1,
		State:       ProfileStateProvisional,
		Signals:     cloneSignals(signals),
		Consecutive: 0,
		CreatedAt:   m.clock(),
	}
	m.profiles[id] = profile
	m.sessions[sessionID] = id

	return cloneProfile(profile), nil
}

// Observe 用一次采集结果比对会话画像并给出裁决。
func (m *SignalMigrator) Observe(sessionID string, signals map[string]string) (MatchResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	profileID, ok := m.sessions[sessionID]
	if !ok {
		return MatchResult{Decision: DecisionNew}, nil
	}
	profile, ok := m.profiles[profileID]
	if !ok {
		return MatchResult{Decision: DecisionNew}, nil
	}

	score, matched, missing := scoreSignals(profile.Signals, signals)
	result := MatchResult{
		Score:     score,
		ProfileID: profile.ID,
		UserID:    profile.UserID,
		Matched:   matched,
		Missing:   missing,
		Version:   profile.Version,
	}

	if profile.State == ProfileStateChallenged {
		result.Decision = DecisionChallenge
		return result, nil
	}

	if !strongSignalsMatch(profile.Signals, signals) ||
		missing > maxMissingSignals ||
		score < consistentFloor {
		profile.State = ProfileStateChallenged
		profile.Consecutive = 0
		result.Decision = DecisionChallenge
		return result, nil
	}

	profile.Consecutive++
	if profile.Consecutive >= requiredConsistent {
		profile.State = ProfileStateBound
		for key, value := range signals {
			if _, known := signalWeights[key]; known {
				profile.Signals[key] = value
			}
		}
		result.Decision = DecisionBound
	} else {
		profile.State = ProfileStateProvisional
		result.Decision = DecisionProvisional
	}
	return result, nil
}

// Migrate 把用户的画像迁移到目标 schema 版本。
func (m *SignalMigrator) Migrate(userID string, toVersion int) (int, error) {
	if toVersion != SchemaV2 {
		return 0, ErrInvalidMigration
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	migrated := 0
	for _, profile := range m.profiles {
		if profile.UserID != userID || profile.Version != SchemaV1 {
			continue
		}
		if profile.Signals == nil {
			profile.Signals = make(map[string]string)
		}
		profile.Signals[SignalCanvas] = migratedUnknown
		profile.Signals[SignalWebGL] = migratedUnknown
		profile.Version = SchemaV2
		profile.State = ProfileStateProvisional
		profile.Consecutive = 0
		migrated++
	}
	return migrated, nil
}

// Challenge 把会话画像置为待重新认证。
func (m *SignalMigrator) Challenge(sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	profileID, ok := m.sessions[sessionID]
	if !ok {
		return ErrSessionNotFound
	}
	profile, ok := m.profiles[profileID]
	if !ok {
		return ErrSessionNotFound
	}
	profile.State = ProfileStateChallenged
	profile.Consecutive = 0
	return nil
}

// Reset 删除用户的指定画像及其会话绑定。
func (m *SignalMigrator) Reset(userID, profileID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	profile, ok := m.profiles[profileID]
	if !ok || profile.UserID != userID {
		return ErrProfileNotFound
	}
	delete(m.profiles, profileID)
	for sessionID, boundProfileID := range m.sessions {
		if boundProfileID == profileID {
			delete(m.sessions, sessionID)
		}
	}
	return nil
}

// Profiles 返回用户的画像数量。
func (m *SignalMigrator) Profiles(userID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.profileCount(userID)
}

// Profile 按 ID 查询画像。
func (m *SignalMigrator) Profile(profileID string) (SignalProfile, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	profile, ok := m.profiles[profileID]
	if !ok {
		return SignalProfile{}, false
	}
	return cloneProfile(profile), true
}

// Snapshot 导出画像与会话绑定。
func (m *SignalMigrator) Snapshot() (ProfileState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ids := make([]string, 0, len(m.profiles))
	for id := range m.profiles {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	state := ProfileState{
		Profiles: make([]SignalProfile, 0, len(ids)),
		Sessions: cloneSessions(m.sessions),
		NextSeq:  m.seq,
	}
	for _, id := range ids {
		state.Profiles = append(state.Profiles, cloneProfile(m.profiles[id]))
	}
	return state, nil
}

// Restore 用给定视图覆盖内部状态。
func (m *SignalMigrator) Restore(state ProfileState) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	profiles := make(map[string]*SignalProfile, len(state.Profiles))
	for _, current := range state.Profiles {
		profile := cloneProfile(&current)
		profiles[profile.ID] = &profile
	}

	sessions := cloneSessions(state.Sessions)
	if state.Sessions == nil {
		sessions = make(map[string]string, len(state.Profiles))
		for _, profile := range state.Profiles {
			if profile.SessionID != "" {
				sessions[profile.SessionID] = profile.ID
			}
		}
	}

	m.profiles = profiles
	m.sessions = sessions
	m.seq = state.NextSeq
	return nil
}

func (m *SignalMigrator) profileCount(userID string) int {
	count := 0
	for _, profile := range m.profiles {
		if profile.UserID == userID {
			count++
		}
	}
	return count
}

func scoreSignals(profile, observed map[string]string) (float64, int, int) {
	totalWeight := 0
	matchedWeight := 0
	matched := 0
	missing := 0

	for key, weight := range signalWeights {
		baseline, present := profile[key]
		if !present {
			continue
		}
		totalWeight += weight

		value, present := observed[key]
		if !present || value == "" {
			missing++
			continue
		}
		if baseline != "" && baseline == value {
			matched++
			matchedWeight += weight
		}
	}

	if totalWeight == 0 {
		return 0, matched, missing
	}
	return float64(matchedWeight) / float64(totalWeight), matched, missing
}

func strongSignalsMatch(profile, observed map[string]string) bool {
	for _, key := range []string{SignalUA, SignalCanvas} {
		baseline, present := profile[key]
		if !present || baseline == "" {
			return false
		}
		value, present := observed[key]
		if !present || value == "" || value != baseline {
			return false
		}
	}
	return true
}

func cloneProfile(profile *SignalProfile) SignalProfile {
	cloned := *profile
	cloned.Signals = cloneSignals(profile.Signals)
	return cloned
}

func cloneSignals(signals map[string]string) map[string]string {
	if signals == nil {
		return nil
	}
	cloned := make(map[string]string, len(signals))
	for key, value := range signals {
		cloned[key] = value
	}
	return cloned
}

func cloneSessions(sessions map[string]string) map[string]string {
	if sessions == nil {
		return nil
	}
	cloned := make(map[string]string, len(sessions))
	for sessionID, profileID := range sessions {
		cloned[sessionID] = profileID
	}
	return cloned
}
