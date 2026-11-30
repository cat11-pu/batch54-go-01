package task

import (
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-04"
)

func newBucket() *impl.Bucket {
	return impl.NewBucket(impl.BucketConfig{
		PrefixBits:             24,
		CookieLen:              16,
		RotationPeriod:         10 * time.Minute,
		OverlapWindow:          5 * time.Minute,
		PrefixWindow:           60 * time.Second,
		MaxEarlyBytesPerPrefix: 8192,
		MaxEarlyBytesPerConn:   16384,
	})
}

func newSmallConnBucket() *impl.Bucket {
	return impl.NewBucket(impl.BucketConfig{
		PrefixBits:             24,
		CookieLen:              16,
		RotationPeriod:         10 * time.Minute,
		OverlapWindow:          5 * time.Minute,
		PrefixWindow:           60 * time.Second,
		MaxEarlyBytesPerPrefix: 8192,
		MaxEarlyBytesPerConn:   4096,
	})
}

func TestIssueCookieSetsFields(t *testing.T) {
	b := newBucket()
	addr := netip.MustParseAddr("10.0.0.5")
	t0 := time.Unix(1700000000, 0)
	ck, err := b.IssueCookie(addr, t0)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if len(ck.Value) != 16 {
		t.Fatalf("want cookie len 16, got %d", len(ck.Value))
	}
	if ck.Generation != 1 {
		t.Fatalf("want generation 1, got %d", ck.Generation)
	}
	if !ck.IssuedAt.Equal(t0) {
		t.Fatalf("want issued at %v, got %v", t0, ck.IssuedAt)
	}
}

func TestIssueCookieRejectsZeroAddr(t *testing.T) {
	b := newBucket()
	if _, err := b.IssueCookie(netip.Addr{}, time.Unix(1700000000, 0)); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestValidateAcceptsFreshCookie(t *testing.T) {
	b := newBucket()
	addr := netip.MustParseAddr("10.0.0.5")
	t0 := time.Unix(1700000000, 0)
	ck, err := b.IssueCookie(addr, t0)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	st, err := b.Validate(addr, ck.Value, t0.Add(time.Second))
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if st != impl.CookieValid {
		t.Fatalf("want CookieValid, got %d", st)
	}
}

func TestValidateRejectsForeignKey(t *testing.T) {
	b := newBucket()
	owner := netip.MustParseAddr("10.0.0.5")
	other := netip.MustParseAddr("10.0.0.6")
	t0 := time.Unix(1700000000, 0)
	ck, err := b.IssueCookie(owner, t0)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	st, err := b.Validate(other, ck.Value, t0.Add(time.Second))
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if st != impl.CookieInvalid {
		t.Fatalf("want CookieInvalid, got %d", st)
	}
}

func TestValidateRejectsMalformedCookie(t *testing.T) {
	b := newBucket()
	addr := netip.MustParseAddr("10.0.0.5")
	st, err := b.Validate(addr, []byte{1, 2, 3}, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatalf("want nil error for malformed cookie, got %v", err)
	}
	if st != impl.CookieInvalid {
		t.Fatalf("want CookieInvalid, got %d", st)
	}
}

func TestValidateExpiredCookie(t *testing.T) {
	b := newBucket()
	addr := netip.MustParseAddr("10.0.0.5")
	t0 := time.Unix(1700000000, 0)
	ck, err := b.IssueCookie(addr, t0)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	st, err := b.Validate(addr, ck.Value, t0.Add(16*time.Minute))
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if st != impl.CookieExpired {
		t.Fatalf("want CookieExpired, got %d", st)
	}
}

func TestRotateKeysAdvancesGeneration(t *testing.T) {
	b := newBucket()
	addr := netip.MustParseAddr("10.0.0.5")
	t0 := time.Unix(1700000000, 0)
	if err := b.RotateKeys(t0.Add(10 * time.Minute)); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if gen := b.Stats().Generation; gen != 2 {
		t.Fatalf("want generation 2, got %d", gen)
	}
	ck, err := b.IssueCookie(addr, t0.Add(10*time.Minute))
	if err != nil {
		t.Fatalf("issue after rotate: %v", err)
	}
	if ck.Generation != 2 {
		t.Fatalf("want new cookie generation 2, got %d", ck.Generation)
	}
}

func TestAdmitDataWithinBudget(t *testing.T) {
	b := newBucket()
	p := netip.MustParsePrefix("10.1.0.0/24")
	v, err := b.AdmitData(p, 1, 2000, false)
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	if v != impl.VerdictAdmit {
		t.Fatalf("want VerdictAdmit, got %d", v)
	}
	if got := b.Budget(p); got != 6192 {
		t.Fatalf("want budget 6192, got %d", got)
	}
}

func TestAdmitDataRejectsOverConnLimit(t *testing.T) {
	b := newSmallConnBucket()
	p := netip.MustParsePrefix("10.1.0.0/24")
	if _, err := b.AdmitData(p, 7, 9000, false); !errors.Is(err, impl.ErrConnLimit) {
		t.Fatalf("want ErrConnLimit, got %v", err)
	}
}

func TestAdmitDataRejectsNegative(t *testing.T) {
	b := newBucket()
	p := netip.MustParsePrefix("10.1.0.0/24")
	if _, err := b.AdmitData(p, 1, -1, false); !errors.Is(err, impl.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestAdmitDataUpdatesStats(t *testing.T) {
	b := newBucket()
	p := netip.MustParsePrefix("10.2.0.0/24")
	if _, err := b.AdmitData(p, 3, 2000, false); err != nil {
		t.Fatalf("admit: %v", err)
	}
	st := b.Stats()
	if st.AcceptedEarly != 1 {
		t.Fatalf("want accepted 1, got %d", st.AcceptedEarly)
	}
	if st.Prefixes != 1 {
		t.Fatalf("want prefixes 1, got %d", st.Prefixes)
	}
	if st.PrefixBytes != 2000 {
		t.Fatalf("want prefix bytes 2000, got %d", st.PrefixBytes)
	}
}

func TestAdvanceResetsWindowBudget(t *testing.T) {
	b := newBucket()
	p := netip.MustParsePrefix("10.3.0.0/24")
	if _, err := b.AdmitData(p, 4, 8192, false); err != nil {
		t.Fatalf("admit: %v", err)
	}
	if got := b.Budget(p); got != 0 {
		t.Fatalf("want budget 0, got %d", got)
	}
	if n := b.Advance(time.Now().Add(2 * time.Minute)); n != 1 {
		t.Fatalf("want 1 window reset, got %d", n)
	}
	if got := b.Budget(p); got != 8192 {
		t.Fatalf("want budget 8192 after reset, got %d", got)
	}
}

func TestMarkReplayableUpdatesStats(t *testing.T) {
	b := newBucket()
	if err := b.MarkReplayable(42, true); err != nil {
		t.Fatalf("mark replayable: %v", err)
	}
	if got := b.Stats().ReplayableConns; got != 1 {
		t.Fatalf("want 1 replayable conn, got %d", got)
	}
	if err := b.MarkReplayable(42, false); err != nil {
		t.Fatalf("mark non replayable: %v", err)
	}
	if got := b.Stats().ReplayableConns; got != 0 {
		t.Fatalf("want 0 replayable conn after re-mark, got %d", got)
	}
}

func TestSnapshotRestoreKeepsUsedBudget(t *testing.T) {
	b := newBucket()
	p := netip.MustParsePrefix("10.4.0.0/24")
	if _, err := b.AdmitData(p, 5, 1000, false); err != nil {
		t.Fatalf("admit: %v", err)
	}
	data, err := b.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatalf("want non-empty snapshot")
	}
	b2 := newBucket()
	if err := b2.Restore(data); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := b2.Budget(p); got != 7192 {
		t.Fatalf("want budget 7192 after restore, got %d", got)
	}
}

func TestConcurrentAdmitDataNeverOverdraws(t *testing.T) {
	b := newSmallConnBucket()
	p := netip.MustParsePrefix("10.5.0.0/24")
	var wg sync.WaitGroup
	var mu sync.Mutex
	admitted := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := b.AdmitData(p, 9, 1000, false)
			if err == nil && v == impl.VerdictAdmit {
				mu.Lock()
				admitted++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if admitted != 4 {
		t.Fatalf("want 4 admitted, got %d", admitted)
	}
	if got := b.Stats().AcceptedEarly; got != 4 {
		t.Fatalf("want stats accepted 4, got %d", got)
	}
	if got := b.Budget(p); got != 4192 {
		t.Fatalf("want budget 4192, got %d", got)
	}
}
