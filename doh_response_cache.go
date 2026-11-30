package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented   = errors.New("not implemented")
	ErrUnsupportedMedia = errors.New("unsupported media type")
	ErrMalformedQuery   = errors.New("malformed query")
	ErrNotCacheable     = errors.New("response not cacheable")
	ErrUnknownRefresh   = errors.New("unknown refresh token")
	ErrCacheFull        = errors.New("cache entry too large")
	ErrRefreshFailed    = errors.New("refresh failed")
)

// Key is the canonical wire form of one DNS query.
type Key string

func (k Key) Empty() bool { return true }

// RRKind classifies one resource record inside a response.
type RRKind int

const (
	RRAnswer RRKind = iota
	RRAuthority
	RRAdditional
	RROPT
)

func (k RRKind) String() string { return "" }

// RR is one resource record of a DNS response.
type RR struct {
	Name string
	Kind RRKind
	TTL  uint32
	Data []byte
}

// Response is the decoded DNS response kept in the cache.
type Response struct {
	RCode          int
	Truncated      bool
	Question       string
	Answers        []RR
	Authority      []RR
	Additional     []RR
	TransportError string
	Stale          bool
}

// RefreshToken identifies one in-flight background refresh.
type RefreshToken struct {
	Key   Key
	Epoch int
}

// DohEntry is one cached DNS response with its freshness metadata.
type DohEntry struct {
	Key       Key
	Response  Response
	StoredAt  time.Time
	ExpiresAt time.Time
	StaleTill time.Time
	Hits      int
}

func (e DohEntry) ExpiredAt(now time.Time) bool { return false }

// CacheConfig tunes capacity and the stale window.
type CacheConfig struct {
	MaxEntries  int
	MaxBytes    int
	StaleWindow time.Duration
	Shards      int
}

// CacheStats is the observable state of the cache.
type CacheStats struct {
	Entries   int
	Bytes     int
	Hits      int
	Misses    int
	StaleHits int
	Evictions int
	Refreshes int
}

func (s CacheStats) HitRate() float64 { return 0 }

// Cache is the DoH edge cache keyed by canonical queries.
type Cache struct {
	cfg CacheConfig
}

func NewCache(cfg CacheConfig) *Cache { return &Cache{cfg: cfg} }

func (c *Cache) CanonicalKey(media string, body []byte) (Key, error) {
	return "", errNotImplemented
}

func (c *Cache) Put(k Key, resp Response, now time.Time) error {
	return errNotImplemented
}

func (c *Cache) Get(k Key, now time.Time) (Response, bool) {
	return Response{}, false
}

func (c *Cache) BeginRefresh(k Key, now time.Time) (RefreshToken, bool) {
	return RefreshToken{}, false
}

func (c *Cache) CompleteRefresh(tok RefreshToken, resp Response, now time.Time) error {
	return errNotImplemented
}

func (c *Cache) Purge(prefix []byte) int { return 0 }

func (c *Cache) Stats() CacheStats { return CacheStats{} }
