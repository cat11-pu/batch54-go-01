package task

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-19"
)

func cacheCfg() impl.CacheConfig {
	return impl.CacheConfig{MaxNames: 16, MaxTtl: 300 * time.Second}
}

func soaTtl(d time.Duration) impl.SoaTtl {
	return impl.SoaTtl{TTL: d, Minimum: d}
}

func baseTime() time.Time {
	return time.Unix(1700000000, 0).UTC()
}

func mustNxdomain(t *testing.T, c *impl.Cache, name string, ttl time.Duration, now time.Time) {
	t.Helper()
	if err := c.PutNxdomain(name, soaTtl(ttl), now); err != nil {
		t.Fatalf("put nxdomain %s: %v", name, err)
	}
}

func TestPutNxdomainStoresEntry(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "example.com", 60*time.Second, now)
	e, ok := c.Lookup("example.com", impl.TypeA, now)
	if !ok {
		t.Fatalf("lookup example.com: not found")
	}
	if e.Kind != impl.KindNxdomain || e.Name != "example.com" {
		t.Fatalf("entry = %+v, want an nxdomain entry for example.com", e)
	}
	if !e.Expires.Equal(now.Add(60 * time.Second)) {
		t.Fatalf("expires = %v, want %v", e.Expires, now.Add(60*time.Second))
	}
	if st := c.Stats(); st.Names != 1 || st.Nxdomain != 1 {
		t.Fatalf("stats = %+v, want one nxdomain name", st)
	}
}

func TestPutNodataStoresTypedEntry(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	if err := c.PutNodata("www.example.com", impl.TypeAAAA, soaTtl(90*time.Second), now); err != nil {
		t.Fatalf("put nodata: %v", err)
	}
	e, ok := c.Lookup("www.example.com", impl.TypeAAAA, now)
	if !ok {
		t.Fatalf("lookup www.example.com/AAAA: not found")
	}
	if e.Kind != impl.KindNodata || e.Qtype != impl.TypeAAAA {
		t.Fatalf("entry = %+v, want a nodata entry for AAAA", e)
	}
	if st := c.Stats(); st.Nodata != 1 || st.Names != 1 {
		t.Fatalf("stats = %+v, want one nodata entry", st)
	}
}

func TestLookupMissForUnknownName(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "known.example.com", 60*time.Second, now)
	e, ok := c.Lookup("absent.example.com", impl.TypeA, now)
	if ok {
		t.Fatalf("lookup returned %+v, want a miss", e)
	}
	if e.Name != "" || e.Kind != "" || !e.Expires.IsZero() {
		t.Fatalf("miss returned a non zero entry: %+v", e)
	}
	if _, ok := c.Lookup("known.example.com", impl.TypeA, now); !ok {
		t.Fatalf("lookup of a cached name missed, the cache does not answer at all")
	}
	if st := c.Stats(); st.Names != 1 {
		t.Fatalf("stats = %+v, want one cached name", st)
	}
}

func TestLookupAfterExpiryMiss(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "stale.example.com", 60*time.Second, now)
	if _, ok := c.Lookup("stale.example.com", impl.TypeA, now.Add(59*time.Second)); !ok {
		t.Fatalf("lookup 59s later: want a hit")
	}
	if e, ok := c.Lookup("stale.example.com", impl.TypeA, now.Add(60*time.Second)); ok {
		t.Fatalf("lookup at expiry returned %+v, want a miss", e)
	}
}

func TestRemainingClampsToZero(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "left.example.com", 60*time.Second, now)
	e, ok := c.Lookup("left.example.com", impl.TypeA, now)
	if !ok {
		t.Fatalf("lookup: not found")
	}
	if got := c.Remaining(e, now.Add(10*time.Second)); got != 50*time.Second {
		t.Fatalf("remaining = %v, want 50s", got)
	}
	if got := c.Remaining(e, now.Add(600*time.Second)); got != 0 {
		t.Fatalf("remaining after expiry = %v, want 0", got)
	}
}

func TestPutRejectsBadInput(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	if err := c.PutNxdomain("", soaTtl(time.Minute), now); !errors.Is(err, impl.ErrBadName) {
		t.Fatalf("empty name: want ErrBadName, got %v", err)
	}
	if err := c.PutNodata("a.example.com", 0, soaTtl(time.Minute), now); !errors.Is(err, impl.ErrBadQtype) {
		t.Fatalf("zero qtype: want ErrBadQtype, got %v", err)
	}
	if err := c.PutNxdomain("a.example.com", impl.SoaTtl{TTL: 0, Minimum: time.Minute}, now); !errors.Is(err, impl.ErrBadSoa) {
		t.Fatalf("zero ttl: want ErrBadSoa, got %v", err)
	}
	if err := c.PutNxdomain("a.example.com", impl.SoaTtl{TTL: time.Minute, Minimum: -time.Second}, now); !errors.Is(err, impl.ErrBadSoa) {
		t.Fatalf("negative minimum: want ErrBadSoa, got %v", err)
	}
	if st := c.Stats(); st.Names != 0 || st.Nxdomain != 0 || st.Nodata != 0 {
		t.Fatalf("rejected puts changed the cache: %+v", st)
	}
}

func TestNameNormalization(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "WWW.Example.COM.", 60*time.Second, now)
	names := c.Names()
	if len(names) != 1 || names[0] != "www.example.com" {
		t.Fatalf("names = %v, want [www.example.com]", names)
	}
	if _, ok := c.Lookup("www.example.com", impl.TypeA, now); !ok {
		t.Fatalf("lookup lowercase: want a hit")
	}
	if _, ok := c.Lookup("WwW.eXample.com.", impl.TypeA, now); !ok {
		t.Fatalf("lookup mixed case with a trailing dot: want a hit")
	}
}

func TestSetMaxTtlRejectsNonPositive(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	if err := c.SetMaxTtl(0); !errors.Is(err, impl.ErrBadMaxTtl) {
		t.Fatalf("zero: want ErrBadMaxTtl, got %v", err)
	}
	if err := c.SetMaxTtl(-time.Second); !errors.Is(err, impl.ErrBadMaxTtl) {
		t.Fatalf("negative: want ErrBadMaxTtl, got %v", err)
	}
	if err := c.SetMaxTtl(30 * time.Second); err != nil {
		t.Fatalf("valid max ttl: %v", err)
	}
}

func TestInvalidateRemovesName(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "a.example.com", 60*time.Second, now)
	mustNxdomain(t, c, "b.example.com", 60*time.Second, now)
	if got := c.Invalidate("a.example.com"); got != 1 {
		t.Fatalf("invalidate a = %d, want 1", got)
	}
	if _, ok := c.Lookup("a.example.com", impl.TypeA, now); ok {
		t.Fatalf("a.example.com still cached after invalidate")
	}
	if _, ok := c.Lookup("b.example.com", impl.TypeA, now); !ok {
		t.Fatalf("b.example.com dropped by an unrelated invalidate")
	}
	if got := c.Invalidate("a.example.com"); got != 0 {
		t.Fatalf("second invalidate = %d, want 0", got)
	}
	if got := c.Invalidate("never.example.com"); got != 0 {
		t.Fatalf("unknown invalidate = %d, want 0", got)
	}
}

func TestPositiveRecordCoexists(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	if err := c.PutPositive("cdn.example.com", impl.TypeA, now); err != nil {
		t.Fatalf("put positive: %v", err)
	}
	if !c.HasPositive("cdn.example.com", impl.TypeA) {
		t.Fatalf("positive A record missing right after put")
	}
	if c.HasPositive("cdn.example.com", impl.TypeAAAA) {
		t.Fatalf("positive AAAA record reported for an A only name")
	}
	if err := c.PutNodata("cdn.example.com", impl.TypeAAAA, soaTtl(60*time.Second), now); err != nil {
		t.Fatalf("put nodata: %v", err)
	}
	e, ok := c.Lookup("cdn.example.com", impl.TypeAAAA, now)
	if !ok || e.Kind != impl.KindNodata {
		t.Fatalf("nodata lookup = %+v ok=%v, want a nodata hit", e, ok)
	}
	if !c.HasPositive("cdn.example.com", impl.TypeA) {
		t.Fatalf("negative entry wiped the positive A record")
	}
	if st := c.Stats(); st.Positive != 1 || st.Nodata != 1 {
		t.Fatalf("stats = %+v, want one positive and one nodata", st)
	}
}

func TestCapacityEvictsLeastRecentlyUsed(t *testing.T) {
	cfg := cacheCfg()
	cfg.MaxNames = 2
	c := impl.NewCache(cfg)
	now := baseTime()
	mustNxdomain(t, c, "a.example.com", 60*time.Second, now)
	mustNxdomain(t, c, "b.example.com", 60*time.Second, now)
	if _, ok := c.Lookup("a.example.com", impl.TypeA, now.Add(time.Second)); !ok {
		t.Fatalf("a.example.com: want a hit before eviction")
	}
	mustNxdomain(t, c, "c.example.com", 60*time.Second, now.Add(2*time.Second))
	if _, ok := c.Lookup("b.example.com", impl.TypeA, now.Add(3*time.Second)); ok {
		t.Fatalf("b.example.com survived eviction, want the least recently used name gone")
	}
	if _, ok := c.Lookup("a.example.com", impl.TypeA, now.Add(3*time.Second)); !ok {
		t.Fatalf("a.example.com was evicted although it was used most recently")
	}
	if _, ok := c.Lookup("c.example.com", impl.TypeA, now.Add(3*time.Second)); !ok {
		t.Fatalf("c.example.com: want a hit after insert")
	}
	st := c.Stats()
	if st.Names != 2 || st.Evictions != 1 {
		t.Fatalf("stats = %+v, want 2 names and 1 eviction", st)
	}
}

func TestPurgeRemovesExpired(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "short.example.com", 60*time.Second, now)
	mustNxdomain(t, c, "long.example.com", 120*time.Second, now)
	if got := c.Purge(now.Add(90 * time.Second)); got != 1 {
		t.Fatalf("purged = %d, want 1", got)
	}
	if _, ok := c.Lookup("short.example.com", impl.TypeA, now.Add(90*time.Second)); ok {
		t.Fatalf("short.example.com still cached after purge")
	}
	if _, ok := c.Lookup("long.example.com", impl.TypeA, now.Add(90*time.Second)); !ok {
		t.Fatalf("long.example.com purged although still fresh")
	}
	if st := c.Stats(); st.Names != 1 {
		t.Fatalf("names = %d, want 1 after purge", st.Names)
	}
}

func TestStatsReportsCounts(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "a.example.com", 60*time.Second, now)
	mustNxdomain(t, c, "b.example.com", 60*time.Second, now)
	if err := c.PutNodata("c.example.com", impl.TypeA, soaTtl(60*time.Second), now); err != nil {
		t.Fatalf("put nodata: %v", err)
	}
	if err := c.PutPositive("c.example.com", impl.TypeA, now); err != nil {
		t.Fatalf("put positive: %v", err)
	}
	st := c.Stats()
	if st.Names != 3 || st.Nxdomain != 2 || st.Nodata != 1 || st.Positive != 1 {
		t.Fatalf("stats = %+v, want 3 names, 2 nxdomain, 1 nodata, 1 positive", st)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	c := impl.NewCache(cacheCfg())
	now := baseTime()
	mustNxdomain(t, c, "a.example.com", 60*time.Second, now)
	if err := c.PutPositive("b.example.com", impl.TypeA, now); err != nil {
		t.Fatalf("put positive: %v", err)
	}
	state, err := c.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(state.Entries) != 1 || len(state.Positive) != 1 {
		t.Fatalf("snapshot = %+v, want one entry and one positive", state)
	}
	restored := impl.NewCache(cacheCfg())
	if err := restored.Restore(state); err != nil {
		t.Fatalf("restore: %v", err)
	}
	e, ok := restored.Lookup("a.example.com", impl.TypeA, now.Add(10*time.Second))
	if !ok || e.Kind != impl.KindNxdomain {
		t.Fatalf("restored lookup = %+v ok=%v, want nxdomain", e, ok)
	}
	if got := restored.Remaining(e, now.Add(10*time.Second)); got != 50*time.Second {
		t.Fatalf("restored remaining = %v, want 50s", got)
	}
	if !restored.HasPositive("b.example.com", impl.TypeA) {
		t.Fatalf("positive record lost by restore")
	}
	bad := impl.CacheState{Entries: []impl.NegativeEntry{{Name: "x.example.com", Kind: "bogus", Ttl: time.Minute}}}
	if err := restored.Restore(bad); !errors.Is(err, impl.ErrBadState) {
		t.Fatalf("bogus kind: want ErrBadState, got %v", err)
	}
	if st := restored.Stats(); st.Names != 1 {
		t.Fatalf("rejected restore changed the cache: %+v", st)
	}
}

func TestConcurrentPutAndLookup(t *testing.T) {
	cfg := cacheCfg()
	cfg.MaxNames = 64
	c := impl.NewCache(cfg)
	now := baseTime()
	var wg sync.WaitGroup
	var mu sync.Mutex
	errCount := 0
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := "n" + strconv.Itoa(i) + ".example.com"
			if err := c.PutNxdomain(name, soaTtl(60*time.Second), now); err != nil {
				mu.Lock()
				errCount++
				mu.Unlock()
				return
			}
			for n := 0; n < 20; n++ {
				if _, ok := c.Lookup(name, impl.TypeA, now); !ok {
					mu.Lock()
					errCount++
					mu.Unlock()
					return
				}
			}
		}(i)
	}
	wg.Wait()
	if errCount != 0 {
		t.Fatalf("concurrent failures = %d, want 0", errCount)
	}
	if st := c.Stats(); st.Names != 12 || st.Nxdomain != 12 {
		t.Fatalf("stats = %+v, want 12 cached names", st)
	}
}
