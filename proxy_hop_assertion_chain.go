// Package task implements the per hop assertion chain of the proxy fleet:
// each hop signs the client address, its timestamp and the previous digest.
package task

import (
	"errors"
	"net/netip"
	"time"
)

// errNotImplemented marks behaviour that is still missing.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the hop chain.
var (
	ErrChainTooLong      = errors.New("hop chain is too long")
	ErrAssertionTooLarge = errors.New("hop assertion exceeds the size budget")
	ErrDuplicateHop      = errors.New("hop id is already present")
	ErrBadAssertion      = errors.New("hop assertion is not usable")
	ErrPrevMismatch      = errors.New("previous digest does not match the chain head")
	ErrUnknownKey        = errors.New("unknown key id")
	ErrNoTrustedHop      = errors.New("no trusted hop in the chain")
	ErrEmptyChain        = errors.New("hop chain is empty")
	ErrBadState          = errors.New("hop chain state is not usable")
)

// Signer signs the canonical bytes of one hop and names its key id.
type Signer interface {
	Kid() string
	Sign(msg []byte) ([]byte, error)
}

// HopAssertion is one hop's signed statement about the client it received
// traffic from.
type HopAssertion struct {
	HopID      string
	ClientAddr netip.Addr
	Kid        string
	Timestamp  time.Time
	PrevDigest []byte
	Signature  []byte
}

// ChainConfig bounds one hop chain.
type ChainConfig struct {
	MaxHops     int
	MaxHopBytes int
	SkewWindow  time.Duration
}

// TrustedChain is the contiguous suffix of hops that verified.
type TrustedChain struct {
	Hops       []HopAssertion
	ClientAddr netip.Addr
	Depth      int
}

// ChainState is a full snapshot of one hop chain.
type ChainState struct {
	Hops []HopAssertion
}

// ChainStats reports the chain size and the append counters.
type ChainStats struct {
	Hops      int
	Appended  uint64
	Rejected  uint64
	LastDepth int
}

// Chain holds the ordered assertions of one proxied connection.
type Chain struct {
	cfg ChainConfig
}

// NewChain builds an empty chain with the given limits.
func NewChain(cfg ChainConfig) *Chain {
	return &Chain{cfg: cfg}
}

// SetClientAddr records the peer address the next sealed hop should claim.
func (c *Chain) SetClientAddr(addr netip.Addr) error {
	return errNotImplemented
}

// Append adds one assertion to the chain after checking its linkage.
func (c *Chain) Append(a HopAssertion) error {
	return errNotImplemented
}

// Seal builds and signs the assertion of one hop on top of the current chain.
func (c *Chain) Seal(hopID string, signer Signer) (HopAssertion, error) {
	return HopAssertion{}, errNotImplemented
}

// Verify returns the contiguous trusted suffix of the chain.
func (c *Chain) Verify(lookup func(kid string) ([]byte, error), now time.Time) (TrustedChain, error) {
	return TrustedChain{}, errNotImplemented
}

// ClientAddr returns the client address proven by the last successful Verify.
func (c *Chain) ClientAddr() (netip.Addr, error) {
	return netip.Addr{}, errNotImplemented
}

// TrustDepth returns the trusted depth of the last Verify.
func (c *Chain) TrustDepth() int {
	return 0
}

// Reset drops every hop and the last verification result.
func (c *Chain) Reset() error {
	return errNotImplemented
}

// Hops copies the chain assertions in order.
func (c *Chain) Hops() []HopAssertion {
	return nil
}

// Snapshot copies the chain for persistence.
func (c *Chain) Snapshot() (ChainState, error) {
	return ChainState{}, errNotImplemented
}

// Restore replaces the chain with a persisted snapshot.
func (c *Chain) Restore(state ChainState) error {
	return errNotImplemented
}

// Stats returns the chain size and the append counters.
func (c *Chain) Stats() ChainStats {
	return ChainStats{}
}
