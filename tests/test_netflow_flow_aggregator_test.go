package task

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-09"
)

func testAggregator() *impl.Aggregator {
	return impl.NewAggregator(impl.AggregatorConfig{
		ActiveTimeout:   time.Hour,
		InactiveTimeout: time.Hour,
		MaxFlows:        16,
		CompletedLimit:  32,
	})
}

func installTemplate(t *testing.T, a *impl.Aggregator, id, version uint32) {
	t.Helper()
	if err := a.MergeTemplate(id, impl.Template{ID: id, Version: version, FieldCount: 5}); err != nil {
		t.Fatalf("MergeTemplate(%d): %v", id, err)
	}
}

func metaFor(id uint32) impl.PacketMeta {
	return impl.PacketMeta{
		TemplateID: id,
		Iface:      "eth0",
		Src:        netip.MustParseAddr("10.0.0.1"),
		Dst:        netip.MustParseAddr("10.0.0.2"),
		SrcPort:    12345,
		DstPort:    443,
		Proto:      6,
		ExportSeq:  1,
		Packets:    1,
		Bytes:      1000,
	}
}

func TestObserveCreatesActiveFlow(t *testing.T) {
	a := testAggregator()
	installTemplate(t, a, 1, 1)
	now := time.Unix(1000, 0)
	m := metaFor(1)
	if err := a.Observe(m, now); err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if got := a.Active(now); got != 1 {
		t.Fatalf("want 1 active flow, got %d", got)
	}
	rec, ok := a.Lookup(impl.FlowKeyFor(m))
	if !ok || rec.TemplateID != 1 {
		t.Fatalf("want template 1 record, got ok=%v rec=%+v", ok, rec)
	}
}

func TestObserveAggregatesInOrderCounters(t *testing.T) {
	a := testAggregator()
	installTemplate(t, a, 1, 1)
	now := time.Unix(2000, 0)
	m1 := metaFor(1)
	m1.ExportSeq = 1
	m1.Packets = 1
	m1.Bytes = 1000
	if err := a.Observe(m1, now); err != nil {
		t.Fatalf("Observe first: %v", err)
	}
	m2 := m1
	m2.ExportSeq = 2
	m2.Packets = 2
	m2.Bytes = 1500
	if err := a.Observe(m2, now); err != nil {
		t.Fatalf("Observe second: %v", err)
	}
	rec, ok := a.Lookup(impl.FlowKeyFor(m2))
	if !ok {
		t.Fatalf("flow missing after in-order updates")
	}
	if rec.Bytes != 1500 || rec.Packets != 2 {
		t.Fatalf("want bytes=1500 packets=2, got bytes=%d packets=%d", rec.Bytes, rec.Packets)
	}
}

func TestObserveRejectsUnknownTemplate(t *testing.T) {
	a := testAggregator()
	err := a.Observe(metaFor(7), time.Unix(3000, 0))
	if !errors.Is(err, impl.ErrUnknownTemplate) {
		t.Fatalf("want ErrUnknownTemplate, got %v", err)
	}
}

func TestMergeTemplateRejectsInvalidIDs(t *testing.T) {
	a := testAggregator()
	if err := a.MergeTemplate(0, impl.Template{ID: 0, Version: 1}); !errors.Is(err, impl.ErrInvalidTemplate) {
		t.Fatalf("want ErrInvalidTemplate for id 0, got %v", err)
	}
	if err := a.MergeTemplate(3, impl.Template{ID: 4, Version: 1}); !errors.Is(err, impl.ErrInvalidTemplate) {
		t.Fatalf("want ErrInvalidTemplate for mismatched id, got %v", err)
	}
}

func TestMergeTemplateFlushesOldFlows(t *testing.T) {
	a := testAggregator()
	installTemplate(t, a, 1, 1)
	now := time.Unix(4000, 0)
	if err := a.Observe(metaFor(1), now); err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if err := a.MergeTemplate(1, impl.Template{ID: 1, Version: 2, FieldCount: 5}); err != nil {
		t.Fatalf("MergeTemplate v2: %v", err)
	}
	records := a.Flush(now)
	if len(records) != 1 || records[0].TemplateID != 1 {
		t.Fatalf("want one record for template 1, got %+v", records)
	}
	if got := a.Active(now); got != 0 {
		t.Fatalf("old-template flow must leave the table, got %d active", got)
	}
}

func TestFlushInactiveTimeout(t *testing.T) {
	a := impl.NewAggregator(impl.AggregatorConfig{
		ActiveTimeout:   time.Hour,
		InactiveTimeout: 5 * time.Second,
		MaxFlows:        16,
		CompletedLimit:  32,
	})
	installTemplate(t, a, 1, 1)
	now := time.Unix(5000, 0)
	if err := a.Observe(metaFor(1), now); err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if records := a.Flush(now.Add(6 * time.Second)); len(records) != 1 {
		t.Fatalf("want inactive flow flushed, got %d records", len(records))
	}
	if got := a.Active(now.Add(6 * time.Second)); got != 0 {
		t.Fatalf("want 0 active after inactive flush, got %d", got)
	}
}

func TestFlushActiveTimeout(t *testing.T) {
	a := impl.NewAggregator(impl.AggregatorConfig{
		ActiveTimeout:   10 * time.Second,
		InactiveTimeout: time.Hour,
		MaxFlows:        16,
		CompletedLimit:  32,
	})
	installTemplate(t, a, 1, 1)
	now := time.Unix(6000, 0)
	if err := a.Observe(metaFor(1), now); err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if records := a.Flush(now.Add(11 * time.Second)); len(records) != 1 {
		t.Fatalf("want active flow flushed, got %d records", len(records))
	}
}

func TestFlushBeforeTimeoutReturnsEmpty(t *testing.T) {
	a := testAggregator()
	installTemplate(t, a, 1, 1)
	now := time.Unix(7000, 0)
	if err := a.Observe(metaFor(1), now); err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if records := a.Flush(now.Add(time.Second)); len(records) != 0 {
		t.Fatalf("want no records before timeout, got %d", len(records))
	}
	if got := a.Active(now.Add(time.Second)); got != 1 {
		t.Fatalf("want 1 active flow, got %d", got)
	}
}

func TestMaxFlowsEvictsLeastRecentlyUpdated(t *testing.T) {
	a := impl.NewAggregator(impl.AggregatorConfig{
		ActiveTimeout:   time.Hour,
		InactiveTimeout: time.Hour,
		MaxFlows:        2,
		CompletedLimit:  32,
	})
	installTemplate(t, a, 1, 1)
	now := time.Unix(8000, 0)
	mA := metaFor(1)
	mA.SrcPort = 1001
	mB := metaFor(1)
	mB.SrcPort = 1002
	mC := metaFor(1)
	mC.SrcPort = 1003
	if err := a.Observe(mA, now); err != nil {
		t.Fatalf("Observe A: %v", err)
	}
	if err := a.Observe(mB, now.Add(time.Second)); err != nil {
		t.Fatalf("Observe B: %v", err)
	}
	if err := a.Observe(mC, now.Add(2*time.Second)); err != nil {
		t.Fatalf("Observe C: %v", err)
	}
	if got := a.Active(now.Add(2 * time.Second)); got != 2 {
		t.Fatalf("want 2 active flows at cap, got %d", got)
	}
	records := a.Flush(now.Add(2 * time.Second))
	if len(records) != 1 || records[0].Key != impl.FlowKeyFor(mA) {
		t.Fatalf("want oldest flow evicted, got %+v", records)
	}
}

func TestCloseReturnsFinalRecord(t *testing.T) {
	a := testAggregator()
	installTemplate(t, a, 1, 1)
	now := time.Unix(9000, 0)
	m := metaFor(1)
	m.Bytes = 900
	if err := a.Observe(m, now); err != nil {
		t.Fatalf("Observe: %v", err)
	}
	key := impl.FlowKeyFor(m)
	rec, err := a.Close(key)
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	if rec.Bytes != 900 {
		t.Fatalf("want final bytes 900, got %d", rec.Bytes)
	}
	if got := a.Active(now); got != 0 {
		t.Fatalf("want 0 active after close, got %d", got)
	}
	if _, err := a.Close(key); !errors.Is(err, impl.ErrFlowNotFound) {
		t.Fatalf("want ErrFlowNotFound on second close, got %v", err)
	}
}

func TestSetSamplingRejectsNegativeRate(t *testing.T) {
	a := testAggregator()
	if err := a.SetSampling("eth0", -1); !errors.Is(err, impl.ErrInvalidSampling) {
		t.Fatalf("want ErrInvalidSampling, got %v", err)
	}
	if err := a.SetSampling("eth0", 0); err != nil {
		t.Fatalf("rate 0 must be accepted: %v", err)
	}
	if got := a.SamplingRate("eth0"); got != 0 {
		t.Fatalf("want sampling rate 0, got %d", got)
	}
}

func TestSetTimeoutsRejectsNonPositiveValues(t *testing.T) {
	a := testAggregator()
	if err := a.SetTimeouts(0, time.Second); !errors.Is(err, impl.ErrInvalidTimeout) {
		t.Fatalf("want ErrInvalidTimeout for active 0, got %v", err)
	}
	if err := a.SetTimeouts(time.Second, 0); !errors.Is(err, impl.ErrInvalidTimeout) {
		t.Fatalf("want ErrInvalidTimeout for inactive 0, got %v", err)
	}
	if err := a.SetTimeouts(time.Second, 2*time.Second); err != nil {
		t.Fatalf("valid timeouts must be accepted: %v", err)
	}
}

func TestObserveDuplicateExportIsIdempotent(t *testing.T) {
	a := testAggregator()
	installTemplate(t, a, 1, 1)
	now := time.Unix(10000, 0)
	m := metaFor(1)
	m.ExportSeq = 5
	m.Packets = 3
	m.Bytes = 900
	if err := a.Observe(m, now); err != nil {
		t.Fatalf("Observe first: %v", err)
	}
	if err := a.Observe(m, now); err != nil {
		t.Fatalf("Observe duplicate: %v", err)
	}
	rec, ok := a.Lookup(impl.FlowKeyFor(m))
	if !ok {
		t.Fatalf("flow missing after duplicate export")
	}
	if rec.Packets != 3 || rec.Bytes != 900 {
		t.Fatalf("duplicate export must not double counters, got packets=%d bytes=%d", rec.Packets, rec.Bytes)
	}
}

func TestStatsCountsObservedAndFlushed(t *testing.T) {
	a := impl.NewAggregator(impl.AggregatorConfig{
		ActiveTimeout:   time.Hour,
		InactiveTimeout: time.Second,
		MaxFlows:        16,
		CompletedLimit:  32,
	})
	installTemplate(t, a, 1, 1)
	now := time.Unix(11000, 0)
	m1 := metaFor(1)
	m1.SrcPort = 2001
	m2 := metaFor(1)
	m2.SrcPort = 2002
	if err := a.Observe(m1, now); err != nil {
		t.Fatalf("Observe m1: %v", err)
	}
	if err := a.Observe(m2, now); err != nil {
		t.Fatalf("Observe m2: %v", err)
	}
	records := a.Flush(now.Add(2 * time.Second))
	if len(records) != 2 {
		t.Fatalf("want 2 flushed records, got %d", len(records))
	}
	s := a.Stats()
	if s.Observed != 2 || s.Flushed != 2 || s.Active != 0 {
		t.Fatalf("want observed=2 flushed=2 active=0, got %+v", s)
	}
}

func TestObserveRejectsInvalidPacket(t *testing.T) {
	a := testAggregator()
	installTemplate(t, a, 1, 1)
	m := metaFor(1)
	m.Src = netip.Addr{}
	if err := a.Observe(m, time.Unix(12000, 0)); !errors.Is(err, impl.ErrInvalidPacket) {
		t.Fatalf("want ErrInvalidPacket for zero source, got %v", err)
	}
	m = metaFor(1)
	m.Proto = 0
	if err := a.Observe(m, time.Unix(12000, 0)); !errors.Is(err, impl.ErrInvalidPacket) {
		t.Fatalf("want ErrInvalidPacket for zero proto, got %v", err)
	}
}
