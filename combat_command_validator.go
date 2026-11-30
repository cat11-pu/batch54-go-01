// Package task implements the combat command validator used inside one combat
// frame: cooldown, resource, range, facing, target liveness and seq replay.
package task

import (
	"errors"
	"math"
	"strconv"
	"sync"
	"time"
)

// Errors reported by the combat command validator.
var (
	ErrUnknownActor         = errors.New("unknown actor")
	ErrUnknownTarget        = errors.New("unknown target")
	ErrBadActor             = errors.New("actor definition is invalid")
	ErrActorExists          = errors.New("actor is already registered")
	ErrBadCommand           = errors.New("combat command is invalid")
	ErrTargetDead           = errors.New("target is not alive")
	ErrOutOfRange           = errors.New("target is out of range")
	ErrOutOfFacing          = errors.New("target is outside the facing arc")
	ErrInsufficientResource = errors.New("insufficient resource")
	ErrOnCooldown           = errors.New("skill is still cooling down")
	ErrQueueFull            = errors.New("verdict queue is full")
	ErrUnknownVerdict       = errors.New("unknown verdict")
	ErrVerdictClosed        = errors.New("verdict is already closed")
)

// Verdict codes reported for accepted and replayed commands.
const (
	CodeOK            = "ok"
	CodeBadCommand    = "bad command"
	CodeTargetDead    = "target dead"
	CodeOutOfRange    = "out of range"
	CodeOutOfFacing   = "out of facing"
	CodeNoResource    = "insufficient resource"
	CodeOnCooldown    = "on cooldown"
	CodeUnknownTarget = "unknown target"
)

// ActorID identifies one combatant.
type ActorID string

// Vec2 is a planar position on the combat map.
type Vec2 struct {
	X float64
	Y float64
}

// CombatCommand is one client command submitted for a combat frame.
type CombatCommand struct {
	Skill    string
	Cost     int
	Range    float64
	Cooldown time.Duration
	Target   ActorID
}

// Verdict is the decision issued for one combat command.
type Verdict struct {
	ID    string
	Actor ActorID
	Seq   uint64
	Skill string
	OK    bool
	Code  string
}

// ValidatorStats aggregates the verdict counters of one actor.
type ValidatorStats struct {
	Passed   int
	Rejected int
	Replayed int
}

// ValidatorConfig configures the combat command validator.
type ValidatorConfig struct {
	FacingArc  float64
	MaxPending int
}

type actorState struct {
	pos      Vec2
	facing   float64
	alive    bool
	resource int
}

// CommandVerdict validates combat commands for all actors of one arena.
type CommandVerdict struct {
	mu       sync.Mutex
	cfg      ValidatorConfig
	actors   map[ActorID]*actorState
	verdicts map[string]*verdictRecord
	seqs     map[ActorID]map[uint64]string
	cooldown map[ActorID]map[string]time.Time
	stats    map[ActorID]*ValidatorStats
	clock    time.Time
	pending  int
	nextID   uint64
}

type verdictRecord struct {
	verdict Verdict
	cost    int
	cool    time.Duration
	closed  bool
	err     error
}

// NewCommandVerdict builds an empty validator.
func NewCommandVerdict(cfg ValidatorConfig) *CommandVerdict {
	return &CommandVerdict{
		cfg:      cfg,
		actors:   make(map[ActorID]*actorState),
		verdicts: make(map[string]*verdictRecord),
		seqs:     make(map[ActorID]map[uint64]string),
		cooldown: make(map[ActorID]map[string]time.Time),
		stats:    make(map[ActorID]*ValidatorStats),
	}
}

// RegisterActor adds one combatant with hit points, resource and position.
func (c *CommandVerdict) RegisterActor(id string, hp int, resource int, at Vec2) error {
	if id == "" || hp < 0 || resource < 0 {
		return ErrBadActor
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	actor := ActorID(id)
	if _, ok := c.actors[actor]; ok {
		return ErrActorExists
	}
	c.actors[actor] = &actorState{
		pos:      at,
		alive:    true,
		resource: resource,
	}
	c.seqs[actor] = make(map[uint64]string)
	c.cooldown[actor] = make(map[string]time.Time)
	c.stats[actor] = &ValidatorStats{}
	return nil
}

// SetAlive toggles the liveness of one actor.
func (c *CommandVerdict) SetAlive(id string, alive bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	actor, ok := c.actors[ActorID(id)]
	if !ok {
		return ErrUnknownActor
	}
	actor.alive = alive
	return nil
}

// SetPosition moves one actor on the combat map.
func (c *CommandVerdict) SetPosition(id string, at Vec2) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	actor, ok := c.actors[ActorID(id)]
	if !ok {
		return ErrUnknownActor
	}
	actor.pos = at
	return nil
}

// SetFacing sets the facing angle of one actor in degrees.
func (c *CommandVerdict) SetFacing(id string, deg float64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	actor, ok := c.actors[ActorID(id)]
	if !ok {
		return ErrUnknownActor
	}
	actor.facing = deg
	return nil
}

// SyncClock sets the arena clock used for cooldown checks.
func (c *CommandVerdict) SyncClock(at time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clock = at
	return nil
}

// Submit validates one command and issues a verdict for the frame.
func (c *CommandVerdict) Submit(actorID string, cmd CombatCommand, seq uint64) (Verdict, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	actor := ActorID(actorID)
	if bySeq, ok := c.seqs[actor]; ok {
		if verdictID, dup := bySeq[seq]; dup {
			record := c.verdicts[verdictID]
			return record.verdict, record.err
		}
	}

	verdict, err := c.validate(actor, cmd)
	verdict.Seq = seq
	record := &verdictRecord{
		verdict: verdict,
		cost:    cmd.Cost,
		cool:    cmd.Cooldown,
		err:     err,
	}
	if err != nil {
		record.closed = true
		if st, ok := c.stats[actor]; ok {
			st.Rejected++
		}
	} else {
		if c.cfg.MaxPending > 0 && c.pending >= c.cfg.MaxPending {
			return Verdict{}, ErrQueueFull
		}
		c.pending++
		c.stats[actor].Passed++
	}

	c.nextID++
	record.verdict.ID = "verdict-" + strconv.FormatUint(c.nextID, 10)
	c.verdicts[record.verdict.ID] = record
	if _, ok := c.seqs[actor]; !ok {
		c.seqs[actor] = make(map[uint64]string)
	}
	c.seqs[actor][seq] = record.verdict.ID
	return record.verdict, err
}

// Check validates one command without issuing a verdict.
func (c *CommandVerdict) Check(actorID string, cmd CombatCommand) (Verdict, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.validate(ActorID(actorID), cmd)
}

// Apply commits one accepted verdict: resource and cooldown are consumed.
func (c *CommandVerdict) Apply(verdictID string, at time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	record, ok := c.verdicts[verdictID]
	if !ok {
		return ErrUnknownVerdict
	}
	if record.closed {
		return ErrVerdictClosed
	}
	actor := record.verdict.Actor
	state := c.actors[actor]
	if state.resource < record.cost {
		return ErrInsufficientResource
	}
	state.resource -= record.cost
	c.cooldown[actor][record.verdict.Skill] = at.Add(record.cool)
	record.closed = true
	c.pending--
	return nil
}

// Reject closes one verdict without applying it.
func (c *CommandVerdict) Reject(verdictID, code string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	record, ok := c.verdicts[verdictID]
	if !ok {
		return ErrUnknownVerdict
	}
	if record.closed {
		return ErrVerdictClosed
	}
	record.closed = true
	c.pending--
	return nil
}

// Replay validates a command sequence and returns the matching verdicts.
func (c *CommandVerdict) Replay(actorID string, cmds []CombatCommand) ([]Verdict, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	actor := ActorID(actorID)
	if _, ok := c.actors[actor]; !ok {
		return nil, ErrUnknownActor
	}
	verdicts := make([]Verdict, len(cmds))
	for i, cmd := range cmds {
		verdict, _ := c.validate(actor, cmd)
		verdicts[i] = verdict
	}
	c.stats[actor].Replayed += len(cmds)
	return verdicts, nil
}

// Stats returns the verdict counters of one actor.
func (c *CommandVerdict) Stats(actorID string) (ValidatorStats, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stats, ok := c.stats[ActorID(actorID)]
	if !ok {
		return ValidatorStats{}, ErrUnknownActor
	}
	return *stats, nil
}

// Resource reports the remaining resource of one actor.
func (c *CommandVerdict) Resource(actorID string) (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	state, ok := c.actors[ActorID(actorID)]
	if !ok {
		return 0, false
	}
	return state.resource, true
}

// CooldownUntil reports when one skill becomes usable again.
func (c *CommandVerdict) CooldownUntil(actorID, skill string) (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	skills, ok := c.cooldown[ActorID(actorID)]
	if !ok {
		return time.Time{}, false
	}
	until, ok := skills[skill]
	if !ok || !until.After(c.clock) {
		return time.Time{}, false
	}
	return until, true
}

// VerdictOf returns one issued verdict by id.
func (c *CommandVerdict) VerdictOf(verdictID string) (Verdict, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	record, ok := c.verdicts[verdictID]
	if !ok {
		return Verdict{}, false
	}
	return record.verdict, true
}

// validate runs the full command validation chain. Callers must hold c.mu.
func (c *CommandVerdict) validate(actor ActorID, cmd CombatCommand) (Verdict, error) {
	verdict := Verdict{Actor: actor, Skill: cmd.Skill}
	state, ok := c.actors[actor]
	if !ok {
		return verdict, ErrUnknownActor
	}
	if cmd.Skill == "" || cmd.Cost < 0 || cmd.Range < 0 || cmd.Cooldown < 0 {
		verdict.Code = CodeBadCommand
		return verdict, ErrBadCommand
	}
	target, ok := c.actors[cmd.Target]
	if !ok {
		verdict.Code = CodeUnknownTarget
		return verdict, ErrUnknownTarget
	}
	if !target.alive {
		verdict.Code = CodeTargetDead
		return verdict, ErrTargetDead
	}
	dx := target.pos.X - state.pos.X
	dy := target.pos.Y - state.pos.Y
	distance := math.Sqrt(dx*dx + dy*dy)
	if distance > cmd.Range {
		verdict.Code = CodeOutOfRange
		return verdict, ErrOutOfRange
	}
	if distance > 0 {
		bearing := normalizeDegrees(math.Atan2(dy, dx) * 180 / math.Pi)
		diff := math.Abs(normalizeDegrees(bearing - state.facing))
		if diff > c.cfg.FacingArc/2 {
			verdict.Code = CodeOutOfFacing
			return verdict, ErrOutOfFacing
		}
	}
	if until, ok := c.cooldown[actor][cmd.Skill]; ok && until.After(c.clock) {
		verdict.Code = CodeOnCooldown
		return verdict, ErrOnCooldown
	}
	if state.resource < cmd.Cost {
		verdict.Code = CodeNoResource
		return verdict, ErrInsufficientResource
	}
	verdict.OK = true
	verdict.Code = CodeOK
	return verdict, nil
}

// normalizeDegrees maps an angle to the half-open range [0, 360).
func normalizeDegrees(deg float64) float64 {
	deg = math.Mod(deg, 360)
	if deg < 0 {
		deg += 360
	}
	return deg
}
