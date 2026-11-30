package task

import (
	"errors"
	"net/netip"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrUnknownTemplate = errors.New("unknown template")
	ErrInvalidTemplate = errors.New("invalid template")
	ErrInvalidPacket   = errors.New("invalid packet")
	ErrInvalidSampling = errors.New("invalid sampling rate")
	ErrInvalidTimeout  = errors.New("invalid timeout")
	ErrFlowNotFound    = errors.New("flow not found")
)

const (
	shardCount       = 32
	bidirMergeWindow = 30 * time.Second

	tcpFIN = 0x01
	tcpRST = 0x04
)

// FlowKey is the normalized five-tuple that identifies one flow.
type FlowKey struct {
	Src     netip.Addr
	Dst     netip.Addr
	SrcPort uint16
	DstPort uint16
	Proto   uint8
}

// FlowRecord is one aggregated flow handed to the exporter.
type FlowRecord struct {
	Key          FlowKey
	TemplateID   uint32
	FirstSeen    time.Time
	LastSeen     time.Time
	Packets      uint64
	Bytes        uint64
	ForwardBytes uint64
	ReverseBytes uint64
	Sampled      bool
}

// PacketMeta is one exported observation from a NetFlow packet.
type PacketMeta struct {
	TemplateID uint32
	Iface      string
	Src        netip.Addr
	Dst        netip.Addr
	SrcPort    uint16
	DstPort    uint16
	Proto      uint8
	ExportSeq  uint32
	Packets    uint64
	Bytes      uint64
	TCPFlags   uint8
}

// Template describes a NetFlow template revision.
type Template struct {
	ID         uint32
	Version    uint32
	FieldCount int
}

// AggregatorConfig holds flow timeouts and table limits.
type AggregatorConfig struct {
	ActiveTimeout   time.Duration
	InactiveTimeout time.Duration
	MaxFlows        int
	CompletedLimit  int
}

// AggregatorStats is a point-in-time snapshot of aggregator counters.
type AggregatorStats struct {
	Observed  uint64
	Flushed   uint64
	Dropped   uint64
	Active    int
	Templates int
}

// directionState folds the cumulative counters of one flow direction.
type directionState struct {
	seen    bool
	lastSeq uint32
	packets uint64
	bytes   uint64
}

// flowState is the mutable per-flow aggregation state inside a shard.
type flowState struct {
	key        FlowKey
	templateID uint32
	firstSeen  time.Time
	lastSeen   time.Time
	fwd        directionState
	rev        directionState
	sampled    bool
	finSeen    bool
}

func (f *flowState) record() FlowRecord {
	return FlowRecord{
		Key:          f.key,
		TemplateID:   f.templateID,
		FirstSeen:    f.firstSeen,
		LastSeen:     f.lastSeen,
		Packets:      f.fwd.packets + f.rev.packets,
		Bytes:        f.fwd.bytes + f.rev.bytes,
		ForwardBytes: f.fwd.bytes,
		ReverseBytes: f.rev.bytes,
		Sampled:      f.sampled,
	}
}

// shard holds one slice of the flow table; a single writer at a time.
type shard struct {
	mu    sync.Mutex
	flows map[FlowKey]*flowState
}

// Aggregator merges exported observations into flow records.
type Aggregator struct {
	cfg AggregatorConfig

	activeTimeout   atomic.Int64
	inactiveTimeout atomic.Int64

	shards [shardCount]shard

	// insertMu serializes structural changes (insert + eviction) so the
	// global MaxFlows bound is never exceeded.
	insertMu sync.Mutex
	count    atomic.Int64

	tplMu     sync.RWMutex
	templates map[uint32]Template

	sampMu   sync.RWMutex
	sampling map[string]int

	pendMu  sync.Mutex
	pending []FlowRecord

	observed atomic.Uint64
	flushed  atomic.Uint64
	dropped  atomic.Uint64
}

// NewAggregator builds an Aggregator with the supplied configuration.
func NewAggregator(cfg AggregatorConfig) *Aggregator {
	a := &Aggregator{
		cfg:       cfg,
		templates: make(map[uint32]Template),
		sampling:  make(map[string]int),
	}
	for i := range a.shards {
		a.shards[i].flows = make(map[FlowKey]*flowState)
	}
	a.activeTimeout.Store(int64(cfg.ActiveTimeout))
	a.inactiveTimeout.Store(int64(cfg.InactiveTimeout))
	return a
}

func lessEndpoint(addrA netip.Addr, portA uint16, addrB netip.Addr, portB uint16) bool {
	if c := addrA.Compare(addrB); c != 0 {
		return c < 0
	}
	return portA < portB
}

// FlowKeyFor normalizes a packet observation into its flow key.
func FlowKeyFor(meta PacketMeta) FlowKey {
	src, dst := meta.Src, meta.Dst
	srcPort, dstPort := meta.SrcPort, meta.DstPort
	if lessEndpoint(dst, dstPort, src, srcPort) {
		src, dst = dst, src
		srcPort, dstPort = dstPort, srcPort
	}
	return FlowKey{Src: src, Dst: dst, SrcPort: srcPort, DstPort: dstPort, Proto: meta.Proto}
}

func shardIndex(key FlowKey) int {
	const (
		offset32 = 2166136261
		prime32  = 16777619
	)
	h := uint32(offset32)
	mix := func(b byte) {
		h ^= uint32(b)
		h *= prime32
	}
	for _, b := range key.Src.As16() {
		mix(b)
	}
	for _, b := range key.Dst.As16() {
		mix(b)
	}
	mix(byte(key.SrcPort >> 8))
	mix(byte(key.SrcPort))
	mix(byte(key.DstPort >> 8))
	mix(byte(key.DstPort))
	mix(key.Proto)
	return int(h & (shardCount - 1))
}

// Observe folds one exported observation into the flow table.
func (a *Aggregator) Observe(meta PacketMeta, now time.Time) error {
	a.tplMu.RLock()
	_, ok := a.templates[meta.TemplateID]
	a.tplMu.RUnlock()
	if !ok {
		return ErrUnknownTemplate
	}
	if !meta.Src.IsValid() || !meta.Dst.IsValid() || meta.Proto == 0 {
		return ErrInvalidPacket
	}

	key := FlowKeyFor(meta)
	forward := meta.Src == key.Src && meta.SrcPort == key.SrcPort

	a.sampMu.RLock()
	rate := a.sampling[meta.Iface]
	a.sampMu.RUnlock()
	bytes := meta.Bytes
	sampled := false
	if rate > 0 {
		bytes = bytes * uint64(rate)
		sampled = true
	}

	sh := &a.shards[shardIndex(key)]
	sh.mu.Lock()
	fs, exists := sh.flows[key]
	if exists && fs.finSeen && now.Sub(fs.lastSeen) > bidirMergeWindow {
		// A terminated flow sees traffic again after the merge window:
		// complete the old record and start a fresh one.
		rec := fs.record()
		delete(sh.flows, key)
		a.count.Add(-1)
		exists = false
		a.moveToPending(rec)
	}
	if !exists {
		sh.mu.Unlock()
		a.insertMu.Lock()
		if a.cfg.MaxFlows > 0 && int(a.count.Load()) >= a.cfg.MaxFlows {
			// Evict before taking any shard lock: eviction scans shards.
			a.evictOldestLocked()
		}
		sh.mu.Lock()
		if fs, exists = sh.flows[key]; !exists {
			fs = &flowState{
				key:        key,
				templateID: meta.TemplateID,
				firstSeen:  now,
				lastSeen:   now,
			}
			sh.flows[key] = fs
			a.count.Add(1)
		}
		a.insertMu.Unlock()
	}

	dir := &fs.rev
	if forward {
		dir = &fs.fwd
	}
	switch {
	case !dir.seen || meta.ExportSeq > dir.lastSeq:
		// Newer cumulative export: overwrite, never add.
		dir.packets = meta.Packets
		dir.bytes = bytes
		dir.lastSeq = meta.ExportSeq
		dir.seen = true
	default:
		// Out-of-order or duplicate export: keep the larger absolute
		// values, never accumulate.
		if meta.Packets > dir.packets {
			dir.packets = meta.Packets
		}
		if bytes > dir.bytes {
			dir.bytes = bytes
		}
	}
	if now.Before(fs.firstSeen) {
		fs.firstSeen = now
	}
	if now.After(fs.lastSeen) {
		fs.lastSeen = now
	}
	if sampled {
		fs.sampled = true
	}
	if meta.TCPFlags&(tcpFIN|tcpRST) != 0 {
		fs.finSeen = true
	}
	sh.mu.Unlock()

	a.observed.Add(1)
	return nil
}

// evictOldestLocked removes the least recently updated flow across all
// shards and moves it to the pending list. Callers hold insertMu.
func (a *Aggregator) evictOldestLocked() {
	victimShard := -1
	var victimLastSeen time.Time
	for i := range a.shards {
		sh := &a.shards[i]
		sh.mu.Lock()
		for _, f := range sh.flows {
			if victimShard < 0 || f.lastSeen.Before(victimLastSeen) {
				victimShard = i
				victimLastSeen = f.lastSeen
			}
		}
		sh.mu.Unlock()
	}
	if victimShard < 0 {
		return
	}
	sh := &a.shards[victimShard]
	sh.mu.Lock()
	var oldestKey FlowKey
	var oldest *flowState
	for k, f := range sh.flows {
		if oldest == nil || f.lastSeen.Before(oldest.lastSeen) {
			oldest = f
			oldestKey = k
		}
	}
	if oldest == nil {
		sh.mu.Unlock()
		return
	}
	rec := oldest.record()
	delete(sh.flows, oldestKey)
	a.count.Add(-1)
	sh.mu.Unlock()
	a.moveToPending(rec)
}

// moveToPending appends a completed record to the pending list and
// enforces its hard cap by evicting the least recently updated entries.
func (a *Aggregator) moveToPending(rec FlowRecord) {
	a.pendMu.Lock()
	a.pending = append(a.pending, rec)
	if a.cfg.CompletedLimit > 0 {
		for len(a.pending) > a.cfg.CompletedLimit {
			idx := 0
			for i := range a.pending {
				if a.pending[i].LastSeen.Before(a.pending[idx].LastSeen) {
					idx = i
				}
			}
			a.pending = append(a.pending[:idx], a.pending[idx+1:]...)
			a.dropped.Add(1)
		}
	}
	a.pendMu.Unlock()
}

// Flush returns completed flow records and removes them from the table.
func (a *Aggregator) Flush(now time.Time) []FlowRecord {
	active := time.Duration(a.activeTimeout.Load())
	inactive := time.Duration(a.inactiveTimeout.Load())

	for i := range a.shards {
		sh := &a.shards[i]
		sh.mu.Lock()
		for k, f := range sh.flows {
			expired := false
			if active > 0 && now.Sub(f.firstSeen) >= active {
				expired = true
			}
			if inactive > 0 && now.Sub(f.lastSeen) >= inactive {
				expired = true
			}
			if expired {
				rec := f.record()
				delete(sh.flows, k)
				a.count.Add(-1)
				a.moveToPending(rec)
			}
		}
		sh.mu.Unlock()
	}

	a.pendMu.Lock()
	out := a.pending
	a.pending = nil
	a.pendMu.Unlock()

	if len(out) == 0 {
		return nil
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].FirstSeen.Equal(out[j].FirstSeen) {
			return out[i].FirstSeen.Before(out[j].FirstSeen)
		}
		return lessFlowKey(out[i].Key, out[j].Key)
	})
	a.flushed.Add(uint64(len(out)))
	return out
}

func lessFlowKey(x, y FlowKey) bool {
	if c := x.Src.Compare(y.Src); c != 0 {
		return c < 0
	}
	if c := x.Dst.Compare(y.Dst); c != 0 {
		return c < 0
	}
	if x.SrcPort != y.SrcPort {
		return x.SrcPort < y.SrcPort
	}
	if x.DstPort != y.DstPort {
		return x.DstPort < y.DstPort
	}
	return x.Proto < y.Proto
}

// MergeTemplate installs a template revision.
func (a *Aggregator) MergeTemplate(id uint32, tpl Template) error {
	if id == 0 || tpl.ID != id {
		return ErrInvalidTemplate
	}
	a.tplMu.Lock()
	existing, ok := a.templates[id]
	if ok && existing.Version == tpl.Version {
		a.tplMu.Unlock()
		return nil
	}
	a.templates[id] = tpl
	a.tplMu.Unlock()
	if !ok {
		return nil
	}
	// The template revision changed: complete every in-flight flow that
	// was built from the old revision.
	for i := range a.shards {
		sh := &a.shards[i]
		sh.mu.Lock()
		for k, f := range sh.flows {
			if f.templateID == id {
				rec := f.record()
				delete(sh.flows, k)
				a.count.Add(-1)
				a.moveToPending(rec)
			}
		}
		sh.mu.Unlock()
	}
	return nil
}

// SetSampling sets the sampling rate for an interface.
func (a *Aggregator) SetSampling(iface string, rate int) error {
	if rate < 0 {
		return ErrInvalidSampling
	}
	a.sampMu.Lock()
	if rate == 0 {
		delete(a.sampling, iface)
	} else {
		a.sampling[iface] = rate
	}
	a.sampMu.Unlock()
	return nil
}

// SamplingRate reports the configured sampling rate for an interface.
func (a *Aggregator) SamplingRate(iface string) int {
	a.sampMu.RLock()
	rate := a.sampling[iface]
	a.sampMu.RUnlock()
	return rate
}

// Active reports how many flows are currently in the table.
func (a *Aggregator) Active(now time.Time) int {
	return int(a.count.Load())
}

// Lookup returns the active record for key when present.
func (a *Aggregator) Lookup(key FlowKey) (*FlowRecord, bool) {
	sh := &a.shards[shardIndex(key)]
	sh.mu.Lock()
	fs, ok := sh.flows[key]
	if !ok {
		sh.mu.Unlock()
		return nil, false
	}
	rec := fs.record()
	sh.mu.Unlock()
	return &rec, true
}

// Close removes key from the table and returns its final record.
func (a *Aggregator) Close(key FlowKey) (*FlowRecord, error) {
	sh := &a.shards[shardIndex(key)]
	sh.mu.Lock()
	fs, ok := sh.flows[key]
	if !ok {
		sh.mu.Unlock()
		return nil, ErrFlowNotFound
	}
	rec := fs.record()
	delete(sh.flows, key)
	a.count.Add(-1)
	sh.mu.Unlock()
	return &rec, nil
}

// SetTimeouts replaces the active and inactive timeouts.
func (a *Aggregator) SetTimeouts(active, inactive time.Duration) error {
	if active <= 0 || inactive <= 0 {
		return ErrInvalidTimeout
	}
	a.activeTimeout.Store(int64(active))
	a.inactiveTimeout.Store(int64(inactive))
	return nil
}

// Stats returns a snapshot of the aggregator counters.
func (a *Aggregator) Stats() AggregatorStats {
	a.tplMu.RLock()
	templates := len(a.templates)
	a.tplMu.RUnlock()
	return AggregatorStats{
		Observed:  a.observed.Load(),
		Flushed:   a.flushed.Load(),
		Dropped:   a.dropped.Load(),
		Active:    int(a.count.Load()),
		Templates: templates,
	}
}
