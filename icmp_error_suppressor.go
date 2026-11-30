package task

import (
	"errors"
	"net/netip"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidConfig = errors.New("invalid suppressor config")
	ErrInvalidCap    = errors.New("invalid interface cap")
	ErrInvalidRate   = errors.New("invalid destination rate")
	ErrPmtuTooSmall  = errors.New("pmtu too small")
)

// ReasonCode explains why an ICMP error was allowed or suppressed.
type ReasonCode string

const (
	ReasonNone            ReasonCode = ""
	ReasonIcmpError       ReasonCode = "icmp_error_response"
	ReasonMulticast       ReasonCode = "multicast_destination"
	ReasonDestinationRate ReasonCode = "destination_rate"
	ReasonInterfaceCap    ReasonCode = "interface_cap"
)

// Trigger describes the packet that would cause an ICMP error to be sent.
type Trigger struct {
	Dst       netip.Addr
	Iface     string
	IsIcmp    bool
	IcmpType  uint8
	ReplyType uint8
}

// Verdict is the gate decision for one prospective ICMP error.
type Verdict struct {
	Allow  bool
	Reason ReasonCode
}

// PathKey identifies a path for the PMTU cache.
type PathKey struct {
	Src netip.Addr
	Dst netip.Addr
}

// SuppressorConfig holds limits and aging parameters.
type SuppressorConfig struct {
	PerDestPerSec     int
	PmtuAging         time.Duration
	MaxPmtuEntries    int
	MaxCounterEntries int
}

// SuppressorStats is a point-in-time snapshot of suppressor counters.
type SuppressorStats struct {
	Allowed        uint64
	Suppressed     uint64
	PmtuEntries    int
	CounterEntries int
}

// IcmpErrorBudget gates ICMP error generation per destination and interface.
type IcmpErrorBudget struct {
	cfg SuppressorConfig
}

// NewSuppressor builds an IcmpErrorBudget with the supplied configuration.
func NewSuppressor(cfg SuppressorConfig) *IcmpErrorBudget {
	return &IcmpErrorBudget{cfg: cfg}
}

// ShouldSend decides whether an ICMP error may be generated for trigger.
func (b *IcmpErrorBudget) ShouldSend(trigger Trigger, now time.Time) (Verdict, error) {
	return Verdict{}, errNotImplemented
}

// RecordSent accounts for an ICMP error that was already transmitted.
func (b *IcmpErrorBudget) RecordSent(dst netip.Addr, typ uint8, now time.Time) error {
	return errNotImplemented
}

// SetPmtu records a path MTU observation.
func (b *IcmpErrorBudget) SetPmtu(path PathKey, mtu int, now time.Time) error {
	return errNotImplemented
}

// LookupPmtu returns the cached PMTU for path when present.
func (b *IcmpErrorBudget) LookupPmtu(path PathKey, now time.Time) (int, bool) {
	return 0, false
}

// SetInterfaceCap sets the aggregate per-second cap for an interface.
func (b *IcmpErrorBudget) SetInterfaceCap(iface string, perSec int) error {
	return errNotImplemented
}

// SetPerDestRate overrides the per-second cap for one destination.
func (b *IcmpErrorBudget) SetPerDestRate(dst netip.Addr, perSec int) error {
	return errNotImplemented
}

// Sweep removes expired counter entries and reports how many were removed.
func (b *IcmpErrorBudget) Sweep(now time.Time) int {
	return 0
}

// Reset clears all rate counters for dst.
func (b *IcmpErrorBudget) Reset(dst netip.Addr) error {
	return errNotImplemented
}

// ExportPmtu returns a copy of the PMTU cache.
func (b *IcmpErrorBudget) ExportPmtu() map[PathKey]int {
	return nil
}

// PmtuCount reports the number of cached PMTU entries.
func (b *IcmpErrorBudget) PmtuCount() int {
	return 0
}

// Stats returns a snapshot of the suppressor counters.
func (b *IcmpErrorBudget) Stats() SuppressorStats {
	return SuppressorStats{}
}
