package task

import (
	"errors"
	"strings"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-02"
)

const dnsMedia = "application/dns-message"

func buildQuery(id uint16, name string, qtype uint16) []byte {
	flags := uint16(0x0100)
	var b []byte
	b = append(b, byte(id>>8), byte(id), byte(flags>>8), byte(flags))
	b = append(b, 0, 1, 0, 0, 0, 0, 0, 0)
	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	b = append(b, 0)
	b = append(b, byte(qtype>>8), byte(qtype), 0, 1)
	return b
}

func simpleResponse(question string, ttl uint32, rcode int) impl.Response {
	return impl.Response{
		RCode:    rcode,
		Question: question,
		Answers: []impl.RR{{
			Name: question,
			Kind: impl.RRAnswer,
			TTL:  ttl,
			Data: []byte{10, 0, 0, 1},
		}},
	}
}

func TestCanonicalKeyRejectsUnsupportedMediaType(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20})
	q := buildQuery(1, "example.com", 1)
	if _, err := c.CanonicalKey("application/dns-json", q); !errors.Is(err, impl.ErrUnsupportedMedia) {
		t.Fatalf("want ErrUnsupportedMedia, got %v", err)
	}
}

func TestCanonicalKeyRejectsShortBody(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{})
	if _, err := c.CanonicalKey(dnsMedia, []byte{0, 1, 0, 0}); !errors.Is(err, impl.ErrMalformedQuery) {
		t.Fatalf("want ErrMalformedQuery, got %v", err)
	}
}

func TestCanonicalKeyRejectsZeroQuestions(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{})
	q := buildQuery(1, "example.com", 1)
	q[4], q[5] = 0, 0
	if _, err := c.CanonicalKey(dnsMedia, q); !errors.Is(err, impl.ErrMalformedQuery) {
		t.Fatalf("want ErrMalformedQuery, got %v", err)
	}
}

func TestCanonicalKeyRejectsCutOffQuestion(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{})
	q := buildQuery(1, "example.com", 1)
	if _, err := c.CanonicalKey(dnsMedia, q[:12]); !errors.Is(err, impl.ErrMalformedQuery) {
		t.Fatalf("want ErrMalformedQuery, got %v", err)
	}
}

func TestCanonicalKeyNormalizesID(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{})
	first, err := c.CanonicalKey(dnsMedia, buildQuery(0x1234, "example.com", 1))
	if err != nil {
		t.Fatalf("first key: %v", err)
	}
	second, err := c.CanonicalKey(dnsMedia, buildQuery(0x0000, "example.com", 1))
	if err != nil {
		t.Fatalf("second key: %v", err)
	}
	if first != second {
		t.Fatalf("queries differing only by ID must share a key")
	}
}

func TestCanonicalKeyLowercasesQName(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{})
	first, err := c.CanonicalKey(dnsMedia, buildQuery(1, "Example.COM", 1))
	if err != nil {
		t.Fatalf("first key: %v", err)
	}
	second, err := c.CanonicalKey(dnsMedia, buildQuery(1, "example.com", 1))
	if err != nil {
		t.Fatalf("second key: %v", err)
	}
	if first != second {
		t.Fatalf("QNAME case must not split buckets")
	}
}

func TestPutGetHit(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20})
	now := time.Unix(1700000000, 0)
	k, err := c.CanonicalKey(dnsMedia, buildQuery(1, "example.com", 1))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	if err := c.Put(k, simpleResponse("example.com.", 60, 0), now); err != nil {
		t.Fatalf("put: %v", err)
	}
	resp, ok := c.Get(k, now.Add(10*time.Second))
	if !ok {
		t.Fatalf("want hit")
	}
	if resp.RCode != 0 || len(resp.Answers) != 1 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Stale {
		t.Fatalf("fresh hit must not be stale")
	}
}

func TestGetMissBeforePut(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20})
	now := time.Unix(1700000000, 0)
	k, err := c.CanonicalKey(dnsMedia, buildQuery(1, "example.com", 1))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	if _, ok := c.Get(k, now); ok {
		t.Fatalf("empty cache must miss")
	}
	if err := c.Put(k, simpleResponse("example.com.", 60, 0), now); err != nil {
		t.Fatalf("put: %v", err)
	}
}

func TestEntryExpiresAfterTTL(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20, StaleWindow: 0})
	now := time.Unix(1700000000, 0)
	k, err := c.CanonicalKey(dnsMedia, buildQuery(1, "example.com", 1))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	if err := c.Put(k, simpleResponse("example.com.", 60, 0), now); err != nil {
		t.Fatalf("put: %v", err)
	}
	if _, ok := c.Get(k, now.Add(59*time.Second)); !ok {
		t.Fatalf("want hit before TTL")
	}
	if _, ok := c.Get(k, now.Add(61*time.Second)); ok {
		t.Fatalf("want miss after TTL with zero stale window")
	}
}

func TestPutReplacesSameKey(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20})
	now := time.Unix(1700000000, 0)
	k, err := c.CanonicalKey(dnsMedia, buildQuery(1, "example.com", 1))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	if err := c.Put(k, simpleResponse("example.com.", 60, 0), now); err != nil {
		t.Fatalf("first put: %v", err)
	}
	if err := c.Put(k, simpleResponse("example.com.", 60, 3), now); err != nil {
		t.Fatalf("second put: %v", err)
	}
	if got := c.Stats().Entries; got != 1 {
		t.Fatalf("entries want 1 after replace, got %d", got)
	}
	resp, ok := c.Get(k, now)
	if !ok || resp.RCode != 3 {
		t.Fatalf("want replaced response rcode 3, got %+v ok=%v", resp, ok)
	}
}

func TestBeginRefreshSingleFlight(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20, StaleWindow: 0})
	now := time.Unix(1700000000, 0)
	k, err := c.CanonicalKey(dnsMedia, buildQuery(1, "example.com", 1))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	if err := c.Put(k, simpleResponse("example.com.", 60, 0), now); err != nil {
		t.Fatalf("put: %v", err)
	}
	if _, ok := c.BeginRefresh(k, now.Add(30*time.Second)); ok {
		t.Fatalf("fresh entry must not start a refresh")
	}
	tok, ok := c.BeginRefresh(k, now.Add(61*time.Second))
	if !ok {
		t.Fatalf("expired entry must start a refresh")
	}
	if _, again := c.BeginRefresh(k, now.Add(61*time.Second)); again {
		t.Fatalf("second refresh must be rejected while in flight")
	}
	if err := c.CompleteRefresh(tok, simpleResponse("example.com.", 60, 0), now.Add(61*time.Second)); err != nil {
		t.Fatalf("complete refresh: %v", err)
	}
	resp, ok := c.Get(k, now.Add(62*time.Second))
	if !ok {
		t.Fatalf("refreshed entry must be a hit")
	}
	if resp.Stale {
		t.Fatalf("refreshed entry must not be stale")
	}
	if got := c.Stats().Refreshes; got != 1 {
		t.Fatalf("refreshes want 1, got %d", got)
	}
}

func TestCompleteRefreshUnknownToken(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20})
	now := time.Unix(1700000000, 0)
	tok := impl.RefreshToken{Key: impl.Key("no-such-key"), Epoch: 7}
	if err := c.CompleteRefresh(tok, simpleResponse("example.com.", 60, 0), now); !errors.Is(err, impl.ErrUnknownRefresh) {
		t.Fatalf("want ErrUnknownRefresh, got %v", err)
	}
}

func TestPurgeByKey(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20})
	now := time.Unix(1700000000, 0)
	ka, err := c.CanonicalKey(dnsMedia, buildQuery(1, "a.example.com", 1))
	if err != nil {
		t.Fatalf("key a: %v", err)
	}
	kb, err := c.CanonicalKey(dnsMedia, buildQuery(1, "b.example.com", 1))
	if err != nil {
		t.Fatalf("key b: %v", err)
	}
	if err := c.Put(ka, simpleResponse("a.example.com.", 60, 0), now); err != nil {
		t.Fatalf("put a: %v", err)
	}
	if err := c.Put(kb, simpleResponse("b.example.com.", 60, 0), now); err != nil {
		t.Fatalf("put b: %v", err)
	}
	if got := c.Purge([]byte(ka)); got != 1 {
		t.Fatalf("purge want 1, got %d", got)
	}
	if _, ok := c.Get(ka, now); ok {
		t.Fatalf("purged key must miss")
	}
	if _, ok := c.Get(kb, now); !ok {
		t.Fatalf("untouched key must hit")
	}
}

func TestCapacityEvictsLeastRecentlyUsed(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 2, MaxBytes: 1 << 20, StaleWindow: 0})
	now := time.Unix(1700000000, 0)
	mk := func(name string) impl.Key {
		k, err := c.CanonicalKey(dnsMedia, buildQuery(1, name, 1))
		if err != nil {
			t.Fatalf("key %s: %v", name, err)
		}
		return k
	}
	ka := mk("a.example.com")
	kb := mk("b.example.com")
	kc := mk("c.example.com")
	if err := c.Put(ka, simpleResponse("a.example.com.", 60, 0), now); err != nil {
		t.Fatalf("put a: %v", err)
	}
	if err := c.Put(kb, simpleResponse("b.example.com.", 60, 0), now); err != nil {
		t.Fatalf("put b: %v", err)
	}
	if _, ok := c.Get(ka, now.Add(time.Second)); !ok {
		t.Fatalf("key a must hit before eviction")
	}
	if err := c.Put(kc, simpleResponse("c.example.com.", 60, 0), now.Add(2*time.Second)); err != nil {
		t.Fatalf("put c: %v", err)
	}
	if _, ok := c.Get(ka, now.Add(3*time.Second)); !ok {
		t.Fatalf("recently used key a must survive")
	}
	if _, ok := c.Get(kb, now.Add(3*time.Second)); ok {
		t.Fatalf("least recently used key b must be evicted")
	}
	if got := c.Stats().Evictions; got != 1 {
		t.Fatalf("evictions want 1, got %d", got)
	}
}

func TestStatsCountsHitsAndMisses(t *testing.T) {
	c := impl.NewCache(impl.CacheConfig{MaxEntries: 16, MaxBytes: 1 << 20})
	now := time.Unix(1700000000, 0)
	k, err := c.CanonicalKey(dnsMedia, buildQuery(1, "example.com", 1))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	missing, err := c.CanonicalKey(dnsMedia, buildQuery(1, "missing.example.com", 1))
	if err != nil {
		t.Fatalf("missing key: %v", err)
	}
	if err := c.Put(k, simpleResponse("example.com.", 60, 0), now); err != nil {
		t.Fatalf("put: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, ok := c.Get(k, now); !ok {
			t.Fatalf("hit %d expected", i)
		}
	}
	if _, ok := c.Get(missing, now); ok {
		t.Fatalf("missing key must not hit")
	}
	st := c.Stats()
	if st.Entries != 1 || st.Hits != 2 || st.Misses != 1 {
		t.Fatalf("unexpected stats: %+v", st)
	}
}
