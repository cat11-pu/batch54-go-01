package task

import "errors"

const (
	// TilePixels is the edge length of one screen tile in pixels.
	TilePixels = 16
	// SliceCount is the number of depth slices.
	SliceCount = 24
	// SlotCapacity is the fixed per tile-slice light slot count.
	SlotCapacity = 64
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrInvalidCapacity = errors.New("invalid capacity")
	ErrInvalidBounds   = errors.New("invalid bounds")
)

// TileID identifies one screen tile.
type TileID struct {
	X, Y int
}

// Rect is an axis aligned rectangle in pixels.
type Rect struct {
	MinX, MinY, MaxX, MaxY float64
}

// Vec3 is a three component vector; X and Y are screen pixels and Z is view depth.
type Vec3 struct {
	X, Y, Z float64
}

// Light is a spherical light in screen space.
type Light struct {
	ID     uint16
	Center Vec3
	Radius float64
}

// Stats summarizes one culling pass.
type Stats struct {
	Tiles      int
	Slices     int
	Considered int
	Accepted   int
	Rejected   int
	Dropped    int
	Overflowed int
}

// CullerConfig configures the tile grid and depth range.
type CullerConfig struct {
	Bounds    Rect
	Near      float64
	Far       float64
	MaxLights int
}

// TileLightList culls lights into tile-slice lists.
type TileLightList struct {
	cfg CullerConfig
}

// NewTileLightList builds a culler with defaults for unset fields.
func NewTileLightList(cfg CullerConfig) *TileLightList { return &TileLightList{cfg: cfg} }

// TileOf maps a pixel coordinate to its tile, clamping to the grid.
func (c *TileLightList) TileOf(x, y int) TileID { return TileID{} }

// SliceOf maps a view depth to a slice index, clamping to the range.
func (c *TileLightList) SliceOf(z float64) int { return 0 }

// Cull rebuilds all tile-slice light lists for one frame.
func (c *TileLightList) Cull(lights []Light) Stats { return Stats{} }

// LightIndices returns the deduplicated union of lights over all slices of t.
func (c *TileLightList) LightIndices(t TileID) []uint16 { return nil }

// SliceLightIndices returns the lights of one tile-slice slot.
func (c *TileLightList) SliceLightIndices(t TileID, slice int) []uint16 { return nil }

// OverflowMask returns the overflow bitset over tile-slice slots.
func (c *TileLightList) OverflowMask() []uint64 { return nil }

// GlobalFallback reports whether t must fall back to all lights.
func (c *TileLightList) GlobalFallback(t TileID) bool { return false }

// SetCapacity sets the maximum number of lights accepted per Cull call.
func (c *TileLightList) SetCapacity(n int) error { return errNotImplemented }

// Capacity returns the maximum number of lights accepted per Cull call.
func (c *TileLightList) Capacity() int { return 0 }

// Reset rebuilds the tile grid for bounds and clears all lists.
func (c *TileLightList) Reset(bounds Rect) {}

// TileCount returns the number of tiles in the grid.
func (c *TileLightList) TileCount() int { return 0 }

// Stats returns the summary of the last Cull call.
func (c *TileLightList) Stats() Stats { return Stats{} }
