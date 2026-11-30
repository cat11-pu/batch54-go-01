package task

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-08"
)

func testBudget() *impl.IcmpErrorBudget {
	return impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     4,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    8,
		MaxCounterEntries: 32,
	})
}

func TestShouldSendAllowsUnicastTrigger(t *testing.T) {
	b := testBudget()
	now := time.Unix(1000, 0)
	v, err := b.ShouldSend(impl.Trigger{
		Dst:       netip.MustParseAddr("10.0.0.1"),
		Iface:     "eth0",
		ReplyType: 3,
	}, now)
	if err != nil {
		t.Fatalf("ShouldSend: %v", err)
	}
	if !v.Allow || v.Reason != impl.ReasonNone {
		t.Fatalf("want allow with empty reason, got allow=%v reason=%q", v.Allow, v.Reason)
	}
}

func TestShouldSendSuppressesMulticastDestination(t *testing.T) {
	b := testBudget()
	v, err := b.ShouldSend(impl.Trigger{
		Dst:       netip.MustParseAddr("224.0.0.1"),
		Iface:     "eth0",
		ReplyType: 3,
	}, time.Unix(1000, 0))
	if err != nil {
		t.Fatalf("ShouldSend: %v", err)
	}
	if v.Allow || v.Reason != impl.ReasonMulticast {
		t.Fatalf("want multicast suppression, got allow=%v reason=%q", v.Allow, v.Reason)
	}
}

func TestShouldSendSuppressesAfterDestinationRate(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     2,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    4,
		MaxCounterEntries: 16,
	})
	now := time.Unix(2000, 0)
	dst := netip.MustParseAddr("10.1.0.9")
	for i := 0; i < 2; i++ {
		v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now)
		if err != nil || !v.Allow {
			t.Fatalf("attempt %d: want allow, got allow=%v err=%v", i, v.Allow, err)
		}
	}
	v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now)
	if err != nil {
		t.Fatalf("third ShouldSend: %v", err)
	}
	if v.Allow || v.Reason != impl.ReasonDestinationRate {
		t.Fatalf("want destination rate suppression, got allow=%v reason=%q", v.Allow, v.Reason)
	}
}

func TestShouldSendRateWindowResetsNextSecond(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     1,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    4,
		MaxCounterEntries: 16,
	})
	now := time.Unix(3000, 0)
	dst := netip.MustParseAddr("10.2.0.9")
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now); err != nil || !v.Allow {
		t.Fatalf("first: allow=%v err=%v", v.Allow, err)
	}
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now); err != nil || v.Allow {
		t.Fatalf("second in same second must be suppressed, got allow=%v err=%v", v.Allow, err)
	}
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now.Add(time.Second)); err != nil || !v.Allow {
		t.Fatalf("new second must allow again, got allow=%v err=%v", v.Allow, err)
	}
}

func TestShouldSendCountsReplyTypesSeparately(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     1,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    4,
		MaxCounterEntries: 16,
	})
	now := time.Unix(4000, 0)
	dst := netip.MustParseAddr("10.3.0.9")
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now); err != nil || !v.Allow {
		t.Fatalf("type 3 first: allow=%v err=%v", v.Allow, err)
	}
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now); err != nil || v.Allow {
		t.Fatalf("type 3 second must be suppressed, got allow=%v err=%v", v.Allow, err)
	}
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 11}, now); err != nil || !v.Allow {
		t.Fatalf("type 11 must have its own budget, got allow=%v err=%v", v.Allow, err)
	}
}

func TestShouldSendSuppressesWhenInterfaceCapExhausted(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     10,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    4,
		MaxCounterEntries: 16,
	})
	if err := b.SetInterfaceCap("eth0", 2); err != nil {
		t.Fatalf("SetInterfaceCap: %v", err)
	}
	now := time.Unix(5000, 0)
	for i := 0; i < 2; i++ {
		v, err := b.ShouldSend(impl.Trigger{Dst: netip.MustParseAddr("10.4.0.1"), Iface: "eth0", ReplyType: 3}, now)
		if err != nil || !v.Allow {
			t.Fatalf("iface attempt %d: allow=%v err=%v", i, v.Allow, err)
		}
	}
	v, err := b.ShouldSend(impl.Trigger{Dst: netip.MustParseAddr("10.4.0.2"), Iface: "eth0", ReplyType: 3}, now)
	if err != nil {
		t.Fatalf("third ShouldSend: %v", err)
	}
	if v.Allow || v.Reason != impl.ReasonInterfaceCap {
		t.Fatalf("want interface cap suppression, got allow=%v reason=%q", v.Allow, v.Reason)
	}
}

func TestSetLimitsRejectsNonPositiveValues(t *testing.T) {
	b := testBudget()
	if err := b.SetInterfaceCap("eth0", 0); !errors.Is(err, impl.ErrInvalidCap) {
		t.Fatalf("want ErrInvalidCap for zero cap, got %v", err)
	}
	if err := b.SetPerDestRate(netip.MustParseAddr("10.5.0.1"), -1); !errors.Is(err, impl.ErrInvalidRate) {
		t.Fatalf("want ErrInvalidRate for negative rate, got %v", err)
	}
}

func TestSetPmtuAndLookup(t *testing.T) {
	b := testBudget()
	now := time.Unix(6000, 0)
	path := impl.PathKey{Src: netip.MustParseAddr("10.6.0.1"), Dst: netip.MustParseAddr("10.6.0.2")}
	missing := impl.PathKey{Src: netip.MustParseAddr("10.6.0.3"), Dst: netip.MustParseAddr("10.6.0.4")}
	if err := b.SetPmtu(path, 1400, now); err != nil {
		t.Fatalf("SetPmtu: %v", err)
	}
	mtu, ok := b.LookupPmtu(path, now)
	if !ok || mtu != 1400 {
		t.Fatalf("want 1400/true, got %d/%v", mtu, ok)
	}
	if mtu, ok := b.LookupPmtu(missing, now); ok || mtu != 0 {
		t.Fatalf("missing path must return 0/false, got %d/%v", mtu, ok)
	}
}

func TestRecordSentConsumesDestinationBudget(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     4,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    4,
		MaxCounterEntries: 16,
	})
	dst := netip.MustParseAddr("10.7.0.1")
	if err := b.SetPerDestRate(dst, 2); err != nil {
		t.Fatalf("SetPerDestRate: %v", err)
	}
	now := time.Unix(7000, 0)
	if err := b.RecordSent(dst, 3, now); err != nil {
		t.Fatalf("RecordSent first: %v", err)
	}
	if err := b.RecordSent(dst, 3, now); err != nil {
		t.Fatalf("RecordSent second: %v", err)
	}
	v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now)
	if err != nil {
		t.Fatalf("ShouldSend: %v", err)
	}
	if v.Allow || v.Reason != impl.ReasonDestinationRate {
		t.Fatalf("recorded sends must consume budget, got allow=%v reason=%q", v.Allow, v.Reason)
	}
}

func TestSetPmtuRejectsTooSmallValues(t *testing.T) {
	b := testBudget()
	path := impl.PathKey{Src: netip.MustParseAddr("10.8.0.1"), Dst: netip.MustParseAddr("10.8.0.2")}
	err := b.SetPmtu(path, 500, time.Unix(8000, 0))
	if !errors.Is(err, impl.ErrPmtuTooSmall) {
		t.Fatalf("want ErrPmtuTooSmall, got %v", err)
	}
}

func TestExportPmtuReturnsIndependentCopy(t *testing.T) {
	b := testBudget()
	now := time.Unix(9000, 0)
	path := impl.PathKey{Src: netip.MustParseAddr("10.9.0.1"), Dst: netip.MustParseAddr("10.9.0.2")}
	if err := b.SetPmtu(path, 1400, now); err != nil {
		t.Fatalf("SetPmtu: %v", err)
	}
	exported := b.ExportPmtu()
	if got := exported[path]; got != 1400 {
		t.Fatalf("want exported mtu 1400, got %d", got)
	}
	exported[path] = 900
	if mtu, ok := b.LookupPmtu(path, now); !ok || mtu != 1400 {
		t.Fatalf("export must be a copy, cache now %d/%v", mtu, ok)
	}
}

func TestPmtuCacheEvictsLeastRecentlyUsed(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     4,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    2,
		MaxCounterEntries: 16,
	})
	now := time.Unix(10000, 0)
	p1 := impl.PathKey{Src: netip.MustParseAddr("10.10.0.1"), Dst: netip.MustParseAddr("10.10.0.2")}
	p2 := impl.PathKey{Src: netip.MustParseAddr("10.10.0.3"), Dst: netip.MustParseAddr("10.10.0.4")}
	p3 := impl.PathKey{Src: netip.MustParseAddr("10.10.0.5"), Dst: netip.MustParseAddr("10.10.0.6")}
	if err := b.SetPmtu(p1, 1300, now); err != nil {
		t.Fatalf("SetPmtu p1: %v", err)
	}
	if err := b.SetPmtu(p2, 1300, now.Add(time.Second)); err != nil {
		t.Fatalf("SetPmtu p2: %v", err)
	}
	if err := b.SetPmtu(p3, 1300, now.Add(2*time.Second)); err != nil {
		t.Fatalf("SetPmtu p3: %v", err)
	}
	if got := b.PmtuCount(); got != 2 {
		t.Fatalf("want 2 pmtu entries, got %d", got)
	}
	if _, ok := b.LookupPmtu(p1, now.Add(2*time.Second)); ok {
		t.Fatalf("least recently used entry must be evicted")
	}
	if mtu, ok := b.LookupPmtu(p3, now.Add(2*time.Second)); !ok || mtu != 1300 {
		t.Fatalf("newest entry must remain, got %d/%v", mtu, ok)
	}
}

func TestSweepDropsExpiredCounterEntries(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     4,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    4,
		MaxCounterEntries: 16,
	})
	now := time.Unix(11000, 0)
	if v, err := b.ShouldSend(impl.Trigger{Dst: netip.MustParseAddr("10.11.0.1"), Iface: "eth0", ReplyType: 3}, now); err != nil || !v.Allow {
		t.Fatalf("ShouldSend: allow=%v err=%v", v.Allow, err)
	}
	if got := b.Sweep(now.Add(2 * time.Second)); got != 1 {
		t.Fatalf("want 1 swept entry, got %d", got)
	}
	if got := b.Stats().CounterEntries; got != 0 {
		t.Fatalf("want 0 counter entries after sweep, got %d", got)
	}
}

func TestStatsCountsAllowedAndSuppressed(t *testing.T) {
	b := testBudget()
	now := time.Unix(12000, 0)
	if _, err := b.ShouldSend(impl.Trigger{Dst: netip.MustParseAddr("10.12.0.1"), Iface: "eth0", ReplyType: 3}, now); err != nil {
		t.Fatalf("allowed ShouldSend: %v", err)
	}
	if _, err := b.ShouldSend(impl.Trigger{Dst: netip.MustParseAddr("224.0.0.9"), Iface: "eth0", ReplyType: 3}, now); err != nil {
		t.Fatalf("suppressed ShouldSend: %v", err)
	}
	s := b.Stats()
	if s.Allowed != 1 || s.Suppressed != 1 {
		t.Fatalf("want allowed=1 suppressed=1, got allowed=%d suppressed=%d", s.Allowed, s.Suppressed)
	}
}

func TestResetClearsDestinationBudget(t *testing.T) {
	b := impl.NewSuppressor(impl.SuppressorConfig{
		PerDestPerSec:     1,
		PmtuAging:         time.Minute,
		MaxPmtuEntries:    4,
		MaxCounterEntries: 16,
	})
	now := time.Unix(13000, 0)
	dst := netip.MustParseAddr("10.13.0.1")
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now); err != nil || !v.Allow {
		t.Fatalf("first: allow=%v err=%v", v.Allow, err)
	}
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now); err != nil || v.Allow {
		t.Fatalf("second must be suppressed, got allow=%v err=%v", v.Allow, err)
	}
	if err := b.Reset(dst); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if v, err := b.ShouldSend(impl.Trigger{Dst: dst, Iface: "eth0", ReplyType: 3}, now); err != nil || !v.Allow {
		t.Fatalf("after reset must allow, got allow=%v err=%v", v.Allow, err)
	}
}
