package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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
	cfg ChainConfig
}

func NewChainLink(cfg ChainConfig) *ChainLink {
	return &ChainLink{cfg: cfg}
}

func (c *ChainLink) RegisterSkill(skillID string) error {
	return errNotImplemented
}

func (c *ChainLink) SetRepeatLimit(skillID string, max int) error {
	return errNotImplemented
}

func (c *ChainLink) RegisterActor(actorID string) error {
	return errNotImplemented
}

func (c *ChainLink) AddEdge(from, to string) error {
	return errNotImplemented
}

func (c *ChainLink) Press(actorID, skillID string, at time.Time) (ChainStep, error) {
	return ChainStep{}, errNotImplemented
}

func (c *ChainLink) Allowed(actorID, skillID string) bool {
	return false
}

func (c *ChainLink) Depth(actorID string) int {
	return 0
}

func (c *ChainLink) PeakDepth(actorID string) int {
	return 0
}

func (c *ChainLink) Break(actorID, reason string) BreakResult {
	return BreakResult{}
}

func (c *ChainLink) Settle(actorID string) (ComboReward, error) {
	return ComboReward{}, errNotImplemented
}

func (c *ChainLink) Replay(actorID string, events []InputEvent) ([]ChainStep, error) {
	return nil, errNotImplemented
}
