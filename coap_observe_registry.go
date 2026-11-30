package task

import (
	"errors"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

	// ErrBadResource reports a resource path that is not absolute.
	ErrBadResource = errors.New("bad resource path")
	// ErrBadToken reports an observe token outside the 1 to 8 byte range.
	ErrBadToken = errors.New("bad observe token")
	// ErrNotRegistered reports an observer link that is not in the registry.
	ErrNotRegistered = errors.New("observer not registered")
)

// RegistryConfig tunes per resource capacity, notification pacing and staleness.
type RegistryConfig struct {
	MaxObserversPerResource int
	MinNotifyInterval       time.Duration
	StaleAfter              time.Duration
}

// ObserverLink is one observation relationship on a resource.
type ObserverLink struct {
	Resource   string
	Addr       string
	Token      []byte
	LastSeq    uint32
	LastNotify time.Time
	Notifies   int
}

// RegistryStats is a point in time summary of the registry.
type RegistryStats struct {
	Resources int
	Observers int
	Cancelled int
	Swept     int
}

// RegistrySnapshot is the persisted form of every observation relationship.
type RegistrySnapshot struct {
	Links []ObserverLink
}

// Registry owns observation relationships grouped by resource.
type Registry struct {
	cfg RegistryConfig
}

// NewRegistry builds an empty registry with the given limits.
func NewRegistry(cfg RegistryConfig) *Registry {
	return &Registry{cfg: cfg}
}

// Register adds or replaces one observation relationship.
func (r *Registry) Register(resource string, addr string, token []byte, now time.Time) (*ObserverLink, error) {
	return nil, errNotImplemented
}

// Freshness reports whether seq is newer than the last notified sequence.
func (r *Registry) Freshness(link *ObserverLink, seq uint32) bool {
	return false
}

// ShouldNotify reports whether the pacing interval allows a notification.
func (r *Registry) ShouldNotify(link *ObserverLink, now time.Time) bool {
	return false
}

// NoteNotify records a successful notification for one link.
func (r *Registry) NoteNotify(link *ObserverLink, seq uint32, now time.Time) error {
	return errNotImplemented
}

// Cancel removes one observation relationship if the token matches.
func (r *Registry) Cancel(resource string, addr string, token []byte) bool {
	return false
}

// ResourceGone removes every observer of a resource and reports the count.
func (r *Registry) ResourceGone(resource string) int {
	return 0
}

// Links returns a copy of the observers of one resource.
func (r *Registry) Links(resource string) []*ObserverLink {
	return nil
}

// Sweep removes observers idle for longer than StaleAfter.
func (r *Registry) Sweep(now time.Time) int {
	return 0
}

// Stats reports a snapshot of the registry counters.
func (r *Registry) Stats() RegistryStats {
	return RegistryStats{}
}

// Snapshot exports every observation relationship with its sequence state.
func (r *Registry) Snapshot() RegistrySnapshot {
	return RegistrySnapshot{}
}

// Restore imports a previously exported snapshot.
func (r *Registry) Restore(s RegistrySnapshot) error {
	return errNotImplemented
}
