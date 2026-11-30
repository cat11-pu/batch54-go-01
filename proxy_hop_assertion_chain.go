// Package task implements the per hop assertion chain of the proxy fleet:
// each hop signs the client address, its timestamp and the previous digest.
package task

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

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
	mu sync.Mutex

	cfg ChainConfig

	hops []HopAssertion
	head []byte

	clientAddr netip.Addr
	hasClient  bool

	trustedAddr netip.Addr
	trustDepth  int
	hasTrusted  bool

	appended uint64
	rejected uint64
}

// NewChain builds an empty chain with the given limits.
func NewChain(cfg ChainConfig) *Chain {
	return &Chain{cfg: cfg}
}

// SetClientAddr records the peer address the next sealed hop should claim.
func (c *Chain) SetClientAddr(addr netip.Addr) error {
	if !addr.IsValid() {
		return ErrBadAssertion
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clientAddr = addr
	c.hasClient = true
	return nil
}

// Append adds one assertion to the chain after checking its linkage.
func (c *Chain) Append(a HopAssertion) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.appendLocked(a); err != nil {
		c.rejected++
		return err
	}
	c.appended++
	return nil
}

// Seal builds and signs the assertion of one hop on top of the current chain.
func (c *Chain) Seal(hopID string, signer Signer) (HopAssertion, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if hopID == "" || signer == nil {
		return HopAssertion{}, ErrBadAssertion
	}
	if c.hasHopID(hopID) {
		return HopAssertion{}, ErrDuplicateHop
	}
	if !c.hasClient || !c.clientAddr.IsValid() {
		return HopAssertion{}, ErrBadAssertion
	}
	if len(c.hops) >= c.cfg.MaxHops {
		return HopAssertion{}, ErrChainTooLong
	}

	prev := cloneBytes(c.head)
	a := HopAssertion{
		HopID:      hopID,
		ClientAddr: c.clientAddr,
		Kid:        signer.Kid(),
		Timestamp:  time.Now(),
		PrevDigest: prev,
	}
	sig, err := signer.Sign(canonicalBytes(a))
	if err != nil {
		return HopAssertion{}, err
	}
	if hopBytes(a.HopID, sig, prev) > c.cfg.MaxHopBytes {
		return HopAssertion{}, ErrAssertionTooLarge
	}
	a.Signature = cloneBytes(sig)
	return a, nil
}

// Verify returns the contiguous trusted suffix of the chain.
func (c *Chain) Verify(lookup func(kid string) ([]byte, error), now time.Time) (TrustedChain, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.clearTrust()

	if len(c.hops) == 0 {
		return TrustedChain{}, ErrEmptyChain
	}

	last := len(c.hops) - 1
	headKey, err := lookupKey(lookup, c.hops[last].Kid)
	if err != nil {
		return TrustedChain{}, ErrUnknownKey
	}
	if !verifyHop(headKey, c.hops[last]) || !withinSkew(c.hops[last], now, c.cfg.SkewWindow) {
		return TrustedChain{}, ErrNoTrustedHop
	}

	trusted := []HopAssertion{cloneAssertion(c.hops[last])}
	expectedPrev := c.hops[last].PrevDigest

	for i := last - 1; i >= 0; i-- {
		h := c.hops[i]
		key, lookupErr := lookupKey(lookup, h.Kid)
		if lookupErr != nil || !verifyHop(key, h) {
			break
		}
		if !bytes.Equal(assertionDigest(h), expectedPrev) {
			break
		}
		if !withinSkew(h, now, c.cfg.SkewWindow) {
			break
		}

		trusted = append(trusted, cloneAssertion(h))
		expectedPrev = h.PrevDigest
	}

	ordered := make([]HopAssertion, len(trusted))
	for i := range trusted {
		ordered[len(trusted)-1-i] = trusted[i]
	}

	result := TrustedChain{
		Hops:       ordered,
		ClientAddr: ordered[0].ClientAddr,
		Depth:      len(ordered),
	}
	c.trustedAddr = result.ClientAddr
	c.trustDepth = result.Depth
	c.hasTrusted = true
	return cloneTrustedChain(result), nil
}

// ClientAddr returns the client address proven by the last successful Verify.
func (c *Chain) ClientAddr() (netip.Addr, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.hasTrusted || !c.trustedAddr.IsValid() {
		return netip.Addr{}, ErrNoTrustedHop
	}
	return c.trustedAddr, nil
}

// TrustDepth returns the trusted depth of the last Verify.
func (c *Chain) TrustDepth() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.trustDepth
}

// Reset drops every hop and the last verification result.
func (c *Chain) Reset() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hops = nil
	c.head = nil
	c.clientAddr = netip.Addr{}
	c.hasClient = false
	c.clearTrust()
	return nil
}

// Hops copies the chain assertions in order.
func (c *Chain) Hops() []HopAssertion {
	c.mu.Lock()
	defer c.mu.Unlock()
	return cloneHops(c.hops)
}

// Snapshot copies the chain for persistence.
func (c *Chain) Snapshot() (ChainState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return ChainState{Hops: cloneHops(c.hops)}, nil
}

// Restore replaces the chain with a persisted snapshot.
func (c *Chain) Restore(state ChainState) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	hops := cloneHops(state.Hops)
	if !c.validState(hops) {
		return ErrBadState
	}

	c.hops = hops
	c.head = nil
	if len(hops) > 0 {
		c.head = assertionDigest(hops[len(hops)-1])
	}
	c.clientAddr = netip.Addr{}
	c.hasClient = false
	c.clearTrust()
	return nil
}

// Stats returns the chain size and the append counters.
func (c *Chain) Stats() ChainStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return ChainStats{
		Hops:      len(c.hops),
		Appended:  c.appended,
		Rejected:  c.rejected,
		LastDepth: c.trustDepth,
	}
}

func (c *Chain) appendLocked(a HopAssertion) error {
	if a.HopID == "" || !a.ClientAddr.IsValid() {
		return ErrBadAssertion
	}
	if c.hasHopID(a.HopID) {
		return ErrDuplicateHop
	}
	if hopBytes(a.HopID, a.Signature, a.PrevDigest) > c.cfg.MaxHopBytes {
		return ErrAssertionTooLarge
	}
	if !bytes.Equal(a.PrevDigest, c.head) {
		return ErrPrevMismatch
	}
	if len(c.hops) >= c.cfg.MaxHops {
		return ErrChainTooLong
	}

	stored := cloneAssertion(a)
	c.hops = append(c.hops, stored)
	c.head = assertionDigest(stored)
	return nil
}

func (c *Chain) hasHopID(hopID string) bool {
	for i := range c.hops {
		if c.hops[i].HopID == hopID {
			return true
		}
	}
	return false
}

func (c *Chain) clearTrust() {
	c.trustedAddr = netip.Addr{}
	c.trustDepth = 0
	c.hasTrusted = false
}

func (c *Chain) validState(hops []HopAssertion) bool {
	if len(hops) > c.cfg.MaxHops {
		return false
	}

	seen := make(map[string]struct{}, len(hops))
	var prev []byte
	for i := range hops {
		h := hops[i]
		if h.HopID == "" || !h.ClientAddr.IsValid() {
			return false
		}
		if _, ok := seen[h.HopID]; ok {
			return false
		}
		seen[h.HopID] = struct{}{}
		if hopBytes(h.HopID, h.Signature, h.PrevDigest) > c.cfg.MaxHopBytes {
			return false
		}
		if !bytes.Equal(h.PrevDigest, prev) {
			return false
		}
		prev = assertionDigest(h)
	}
	return true
}

func lookupKey(lookup func(kid string) ([]byte, error), kid string) ([]byte, error) {
	if lookup == nil {
		return nil, errors.New("no key lookup")
	}
	return lookup(kid)
}

func verifyHop(key []byte, a HopAssertion) bool {
	return ed25519.Verify(key, canonicalBytes(a), a.Signature)
}

func withinSkew(a HopAssertion, now time.Time, window time.Duration) bool {
	delta := a.Timestamp.Sub(now)
	if delta < 0 {
		delta = -delta
	}
	return delta <= window
}

func hopBytes(hopID string, signature, prevDigest []byte) int {
	return len(hopID) + len(signature) + len(prevDigest)
}

func canonicalBytes(a HopAssertion) []byte {
	return []byte(a.HopID + "\n" +
		a.ClientAddr.String() + "\n" +
		strconv.FormatInt(a.Timestamp.Unix(), 10) + "\n" +
		hex.EncodeToString(a.PrevDigest))
}

func assertionDigest(a HopAssertion) []byte {
	sum := sha256.Sum256(canonicalBytes(a))
	return sum[:]
}

func cloneBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

func cloneAssertion(a HopAssertion) HopAssertion {
	a.PrevDigest = cloneBytes(a.PrevDigest)
	a.Signature = cloneBytes(a.Signature)
	return a
}

func cloneHops(hops []HopAssertion) []HopAssertion {
	if hops == nil {
		return nil
	}
	out := make([]HopAssertion, len(hops))
	for i := range hops {
		out[i] = cloneAssertion(hops[i])
	}
	return out
}

func cloneTrustedChain(t TrustedChain) TrustedChain {
	t.Hops = cloneHops(t.Hops)
	return t
}
