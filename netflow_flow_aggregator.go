package task

import (
	"errors"
	"net/netip"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrUnknownTemplate = errors.New("unknown template")
	ErrInvalidTemplate = errors.New("invalid template")
	ErrInvalidPacket   = errors.New("invalid packet")
	ErrInvalidSampling = errors.New("invalid sampling rate")
	ErrInvalidTimeout  = errors.New("invalid timeout")
	ErrFlowNotFound    = errors.New("flow not found")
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

// Aggregator merges exported observations into flow records.
type Aggregator struct {
	cfg AggregatorConfig
}

// NewAggregator builds an Aggregator with the supplied configuration.
func NewAggregator(cfg AggregatorConfig) *Aggregator {
	return &Aggregator{cfg: cfg}
}

// FlowKeyFor normalizes a packet observation into its flow key.
func FlowKeyFor(meta PacketMeta) FlowKey {
	return FlowKey{}
}

// Observe folds one exported observation into the flow table.
func (a *Aggregator) Observe(meta PacketMeta, now time.Time) error {
	return errNotImplemented
}

// Flush returns completed flow records and removes them from the table.
func (a *Aggregator) Flush(now time.Time) []FlowRecord {
	return nil
}

// MergeTemplate installs a template revision.
func (a *Aggregator) MergeTemplate(id uint32, tpl Template) error {
	return errNotImplemented
}

// SetSampling sets the sampling rate for an interface.
func (a *Aggregator) SetSampling(iface string, rate int) error {
	return errNotImplemented
}

// SamplingRate reports the configured sampling rate for an interface.
func (a *Aggregator) SamplingRate(iface string) int {
	return 0
}

// Active reports how many flows are currently in the table.
func (a *Aggregator) Active(now time.Time) int {
	return 0
}

// Lookup returns the active record for key when present.
func (a *Aggregator) Lookup(key FlowKey) (*FlowRecord, bool) {
	return nil, false
}

// Close removes key from the table and returns its final record.
func (a *Aggregator) Close(key FlowKey) (*FlowRecord, error) {
	return nil, errNotImplemented
}

// SetTimeouts replaces the active and inactive timeouts.
func (a *Aggregator) SetTimeouts(active, inactive time.Duration) error {
	return errNotImplemented
}

// Stats returns a snapshot of the aggregator counters.
func (a *Aggregator) Stats() AggregatorStats {
	return AggregatorStats{}
}
