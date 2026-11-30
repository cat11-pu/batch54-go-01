package task

import (
	"errors"
	"sync"
	"time"
)

const (
	PotGold = "gold"
	PotExp  = "exp"

	DefaultHostCapacity = 32
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidParty     = errors.New("invalid party id")
	ErrInvalidMember    = errors.New("invalid member id")
	ErrMemberExists     = errors.New("member already joined")
	ErrUnknownMember    = errors.New("member not joined")
	ErrInvalidWeight    = errors.New("invalid weight")
	ErrInvalidKind      = errors.New("invalid pot kind")
	ErrInvalidAmount    = errors.New("invalid pot amount")
	ErrInvalidRound     = errors.New("invalid round id")
	ErrNoRecipients     = errors.New("no member with positive weight")
	ErrQueueFull        = errors.New("hosting queue full")
	ErrUnknownLine      = errors.New("delivery line not found")
	ErrAlreadyDelivered = errors.New("delivery line already delivered")
	ErrUnknownRound     = errors.New("round not found")
)

// ShareLine is one member share produced by Distribute or waiting for delivery.
type ShareLine struct {
	RoundID   string
	PartyID   string
	MemberID  string
	Kind      string
	Amount    int64
	Seq       int
	Delivered bool
}

// PartyState is the full snapshot of the ledger.
type PartyState struct {
	Balances  map[string]int64
	Offline   map[string]bool
	Pending   []ShareLine
	Rounds    map[string][]ShareLine
	Pots      map[string]map[string]int64
	Weights   map[string]map[string]int
	JoinOrder map[string][]string
	Seq       int
}

// PartyShare splits party pots by contribution weight and hosts offline shares.
type PartyShare struct {
	mu       sync.Mutex
	capacity int
	clock    func() time.Time
	balances map[string]int64
	offline  map[string]bool
	pending  []ShareLine
	rounds   map[string][]ShareLine
	pots     map[string]map[string]int64
	weights  map[string]map[string]int
	join     map[string][]string
	seq      int
}

// NewPartyShare builds a ledger with a bounded offline hosting queue.
func NewPartyShare(queueCap int, clock func() time.Time) *PartyShare {
	if queueCap <= 0 {
		queueCap = DefaultHostCapacity
	}
	if clock == nil {
		clock = time.Now
	}
	return &PartyShare{
		capacity: queueCap,
		clock:    clock,
		balances: make(map[string]int64),
		offline:  make(map[string]bool),
		rounds:   make(map[string][]ShareLine),
		pots:     make(map[string]map[string]int64),
		weights:  make(map[string]map[string]int),
		join:     make(map[string][]string),
	}
}

// Join adds a member to a party in join order.
func (s *PartyShare) Join(partyID, memberID string) error { return errNotImplemented }

// SetWeight sets a non-negative contribution weight for a member.
func (s *PartyShare) SetWeight(partyID, memberID string, weight int) error { return errNotImplemented }

// AddPot accumulates gold or exp into the party pot.
func (s *PartyShare) AddPot(partyID, kind string, amount int64) error { return errNotImplemented }

// Distribute splits the current pots into shares for one round.
func (s *PartyShare) Distribute(partyID, roundID string) ([]ShareLine, error) {
	return nil, errNotImplemented
}

// Pending lists the offline shares still waiting for delivery.
func (s *PartyShare) Pending(partyID string) ([]ShareLine, error) { return nil, errNotImplemented }

// Deliver hands one hosted share to its member.
func (s *PartyShare) Deliver(memberID string, line ShareLine) error { return errNotImplemented }

// Audit returns the shares recorded for one round id.
func (s *PartyShare) Audit(roundID string) ([]ShareLine, error) { return nil, errNotImplemented }

// Balance returns the credited total of one member.
func (s *PartyShare) Balance(memberID string) int64 { return 0 }

// SetOffline marks a member as offline or back online.
func (s *PartyShare) SetOffline(memberID string, offline bool) error { return errNotImplemented }

// Snapshot returns a deep copy of the ledger state.
func (s *PartyShare) Snapshot() PartyState { return PartyState{} }

// Restore replaces the ledger state with a snapshot.
func (s *PartyShare) Restore(state PartyState) error { return errNotImplemented }
