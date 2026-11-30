package task

import (
	"errors"
	"net/netip"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidInput       = errors.New("invalid input")
	ErrNoCookie           = errors.New("no cookie")
	ErrPrefixBudget       = errors.New("prefix budget exhausted")
	ErrConnLimit          = errors.New("conn early data limit")
	ErrDuplicateEarlyData = errors.New("duplicate early data")
	ErrStaleGeneration    = errors.New("stale cookie generation")
)

// FastOpenCookie is one issued TCP Fast Open cookie.
type FastOpenCookie struct {
	Value      []byte
	IssuedAt   time.Time
	Generation int
}

// CookieState is the result of validating a cookie.
type CookieState int

const (
	CookieInvalid CookieState = iota
	CookieValid
	CookieExpired
)

// Verdict is the admission decision for SYN early data.
type Verdict int

const (
	VerdictDrop Verdict = iota
	VerdictAdmit
)

// BucketConfig bounds the cookie bucket and early data budget.
type BucketConfig struct {
	PrefixBits             int
	CookieLen              int
	RotationPeriod         time.Duration
	OverlapWindow          time.Duration
	PrefixWindow           time.Duration
	MaxEarlyBytesPerPrefix int
	MaxEarlyBytesPerConn   int
}

// BucketStats is a point-in-time view of the bucket.
type BucketStats struct {
	Generation      int
	CookiesIssued   int
	AcceptedEarly   int
	RejectedEarly   int
	ReplayableConns int
	Prefixes        int
	PrefixBytes     int
}

// Bucket issues and validates fast open cookies per client prefix.
type Bucket struct {
	cfg BucketConfig
}

// NewBucket builds an empty cookie bucket with the given bounds.
func NewBucket(cfg BucketConfig) *Bucket {
	return &Bucket{cfg: cfg}
}

// IssueCookie mints a cookie for one client address.
func (b *Bucket) IssueCookie(addr netip.Addr, now time.Time) (FastOpenCookie, error) {
	return FastOpenCookie{}, errNotImplemented
}

// Validate checks a cookie presented by a client address.
func (b *Bucket) Validate(addr netip.Addr, cookie []byte, now time.Time) (CookieState, error) {
	return CookieInvalid, errNotImplemented
}

// AdmitData decides whether SYN early data may be delivered.
func (b *Bucket) AdmitData(prefix netip.Prefix, connID uint64, n int, replayable bool) (Verdict, error) {
	return VerdictDrop, errNotImplemented
}

// RotateKeys advances the cookie key generation.
func (b *Bucket) RotateKeys(now time.Time) error {
	return errNotImplemented
}

// MarkReplayable records whether a connection tolerates early data replay.
func (b *Bucket) MarkReplayable(connID uint64, replayable bool) error {
	return errNotImplemented
}

// Budget reports remaining early data bytes for a prefix window.
func (b *Bucket) Budget(prefix netip.Prefix) int {
	return 0
}

// Advance closes elapsed prefix windows and returns how many reset.
func (b *Bucket) Advance(now time.Time) int {
	return 0
}

// Stats returns a point-in-time bucket view.
func (b *Bucket) Stats() BucketStats {
	return BucketStats{}
}

// Snapshot serializes the bucket state.
func (b *Bucket) Snapshot() ([]byte, error) {
	return nil, errNotImplemented
}

// Restore loads a previously serialized bucket state.
func (b *Bucket) Restore(data []byte) error {
	return errNotImplemented
}
