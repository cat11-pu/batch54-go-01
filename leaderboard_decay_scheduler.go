package task

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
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
	score     int
	activeAt  time.Time
	settledAt time.Time
	events    []DecayEvent
}

type boardState struct {
	period  time.Duration
	rate    int
	floor   int
	players map[string]*playerState
	events  []DecayEvent
}

// DecayClock 维护每个榜单的衰减周期、玩家分数与结算事件账本。
type DecayClock struct {
	cfg    DecayConfig
	mu     sync.Mutex
	boards map[string]*boardState
}

// NewDecayClock 构造一个 DecayClock。
func NewDecayClock(cfg DecayConfig) *DecayClock {
	return &DecayClock{
		cfg:    cfg,
		boards: make(map[string]*boardState),
	}
}

// Schedule 登记榜单的衰减周期与单周期扣分速率。
func (c *DecayClock) Schedule(boardID string, period time.Duration, rate int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.boards[boardID]; ok {
		return ErrBoardExists
	}
	if period <= 0 {
		return ErrInvalidPeriod
	}
	if rate <= 0 {
		return ErrInvalidRate
	}

	c.boards[boardID] = &boardState{
		period:  period,
		rate:    rate,
		players: make(map[string]*playerState),
	}
	return nil
}

// Track 为玩家建立档案并记录最近活跃时间。
func (c *DecayClock) Track(boardID, playerID string, activeAt time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return ErrNotScheduled
	}

	player, ok := board.players[playerID]
	if !ok {
		board.players[playerID] = &playerState{
			activeAt:  activeAt,
			settledAt: activeAt,
		}
		return nil
	}

	player.touch(activeAt)
	return nil
}

// SetScore 直接设置玩家当前分数。
func (c *DecayClock) SetScore(boardID, playerID string, score int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return ErrNotScheduled
	}
	if score < 0 {
		return ErrInvalidScore
	}

	player, ok := board.players[playerID]
	if !ok {
		return ErrUnknownPlayer
	}
	player.score = score
	return nil
}

// Score 返回玩家当前分数。
func (c *DecayClock) Score(boardID, playerID string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return 0, ErrNotScheduled
	}

	player, ok := board.players[playerID]
	if !ok {
		return 0, ErrUnknownPlayer
	}
	return player.score, nil
}

// SetFloor 设置榜单的分数下限。
func (c *DecayClock) SetFloor(boardID string, floor int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return ErrNotScheduled
	}
	if floor < 0 {
		return ErrInvalidFloor
	}
	board.floor = floor
	return nil
}

// Floor 返回榜单当前的分数下限。
func (c *DecayClock) Floor(boardID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return 0
	}
	return board.floor
}

// Sweep 对榜单上所有不活跃玩家做一次周期结算。
func (c *DecayClock) Sweep(boardID string, now time.Time) ([]DecayEvent, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return nil, ErrNotScheduled
	}

	playerIDs := make([]string, 0, len(board.players))
	for playerID := range board.players {
		playerIDs = append(playerIDs, playerID)
	}
	sort.Strings(playerIDs)

	events := make([]DecayEvent, 0)
	for _, playerID := range playerIDs {
		player := board.players[playerID]
		if !now.After(player.settledAt) {
			continue
		}

		periods := int(now.Sub(player.settledAt) / board.period)
		if periods <= 0 {
			continue
		}

		// Consume every complete period even when the score is already at the
		// floor, so raising the score later cannot revive old settlement debt.
		player.settledAt = player.settledAt.Add(time.Duration(periods) * board.period)

		available := player.score - board.floor
		if available <= 0 {
			continue
		}

		delta := available
		if periods <= available/board.rate {
			delta = periods * board.rate
		}
		if delta <= 0 {
			continue
		}

		player.score -= delta
		event := DecayEvent{
			BoardID:    boardID,
			PlayerID:   playerID,
			Periods:    periods,
			Delta:      delta,
			ScoreAfter: player.score,
			At:         now,
		}
		events = append(events, event)
		player.events = append(player.events, event)
		board.events = append(board.events, event)
	}

	return events, nil
}

// Resume 记录玩家重新活跃并返回其当前分数。
func (c *DecayClock) Resume(boardID, playerID string, at time.Time) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return 0, ErrNotScheduled
	}

	player, ok := board.players[playerID]
	if !ok {
		return 0, ErrUnknownPlayer
	}

	player.touch(at)
	return player.score, nil
}

// History 返回玩家最近的衰减事件，按时间从新到旧。
func (c *DecayClock) History(boardID, playerID string, limit int) ([]DecayEvent, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return nil, ErrNotScheduled
	}

	player, ok := board.players[playerID]
	if !ok {
		return nil, ErrUnknownPlayer
	}

	type indexedEvent struct {
		event DecayEvent
		index int
	}
	indexed := make([]indexedEvent, len(player.events))
	for i, event := range player.events {
		indexed[i] = indexedEvent{event: event, index: i}
	}
	sort.Slice(indexed, func(i, j int) bool {
		if indexed[i].event.At.Equal(indexed[j].event.At) {
			return indexed[i].index > indexed[j].index
		}
		return indexed[i].event.At.After(indexed[j].event.At)
	})

	n := len(indexed)
	if limit > 0 && limit < n {
		n = limit
	}
	history := make([]DecayEvent, n)
	for i := 0; i < n; i++ {
		history[i] = indexed[i].event
	}
	return history, nil
}

// Boards 返回已登记的榜单编号。
func (c *DecayClock) Boards() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	boards := make([]string, 0, len(c.boards))
	for boardID := range c.boards {
		boards = append(boards, boardID)
	}
	sort.Strings(boards)
	return boards
}

// EventsSince 返回结算时刻不早于 since 的全部事件。
func (c *DecayClock) EventsSince(boardID string, since time.Time) []DecayEvent {
	c.mu.Lock()
	defer c.mu.Unlock()

	board, ok := c.boards[boardID]
	if !ok {
		return []DecayEvent{}
	}

	events := make([]DecayEvent, 0, len(board.events))
	for _, event := range board.events {
		if !event.At.Before(since) {
			events = append(events, event)
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		return events[i].At.Before(events[j].At)
	})
	return events
}

func (p *playerState) touch(at time.Time) {
	if !at.After(p.activeAt) {
		return
	}
	p.activeAt = at
	if at.After(p.settledAt) {
		p.settledAt = at
	}
}
