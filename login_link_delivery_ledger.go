package task

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	// MaxOutstandingLinks caps non-terminal links per account.
	MaxOutstandingLinks = 5
	// MaxResendsPerHour caps successful resends per account in one hour.
	MaxResendsPerHour = 3
	// ResendWindow is the sliding window used for the resend quota.
	ResendWindow = time.Hour
)

var (
	ErrInvalidInput        = errors.New("invalid input")
	ErrInvalidState        = errors.New("invalid link state")
	ErrLinkNotFound        = errors.New("link not found")
	ErrLinkConsumed        = errors.New("link already consumed")
	ErrLinkVoided          = errors.New("link voided")
	ErrAccountEpochChanged = errors.New("account epoch changed")
	ErrOutstandingLimit    = errors.New("outstanding link limit reached")
	ErrResendThrottled     = errors.New("resend throttled")
	ErrInvalidStatus       = errors.New("invalid receipt status")
	ErrStateRollback       = errors.New("state rollback rejected")
)

// Link lifecycle states.
const (
	stateCreated   = "created"
	stateQueued    = "queued"
	stateDelivered = "delivered"
	stateOpened    = "opened"
	stateConsumed  = "consumed"
	stateVoided    = "voided"
)

// Receipt statuses accepted by Receipt.
const (
	receiptDelivered = "delivered"
	receiptBounced   = "bounced"
)

// LoginLink is one one-time login link owned by an account.
type LoginLink struct {
	ID        string
	AccountID string
	Epoch     int
	Channel   string
	State     string
	CreatedAt time.Time
}

// Session is minted when a delivered link is consumed.
type Session struct {
	AccountID string
	Token     string
	Epoch     int
	IssuedAt  time.Time
}

// LinkState is the portable form of the whole ledger.
type LinkState struct {
	Links     []LoginLink
	Sequence  map[string]int
	ResendLog map[string][]time.Time
	Sessions  []Session
}

// LoginLinkLedger owns the delivery and redemption state of login links.
type LoginLinkLedger struct {
	clock func() time.Time

	mu       sync.Mutex
	links    map[string]LoginLink
	order    []string
	sequence map[string]int
	resend   map[string][]time.Time
	sessions []Session
}

// NewLoginLinkLedger builds an empty ledger driven by clock.
func NewLoginLinkLedger(clock func() time.Time) *LoginLinkLedger {
	if clock == nil {
		clock = time.Now
	}
	return &LoginLinkLedger{
		clock:    clock,
		links:    make(map[string]LoginLink),
		sequence: make(map[string]int),
		resend:   make(map[string][]time.Time),
	}
}

func isTerminal(state string) bool {
	return state == stateConsumed || state == stateVoided
}

func isOutstanding(state string) bool {
	switch state {
	case stateCreated, stateQueued, stateDelivered, stateOpened:
		return true
	}
	return false
}

func isKnownState(state string) bool {
	return isOutstanding(state) || isTerminal(state)
}

// outstandingLocked counts non-terminal links for accountID.
// Caller must hold l.mu.
func (l *LoginLinkLedger) outstandingLocked(accountID string) int {
	count := 0
	for _, id := range l.order {
		link := l.links[id]
		if link.AccountID == accountID && isOutstanding(link.State) {
			count++
		}
	}
	return count
}

// issueLocked creates a link for the account. Caller must hold l.mu and
// must have validated input and capacity already.
func (l *LoginLinkLedger) issueLocked(accountID string, epoch int, channel string) LoginLink {
	l.sequence[accountID]++
	link := LoginLink{
		ID:        fmt.Sprintf("ll-%s-%04d", accountID, l.sequence[accountID]),
		AccountID: accountID,
		Epoch:     epoch,
		Channel:   channel,
		State:     stateCreated,
		CreatedAt: l.clock(),
	}
	l.links[link.ID] = link
	l.order = append(l.order, link.ID)
	return link
}

// Issue creates a link bound to the account's current auth epoch.
func (l *LoginLinkLedger) Issue(accountID string, epoch int, channel string) (LoginLink, error) {
	if accountID == "" || epoch <= 0 || channel == "" {
		return LoginLink{}, ErrInvalidInput
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.outstandingLocked(accountID) >= MaxOutstandingLinks {
		return LoginLink{}, ErrOutstandingLimit
	}
	return l.issueLocked(accountID, epoch, channel), nil
}

// Queue marks a created link as handed to the delivery channel.
func (l *LoginLinkLedger) Queue(linkID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	link, ok := l.links[linkID]
	if !ok {
		return ErrLinkNotFound
	}
	if link.State != stateCreated {
		return ErrInvalidState
	}
	link.State = stateQueued
	l.links[linkID] = link
	return nil
}

// Receipt records the delivery outcome of a queued link.
func (l *LoginLinkLedger) Receipt(linkID, status string) error {
	if status != receiptDelivered && status != receiptBounced {
		return ErrInvalidStatus
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	link, ok := l.links[linkID]
	if !ok {
		return ErrLinkNotFound
	}
	if link.State != stateQueued {
		return ErrInvalidState
	}
	if status == receiptDelivered {
		link.State = stateDelivered
	} else {
		link.State = stateVoided
	}
	l.links[linkID] = link
	return nil
}

// Open prefetches a delivered link without consuming it.
func (l *LoginLinkLedger) Open(linkID string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	link, ok := l.links[linkID]
	if !ok {
		return 0, ErrLinkNotFound
	}
	if link.State != stateDelivered {
		return 0, ErrInvalidState
	}
	return link.Epoch, nil
}

// Consume redeems a delivered link once and returns a session.
func (l *LoginLinkLedger) Consume(linkID string, epoch int) (Session, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	link, ok := l.links[linkID]
	if !ok {
		return Session{}, ErrLinkNotFound
	}
	switch link.State {
	case stateConsumed:
		return Session{}, ErrLinkConsumed
	case stateVoided:
		return Session{}, ErrLinkVoided
	case stateDelivered:
	default:
		return Session{}, ErrInvalidState
	}
	if link.Epoch != epoch {
		link.State = stateVoided
		l.links[linkID] = link
		return Session{}, ErrAccountEpochChanged
	}
	link.State = stateConsumed
	l.links[linkID] = link
	session := Session{
		AccountID: link.AccountID,
		Token:     fmt.Sprintf("sess-%s-%d", link.ID, link.Epoch),
		Epoch:     link.Epoch,
		IssuedAt:  l.clock(),
	}
	l.sessions = append(l.sessions, session)
	return session, nil
}

// Resend issues a fresh link for an account under a rate limit.
func (l *LoginLinkLedger) Resend(accountID string) (LoginLink, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	epoch := 0
	channel := ""
	found := false
	for i := len(l.order) - 1; i >= 0 && !found; i-- {
		link := l.links[l.order[i]]
		if link.AccountID == accountID {
			epoch = link.Epoch
			channel = link.Channel
			found = true
		}
	}
	if !found {
		return LoginLink{}, ErrLinkNotFound
	}
	now := l.clock()
	cutoff := now.Add(-ResendWindow)
	kept := l.resend[accountID][:0]
	for _, at := range l.resend[accountID] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	l.resend[accountID] = kept
	if len(kept) >= MaxResendsPerHour {
		return LoginLink{}, ErrResendThrottled
	}
	if l.outstandingLocked(accountID) >= MaxOutstandingLinks {
		return LoginLink{}, ErrOutstandingLimit
	}
	link := l.issueLocked(accountID, epoch, channel)
	l.resend[accountID] = append(l.resend[accountID], now)
	return link, nil
}

// Void terminates a link that has not been consumed yet.
func (l *LoginLinkLedger) Void(linkID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	link, ok := l.links[linkID]
	if !ok {
		return ErrLinkNotFound
	}
	switch link.State {
	case stateConsumed:
		return ErrLinkConsumed
	case stateVoided:
		return ErrLinkVoided
	}
	link.State = stateVoided
	l.links[linkID] = link
	return nil
}

// Status reports the lifecycle state of one link.
func (l *LoginLinkLedger) Status(linkID string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	link, ok := l.links[linkID]
	if !ok {
		return "", ErrLinkNotFound
	}
	return link.State, nil
}

// Outstanding counts non-terminal links for one account.
func (l *LoginLinkLedger) Outstanding(accountID string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.outstandingLocked(accountID)
}

// Snapshot captures the full ledger state.
func (l *LoginLinkLedger) Snapshot() (LinkState, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	state := LinkState{
		Links:     make([]LoginLink, 0, len(l.order)),
		Sequence:  make(map[string]int, len(l.sequence)),
		ResendLog: make(map[string][]time.Time, len(l.resend)),
		Sessions:  make([]Session, len(l.sessions)),
	}
	for _, id := range l.order {
		state.Links = append(state.Links, l.links[id])
	}
	for account, seq := range l.sequence {
		state.Sequence[account] = seq
	}
	for account, log := range l.resend {
		state.ResendLog[account] = append([]time.Time(nil), log...)
	}
	copy(state.Sessions, l.sessions)
	return state, nil
}

// Restore replaces the ledger state with a previously captured snapshot.
func (l *LoginLinkLedger) Restore(state LinkState) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Validate the whole snapshot before touching the ledger.
	seen := make(map[string]bool, len(state.Links))
	for _, link := range state.Links {
		if link.ID == "" || link.AccountID == "" || !isKnownState(link.State) {
			return ErrInvalidInput
		}
		if seen[link.ID] {
			return ErrInvalidInput
		}
		seen[link.ID] = true
	}
	incoming := make(map[string]LoginLink, len(state.Links))
	for _, link := range state.Links {
		incoming[link.ID] = link
	}
	// Terminal links must never be rolled back by an older snapshot.
	for _, id := range l.order {
		current := l.links[id]
		if !isTerminal(current.State) {
			continue
		}
		next, ok := incoming[id]
		if !ok || next.State != current.State {
			return ErrStateRollback
		}
	}

	links := make(map[string]LoginLink, len(state.Links))
	order := make([]string, 0, len(state.Links))
	for _, link := range state.Links {
		links[link.ID] = link
		order = append(order, link.ID)
	}
	sequence := make(map[string]int, len(state.Sequence))
	for account, seq := range state.Sequence {
		sequence[account] = seq
	}
	resend := make(map[string][]time.Time, len(state.ResendLog))
	for account, log := range state.ResendLog {
		resend[account] = append([]time.Time(nil), log...)
	}
	sessions := make([]Session, len(state.Sessions))
	copy(sessions, state.Sessions)

	l.links = links
	l.order = order
	l.sequence = sequence
	l.resend = resend
	l.sessions = sessions
	return nil
}
