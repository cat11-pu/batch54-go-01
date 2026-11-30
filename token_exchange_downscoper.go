package task

import (
	"errors"
	"time"
)

var errNotImplemented = errors.New("not implemented")

const (
	// MaxExchangeDepth caps how deep a token exchange chain may go.
	MaxExchangeDepth = 3
	// MaxChildTTL caps the lifetime of an exchanged token.
	MaxChildTTL = 900 * time.Second
	// IdempotencyWindow is how long a request key keeps returning the same child.
	IdempotencyWindow = 10 * time.Minute
)

var (
	ErrInvalidRequest  = errors.New("invalid exchange request")
	ErrScopeEscalation = errors.New("scope escalation")
	ErrExchangeDepth   = errors.New("exchange depth exceeded")
	ErrUnknownToken    = errors.New("unknown token")
	ErrRevoked         = errors.New("token revoked")
	ErrTokenExpired    = errors.New("token expired")
	ErrStateRollback   = errors.New("state rollback rejected")
)

// ExchangeRequest describes one downscoped token request.
type ExchangeRequest struct {
	Scopes     []string
	TTL        time.Duration
	RequestKey string
}

// ExchangedToken is one token in an exchange chain.
type ExchangedToken struct {
	JTI       string
	ParentJTI string
	Subject   string
	Scopes    []string
	IssuedAt  time.Time
	ExpiresAt time.Time
	Depth     int
	State     string
}

// Claims is the verified view of a token.
type Claims struct {
	Subject   string
	JTI       string
	Scopes    []string
	ExpiresAt time.Time
	Depth     int
}

// ExchangeState is the portable form of all chains and revocations.
type ExchangeState struct {
	Tokens   []ExchangedToken
	Revoked  map[string]bool
	Requests map[string]string
}

// Downscoper issues and exchanges tokens that narrow their parent's rights.
type Downscoper struct {
	clock func() time.Time
}

// NewDownscoper builds an empty exchange ledger driven by clock.
func NewDownscoper(clock func() time.Time) *Downscoper {
	return &Downscoper{clock: clock}
}

// Issue mints a root token for a subject.
func (d *Downscoper) Issue(subject string, scopes []string, ttl time.Duration) (ExchangedToken, error) {
	return ExchangedToken{}, errNotImplemented
}

// Exchange mints a child token whose rights are a subset of its parent.
func (d *Downscoper) Exchange(parent string, req ExchangeRequest) (ExchangedToken, error) {
	return ExchangedToken{}, errNotImplemented
}

// Verify checks a token and returns its claims.
func (d *Downscoper) Verify(child string) (Claims, error) {
	return Claims{}, errNotImplemented
}

// Revoke invalidates a token and every descendant, returning how many
// descendants were newly revoked.
func (d *Downscoper) Revoke(parentJTI string) int {
	return 0
}

// Descendants lists all descendants of a token in breadth-first order.
func (d *Downscoper) Descendants(jti string) []string {
	return nil
}

// Depth reports the exchange depth of a token, or -1 when unknown.
func (d *Downscoper) Depth(jti string) int {
	return -1
}

// Scopes returns the scopes carried by a token.
func (d *Downscoper) Scopes(jti string) ([]string, error) {
	return nil, errNotImplemented
}

// Status reports the lifecycle state of a token.
func (d *Downscoper) Status(jti string) (string, error) {
	return "", errNotImplemented
}

// Snapshot captures the full exchange ledger.
func (d *Downscoper) Snapshot() (ExchangeState, error) {
	return ExchangeState{}, errNotImplemented
}

// Restore replaces the ledger state with a previously captured snapshot.
func (d *Downscoper) Restore(state ExchangeState) error {
	return errNotImplemented
}
