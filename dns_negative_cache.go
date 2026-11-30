// Package task implements the DNS negative cache that keeps NXDOMAIN and
// NODATA answers with their SOA derived lifetimes.
package task

import (
	"errors"
	"time"
)

// errNotImplemented marks behaviour that is still missing.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the negative cache.
var (
	ErrBadName   = errors.New("name is not usable")
	ErrBadQtype  = errors.New("query type is not usable")
	ErrBadSoa    = errors.New("soa ttl is not usable")
	ErrBadMaxTtl = errors.New("max ttl must be positive")
	ErrBadState  = errors.New("negative cache state is not usable")
)

// Query types the cache distinguishes.
const (
	TypeA    uint16 = 1
	TypeAAAA uint16 = 28
)

// EntryKind tells a name level denial from a type level one.
type EntryKind string

// Negative answer kinds.
const (
	KindNxdomain EntryKind = "nxdomain"
	KindNodata   EntryKind = "nodata"
)

// SoaTtl carries the two lifetimes of the covering SOA record.
type SoaTtl struct {
	TTL     time.Duration
	Minimum time.Duration
}

// NegativeEntry is one cached negative answer.
type NegativeEntry struct {
	Name    string
	Qtype   uint16
	Kind    EntryKind
	Ttl     time.Duration
	Expires time.Time
}

// PositiveRecord is one cached positive answer marker kept next to the
// negative entries of the same name.
type PositiveRecord struct {
	Name  string
	Qtype uint16
}

// CacheConfig bounds one negative cache.
type CacheConfig struct {
	MaxNames int
	MaxTtl   time.Duration
}

// CacheState is a full snapshot of the cache contents.
type CacheState struct {
	Entries  []NegativeEntry
	Positive []PositiveRecord
}

// CacheStats reports the size and the lookup counters of one cache.
type CacheStats struct {
	Names     int
	Nxdomain  int
	Nodata    int
	Positive  int
	Evictions uint64
	Hits      uint64
	Misses    uint64
}

// Cache holds the negative answers of one resolver.
type Cache struct {
	cfg CacheConfig
}

// NewCache builds an empty cache with the given limits.
func NewCache(cfg CacheConfig) *Cache {
	return &Cache{cfg: cfg}
}

// PutNxdomain caches a name level denial for every query type.
func (c *Cache) PutNxdomain(name string, soa SoaTtl, now time.Time) error {
	return errNotImplemented
}

// PutNodata caches a type level denial for one query type.
func (c *Cache) PutNodata(name string, qtype uint16, soa SoaTtl, now time.Time) error {
	return errNotImplemented
}

// PutPositive records that a positive answer for the name and type exists.
func (c *Cache) PutPositive(name string, qtype uint16, now time.Time) error {
	return errNotImplemented
}

// Lookup returns the negative entry matching the name and query type.
func (c *Cache) Lookup(name string, qtype uint16, now time.Time) (NegativeEntry, bool) {
	return NegativeEntry{}, false
}

// Remaining returns how long the entry is still valid.
func (c *Cache) Remaining(e NegativeEntry, now time.Time) time.Duration {
	return 0
}

// Invalidate drops every negative entry of one name.
func (c *Cache) Invalidate(name string) int {
	return 0
}

// SetMaxTtl changes the global lifetime ceiling.
func (c *Cache) SetMaxTtl(d time.Duration) error {
	return errNotImplemented
}

// HasPositive reports whether a positive answer is recorded for name and type.
func (c *Cache) HasPositive(name string, qtype uint16) bool {
	return false
}

// Names lists the names with at least one negative entry, sorted.
func (c *Cache) Names() []string {
	return nil
}

// Purge drops every expired entry and returns how many were removed.
func (c *Cache) Purge(now time.Time) int {
	return 0
}

// Snapshot copies the cache contents for persistence.
func (c *Cache) Snapshot() (CacheState, error) {
	return CacheState{}, errNotImplemented
}

// Restore replaces the cache contents with a persisted snapshot.
func (c *Cache) Restore(state CacheState) error {
	return errNotImplemented
}

// Stats returns the current size and lookup counters.
func (c *Cache) Stats() CacheStats {
	return CacheStats{}
}
