package task

import (
	"errors"
	"net/netip"
	"time"
)

var (
	errNotImplemented   = errors.New("not implemented")
	ErrInvalidHost      = errors.New("invalid host")
	ErrNotMetadata      = errors.New("not metadata endpoint")
	ErrUnknownKind      = errors.New("unknown endpoint kind")
	ErrInvalidMethod    = errors.New("invalid method")
	ErrInvalidAudience  = errors.New("invalid audience")
	ErrTokenInvalid     = errors.New("token invalid")
	ErrTokenAudience    = errors.New("token audience mismatch")
	ErrTokenStale       = errors.New("token stale")
	ErrMetadataRedirect = errors.New("metadata redirect")
	ErrTooManyHops      = errors.New("too many hops")
	ErrInvalidHop       = errors.New("invalid hop")
)

// Kind classifies one metadata endpoint family.
type Kind int

const (
	KindUnknown Kind = iota
	KindIMDSv1
	KindIMDSv2
	KindGCP
	KindECS
)

func (k Kind) String() string { return "" }

// MetadataEndpoint is the normalized identity of one metadata target.
type MetadataEndpoint struct {
	Kind   Kind
	Vendor string
	Host   string
	Addr   netip.Addr
}

// Token is one session token issued by the guard.
type Token struct {
	Value    string
	Audience string
	Epoch    int
}

func (t Token) Redacted() string { return "" }

// Hop is one step of an outbound redirect chain.
type Hop struct {
	Status   int
	Location string
}

// Endpoint is one entry of the immutable endpoint snapshot.
type Endpoint struct {
	Kind Kind
	Host string
	Addr netip.Addr
}

// GuardConfig tunes the per-request redirect budget.
type GuardConfig struct {
	MaxHops int
}

// Guard is stateless apart from the immutable endpoint and key snapshots.
type Guard struct {
	cfg GuardConfig
}

func NewGuard(cfg GuardConfig) *Guard { return &Guard{cfg: cfg} }

func (g *Guard) Classify(raw string) (MetadataEndpoint, error) {
	return MetadataEndpoint{}, errNotImplemented
}

func (g *Guard) Normalize(host string) (netip.Addr, error) {
	return netip.Addr{}, errNotImplemented
}

func (g *Guard) RequireToken(kind Kind, method string) (bool, error) {
	return false, errNotImplemented
}

func (g *Guard) IssueToken(audience string) (Token, error) {
	return Token{}, errNotImplemented
}

func (g *Guard) VerifyToken(t Token, audience string) error { return errNotImplemented }

func (g *Guard) CheckHop(hop Hop) error { return errNotImplemented }

func (g *Guard) CheckChain(hops []Hop) error { return errNotImplemented }

func (g *Guard) Scrub(text string) string { return "" }

func (g *Guard) Endpoints() []Endpoint { return nil }

func (g *Guard) Rotate(now time.Time) error { return errNotImplemented }

func (g *Guard) HopBudget() int { return 0 }
