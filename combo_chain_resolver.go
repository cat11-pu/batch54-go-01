package task

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrActorNotFound = errors.New("actor not found")
	ErrActorExists   = errors.New("actor already registered")
	ErrInvalidActor  = errors.New("invalid actor")
	ErrSkillExists   = errors.New("skill already registered")
	ErrInvalidSkill  = errors.New("invalid skill")
	ErrUnknownSkill  = errors.New("unknown skill")
	ErrEdgeExists    = errors.New("edge already exists")
	ErrIllegalChain  = errors.New("illegal chain transition")
	ErrWindowExpired = errors.New("chain window expired")
	ErrEmptyChain    = errors.New("empty chain")
	ErrInvalidLimit  = errors.New("invalid repeat limit")
)

// ChainConfig 描述连段图的窗口与单技能重复上限。
type ChainConfig struct {
	Window       time.Duration
	RepeatLimits map[string]int
}

// InputEvent 是一条待重放的输入。
type InputEvent struct {
	SkillID string
	At      time.Time
}

// ChainStep 描述一次成功输入后的连段状态。
type ChainStep struct {
	ActorID string
	SkillID string
	Depth   int
	Score   int
	At      time.Time
}

// BreakResult 描述一次断连结算。
type BreakResult struct {
	Depth     int
	PeakDepth int
	Reason    string
	Score     int
}

// ComboReward 描述一次连段结算奖励。
type ComboReward struct {
	Steps     int
	PeakDepth int
	Score     int
}

// ChainLink 维护每个角色的连段图游标与深度。
type ChainLink struct {
	mu           sync.Mutex
	cfg          ChainConfig
	repeatLimits map[string]int
	skills       map[string]struct{}
	edges        map[string]map[string]struct{}
	actors       map[string]*chainState
}

type chainState struct {
	depth       int
	steps       int
	score       int
	peak        int
	lastSkill   string
	lastAt      time.Time
	skillCounts map[string]int
}

func NewChainLink(cfg ChainConfig) *ChainLink {
	limits := cloneLimits(cfg.RepeatLimits)
	cfg.RepeatLimits = limits
	return &ChainLink{
		cfg:          cfg,
		repeatLimits: limits,
		skills:       make(map[string]struct{}),
		edges:        make(map[string]map[string]struct{}),
		actors:       make(map[string]*chainState),
	}
}

func (c *ChainLink) RegisterSkill(skillID string) error {
	if skillID == "" {
		return ErrInvalidSkill
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	if _, exists := c.skills[skillID]; exists {
		return ErrSkillExists
	}
	c.skills[skillID] = struct{}{}
	return nil
}

func (c *ChainLink) SetRepeatLimit(skillID string, max int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	if _, exists := c.skills[skillID]; !exists {
		return ErrUnknownSkill
	}
	if max < 1 {
		return ErrInvalidLimit
	}
	c.repeatLimits[skillID] = max
	return nil
}

func (c *ChainLink) RegisterActor(actorID string) error {
	if actorID == "" {
		return ErrInvalidActor
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	if _, exists := c.actors[actorID]; exists {
		return ErrActorExists
	}
	c.actors[actorID] = newChainState()
	return nil
}

func (c *ChainLink) AddEdge(from, to string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	if _, exists := c.skills[from]; !exists {
		return ErrUnknownSkill
	}
	if _, exists := c.skills[to]; !exists {
		return ErrUnknownSkill
	}
	if _, exists := c.edges[from][to]; exists {
		return ErrEdgeExists
	}
	if c.edges[from] == nil {
		c.edges[from] = make(map[string]struct{})
	}
	c.edges[from][to] = struct{}{}
	return nil
}

func (c *ChainLink) Press(actorID, skillID string, at time.Time) (ChainStep, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	state, exists := c.actors[actorID]
	if !exists {
		return ChainStep{}, ErrActorNotFound
	}
	if _, exists := c.skills[skillID]; !exists {
		return ChainStep{}, ErrUnknownSkill
	}

	if state.depth > 0 {
		if at.Sub(state.lastAt) > c.cfg.Window {
			c.resetChainLocked(state)
			return ChainStep{}, ErrWindowExpired
		}
		if !c.hasEdgeLocked(state.lastSkill, skillID) {
			c.resetChainLocked(state)
			return ChainStep{}, ErrIllegalChain
		}
		if limit := c.repeatLimits[skillID]; limit > 0 && state.skillCounts[skillID] >= limit {
			c.resetChainLocked(state)
			return ChainStep{}, ErrIllegalChain
		}
	}

	state.depth++
	state.steps++
	stepScore := 10 * state.depth
	state.score += stepScore
	state.skillCounts[skillID]++
	state.lastSkill = skillID
	state.lastAt = at
	if state.depth > state.peak {
		state.peak = state.depth
	}

	return ChainStep{
		ActorID: actorID,
		SkillID: skillID,
		Depth:   state.depth,
		Score:   stepScore,
		At:      at,
	}, nil
}

func (c *ChainLink) Allowed(actorID, skillID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	state, exists := c.actors[actorID]
	if !exists {
		return false
	}
	if _, exists := c.skills[skillID]; !exists {
		return false
	}
	if state.depth == 0 {
		return true
	}
	if !c.hasEdgeLocked(state.lastSkill, skillID) {
		return false
	}
	limit := c.repeatLimits[skillID]
	return limit <= 0 || state.skillCounts[skillID] < limit
}

func (c *ChainLink) Depth(actorID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	if state, exists := c.actors[actorID]; exists {
		return state.depth
	}
	return 0
}

func (c *ChainLink) PeakDepth(actorID string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	if state, exists := c.actors[actorID]; exists {
		return state.peak
	}
	return 0
}

func (c *ChainLink) Break(actorID, reason string) BreakResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	state, exists := c.actors[actorID]
	if !exists {
		return BreakResult{}
	}
	result := BreakResult{
		Depth:     state.depth,
		PeakDepth: state.peak,
		Reason:    reason,
		Score:     state.score,
	}
	c.resetChainLocked(state)
	return result
}

func (c *ChainLink) Settle(actorID string) (ComboReward, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.initLocked()

	state, exists := c.actors[actorID]
	if !exists {
		return ComboReward{}, ErrActorNotFound
	}
	if state.depth == 0 {
		return ComboReward{}, ErrEmptyChain
	}

	reward := ComboReward{
		Steps:     state.steps,
		PeakDepth: state.peak,
		Score:     state.score,
	}
	c.resetChainLocked(state)
	return reward, nil
}

func (c *ChainLink) Replay(actorID string, events []InputEvent) ([]ChainStep, error) {
	c.mu.Lock()
	c.initLocked()
	if _, exists := c.actors[actorID]; !exists {
		c.mu.Unlock()
		return nil, ErrActorNotFound
	}
	replay := c.cloneForReplayLocked()
	c.mu.Unlock()

	steps := make([]ChainStep, 0, len(events))
	for _, event := range events {
		step, err := replay.Press(actorID, event.SkillID, event.At)
		if err != nil {
			return steps, err
		}
		steps = append(steps, step)
	}
	return steps, nil
}

func newChainState() *chainState {
	return &chainState{skillCounts: make(map[string]int)}
}

func cloneLimits(src map[string]int) map[string]int {
	dst := make(map[string]int, len(src))
	for skillID, limit := range src {
		dst[skillID] = limit
	}
	return dst
}

func (c *ChainLink) initLocked() {
	if c.skills == nil {
		c.skills = make(map[string]struct{})
	}
	if c.edges == nil {
		c.edges = make(map[string]map[string]struct{})
	}
	if c.actors == nil {
		c.actors = make(map[string]*chainState)
	}
	if c.repeatLimits == nil {
		c.repeatLimits = cloneLimits(c.cfg.RepeatLimits)
	}
}

func (c *ChainLink) hasEdgeLocked(from, to string) bool {
	_, exists := c.edges[from][to]
	return exists
}

func (c *ChainLink) resetChainLocked(state *chainState) {
	state.depth = 0
	state.steps = 0
	state.score = 0
	state.lastSkill = ""
	state.lastAt = time.Time{}
	state.skillCounts = make(map[string]int)
}

func (c *ChainLink) cloneForReplayLocked() *ChainLink {
	limits := cloneLimits(c.repeatLimits)
	cfg := c.cfg
	cfg.RepeatLimits = cloneLimits(limits)

	replay := &ChainLink{
		cfg:          cfg,
		repeatLimits: limits,
		skills:       make(map[string]struct{}, len(c.skills)),
		edges:        make(map[string]map[string]struct{}, len(c.edges)),
		actors:       make(map[string]*chainState, len(c.actors)),
	}
	for skillID := range c.skills {
		replay.skills[skillID] = struct{}{}
	}
	for from, targets := range c.edges {
		replay.edges[from] = make(map[string]struct{}, len(targets))
		for to := range targets {
			replay.edges[from][to] = struct{}{}
		}
	}
	for actorID := range c.actors {
		replay.actors[actorID] = newChainState()
	}
	return replay
}
