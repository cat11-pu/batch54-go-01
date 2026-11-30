package task

import (
	"errors"
	"net/netip"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidInput  = errors.New("invalid input")
	ErrPoolExhausted = errors.New("pool exhausted")
	ErrOfferMismatch = errors.New("offer mismatch")
	ErrOfferExpired  = errors.New("offer expired")
	ErrUnknownLease  = errors.New("unknown lease")
	ErrDeclined      = errors.New("address declined")
	ErrReserved      = errors.New("address reserved")
)

// LeaseState reports the lifecycle state of a lease.
type LeaseState int

const (
	LeaseOffered LeaseState = iota
	LeaseBound
)

// LeaseOffer is one outstanding OFFER handed to a client.
type LeaseOffer struct {
	IP        netip.Addr
	MAC       string
	OfferedAt time.Time
	ExpiresAt time.Time
}

// Lease is one bound address assignment.
type Lease struct {
	IP        netip.Addr
	MAC       string
	ExpiresAt time.Time
	State     LeaseState
}

// RequestOptions carries client preferences for one DISCOVER.
type RequestOptions struct {
	Hostname  string
	Requested netip.Addr
}

// PoolConfig describes the managed address pool.
type PoolConfig struct {
	Subnet      netip.Prefix
	Reserved    []netip.Addr
	Excluded    []netip.Addr
	LeaseTTL    time.Duration
	OfferTTL    time.Duration
	DeclineTTL  time.Duration
	MaxDeclined int
}

// PoolStats is a point-in-time view of the pool.
type PoolStats struct {
	Total     int
	Available int
	Offered   int
	Bound     int
	Declined  int
}

// Pool tracks DHCPv4 address assignments for one subnet.
type Pool struct {
	cfg PoolConfig
}

// NewPool builds an empty pool for the configured subnet.
func NewPool(cfg PoolConfig) *Pool {
	return &Pool{cfg: cfg}
}

// Discover allocates or reuses an address offer for a client.
func (p *Pool) Discover(mac string, opts RequestOptions, now time.Time) (LeaseOffer, error) {
	return LeaseOffer{}, errNotImplemented
}

// Request confirms a previously offered address.
func (p *Pool) Request(mac string, offered netip.Addr, now time.Time) (Lease, error) {
	return Lease{}, errNotImplemented
}

// Renew extends one existing lease for the same client.
func (p *Pool) Renew(ip netip.Addr, mac string, now time.Time) (Lease, error) {
	return Lease{}, errNotImplemented
}

// Release returns one bound address to the pool.
func (p *Pool) Release(ip netip.Addr) error {
	return errNotImplemented
}

// Decline quarantines an address until the given deadline.
func (p *Pool) Decline(ip netip.Addr, until time.Time) error {
	return errNotImplemented
}

// Sweep reclaims expired offers and leases.
func (p *Pool) Sweep(now time.Time) int {
	return 0
}

// Available reports the number of assignable addresses.
func (p *Pool) Available() int {
	return 0
}

// OfferOf reports the outstanding offer of one client.
func (p *Pool) OfferOf(mac string) (netip.Addr, bool) {
	return netip.Addr{}, false
}

// DeclineUntil reports the quarantine deadline of an address.
func (p *Pool) DeclineUntil(ip netip.Addr) (time.Time, bool) {
	return time.Time{}, false
}

// Reserve marks one address as never assignable.
func (p *Pool) Reserve(ip netip.Addr) error {
	return errNotImplemented
}

// Stats returns a point-in-time pool view.
func (p *Pool) Stats() PoolStats {
	return PoolStats{}
}

// Snapshot serializes the pool state.
func (p *Pool) Snapshot() ([]byte, error) {
	return nil, errNotImplemented
}

// Restore loads a previously serialized pool state.
func (p *Pool) Restore(data []byte) error {
	return errNotImplemented
}
