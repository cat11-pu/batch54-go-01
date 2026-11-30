package task

import (
	"errors"
	"math"
	"sync"
)

const (
	// TilePixels is the edge length of one screen tile in pixels.
	TilePixels = 16
	// SliceCount is the number of depth slices.
	SliceCount = 24
	// SlotCapacity is the fixed per tile-slice light slot count.
	SlotCapacity = 64

	defaultMaxLights   = 256
	defaultBoundsMaxX  = 640
	defaultBoundsMaxY  = 352
	defaultFarDistance = 24
)

var (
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
	mu sync.Mutex

	cfg CullerConfig

	tilesX int
	tilesY int

	slotCounts   []uint8
	slotLights   []uint16
	tileFallback []bool
	overflowMask []uint64
	lastStats    Stats
}

// NewTileLightList builds a culler with defaults for unset fields.
func NewTileLightList(cfg CullerConfig) *TileLightList {
	if !validRect(cfg.Bounds) {
		cfg.Bounds = Rect{
			MinX: 0,
			MinY: 0,
			MaxX: defaultBoundsMaxX,
			MaxY: defaultBoundsMaxY,
		}
	}
	if !validDepthRange(cfg.Near, cfg.Far) {
		cfg.Near = 0
		cfg.Far = defaultFarDistance
	}
	if cfg.MaxLights <= 0 {
		cfg.MaxLights = defaultMaxLights
	} else if cfg.MaxLights > 1024 {
		cfg.MaxLights = 1024
	}

	c := &TileLightList{cfg: cfg}
	c.rebuildLocked(cfg.Bounds)
	return c
}

// TileOf maps a pixel coordinate to its tile, clamping to the grid.
func (c *TileLightList) TileOf(x, y int) TileID {
	c.mu.Lock()
	defer c.mu.Unlock()

	return TileID{
		X: c.tileXAtLocked(float64(x)),
		Y: c.tileYAtLocked(float64(y)),
	}
}

// SliceOf maps a view depth to a slice index, clamping to the range.
func (c *TileLightList) SliceOf(z float64) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.sliceAtLocked(z)
}

// Cull rebuilds all tile-slice light lists for one frame.
func (c *TileLightList) Cull(lights []Light) Stats {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.clearListsLocked()
	c.lastStats = Stats{
		Tiles:      c.tilesX * c.tilesY,
		Slices:     SliceCount,
		Considered: len(lights),
	}

	processCount := len(lights)
	if processCount > c.cfg.MaxLights {
		processCount = c.cfg.MaxLights
		c.lastStats.Dropped = len(lights) - processCount
	}

	for i := 0; i < processCount; i++ {
		c.addLightLocked(lights[i])
	}

	return c.lastStats
}

func (c *TileLightList) addLightLocked(light Light) {
	if light.Radius < 0 ||
		math.IsNaN(light.Radius) || math.IsInf(light.Radius, 0) ||
		!finiteVec3(light.Center) {
		c.lastStats.Rejected++
		return
	}

	b := c.cfg.Bounds
	radius := light.Radius
	x0 := light.Center.X
	x1 := light.Center.X
	y0 := light.Center.Y
	y1 := light.Center.Y
	z0 := light.Center.Z
	z1 := light.Center.Z

	if radius > 0 {
		x0 -= radius
		x1 += radius
		y0 -= radius
		y1 += radius
		z0 -= radius
		z1 += radius
	}

	if x1 < b.MinX || x0 > b.MaxX || y1 < b.MinY || y0 > b.MaxY {
		c.lastStats.Rejected++
		return
	}
	if z1 < c.cfg.Near || z0 > c.cfg.Far {
		c.lastStats.Rejected++
		return
	}

	x0 = clampFloat(x0, b.MinX, b.MaxX)
	x1 = clampFloat(x1, b.MinX, b.MaxX)
	y0 = clampFloat(y0, b.MinY, b.MaxY)
	y1 = clampFloat(y1, b.MinY, b.MaxY)
	z0 = clampFloat(z0, c.cfg.Near, c.cfg.Far)
	z1 = clampFloat(z1, c.cfg.Near, c.cfg.Far)

	xTile0 := c.tileXAtLocked(x0)
	xTile1 := xTile0
	yTile0 := c.tileYAtLocked(y0)
	yTile1 := yTile0
	if radius > 0 {
		xTile0, xTile1 = c.tileRangeXLocked(x0, x1)
		yTile0, yTile1 = c.tileRangeYLocked(y0, y1)
	}

	slice0 := c.sliceAtLocked(z0)
	slice1 := c.sliceAtLocked(z1)
	if radius == 0 {
		slice1 = slice0
	} else {
		slice0 = c.firstSliceForMinLocked(z0)
	}

	accepted := false
	for ty := yTile0; ty <= yTile1; ty++ {
		tileRow := ty * c.tilesX
		for tx := xTile0; tx <= xTile1; tx++ {
			tile := tileRow + tx
			for slice := slice0; slice <= slice1; slice++ {
				accepted = true
				c.insertLocked(tile, slice, light.ID)
			}
		}
	}

	if accepted {
		c.lastStats.Accepted++
	} else {
		c.lastStats.Rejected++
	}
}

func (c *TileLightList) insertLocked(tile, slice int, id uint16) {
	slot := tile*SliceCount + slice
	count := int(c.slotCounts[slot])
	if count < SlotCapacity {
		c.slotLights[slot*SlotCapacity+count] = id
		c.slotCounts[slot] = uint8(count + 1)
		return
	}

	bit := uint(tile*SliceCount + slice)
	word := bit >> 6
	mask := uint64(1) << (bit & 63)
	if c.overflowMask[word]&mask == 0 {
		c.overflowMask[word] |= mask
		c.lastStats.Overflowed++
	}
	c.tileFallback[tile] = true
}

// LightIndices returns the deduplicated union of lights over all slices of t.
func (c *TileLightList) LightIndices(t TileID) []uint16 {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.validTileLocked(t) {
		return nil
	}

	tile := t.Y*c.tilesX + t.X
	seen := make(map[uint16]struct{})
	var result []uint16
	for slice := 0; slice < SliceCount; slice++ {
		slot := tile*SliceCount + slice
		count := int(c.slotCounts[slot])
		base := slot * SlotCapacity
		for i := 0; i < count; i++ {
			id := c.slotLights[base+i]
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			result = append(result, id)
		}
	}
	return result
}

// SliceLightIndices returns the lights of one tile-slice slot.
func (c *TileLightList) SliceLightIndices(t TileID, slice int) []uint16 {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.validTileLocked(t) || slice < 0 || slice >= SliceCount {
		return nil
	}

	tile := t.Y*c.tilesX + t.X
	slot := tile*SliceCount + slice
	count := int(c.slotCounts[slot])
	if count == 0 {
		return nil
	}

	result := make([]uint16, count)
	copy(result, c.slotLights[slot*SlotCapacity:slot*SlotCapacity+count])
	return result
}

// OverflowMask returns the overflow bitset over tile-slice slots.
func (c *TileLightList) OverflowMask() []uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()

	result := make([]uint64, len(c.overflowMask))
	copy(result, c.overflowMask)
	return result
}

// GlobalFallback reports whether t must fall back to all lights.
func (c *TileLightList) GlobalFallback(t TileID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.validTileLocked(t) {
		return false
	}
	return c.tileFallback[t.Y*c.tilesX+t.X]
}

// SetCapacity sets the maximum number of lights accepted per Cull call.
func (c *TileLightList) SetCapacity(n int) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if n < 1 || n > 1024 {
		return ErrInvalidCapacity
	}
	c.cfg.MaxLights = n
	return nil
}

// Capacity returns the maximum number of lights accepted per Cull call.
func (c *TileLightList) Capacity() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.cfg.MaxLights
}

// Reset rebuilds the tile grid for bounds and clears all lists.
func (c *TileLightList) Reset(bounds Rect) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !validRect(bounds) {
		return
	}
	c.rebuildLocked(bounds)
}

// TileCount returns the number of tiles in the grid.
func (c *TileLightList) TileCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.tilesX * c.tilesY
}

// Stats returns the summary of the last Cull call.
func (c *TileLightList) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.lastStats
}

func (c *TileLightList) rebuildLocked(bounds Rect) {
	c.cfg.Bounds = bounds
	c.tilesX = int(math.Ceil((bounds.MaxX - bounds.MinX) / TilePixels))
	c.tilesY = int(math.Ceil((bounds.MaxY - bounds.MinY) / TilePixels))
	if c.tilesX < 1 {
		c.tilesX = 1
	}
	if c.tilesY < 1 {
		c.tilesY = 1
	}

	tileCount := c.tilesX * c.tilesY
	slotCount := tileCount * SliceCount

	c.slotCounts = make([]uint8, slotCount)
	c.slotLights = make([]uint16, slotCount*SlotCapacity)
	c.tileFallback = make([]bool, tileCount)
	c.overflowMask = make([]uint64, (slotCount+63)/64)
	c.lastStats = Stats{Tiles: tileCount, Slices: SliceCount}
}

func (c *TileLightList) clearListsLocked() {
	clear(c.slotCounts)
	clear(c.tileFallback)
	clear(c.overflowMask)
}

func (c *TileLightList) validTileLocked(t TileID) bool {
	return t.X >= 0 && t.X < c.tilesX && t.Y >= 0 && t.Y < c.tilesY
}

func (c *TileLightList) tileXAtLocked(x float64) int {
	return tileAtLocked(x, c.cfg.Bounds.MinX, c.cfg.Bounds.MaxX, c.tilesX)
}

func (c *TileLightList) tileYAtLocked(y float64) int {
	return tileAtLocked(y, c.cfg.Bounds.MinY, c.cfg.Bounds.MaxY, c.tilesY)
}

func tileAtLocked(value, min, max float64, count int) int {
	if math.IsNaN(value) || value <= min {
		return 0
	}
	if value >= max {
		return count - 1
	}

	tile := int(math.Floor((value - min) / TilePixels))
	if tile < 0 {
		return 0
	}
	if tile >= count {
		return count - 1
	}
	return tile
}

func (c *TileLightList) tileRangeXLocked(lo, hi float64) (int, int) {
	first := c.tileXAtLocked(lo)
	if first > 0 && lo > c.cfg.Bounds.MinX && lo < c.cfg.Bounds.MaxX &&
		onGridBoundary(lo-c.cfg.Bounds.MinX) {
		first--
	}
	return first, c.tileXAtLocked(hi)
}

func (c *TileLightList) tileRangeYLocked(lo, hi float64) (int, int) {
	first := c.tileYAtLocked(lo)
	if first > 0 && lo > c.cfg.Bounds.MinY && lo < c.cfg.Bounds.MaxY &&
		onGridBoundary(lo-c.cfg.Bounds.MinY) {
		first--
	}
	return first, c.tileYAtLocked(hi)
}

func (c *TileLightList) sliceAtLocked(z float64) int {
	if math.IsNaN(z) || z < c.cfg.Near {
		return 0
	}
	if z >= c.cfg.Far {
		return SliceCount - 1
	}

	sliceSize := (c.cfg.Far - c.cfg.Near) / SliceCount
	slice := int(math.Floor((z - c.cfg.Near) / sliceSize))
	if slice < 0 {
		return 0
	}
	if slice >= SliceCount {
		return SliceCount - 1
	}
	return slice
}

func (c *TileLightList) firstSliceForMinLocked(z float64) int {
	first := c.sliceAtLocked(z)
	if first > 0 && z > c.cfg.Near && z < c.cfg.Far {
		sliceSize := (c.cfg.Far - c.cfg.Near) / SliceCount
		if onGridBoundary((z - c.cfg.Near) / sliceSize) {
			first--
		}
	}
	return first
}

func validRect(r Rect) bool {
	return isFinite(r.MinX) && isFinite(r.MinY) &&
		isFinite(r.MaxX) && isFinite(r.MaxY) &&
		r.MaxX > r.MinX && r.MaxY > r.MinY
}

func validDepthRange(near, far float64) bool {
	return isFinite(near) && isFinite(far) && far > near
}

func finiteVec3(v Vec3) bool {
	return isFinite(v.X) && isFinite(v.Y) && isFinite(v.Z)
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func onGridBoundary(v float64) bool {
	nearest := math.Round(v)
	return math.Abs(v-nearest) <= 1e-12
}
