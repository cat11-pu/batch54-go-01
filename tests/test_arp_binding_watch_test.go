package task

import (
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-06"
)

func newWatch() *impl.Watch {
	return impl.NewWatch(impl.WatchConfig{
		Aging:              300 * time.Second,
		TombstoneTTL:       600 * time.Second,
		MaxTombstones:      16,
		ConflictWindow:     60 * time.Second,
		ConflictThreshold:  3,
		QuarantineDuration: 120 * time.Second,
	})
}

func mustMAC(t *testing.T, s string) net.HardwareAddr {
	t.Helper()
	m, err := net.ParseMAC(s)
	if err != nil {
		t.Fatalf("bad mac %q: %v", s, err)
	}
	return m
}

func TestLearnNewAddressBecomesDynamic(t *testing.T) {
	w := newWatch()
	t0 := time.Unix(1700000000, 0)
	ev := impl.ArpEvent{
		IP:    netip.MustParseAddr("10.0.0.1"),
		MAC:   mustMAC(t, "aa:bb:cc:00:00:01"),
		Iface: "eth0",
	}
	v, err := w.Learn(ev, t0)
	if err != nil {
		t.Fatalf("learn: %v", err)
	}
	if v != impl.VerdictLearned {
		t.Fatalf("want VerdictLearned, got %d", v)
	}
	b, ok := w.Lookup(ev.IP)
	if !ok {
		t.Fatalf("want binding for %v", ev.IP)
	}
	if b.Kind != impl.KindDynamic {
		t.Fatalf("want KindDynamic, got %d", b.Kind)
	}
	if b.MAC.String() != "aa:bb:cc:00:00:01" {
		t.Fatalf("want mac aa:bb:cc:00:00:01, got %v", b.MAC)
	}
	if !b.UpdatedAt.Equal(t0) {
		t.Fatalf("want updated at %v, got %v", t0, b.UpdatedAt)
	}
}

func TestLearnRejectsZeroIP(t *testing.T) {
	w := newWatch()
	ev := impl.ArpEvent{MAC: mustMAC(t, "aa:bb:cc:00:00:02"), Iface: "eth0"}
	if _, err := w.Learn(ev, time.Unix(1700000000, 0)); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestLearnRejectsEmptyMAC(t *testing.T) {
	w := newWatch()
	ev := impl.ArpEvent{IP: netip.MustParseAddr("10.0.0.2"), Iface: "eth0"}
	if _, err := w.Learn(ev, time.Unix(1700000000, 0)); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestLearnDynamicConflictKeepsBinding(t *testing.T) {
	w := newWatch()
	ip := netip.MustParseAddr("10.0.0.3")
	t0 := time.Unix(1700000000, 0)
	first := impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:03"), Iface: "eth0"}
	if _, err := w.Learn(first, t0); err != nil {
		t.Fatalf("first learn: %v", err)
	}
	second := impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:04"), Iface: "eth0"}
	v, err := w.Learn(second, t0.Add(time.Second))
	if err != nil {
		t.Fatalf("second learn: %v", err)
	}
	if v != impl.VerdictConflict {
		t.Fatalf("want VerdictConflict, got %d", v)
	}
	b, ok := w.Lookup(ip)
	if !ok {
		t.Fatalf("want binding for %v", ip)
	}
	if b.MAC.String() != "aa:bb:cc:00:00:03" {
		t.Fatalf("want original mac kept, got %v", b.MAC)
	}
	if b.Conflicts != 1 {
		t.Fatalf("want conflicts 1, got %d", b.Conflicts)
	}
}

func TestLearnConflictThresholdQuarantines(t *testing.T) {
	w := impl.NewWatch(impl.WatchConfig{
		Aging:              300 * time.Second,
		TombstoneTTL:       600 * time.Second,
		MaxTombstones:      16,
		ConflictWindow:     60 * time.Second,
		ConflictThreshold:  2,
		QuarantineDuration: 120 * time.Second,
	})
	ip := netip.MustParseAddr("10.0.0.4")
	t0 := time.Unix(1700000000, 0)
	if _, err := w.Learn(impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:05"), Iface: "eth0"}, t0); err != nil {
		t.Fatalf("learn base: %v", err)
	}
	if v, err := w.Learn(impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:06"), Iface: "eth0"}, t0); err != nil || v != impl.VerdictConflict {
		t.Fatalf("want conflict first, got %d err=%v", v, err)
	}
	if v, err := w.Learn(impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:07"), Iface: "eth0"}, t0); err != nil || v != impl.VerdictQuarantined {
		t.Fatalf("want quarantine on threshold, got %d err=%v", v, err)
	}
	if _, ok := w.Quarantined(ip); !ok {
		t.Fatalf("want quarantine record for %v", ip)
	}
}

func TestLearnWhileQuarantinedIsIgnored(t *testing.T) {
	w := newWatch()
	ip := netip.MustParseAddr("10.0.0.5")
	t0 := time.Unix(1700000000, 0)
	if err := w.Quarantine(ip, t0.Add(600*time.Second)); err != nil {
		t.Fatalf("quarantine: %v", err)
	}
	v, err := w.Learn(impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:08"), Iface: "eth0"}, t0)
	if err != nil {
		t.Fatalf("learn: %v", err)
	}
	if v != impl.VerdictQuarantined {
		t.Fatalf("want VerdictQuarantined, got %d", v)
	}
}

func TestBindStaticLookupReturnsStatic(t *testing.T) {
	w := newWatch()
	ip := netip.MustParseAddr("10.0.0.9")
	if err := w.BindStatic(ip, mustMAC(t, "aa:bb:cc:00:00:09"), "eth0"); err != nil {
		t.Fatalf("bind static: %v", err)
	}
	b, ok := w.Lookup(ip)
	if !ok {
		t.Fatalf("want static binding for %v", ip)
	}
	if b.Kind != impl.KindStatic {
		t.Fatalf("want KindStatic, got %d", b.Kind)
	}
	if b.MAC.String() != "aa:bb:cc:00:00:09" {
		t.Fatalf("want mac aa:bb:cc:00:00:09, got %v", b.MAC)
	}
}

func TestBindStaticRejectsEmptyIface(t *testing.T) {
	w := newWatch()
	err := w.BindStatic(netip.MustParseAddr("10.0.0.10"), mustMAC(t, "aa:bb:cc:00:00:0a"), "")
	if !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestSetTrustedPortListsSorted(t *testing.T) {
	w := newWatch()
	if err := w.SetTrustedPort("eth1", true); err != nil {
		t.Fatalf("trust eth1: %v", err)
	}
	if err := w.SetTrustedPort("eth0", true); err != nil {
		t.Fatalf("trust eth0: %v", err)
	}
	got := w.TrustedPorts()
	if len(got) != 2 || got[0] != "eth0" || got[1] != "eth1" {
		t.Fatalf("want [eth0 eth1], got %v", got)
	}
	if err := w.SetTrustedPort("eth1", false); err != nil {
		t.Fatalf("untrust eth1: %v", err)
	}
	got = w.TrustedPorts()
	if len(got) != 1 || got[0] != "eth0" {
		t.Fatalf("want [eth0], got %v", got)
	}
}

func TestQuarantineRecordsDeadline(t *testing.T) {
	w := newWatch()
	ip := netip.MustParseAddr("10.0.0.11")
	t0 := time.Unix(1700000000, 0)
	until := t0.Add(600 * time.Second)
	if err := w.Quarantine(ip, until); err != nil {
		t.Fatalf("quarantine: %v", err)
	}
	got, ok := w.Quarantined(ip)
	if !ok {
		t.Fatalf("want quarantine record")
	}
	if !got.Equal(until) {
		t.Fatalf("want until %v, got %v", until, got)
	}
}

func TestSweepAgesOutDynamicEntry(t *testing.T) {
	w := newWatch()
	ip := netip.MustParseAddr("10.0.0.12")
	t0 := time.Unix(1700000000, 0)
	if _, err := w.Learn(impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:0b"), Iface: "eth0"}, t0); err != nil {
		t.Fatalf("learn: %v", err)
	}
	if n := w.Sweep(t0.Add(301 * time.Second)); n != 1 {
		t.Fatalf("want 1 aged out, got %d", n)
	}
	if _, ok := w.Lookup(ip); ok {
		t.Fatalf("want binding aged out")
	}
}

func TestSweepKeepsFreshEntry(t *testing.T) {
	w := newWatch()
	ip := netip.MustParseAddr("10.0.0.13")
	t0 := time.Unix(1700000000, 0)
	if _, err := w.Learn(impl.ArpEvent{IP: ip, MAC: mustMAC(t, "aa:bb:cc:00:00:0c"), Iface: "eth0"}, t0); err != nil {
		t.Fatalf("learn: %v", err)
	}
	if n := w.Sweep(t0.Add(299 * time.Second)); n != 0 {
		t.Fatalf("want 0 aged out, got %d", n)
	}
	if _, ok := w.Lookup(ip); !ok {
		t.Fatalf("want fresh binding kept")
	}
}

func TestSnapshotRestoreKeepsStaticAndQuarantine(t *testing.T) {
	w := newWatch()
	staticIP := netip.MustParseAddr("10.0.0.14")
	quarIP := netip.MustParseAddr("10.0.0.15")
	if err := w.BindStatic(staticIP, mustMAC(t, "aa:bb:cc:00:00:0d"), "eth0"); err != nil {
		t.Fatalf("bind static: %v", err)
	}
	if err := w.Quarantine(quarIP, time.Unix(1700000000, 0).Add(600*time.Second)); err != nil {
		t.Fatalf("quarantine: %v", err)
	}
	data, err := w.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatalf("want non-empty snapshot")
	}
	w2 := newWatch()
	if err := w2.Restore(data); err != nil {
		t.Fatalf("restore: %v", err)
	}
	b, ok := w2.Lookup(staticIP)
	if !ok || b.Kind != impl.KindStatic {
		t.Fatalf("want static binding after restore, ok=%v kind=%d", ok, b.Kind)
	}
	if _, ok := w2.Quarantined(quarIP); !ok {
		t.Fatalf("want quarantine record after restore")
	}
}

func TestStatsCountsKinds(t *testing.T) {
	w := newWatch()
	if err := w.BindStatic(netip.MustParseAddr("10.0.0.20"), mustMAC(t, "aa:bb:cc:00:00:0e"), "eth0"); err != nil {
		t.Fatalf("bind static: %v", err)
	}
	t0 := time.Unix(1700000000, 0)
	for i, addr := range []string{"10.0.0.21", "10.0.0.22"} {
		ev := impl.ArpEvent{
			IP:    netip.MustParseAddr(addr),
			MAC:   mustMAC(t, []string{"aa:bb:cc:00:00:0f", "aa:bb:cc:00:00:10"}[i]),
			Iface: "eth0",
		}
		if _, err := w.Learn(ev, t0); err != nil {
			t.Fatalf("learn %s: %v", addr, err)
		}
	}
	if err := w.Quarantine(netip.MustParseAddr("10.0.0.23"), t0.Add(600*time.Second)); err != nil {
		t.Fatalf("quarantine: %v", err)
	}
	st := w.Stats()
	if st.Static != 1 || st.Dynamic != 2 || st.Quarantined != 1 {
		t.Fatalf("want static 1 dynamic 2 quarantined 1, got %d %d %d", st.Static, st.Dynamic, st.Quarantined)
	}
}

func TestConcurrentLearnDistinctAddresses(t *testing.T) {
	w := newWatch()
	t0 := time.Unix(1700000000, 0)
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ev := impl.ArpEvent{
				IP:    netip.MustParseAddr(netip.AddrFrom4([4]byte{10, 1, 0, byte(i + 1)}).String()),
				MAC:   net.HardwareAddr{0xaa, 0xbb, 0xcc, 0x11, 0x00, byte(i)},
				Iface: "eth0",
			}
			if _, err := w.Learn(ev, t0); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent learn: %v", err)
	}
	if got := w.Stats().Dynamic; got != 24 {
		t.Fatalf("want 24 dynamic entries, got %d", got)
	}
}
