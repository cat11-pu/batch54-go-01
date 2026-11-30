package task

import (
	"errors"
	"sync"
	"time"
)

// Role is one group responsibility.
type Role string

// Supported roles.
const (
	RoleTank   Role = "tank"
	RoleHealer Role = "healer"
	RoleDPS    Role = "dps"
)

// Eligibility reason codes returned by Eligible.
const (
	ReasonOK      = "ok"
	ReasonLowILvl = "ilvl"
	ReasonLocked  = "locked"
	ReasonQueued  = "queued"
	ReasonInGroup = "ingroup"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidPlayer    = errors.New("invalid player id")
	ErrInvalidDungeon   = errors.New("invalid dungeon definition")
	ErrDungeonExists    = errors.New("dungeon already registered")
	ErrUnknownDungeon   = errors.New("unknown dungeon")
	ErrInvalidRole      = errors.New("invalid role")
	ErrItemLevelTooLow  = errors.New("item level below dungeon minimum")
	ErrAlreadyQueued    = errors.New("player already queued")
	ErrLocked           = errors.New("player locked out of dungeon")
	ErrLockExists       = errors.New("lock already active")
	ErrInvalidLock      = errors.New("invalid lock deadline")
	ErrNotQueued        = errors.New("player not queued")
	ErrNoGroup          = errors.New("not enough eligible players")
	ErrUnknownGroup     = errors.New("unknown group")
	ErrBackfillRejected = errors.New("backfill rejected")
	ErrPlayerOccupied   = errors.New("player already assigned to a group")
)

// Quota is the fixed role quota of one dungeon.
type Quota struct {
	Tank   int
	Healer int
	DPS    int
}

// DungeonInfo describes one dungeon.
type DungeonInfo struct {
	ID         string
	MinILvl    int
	Quota      Quota
	LockPeriod time.Duration
}

// QueueEntry is one waiting player.
type QueueEntry struct {
	PlayerID    string
	DungeonID   string
	Role        Role
	ILvl        int
	Seq         int
	LockedUntil time.Time
}

// RoleSlot is one filled slot of a group.
type RoleSlot struct {
	Role     Role
	PlayerID string
	ILvl     int
}

// Group is one formed party.
type Group struct {
	GroupID   string
	DungeonID string
	Slots     []RoleSlot
}

// MatchConfig configures a RoleMatcher.
type MatchConfig struct {
	MaxGroups int
}

// LockRecord is one active dungeon lock.
type LockRecord struct {
	PlayerID  string
	DungeonID string
	Until     time.Time
}

// MatchState is the exported state of a RoleMatcher.
type MatchState struct {
	Queues []QueueEntry
	Groups []Group
	Locks  []LockRecord
	Seq    int
}

// RoleMatcher assigns dungeon role slots.
type RoleMatcher struct {
	mu       sync.Mutex
	cfg      MatchConfig
	dungeons map[string]DungeonInfo
	queues   map[string][]QueueEntry
	groups   map[string]Group
	locks    map[string]LockRecord
	claimed  map[string]string
	seq      int
}

// NewRoleMatcher builds an empty matcher.
func NewRoleMatcher(cfg MatchConfig) *RoleMatcher {
	return &RoleMatcher{cfg: cfg}
}

// RegisterDungeon adds a dungeon definition.
func (m *RoleMatcher) RegisterDungeon(info DungeonInfo) error { return errNotImplemented }

// Queue puts one player into the waiting list of a dungeon.
func (m *RoleMatcher) Queue(playerID, dungeonID string, role Role, ilvl int) (QueueEntry, error) {
	return QueueEntry{}, errNotImplemented
}

// Form builds one group for a dungeon from the waiting list.
func (m *RoleMatcher) Form(dungeonID string) (Group, error) {
	return Group{}, errNotImplemented
}

// Lock records a periodic lockout for one player and dungeon.
func (m *RoleMatcher) Lock(playerID, dungeonID string, until time.Time) error {
	return errNotImplemented
}

// Eligible reports whether a player may enter a dungeon and why not.
func (m *RoleMatcher) Eligible(playerID, dungeonID string) (bool, string) {
	return false, ""
}

// Cancel removes every waiting entry of one player.
func (m *RoleMatcher) Cancel(playerID string) error { return errNotImplemented }

// Backfill adds one waiting player to an existing group.
func (m *RoleMatcher) Backfill(groupID string, playerID string) error {
	return errNotImplemented
}

// Group returns one formed group.
func (m *RoleMatcher) Group(groupID string) (Group, bool) { return Group{}, false }

// Queued lists the waiting entries of one dungeon in queue order.
func (m *RoleMatcher) Queued(dungeonID string) []QueueEntry { return nil }

// Pending reports whether one player is waiting somewhere.
func (m *RoleMatcher) Pending(playerID string) bool { return false }

// Snapshot exports the whole matcher state.
func (m *RoleMatcher) Snapshot() (MatchState, error) { return MatchState{}, errNotImplemented }

// Restore replaces the matcher state with a snapshot.
func (m *RoleMatcher) Restore(s MatchState) error { return errNotImplemented }
