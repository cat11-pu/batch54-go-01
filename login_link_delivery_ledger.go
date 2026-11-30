package task

import (
	"errors"
	"time"
)

var errNotImplemented = errors.New("not implemented")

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
}

// NewLoginLinkLedger builds an empty ledger driven by clock.
func NewLoginLinkLedger(clock func() time.Time) *LoginLinkLedger {
	return &LoginLinkLedger{clock: clock}
}

// Issue creates a link bound to the account's current auth epoch.
func (l *LoginLinkLedger) Issue(accountID string, epoch int, channel string) (LoginLink, error) {
	return LoginLink{}, errNotImplemented
}

// Queue marks a created link as handed to the delivery channel.
func (l *LoginLinkLedger) Queue(linkID string) error {
	return errNotImplemented
}

// Receipt records the delivery outcome of a queued link.
func (l *LoginLinkLedger) Receipt(linkID, status string) error {
	return errNotImplemented
}

// Open prefetches a delivered link without consuming it.
func (l *LoginLinkLedger) Open(linkID string) (int, error) {
	return 0, errNotImplemented
}

// Consume redeems a delivered link once and returns a session.
func (l *LoginLinkLedger) Consume(linkID string, epoch int) (Session, error) {
	return Session{}, errNotImplemented
}

// Resend issues a fresh link for an account under a rate limit.
func (l *LoginLinkLedger) Resend(accountID string) (LoginLink, error) {
	return LoginLink{}, errNotImplemented
}

// Void terminates a link that has not been consumed yet.
func (l *LoginLinkLedger) Void(linkID string) error {
	return errNotImplemented
}

// Status reports the lifecycle state of one link.
func (l *LoginLinkLedger) Status(linkID string) (string, error) {
	return "", errNotImplemented
}

// Outstanding counts non-terminal links for one account.
func (l *LoginLinkLedger) Outstanding(accountID string) int {
	return 0
}

// Snapshot captures the full ledger state.
func (l *LoginLinkLedger) Snapshot() (LinkState, error) {
	return LinkState{}, errNotImplemented
}

// Restore replaces the ledger state with a previously captured snapshot.
func (l *LoginLinkLedger) Restore(state LinkState) error {
	return errNotImplemented
}
