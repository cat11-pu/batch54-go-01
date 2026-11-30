package task

import (
	"errors"
	"sync"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrNotScheduled 表示该榜单还没有登记衰减周期与扣分速率。
	ErrNotScheduled = errors.New("board not scheduled")
	// ErrBoardExists 表示同一榜单被重复登记。
	ErrBoardExists = errors.New("board already scheduled")
	// ErrInvalidPeriod 表示周期不是正数。
	ErrInvalidPeriod = errors.New("invalid period")
	// ErrInvalidRate 表示单周期扣分速率不是正数。
	ErrInvalidRate = errors.New("invalid decay rate")
	// ErrInvalidFloor 表示榜底分数不合法。
	ErrInvalidFloor = errors.New("invalid floor")
	// ErrInvalidScore 表示分数不合法。
	ErrInvalidScore = errors.New("invalid score")
	// ErrUnknownPlayer 表示玩家没有在该榜单上建立档案。
	ErrUnknownPlayer = errors.New("unknown player")
)

// DecayConfig 是构造 DecayClock 时携带的默认参数。
type DecayConfig struct {
	DefaultPeriod time.Duration
	DefaultRate   int
}

// DecayEvent 描述一次衰减结算写入账本的事件。
type DecayEvent struct {
	BoardID    string
	PlayerID   string
	Periods    int
	Delta      int
	ScoreAfter int
	At         time.Time
}

type playerState struct {
	score    int
	activeAt time.Time
	settled  int
}

type boardState struct {
	period  time.Duration
	rate    int
	floor   int
	players map[string]*playerState
}

// DecayClock 维护每个榜单的衰减周期、玩家分数与结算事件账本。
type DecayClock struct {
	cfg    DecayConfig
	mu     sync.Mutex
	boards map[string]*boardState
}

// NewDecayClock 构造一个 DecayClock。
func NewDecayClock(cfg DecayConfig) *DecayClock {
	return &DecayClock{cfg: cfg}
}

// Schedule 登记榜单的衰减周期与单周期扣分速率。
func (c *DecayClock) Schedule(boardID string, period time.Duration, rate int) error {
	return errNotImplemented
}

// Track 为玩家建立档案并记录最近活跃时间。
func (c *DecayClock) Track(boardID, playerID string, activeAt time.Time) error {
	return errNotImplemented
}

// SetScore 直接设置玩家当前分数。
func (c *DecayClock) SetScore(boardID, playerID string, score int) error {
	return errNotImplemented
}

// Score 返回玩家当前分数。
func (c *DecayClock) Score(boardID, playerID string) (int, error) {
	return 0, errNotImplemented
}

// SetFloor 设置榜单的分数下限。
func (c *DecayClock) SetFloor(boardID string, floor int) error {
	return errNotImplemented
}

// Floor 返回榜单当前的分数下限。
func (c *DecayClock) Floor(boardID string) int {
	return 0
}

// Sweep 对榜单上所有不活跃玩家做一次周期结算。
func (c *DecayClock) Sweep(boardID string, now time.Time) ([]DecayEvent, error) {
	return nil, errNotImplemented
}

// Resume 记录玩家重新活跃并返回其当前分数。
func (c *DecayClock) Resume(boardID, playerID string, at time.Time) (int, error) {
	return 0, errNotImplemented
}

// History 返回玩家最近的衰减事件，按时间从新到旧。
func (c *DecayClock) History(boardID, playerID string, limit int) ([]DecayEvent, error) {
	return nil, errNotImplemented
}

// Boards 返回已登记的榜单编号。
func (c *DecayClock) Boards() []string {
	return nil
}

// EventsSince 返回结算时刻不早于 since 的全部事件。
func (c *DecayClock) EventsSince(boardID string, since time.Time) []DecayEvent {
	return nil
}
