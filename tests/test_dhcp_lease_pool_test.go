package task

import (
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-07"
)

func newPool() *impl.Pool {
	return impl.NewPool(impl.PoolConfig{
		Subnet:      netip.MustParsePrefix("10.0.0.0/29"),
		Reserved:    []netip.Addr{netip.MustParseAddr("10.0.0.1")},
		LeaseTTL:    60 * time.Second,
		OfferTTL:    30 * time.Second,
		DeclineTTL:  600 * time.Second,
		MaxDeclined: 8,
	})
}

func TestDiscoverOffersAddressInSubnet(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:01", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if !offer.IP.IsValid() {
		t.Fatalf("want valid offered address")
	}
	if !netip.MustParsePrefix("10.0.0.0/29").Contains(offer.IP) {
		t.Fatalf("want address inside subnet, got %v", offer.IP)
	}
	if offer.IP == netip.MustParseAddr("10.0.0.0") || offer.IP == netip.MustParseAddr("10.0.0.7") {
		t.Fatalf("network or broadcast address offered: %v", offer.IP)
	}
	if offer.MAC != "aa:bb:cc:00:00:01" {
		t.Fatalf("want offer mac aa:bb:cc:00:00:01, got %q", offer.MAC)
	}
	if want := t0.Add(30 * time.Second); !offer.ExpiresAt.Equal(want) {
		t.Fatalf("want offer expires at %v, got %v", want, offer.ExpiresAt)
	}
}

func TestDiscoverRejectsEmptyMAC(t *testing.T) {
	p := newPool()
	if _, err := p.Discover("", impl.RequestOptions{}, time.Unix(1700000000, 0)); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestRequestBindsOffer(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:02", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	lease, err := p.Request("aa:bb:cc:00:00:02", offer.IP, t0.Add(time.Second))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if lease.State != impl.LeaseBound {
		t.Fatalf("want LeaseBound, got %d", lease.State)
	}
	if lease.IP != offer.IP {
		t.Fatalf("want ip %v, got %v", offer.IP, lease.IP)
	}
	if lease.MAC != "aa:bb:cc:00:00:02" {
		t.Fatalf("want mac aa:bb:cc:00:00:02, got %q", lease.MAC)
	}
	if want := t0.Add(61 * time.Second); !lease.ExpiresAt.Equal(want) {
		t.Fatalf("want lease expires at %v, got %v", want, lease.ExpiresAt)
	}
}

func TestRequestRejectsUnOfferedIP(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	if _, err := p.Discover("aa:bb:cc:00:00:03", impl.RequestOptions{}, t0); err != nil {
		t.Fatalf("discover a: %v", err)
	}
	offerB, err := p.Discover("aa:bb:cc:00:00:04", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover b: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:03", offerB.IP, t0); !errors.Is(err, impl.ErrOfferMismatch) {
		t.Fatalf("want ErrOfferMismatch, got %v", err)
	}
}

func TestRequestRejectsExpiredOffer(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:04", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:04", offer.IP, t0.Add(31*time.Second)); !errors.Is(err, impl.ErrOfferExpired) {
		t.Fatalf("want ErrOfferExpired, got %v", err)
	}
}

func TestRenewExtendsLease(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:05", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:05", offer.IP, t0); err != nil {
		t.Fatalf("request: %v", err)
	}
	lease, err := p.Renew(offer.IP, "aa:bb:cc:00:00:05", t0.Add(50*time.Second))
	if err != nil {
		t.Fatalf("renew: %v", err)
	}
	if want := t0.Add(110 * time.Second); !lease.ExpiresAt.Equal(want) {
		t.Fatalf("want renewed expiry %v, got %v", want, lease.ExpiresAt)
	}
	if lease.State != impl.LeaseBound {
		t.Fatalf("want LeaseBound, got %d", lease.State)
	}
}

func TestRenewRejectsWrongMAC(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:06", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:06", offer.IP, t0); err != nil {
		t.Fatalf("request: %v", err)
	}
	if _, err := p.Renew(offer.IP, "aa:bb:cc:00:00:99", t0.Add(time.Second)); !errors.Is(err, impl.ErrUnknownLease) {
		t.Fatalf("want ErrUnknownLease, got %v", err)
	}
}

func TestReleaseFreesAddress(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	before := p.Available()
	offer, err := p.Discover("aa:bb:cc:00:00:07", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:07", offer.IP, t0); err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := p.Release(offer.IP); err != nil {
		t.Fatalf("release: %v", err)
	}
	if got := p.Stats().Bound; got != 0 {
		t.Fatalf("want 0 bound, got %d", got)
	}
	if got := p.Available(); got != before {
		t.Fatalf("want %d available after release, got %d", before, got)
	}
	if err := p.Release(offer.IP); !errors.Is(err, impl.ErrUnknownLease) {
		t.Fatalf("want ErrUnknownLease, got %v", err)
	}
}

func TestDeclineMarksAddressUnavailable(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:08", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:08", offer.IP, t0); err != nil {
		t.Fatalf("request: %v", err)
	}
	until := t0.Add(600 * time.Second)
	if err := p.Decline(offer.IP, until); err != nil {
		t.Fatalf("decline: %v", err)
	}
	got, ok := p.DeclineUntil(offer.IP)
	if !ok {
		t.Fatalf("want decline record")
	}
	if !got.Equal(until) {
		t.Fatalf("want decline until %v, got %v", until, got)
	}
	if _, err := p.Request("aa:bb:cc:00:00:09", offer.IP, t0.Add(time.Second)); !errors.Is(err, impl.ErrDeclined) {
		t.Fatalf("want ErrDeclined, got %v", err)
	}
	if got := p.Stats().Declined; got != 1 {
		t.Fatalf("want 1 declined, got %d", got)
	}
}

func TestStatsCountsStates(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offerA, err := p.Discover("aa:bb:cc:00:00:0a", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover a: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:0a", offerA.IP, t0); err != nil {
		t.Fatalf("request a: %v", err)
	}
	if _, err := p.Discover("aa:bb:cc:00:00:0b", impl.RequestOptions{}, t0); err != nil {
		t.Fatalf("discover b: %v", err)
	}
	offerC, err := p.Discover("aa:bb:cc:00:00:0c", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover c: %v", err)
	}
	if err := p.Decline(offerC.IP, t0.Add(600*time.Second)); err != nil {
		t.Fatalf("decline: %v", err)
	}
	st := p.Stats()
	if st.Bound != 1 || st.Offered != 1 || st.Declined != 1 {
		t.Fatalf("want bound 1 offered 1 declined 1, got %d %d %d", st.Bound, st.Offered, st.Declined)
	}
}

func TestSweepExpiresOffers(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	before := p.Available()
	if _, err := p.Discover("aa:bb:cc:00:00:0c", impl.RequestOptions{}, t0); err != nil {
		t.Fatalf("discover: %v", err)
	}
	if n := p.Sweep(t0.Add(31 * time.Second)); n != 1 {
		t.Fatalf("want 1 expired offer, got %d", n)
	}
	if got := p.Stats().Offered; got != 0 {
		t.Fatalf("want 0 offers, got %d", got)
	}
	if got := p.Available(); got != before {
		t.Fatalf("want %d available, got %d", before, got)
	}
}

func TestSweepExpiresLeases(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:0d", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:0d", offer.IP, t0); err != nil {
		t.Fatalf("request: %v", err)
	}
	if n := p.Sweep(t0.Add(61 * time.Second)); n != 1 {
		t.Fatalf("want 1 expired lease, got %d", n)
	}
	if got := p.Stats().Bound; got != 0 {
		t.Fatalf("want 0 bound, got %d", got)
	}
	if _, err := p.Renew(offer.IP, "aa:bb:cc:00:00:0d", t0.Add(62*time.Second)); !errors.Is(err, impl.ErrUnknownLease) {
		t.Fatalf("want ErrUnknownLease, got %v", err)
	}
}

func TestSnapshotRestoreKeepsBindings(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	offer, err := p.Discover("aa:bb:cc:00:00:0e", impl.RequestOptions{}, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if _, err := p.Request("aa:bb:cc:00:00:0e", offer.IP, t0); err != nil {
		t.Fatalf("request: %v", err)
	}
	data, err := p.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatalf("want non-empty snapshot")
	}
	p2 := newPool()
	if err := p2.Restore(data); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := p2.Stats().Bound; got != 1 {
		t.Fatalf("want 1 bound after restore, got %d", got)
	}
	lease, err := p2.Renew(offer.IP, "aa:bb:cc:00:00:0e", t0.Add(50*time.Second))
	if err != nil {
		t.Fatalf("renew after restore: %v", err)
	}
	if want := t0.Add(110 * time.Second); !lease.ExpiresAt.Equal(want) {
		t.Fatalf("want renewed expiry %v, got %v", want, lease.ExpiresAt)
	}
}

func TestRequestedAddressHonored(t *testing.T) {
	p := newPool()
	t0 := time.Unix(1700000000, 0)
	opts := impl.RequestOptions{Requested: netip.MustParseAddr("10.0.0.5")}
	offer, err := p.Discover("aa:bb:cc:00:00:0f", opts, t0)
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if offer.IP != netip.MustParseAddr("10.0.0.5") {
		t.Fatalf("want requested 10.0.0.5, got %v", offer.IP)
	}
}

func TestConcurrentDiscoverNeverDuplicates(t *testing.T) {
	p := impl.NewPool(impl.PoolConfig{
		Subnet:      netip.MustParsePrefix("10.9.0.0/28"),
		LeaseTTL:    60 * time.Second,
		OfferTTL:    30 * time.Second,
		DeclineTTL:  600 * time.Second,
		MaxDeclined: 8,
	})
	t0 := time.Unix(1700000000, 0)
	var wg sync.WaitGroup
	var mu sync.Mutex
	seen := make(map[netip.Addr]bool)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			offer, err := p.Discover(fmt.Sprintf("aa:bb:cc:00:01:%02x", i), impl.RequestOptions{}, t0)
			if err != nil {
				errs <- err
				return
			}
			mu.Lock()
			seen[offer.IP] = true
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent discover: %v", err)
	}
	if len(seen) != 8 {
		t.Fatalf("want 8 distinct offers, got %d", len(seen))
	}
	if got := p.Stats().Offered; got != 8 {
		t.Fatalf("want 8 outstanding offers, got %d", got)
	}
}
