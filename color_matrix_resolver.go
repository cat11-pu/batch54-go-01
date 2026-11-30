package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidProfile   = errors.New("invalid color profile")
	ErrDuplicateProfile = errors.New("duplicate color profile")
	ErrUnregistered     = errors.New("profile not registered")
	ErrNoFrame          = errors.New("no active frame")
	ErrFrameOrder       = errors.New("frame id out of order")
	ErrBlockShape       = errors.New("block shape mismatch")
	ErrCacheCapacity    = errors.New("cache capacity out of range")
	ErrSnapshotVersion  = errors.New("snapshot version mismatch")
)

// Primaries identifies the colour primaries of a stream.
type Primaries int

const (
	PrimariesBT709  Primaries = 1
	PrimariesBT601  Primaries = 2
	PrimariesBT2020 Primaries = 3
)

// Transfer identifies the transfer characteristic of a stream.
type Transfer int

const (
	TransferSDR Transfer = 1
	TransferHLG Transfer = 2
	TransferPQ  Transfer = 3
)

// Range identifies the quantisation range of a stream.
type Range int

const (
	RangeLimited Range = 0
	RangeFull    Range = 1
)

// FrameMeta is the colour metadata carried by one frame.
type FrameMeta struct {
	Primaries Primaries
	Transfer  Transfer
	Range     Range
}

// ColorProfile is a registered conversion profile.
type ColorProfile struct {
	Primaries Primaries
	Transfer  Transfer
	Fallback  bool
}

// ResolverStats reports resolver counters.
type ResolverStats struct {
	Hits      int
	Misses    int
	Fallbacks int
	Evictions int
	Cached    int
}

// ResolverSnapshot is the portable state of a ColorMatrix.
type ResolverSnapshot struct {
	Version   int
	Cached    int
	Hits      int
	Misses    int
	Fallbacks int
	Evictions int
}

type resolverCore struct{}

// ColorMatrix resolves per-frame colour metadata into a YUV to RGB matrix and
// converts blocks with it.
type ColorMatrix struct {
	Profile  Primaries
	Transfer Transfer
	Kr       float64
	Kb       float64
	core     *resolverCore
}

// NewColorMatrix creates a resolver with no registered profiles.
func NewColorMatrix() *ColorMatrix { return &ColorMatrix{} }

// RegisterProfile registers or flags a conversion profile.
func (m *ColorMatrix) RegisterProfile(p ColorProfile) error { return errNotImplemented }

// BeginFrame advances to the given frame id and applies pending metadata.
func (m *ColorMatrix) BeginFrame(id uint32) error { return errNotImplemented }

// Resolve returns the matrix and effective range for the given metadata.
func (m *ColorMatrix) Resolve(meta FrameMeta) (ColorMatrix, Range, error) {
	return ColorMatrix{}, RangeLimited, errNotImplemented
}

// ConvertBlock converts one block of YUV samples into interleaved RGB.
func (m *ColorMatrix) ConvertBlock(y, u, v, dst []uint8) error { return errNotImplemented }

// SetCacheCapacity sets the matrix cache capacity.
func (m *ColorMatrix) SetCacheCapacity(n int) error { return errNotImplemented }

// Stats reports resolver counters.
func (m *ColorMatrix) Stats() ResolverStats { return ResolverStats{} }

// CurrentFrame reports the active frame id.
func (m *ColorMatrix) CurrentFrame() uint32 { return 0 }

// CachedProfiles reports how many matrix entries the cache holds.
func (m *ColorMatrix) CachedProfiles() int { return 0 }

// Reset clears the resolver state.
func (m *ColorMatrix) Reset() error { return errNotImplemented }

// Snapshot captures the resolver state.
func (m *ColorMatrix) Snapshot() ResolverSnapshot { return ResolverSnapshot{} }

// Restore reinstates a previously captured state.
func (m *ColorMatrix) Restore(s ResolverSnapshot) error { return errNotImplemented }
