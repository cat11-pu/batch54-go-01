package task

import (
	"errors"
	"sync"
	"time"
)

// LootMode selects how bids of one drop are collected.
type LootMode int

const (
	LootNeedGreed LootMode = iota + 1
	LootGreedOnly
)

// BidKind marks a bid as need or greed.
type BidKind int

const (
	BidNeed BidKind = iota + 1
	BidGreed
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidDrop    = errors.New("invalid drop id")
	ErrInvalidItem    = errors.New("invalid item id")
	ErrNoCandidates   = errors.New("no valid candidates")
	ErrInvalidTTL     = errors.New("invalid ttl")
	ErrInvalidMode    = errors.New("invalid loot mode")
	ErrDropExists     = errors.New("drop already open")
	ErrDropNotFound   = errors.New("drop not found")
	ErrNotCandidate   = errors.New("player not a candidate")
	ErrAlreadyBid     = errors.New("player already bid")
	ErrInvalidRoll    = errors.New("invalid roll")
	ErrNoBids         = errors.New("no bids recorded")
	ErrNotResolved    = errors.New("drop not resolved")
	ErrNotWinner      = errors.New("player did not win")
	ErrAlreadyClaimed = errors.New("drop already claimed")
	ErrExpired        = errors.New("drop expired")
	ErrPassed         = errors.New("player passed")
)

// Winner records the resolved winner of one drop.
type Winner struct {
	DropID   string
	ItemID   string
	PlayerID string
	Roll     int
	Kind     BidKind
	Seq      int
	At       time.Time
}

// BidView is the read-only view of one bid.
type BidView struct {
	PlayerID string
	Kind     BidKind
	Roll     int
	Seq      int
}

// LootBid is the persisted form of one bid.
type LootBid struct {
	PlayerID string
	Kind     BidKind
	Roll     int
	Seq      int
}

// LootDrop is the persisted state of one open or resolved drop.
type LootDrop struct {
	DropID     string
	ItemID     string
	Candidates []string
	Mode       LootMode
	Deadline   time.Time
	Bids       []LootBid
	Passed     []string
	Resolved   bool
	Winner     string
	WinnerRoll int
	WinnerKind BidKind
	WinnerSeq  int
	Claimed    bool
	Reclaimed  bool
}

// LootState is the full snapshot of the assigner.
type LootState struct {
	Drops []LootDrop
	Seq   int
}

// LootClaim tracks pickup rights, bids and claims for dropped items.
type LootClaim struct {
	mu    sync.Mutex
	clock func() time.Time
	drops map[string]*LootDrop
	seq   int
}

// NewLootClaim builds a claim tracker driven by the given clock.
func NewLootClaim(clock func() time.Time) *LootClaim {
	if clock == nil {
		clock = time.Now
	}
	return &LootClaim{clock: clock, drops: make(map[string]*LootDrop)}
}

// Open registers a new drop with its candidates and claim deadline.
func (l *LootClaim) Open(dropID, itemID string, candidates []string, mode LootMode, ttl time.Duration) error {
	return errNotImplemented
}

// Need records a need bid for a candidate.
func (l *LootClaim) Need(dropID, playerID string, roll int) error { return errNotImplemented }

// Greed records a greed bid for a candidate.
func (l *LootClaim) Greed(dropID, playerID string, roll int) error { return errNotImplemented }

// Pass removes a candidate from the current round and drops their bid.
func (l *LootClaim) Pass(dropID, playerID string) error { return errNotImplemented }

// Resolve computes the winner of a drop; repeated calls return the same winner.
func (l *LootClaim) Resolve(dropID string) (Winner, error) { return Winner{}, errNotImplemented }

// Claim hands the item to the resolved winner.
func (l *LootClaim) Claim(dropID, playerID string) error { return errNotImplemented }

// Expire reclaims drops whose TTL elapsed and reports them once.
func (l *LootClaim) Expire(now time.Time) []string { return nil }

// Bids lists the bids of a drop in enqueue order.
func (l *LootClaim) Bids(dropID string) ([]BidView, error) { return nil, errNotImplemented }

// Pending lists drop ids that are still open or resolved but unclaimed.
func (l *LootClaim) Pending() []string { return nil }

// Snapshot returns a deep copy of the assigner state.
func (l *LootClaim) Snapshot() LootState { return LootState{} }

// Restore replaces the assigner state with a snapshot.
func (l *LootClaim) Restore(s LootState) error { return errNotImplemented }
