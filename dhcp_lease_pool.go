package task

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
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
	mu sync.Mutex

	cfg     PoolConfig
	valid   bool
	prefix  netip.Prefix
	network netip.Addr
	bcast   netip.Addr

	rangeStart uint64
	rangeEnd   uint64
	hasRange   bool
	total      int

	reserved map[netip.Addr]struct{}
	excluded map[netip.Addr]struct{}
	offers   map[netip.Addr]LeaseOffer
	offerMAC map[string]netip.Addr
	leases   map[netip.Addr]Lease
	declines map[netip.Addr]time.Time

	hasNow  bool
	lastNow time.Time
}

// NewPool builds an empty pool for the configured subnet.
func NewPool(cfg PoolConfig) *Pool {
	p := &Pool{}
	p.init(cfg)
	return p
}

func (p *Pool) init(cfg PoolConfig) {
	p.cfg = clonePoolConfig(cfg)
	p.reserved = make(map[netip.Addr]struct{})
	p.excluded = make(map[netip.Addr]struct{})
	p.offers = make(map[netip.Addr]LeaseOffer)
	p.offerMAC = make(map[string]netip.Addr)
	p.leases = make(map[netip.Addr]Lease)
	p.declines = make(map[netip.Addr]time.Time)
	p.valid = false

	if !cfg.Subnet.IsValid() || !cfg.Subnet.Addr().Is4() {
		return
	}
	bits := cfg.Subnet.Bits()
	if bits < 0 || bits > 32 {
		return
	}
	if cfg.LeaseTTL <= 0 || cfg.OfferTTL <= 0 || cfg.DeclineTTL <= 0 || cfg.MaxDeclined < 0 {
		return
	}

	p.prefix = cfg.Subnet.Masked()
	p.cfg.Subnet = p.prefix
	base := p.prefix.Addr().As4()
	baseVal := binary.BigEndian.Uint32(base[:])
	size := uint64(1) << uint(32-bits)
	lastVal := uint64(baseVal) + size - 1

	p.network = addrFromUint32(baseVal)
	p.bcast = addrFromUint32(uint32(lastVal))
	if size > 2 {
		p.rangeStart = uint64(baseVal) + 1
		p.rangeEnd = lastVal - 1
		p.hasRange = true
	}

	for _, addr := range cfg.Reserved {
		if addr.IsValid() && addr.Is4() && p.prefix.Contains(addr) {
			p.reserved[addr] = struct{}{}
		}
	}
	for _, addr := range cfg.Excluded {
		if addr.IsValid() && addr.Is4() && p.prefix.Contains(addr) {
			p.excluded[addr] = struct{}{}
		}
	}

	p.valid = true
	p.recomputeTotal()
}

func clonePoolConfig(cfg PoolConfig) PoolConfig {
	cfg.Reserved = append([]netip.Addr(nil), cfg.Reserved...)
	cfg.Excluded = append([]netip.Addr(nil), cfg.Excluded...)
	return cfg
}

func addrFromUint32(v uint32) netip.Addr {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return netip.AddrFrom4(b)
}

func (p *Pool) recomputeTotal() {
	total := 0
	if p.hasRange {
		total = int(p.rangeEnd - p.rangeStart + 1)
	}
	for addr := range p.reserved {
		if p.isUsable(addr) {
			total--
		}
	}
	for addr := range p.excluded {
		if !p.isUsable(addr) {
			continue
		}
		if _, reserved := p.reserved[addr]; !reserved {
			total--
		}
	}
	if total < 0 {
		total = 0
	}
	p.total = total
}

func (p *Pool) isUsable(addr netip.Addr) bool {
	if !addr.IsValid() || !addr.Is4() || !p.prefix.Contains(addr) {
		return false
	}
	a := addr.As4()
	v := uint64(binary.BigEndian.Uint32(a[:]))
	return p.hasRange && v >= p.rangeStart && v <= p.rangeEnd
}

func (p *Pool) isAssignableBase(addr netip.Addr) bool {
	if !p.valid || !p.isUsable(addr) {
		return false
	}
	if _, ok := p.reserved[addr]; ok {
		return false
	}
	_, excluded := p.excluded[addr]
	return !excluded
}

func (p *Pool) isDeclineable(addr netip.Addr) bool {
	return p.valid && p.isUsable(addr)
}

func (p *Pool) advance(now time.Time) {
	if !p.hasNow || now.After(p.lastNow) {
		p.lastNow = now
		p.hasNow = true
	}
}

func (p *Pool) activeAt(deadline time.Time) bool {
	if !p.hasNow {
		return true
	}
	return p.lastNow.Before(deadline)
}

func (p *Pool) purgeExpiredDeclines() {
	for addr, until := range p.declines {
		if p.hasNow && !p.lastNow.Before(until) {
			delete(p.declines, addr)
		}
	}
}

func (p *Pool) declineActiveAt(addr netip.Addr, now time.Time) bool {
	until, ok := p.declines[addr]
	if !ok {
		return false
	}
	if now.Before(until) {
		return true
	}
	delete(p.declines, addr)
	return false
}

// Discover allocates or reuses an address offer for a client.
func (p *Pool) Discover(mac string, opts RequestOptions, now time.Time) (LeaseOffer, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.valid || strings.TrimSpace(mac) == "" {
		return LeaseOffer{}, ErrInvalidInput
	}
	p.advance(now)

	if offer, ok := p.reuseOffer(mac, now); ok {
		return offer, nil
	}

	if opts.Requested.IsValid() && p.addressFreeForOffer(opts.Requested, now) {
		return p.makeOffer(mac, opts.Requested, now), nil
	}

	if p.hasRange {
		for v := p.rangeStart; v <= p.rangeEnd; v++ {
			addr := addrFromUint32(uint32(v))
			if p.addressFreeForOffer(addr, now) {
				return p.makeOffer(mac, addr, now), nil
			}
		}
	}
	return LeaseOffer{}, ErrPoolExhausted
}

func (p *Pool) reuseOffer(mac string, now time.Time) (LeaseOffer, bool) {
	addr, ok := p.offerMAC[mac]
	if !ok {
		return LeaseOffer{}, false
	}
	offer, ok := p.offers[addr]
	if !ok || offer.MAC != mac {
		delete(p.offerMAC, mac)
		return LeaseOffer{}, false
	}
	if !now.Before(offer.ExpiresAt) || !p.isAssignableBase(addr) || p.declineActiveAt(addr, now) {
		delete(p.offers, addr)
		delete(p.offerMAC, mac)
		return LeaseOffer{}, false
	}
	if lease, ok := p.leases[addr]; ok {
		if now.Before(lease.ExpiresAt) {
			delete(p.offers, addr)
			delete(p.offerMAC, mac)
			return LeaseOffer{}, false
		}
		delete(p.leases, addr)
	}

	offer.OfferedAt = now
	offer.ExpiresAt = now.Add(p.cfg.OfferTTL)
	p.offers[addr] = offer
	return offer, true
}

func (p *Pool) addressFreeForOffer(addr netip.Addr, now time.Time) bool {
	if !p.isAssignableBase(addr) {
		return false
	}
	if p.declineActiveAt(addr, now) {
		return false
	}
	if lease, ok := p.leases[addr]; ok {
		if now.Before(lease.ExpiresAt) {
			return false
		}
		delete(p.leases, addr)
	}
	if offer, ok := p.offers[addr]; ok {
		if now.Before(offer.ExpiresAt) {
			return false
		}
		delete(p.offers, addr)
		if p.offerMAC[offer.MAC] == addr {
			delete(p.offerMAC, offer.MAC)
		}
	}
	return true
}

func (p *Pool) makeOffer(mac string, addr netip.Addr, now time.Time) LeaseOffer {
	offer := LeaseOffer{
		IP:        addr,
		MAC:       mac,
		OfferedAt: now,
		ExpiresAt: now.Add(p.cfg.OfferTTL),
	}
	p.offers[addr] = offer
	p.offerMAC[mac] = addr
	return offer
}

// Request confirms a previously offered address.
func (p *Pool) Request(mac string, offered netip.Addr, now time.Time) (Lease, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.valid {
		return Lease{}, ErrInvalidInput
	}
	p.advance(now)

	if p.declineActiveAt(offered, now) {
		return Lease{}, ErrDeclined
	}
	offer, ok := p.offers[offered]
	if !ok {
		return Lease{}, ErrOfferMismatch
	}
	if offer.MAC != mac {
		return Lease{}, ErrOfferMismatch
	}
	if !now.Before(offer.ExpiresAt) {
		delete(p.offers, offered)
		if p.offerMAC[mac] == offered {
			delete(p.offerMAC, mac)
		}
		return Lease{}, ErrOfferExpired
	}
	if !p.isAssignableBase(offered) {
		delete(p.offers, offered)
		if p.offerMAC[mac] == offered {
			delete(p.offerMAC, mac)
		}
		return Lease{}, ErrReserved
	}
	if lease, ok := p.leases[offered]; ok && now.Before(lease.ExpiresAt) {
		return Lease{}, ErrOfferMismatch
	}

	delete(p.offers, offered)
	if p.offerMAC[mac] == offered {
		delete(p.offerMAC, mac)
	}
	lease := Lease{
		IP:        offered,
		MAC:       mac,
		ExpiresAt: now.Add(p.cfg.LeaseTTL),
		State:     LeaseBound,
	}
	p.leases[offered] = lease
	return lease, nil
}

// Renew extends one existing lease for the same client.
func (p *Pool) Renew(ip netip.Addr, mac string, now time.Time) (Lease, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.valid {
		return Lease{}, ErrInvalidInput
	}
	p.advance(now)

	lease, ok := p.leases[ip]
	if !ok || lease.MAC != mac {
		return Lease{}, ErrUnknownLease
	}
	if !now.Before(lease.ExpiresAt) {
		delete(p.leases, ip)
		return Lease{}, ErrUnknownLease
	}
	if !p.isAssignableBase(ip) {
		return Lease{}, ErrReserved
	}

	lease.ExpiresAt = now.Add(p.cfg.LeaseTTL)
	lease.State = LeaseBound
	p.leases[ip] = lease
	return lease, nil
}

// Release returns one bound address to the pool.
func (p *Pool) Release(ip netip.Addr) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.valid {
		return ErrInvalidInput
	}
	lease, ok := p.leases[ip]
	if !ok {
		return ErrUnknownLease
	}
	if !p.activeAt(lease.ExpiresAt) {
		delete(p.leases, ip)
		return ErrUnknownLease
	}

	delete(p.leases, ip)
	if offer, ok := p.offers[ip]; ok {
		delete(p.offers, ip)
		if p.offerMAC[offer.MAC] == ip {
			delete(p.offerMAC, offer.MAC)
		}
	}
	return nil
}

// Decline quarantines an address until the given deadline.
func (p *Pool) Decline(ip netip.Addr, until time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.isDeclineable(ip) {
		return ErrInvalidInput
	}
	p.purgeExpiredDeclines()

	if _, exists := p.declines[ip]; !exists {
		if p.cfg.MaxDeclined <= 0 || len(p.declines) >= p.cfg.MaxDeclined {
			return ErrPoolExhausted
		}
	}

	if offer, ok := p.offers[ip]; ok {
		delete(p.offers, ip)
		if p.offerMAC[offer.MAC] == ip {
			delete(p.offerMAC, offer.MAC)
		}
	}
	delete(p.leases, ip)
	p.declines[ip] = until
	return nil
}

// Sweep reclaims expired offers and leases.
func (p *Pool) Sweep(now time.Time) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.valid {
		return 0
	}
	p.advance(now)

	reclaimed := 0
	for addr, offer := range p.offers {
		if until, declined := p.declines[addr]; declined && now.Before(until) {
			continue
		}
		if !now.Before(offer.ExpiresAt) {
			delete(p.offers, addr)
			if p.offerMAC[offer.MAC] == addr {
				delete(p.offerMAC, offer.MAC)
			}
			reclaimed++
		}
	}
	for addr, lease := range p.leases {
		if until, declined := p.declines[addr]; declined && now.Before(until) {
			continue
		}
		if !now.Before(lease.ExpiresAt) {
			delete(p.leases, addr)
			reclaimed++
		}
	}
	for addr, until := range p.declines {
		if !now.Before(until) {
			delete(p.declines, addr)
			reclaimed++
		}
	}
	return reclaimed
}

// Available reports the number of assignable addresses.
func (p *Pool) Available() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	offered, bound, declined := p.stateCounts()
	available := p.total - offered - bound - declined
	if available < 0 {
		return 0
	}
	return available
}

func (p *Pool) stateCounts() (offered, bound, declined int) {
	for _, offer := range p.offers {
		if p.activeAt(offer.ExpiresAt) {
			offered++
		}
	}
	for _, lease := range p.leases {
		if p.activeAt(lease.ExpiresAt) {
			bound++
		}
	}
	for _, until := range p.declines {
		if p.activeAt(until) {
			declined++
		}
	}
	return offered, bound, declined
}

// OfferOf reports the outstanding offer of one client.
func (p *Pool) OfferOf(mac string) (netip.Addr, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	addr, ok := p.offerMAC[mac]
	if !ok {
		return netip.Addr{}, false
	}
	offer, ok := p.offers[addr]
	if !ok || offer.MAC != mac || !p.activeAt(offer.ExpiresAt) {
		return netip.Addr{}, false
	}
	return addr, true
}

// DeclineUntil reports the quarantine deadline of an address.
func (p *Pool) DeclineUntil(ip netip.Addr) (time.Time, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	until, ok := p.declines[ip]
	if !ok || !p.activeAt(until) {
		return time.Time{}, false
	}
	return until, true
}

// Reserve marks one address as never assignable.
func (p *Pool) Reserve(ip netip.Addr) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.valid || !ip.IsValid() || !ip.Is4() || !p.prefix.Contains(ip) {
		return ErrInvalidInput
	}
	if _, ok := p.reserved[ip]; ok {
		return ErrReserved
	}

	p.reserved[ip] = struct{}{}
	if offer, ok := p.offers[ip]; ok {
		delete(p.offers, ip)
		if p.offerMAC[offer.MAC] == ip {
			delete(p.offerMAC, offer.MAC)
		}
	}
	delete(p.leases, ip)
	p.recomputeTotal()
	return nil
}

// Stats returns a point-in-time pool view.
func (p *Pool) Stats() PoolStats {
	p.mu.Lock()
	defer p.mu.Unlock()

	offered, bound, declined := p.stateCounts()
	available := p.total - offered - bound - declined
	if available < 0 {
		available = 0
	}
	return PoolStats{
		Total:     p.total,
		Available: available,
		Offered:   offered,
		Bound:     bound,
		Declined:  declined,
	}
}

const snapshotVersion = 1

type poolSnapshot struct {
	Version     int               `json:"version"`
	Checksum    string            `json:"checksum"`
	Subnet      string            `json:"subnet"`
	Reserved    []string          `json:"reserved,omitempty"`
	Excluded    []string          `json:"excluded,omitempty"`
	LeaseTTL    time.Duration     `json:"lease_ttl"`
	OfferTTL    time.Duration     `json:"offer_ttl"`
	DeclineTTL  time.Duration     `json:"decline_ttl"`
	MaxDeclined int               `json:"max_declined"`
	HasNow      bool              `json:"has_now"`
	LastNow     time.Time         `json:"last_now"`
	Offers      []snapshotOffer   `json:"offers,omitempty"`
	Leases      []snapshotLease   `json:"leases,omitempty"`
	Declines    []snapshotDecline `json:"declines,omitempty"`
}

func (s poolSnapshot) digest() (string, error) {
	s.Checksum = ""
	data, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

type snapshotOffer struct {
	IP        string    `json:"ip"`
	MAC       string    `json:"mac"`
	OfferedAt time.Time `json:"offered_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type snapshotLease struct {
	IP        string     `json:"ip"`
	MAC       string     `json:"mac"`
	ExpiresAt time.Time  `json:"expires_at"`
	State     LeaseState `json:"state"`
}

type snapshotDecline struct {
	IP    string    `json:"ip"`
	Until time.Time `json:"until"`
}

// Snapshot serializes the pool state.
func (p *Pool) Snapshot() ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.valid {
		return nil, ErrInvalidInput
	}

	snap := poolSnapshot{
		Version:     snapshotVersion,
		Subnet:      p.prefix.String(),
		Reserved:    make([]string, 0, len(p.reserved)),
		Excluded:    make([]string, 0, len(p.excluded)),
		LeaseTTL:    p.cfg.LeaseTTL,
		OfferTTL:    p.cfg.OfferTTL,
		DeclineTTL:  p.cfg.DeclineTTL,
		MaxDeclined: p.cfg.MaxDeclined,
		HasNow:      p.hasNow,
		LastNow:     p.lastNow,
		Offers:      make([]snapshotOffer, 0, len(p.offers)),
		Leases:      make([]snapshotLease, 0, len(p.leases)),
		Declines:    make([]snapshotDecline, 0, len(p.declines)),
	}
	for addr := range p.reserved {
		snap.Reserved = append(snap.Reserved, addr.String())
	}
	for addr := range p.excluded {
		snap.Excluded = append(snap.Excluded, addr.String())
	}
	sort.Strings(snap.Reserved)
	sort.Strings(snap.Excluded)

	for _, offer := range p.offers {
		snap.Offers = append(snap.Offers, snapshotOffer{
			IP:        offer.IP.String(),
			MAC:       offer.MAC,
			OfferedAt: offer.OfferedAt,
			ExpiresAt: offer.ExpiresAt,
		})
	}
	sort.Slice(snap.Offers, func(i, j int) bool {
		return snap.Offers[i].IP < snap.Offers[j].IP
	})
	for _, lease := range p.leases {
		snap.Leases = append(snap.Leases, snapshotLease{
			IP:        lease.IP.String(),
			MAC:       lease.MAC,
			ExpiresAt: lease.ExpiresAt,
			State:     lease.State,
		})
	}
	sort.Slice(snap.Leases, func(i, j int) bool {
		return snap.Leases[i].IP < snap.Leases[j].IP
	})
	for addr, until := range p.declines {
		snap.Declines = append(snap.Declines, snapshotDecline{
			IP:    addr.String(),
			Until: until,
		})
	}
	sort.Slice(snap.Declines, func(i, j int) bool {
		return snap.Declines[i].IP < snap.Declines[j].IP
	})

	checksum, err := snap.digest()
	if err != nil {
		return nil, err
	}
	snap.Checksum = checksum
	data, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Restore loads a previously serialized pool state.
func (p *Pool) Restore(data []byte) error {
	if len(data) == 0 {
		return ErrInvalidInput
	}

	var snap poolSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return ErrInvalidInput
	}
	if snap.Version != snapshotVersion {
		return ErrInvalidInput
	}
	checksum, err := snap.digest()
	if err != nil || checksum == "" || snap.Checksum == "" || checksum != snap.Checksum {
		return ErrInvalidInput
	}

	subnet, err := netip.ParsePrefix(snap.Subnet)
	if err != nil {
		return ErrInvalidInput
	}
	cfg := PoolConfig{
		Subnet:      subnet,
		LeaseTTL:    snap.LeaseTTL,
		OfferTTL:    snap.OfferTTL,
		DeclineTTL:  snap.DeclineTTL,
		MaxDeclined: snap.MaxDeclined,
	}
	for _, raw := range snap.Reserved {
		addr, err := netip.ParseAddr(raw)
		if err != nil || !addr.Is4() || !subnet.Contains(addr) {
			return ErrInvalidInput
		}
		cfg.Reserved = append(cfg.Reserved, addr)
	}
	for _, raw := range snap.Excluded {
		addr, err := netip.ParseAddr(raw)
		if err != nil || !addr.Is4() || !subnet.Contains(addr) {
			return ErrInvalidInput
		}
		cfg.Excluded = append(cfg.Excluded, addr)
	}

	restored := NewPool(cfg)
	if !restored.valid {
		return ErrInvalidInput
	}

	for _, item := range snap.Offers {
		addr, err := netip.ParseAddr(item.IP)
		if err != nil || !restored.isAssignableBase(addr) || item.MAC == "" {
			return ErrInvalidInput
		}
		if !item.ExpiresAt.After(item.OfferedAt) {
			return ErrInvalidInput
		}
		if _, exists := restored.offers[addr]; exists {
			return ErrInvalidInput
		}
		if _, exists := restored.offerMAC[item.MAC]; exists {
			return ErrInvalidInput
		}
		offer := LeaseOffer{
			IP:        addr,
			MAC:       item.MAC,
			OfferedAt: item.OfferedAt,
			ExpiresAt: item.ExpiresAt,
		}
		restored.offers[addr] = offer
		restored.offerMAC[item.MAC] = addr
	}

	for _, item := range snap.Leases {
		addr, err := netip.ParseAddr(item.IP)
		if err != nil || !restored.isAssignableBase(addr) || item.MAC == "" || item.State != LeaseBound {
			return ErrInvalidInput
		}
		if _, exists := restored.leases[addr]; exists {
			return ErrInvalidInput
		}
		if _, exists := restored.offers[addr]; exists {
			return ErrInvalidInput
		}
		restored.leases[addr] = Lease{
			IP:        addr,
			MAC:       item.MAC,
			ExpiresAt: item.ExpiresAt,
			State:     LeaseBound,
		}
	}

	for _, item := range snap.Declines {
		addr, err := netip.ParseAddr(item.IP)
		if err != nil || !restored.isDeclineable(addr) {
			return ErrInvalidInput
		}
		if _, exists := restored.declines[addr]; exists {
			return ErrInvalidInput
		}
		if _, exists := restored.offers[addr]; exists {
			return ErrInvalidInput
		}
		if _, exists := restored.leases[addr]; exists {
			return ErrInvalidInput
		}
		restored.declines[addr] = item.Until
	}
	if len(restored.declines) > restored.cfg.MaxDeclined {
		return ErrInvalidInput
	}

	restored.hasNow = snap.HasNow
	restored.lastNow = snap.LastNow

	p.mu.Lock()
	defer p.mu.Unlock()
	p.cfg = restored.cfg
	p.valid = restored.valid
	p.prefix = restored.prefix
	p.network = restored.network
	p.bcast = restored.bcast
	p.rangeStart = restored.rangeStart
	p.rangeEnd = restored.rangeEnd
	p.hasRange = restored.hasRange
	p.total = restored.total
	p.reserved = restored.reserved
	p.excluded = restored.excluded
	p.offers = restored.offers
	p.offerMAC = restored.offerMAC
	p.leases = restored.leases
	p.declines = restored.declines
	p.hasNow = restored.hasNow
	p.lastNow = restored.lastNow
	return nil
}
