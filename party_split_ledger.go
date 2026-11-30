package task

import (
	"errors"
	"math/big"
	"sort"
	"sync"
	"time"
)

const (
	PotGold = "gold"
	PotExp  = "exp"

	DefaultHostCapacity = 32
)

var (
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
func (s *PartyShare) Join(partyID, memberID string) error {
	if partyID == "" {
		return ErrInvalidParty
	}
	if memberID == "" {
		return ErrInvalidMember
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, id := range s.join[partyID] {
		if id == memberID {
			return ErrMemberExists
		}
	}

	s.join[partyID] = append(s.join[partyID], memberID)
	if s.weights[partyID] == nil {
		s.weights[partyID] = make(map[string]int)
	}
	if _, ok := s.weights[partyID][memberID]; !ok {
		s.weights[partyID][memberID] = 0
	}
	return nil
}

// SetWeight sets a non-negative contribution weight for a member.
func (s *PartyShare) SetWeight(partyID, memberID string, weight int) error {
	if partyID == "" {
		return ErrInvalidParty
	}
	if memberID == "" {
		return ErrInvalidMember
	}
	if weight < 0 {
		return ErrInvalidWeight
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.hasMemberLocked(partyID, memberID) {
		return ErrUnknownMember
	}
	if s.weights[partyID] == nil {
		s.weights[partyID] = make(map[string]int)
	}
	s.weights[partyID][memberID] = weight
	return nil
}

// AddPot accumulates gold or exp into the party pot.
func (s *PartyShare) AddPot(partyID, kind string, amount int64) error {
	if partyID == "" {
		return ErrInvalidParty
	}
	if kind != PotGold && kind != PotExp {
		return ErrInvalidKind
	}
	if amount <= 0 {
		return ErrInvalidAmount
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pots[partyID] == nil {
		s.pots[partyID] = make(map[string]int64)
	}
	s.pots[partyID][kind] += amount
	return nil
}

// Distribute splits the current pots into shares for one round.
func (s *PartyShare) Distribute(partyID, roundID string) ([]ShareLine, error) {
	if roundID == "" {
		return nil, ErrInvalidRound
	}
	if partyID == "" {
		return nil, ErrInvalidParty
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if lines, ok := s.rounds[roundID]; ok {
		return cloneLines(lines), nil
	}

	recipients := s.recipientsLocked(partyID)
	if len(recipients) == 0 {
		return nil, ErrNoRecipients
	}

	totalWeight := new(big.Int)
	for _, r := range recipients {
		totalWeight.Add(totalWeight, big.NewInt(r.weight))
	}

	kinds := []string{PotGold, PotExp}
	amounts := make(map[string]map[string]int64, len(kinds))
	for _, kind := range kinds {
		amount := s.pots[partyID][kind]
		if amount <= 0 {
			continue
		}
		amounts[kind] = splitAmount(amount, recipients, totalWeight)
	}

	nextSeq := s.seq
	lines := make([]ShareLine, 0, len(recipients))
	offlineCount := 0
	for _, r := range recipients {
		for _, kind := range kinds {
			memberAmounts, ok := amounts[kind]
			if !ok {
				continue
			}
			nextSeq++
			line := ShareLine{
				RoundID:  roundID,
				PartyID:  partyID,
				MemberID: r.memberID,
				Kind:     kind,
				Amount:   memberAmounts[r.memberID],
				Seq:      nextSeq,
			}
			if s.offline[r.memberID] {
				line.Delivered = false
				offlineCount++
			} else {
				line.Delivered = true
			}
			lines = append(lines, line)
		}
	}

	if len(s.pending)+offlineCount > s.capacity {
		return nil, ErrQueueFull
	}

	s.seq = nextSeq
	if s.pots[partyID] == nil {
		s.pots[partyID] = make(map[string]int64)
	}
	for _, kind := range kinds {
		s.pots[partyID][kind] = 0
	}
	for _, line := range lines {
		if line.Delivered {
			s.balances[line.MemberID] += line.Amount
		} else {
			s.pending = append(s.pending, line)
		}
	}
	s.rounds[roundID] = cloneLines(lines)

	return cloneLines(lines), nil
}

// Pending lists the offline shares still waiting for delivery.
func (s *PartyShare) Pending(partyID string) ([]ShareLine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	lines := make([]ShareLine, 0)
	for _, line := range s.pending {
		if line.PartyID == partyID {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// Deliver hands one hosted share to its member.
func (s *PartyShare) Deliver(memberID string, line ShareLine) error {
	if memberID == "" {
		return ErrInvalidMember
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for i, pending := range s.pending {
		if pending.MemberID != memberID {
			continue
		}
		if !sameLine(pending, line) {
			continue
		}

		s.balances[memberID] += pending.Amount
		s.pending = append(s.pending[:i], s.pending[i+1:]...)
		s.markDeliveredLocked(pending)
		return nil
	}

	for _, recorded := range s.rounds[line.RoundID] {
		if recorded.Delivered && sameLine(recorded, line) && recorded.MemberID == memberID {
			return ErrAlreadyDelivered
		}
	}
	return ErrUnknownLine
}

// Audit returns the shares recorded for one round id.
func (s *PartyShare) Audit(roundID string) ([]ShareLine, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	lines, ok := s.rounds[roundID]
	if !ok {
		return nil, ErrUnknownRound
	}
	return cloneLines(lines), nil
}

// Balance returns the credited total of one member.
func (s *PartyShare) Balance(memberID string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.balances[memberID]
}

// SetOffline marks a member as offline or back online.
func (s *PartyShare) SetOffline(memberID string, offline bool) error {
	if memberID == "" {
		return ErrInvalidMember
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.hasMemberAnywhereLocked(memberID) {
		return ErrUnknownMember
	}
	s.offline[memberID] = offline
	return nil
}

// Snapshot returns a deep copy of the ledger state.
func (s *PartyShare) Snapshot() PartyState {
	s.mu.Lock()
	defer s.mu.Unlock()

	return PartyState{
		Balances:  cloneBalances(s.balances),
		Offline:   cloneOffline(s.offline),
		Pending:   cloneLines(s.pending),
		Rounds:    cloneRounds(s.rounds),
		Pots:      clonePots(s.pots),
		Weights:   cloneWeights(s.weights),
		JoinOrder: cloneJoinOrder(s.join),
		Seq:       s.seq,
	}
}

// Restore replaces the ledger state with a snapshot.
func (s *PartyShare) Restore(state PartyState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.balances = cloneBalances(state.Balances)
	s.offline = cloneOffline(state.Offline)
	s.pending = cloneLines(state.Pending)
	s.rounds = cloneRounds(state.Rounds)
	s.pots = clonePots(state.Pots)
	s.weights = cloneWeights(state.Weights)
	s.join = cloneJoinOrder(state.JoinOrder)
	s.seq = state.Seq
	return nil
}

type recipient struct {
	memberID string
	weight   int64
	index    int
}

func (s *PartyShare) recipientsLocked(partyID string) []recipient {
	members := s.join[partyID]
	weights := s.weights[partyID]
	out := make([]recipient, 0, len(members))
	for i, memberID := range members {
		weight := weights[memberID]
		if weight > 0 {
			out = append(out, recipient{memberID: memberID, weight: int64(weight), index: i})
		}
	}
	return out
}

func (s *PartyShare) hasMemberLocked(partyID, memberID string) bool {
	for _, id := range s.join[partyID] {
		if id == memberID {
			return true
		}
	}
	return false
}

func (s *PartyShare) hasMemberAnywhereLocked(memberID string) bool {
	for _, members := range s.join {
		for _, id := range members {
			if id == memberID {
				return true
			}
		}
	}
	return false
}

func (s *PartyShare) markDeliveredLocked(line ShareLine) {
	recorded := s.rounds[line.RoundID]
	for i := range recorded {
		if sameLine(recorded[i], line) {
			recorded[i].Delivered = true
			return
		}
	}
}

func splitAmount(amount int64, recipients []recipient, totalWeight *big.Int) map[string]int64 {
	type allocation struct {
		memberID  string
		remainder *big.Int
		index     int
	}

	amountBig := big.NewInt(amount)
	shares := make(map[string]int64, len(recipients))
	remaining := make([]allocation, 0, len(recipients))
	var distributed int64

	for _, r := range recipients {
		numerator := new(big.Int).Mul(amountBig, big.NewInt(r.weight))
		base := new(big.Int)
		remainder := new(big.Int)
		base.QuoRem(numerator, totalWeight, remainder)

		value := base.Int64()
		shares[r.memberID] = value
		distributed += value
		remaining = append(remaining, allocation{
			memberID:  r.memberID,
			remainder: remainder,
			index:     r.index,
		})
	}

	sort.SliceStable(remaining, func(i, j int) bool {
		cmp := remaining[i].remainder.Cmp(remaining[j].remainder)
		if cmp != 0 {
			return cmp > 0
		}
		return remaining[i].index < remaining[j].index
	})

	for i := int64(0); i < amount-distributed; i++ {
		shares[remaining[int(i)].memberID]++
	}
	return shares
}

func sameLine(a, b ShareLine) bool {
	return a.RoundID == b.RoundID &&
		a.PartyID == b.PartyID &&
		a.MemberID == b.MemberID &&
		a.Kind == b.Kind &&
		a.Amount == b.Amount
}

func cloneLines(lines []ShareLine) []ShareLine {
	if len(lines) == 0 {
		return []ShareLine{}
	}
	out := make([]ShareLine, len(lines))
	copy(out, lines)
	return out
}

func cloneBalances(src map[string]int64) map[string]int64 {
	out := make(map[string]int64, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func cloneOffline(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func cloneRounds(src map[string][]ShareLine) map[string][]ShareLine {
	out := make(map[string][]ShareLine, len(src))
	for k, v := range src {
		out[k] = cloneLines(v)
	}
	return out
}

func clonePots(src map[string]map[string]int64) map[string]map[string]int64 {
	out := make(map[string]map[string]int64, len(src))
	for partyID, pots := range src {
		copied := make(map[string]int64, len(pots))
		for kind, amount := range pots {
			copied[kind] = amount
		}
		out[partyID] = copied
	}
	return out
}

func cloneWeights(src map[string]map[string]int) map[string]map[string]int {
	out := make(map[string]map[string]int, len(src))
	for partyID, weights := range src {
		copied := make(map[string]int, len(weights))
		for memberID, weight := range weights {
			copied[memberID] = weight
		}
		out[partyID] = copied
	}
	return out
}

func cloneJoinOrder(src map[string][]string) map[string][]string {
	out := make(map[string][]string, len(src))
	for partyID, members := range src {
		copied := make([]string, len(members))
		copy(copied, members)
		out[partyID] = copied
	}
	return out
}
