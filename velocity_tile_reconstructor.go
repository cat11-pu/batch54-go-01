package task

import (
	"errors"
	"math"
	"sync"
)

var (
	ErrTileID   = errors.New("tile id outside grid")
	ErrTileSize = errors.New("tile sample count mismatch")

	errInvalidConfig = errors.New("invalid tile config")
)

const (
	// TileSide is the fixed edge length of a velocity tile.
	TileSide = 16
	// TileSamples is the fixed number of velocity samples per tile.
	TileSamples = TileSide * TileSide
	// MaxBlurRadiusPx caps the motion blur radius in pixels.
	MaxBlurRadiusPx = 32.0
	// DepthToleranceRatio is the relative depth deviation accepted by Reject.
	DepthToleranceRatio = 0.02
)

// TileID identifies a tile inside the configured grid.
type TileID int

// Vec2 is a two component vector.
type Vec2 struct {
	X float64
	Y float64
}

// Sample is one reconstruction sample with its depth and owning tile.
type Sample struct {
	UV       Vec2
	Velocity Vec2
	Depth    float64
	Tile     TileID
}

// TileConfig describes the tile grid and the target resolution.
type TileConfig struct {
	Columns int
	Rows    int
	Width   int
	Height  int
}

// VelocityTile packs per pixel velocities into tiles for reconstruction.
type VelocityTile struct {
	mu    sync.RWMutex
	cfg   TileConfig
	frame uint64
	tiles map[TileID]tile
}

type tile struct {
	velocities []Vec2
	max        Vec2
}

// NewVelocityTile builds a tile store for cfg.
func NewVelocityTile(cfg TileConfig) *VelocityTile {
	return &VelocityTile{cfg: cfg, tiles: make(map[TileID]tile)}
}

// BeginFrame drops the previous frame and starts a new one.
func (vt *VelocityTile) BeginFrame() error {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	if !validConfig(vt.cfg) {
		return errInvalidConfig
	}

	vt.tiles = make(map[TileID]tile)
	vt.frame++
	return nil
}

// WriteTile stores the 256 velocity samples of one tile.
func (vt *VelocityTile) WriteTile(id TileID, v []Vec2) error {
	if len(v) != TileSamples {
		return ErrTileSize
	}

	vt.mu.Lock()
	defer vt.mu.Unlock()

	if !validConfig(vt.cfg) || !validTileID(vt.cfg, id) {
		return ErrTileID
	}

	velocities := make([]Vec2, len(v))
	copy(velocities, v)
	vt.tiles[id] = tile{
		velocities: velocities,
		max:        vectorExtreme(velocities),
	}
	return nil
}

// TileMax returns the per tile velocity extreme.
func (vt *VelocityTile) TileMax(id TileID) Vec2 {
	vt.mu.RLock()
	defer vt.mu.RUnlock()

	t, ok := vt.tiles[id]
	if !ok {
		return Vec2{}
	}
	return t.max
}

// NeighborMax returns the extreme over the 3x3 neighbourhood of id.
func (vt *VelocityTile) NeighborMax(id TileID) Vec2 {
	vt.mu.RLock()
	defer vt.mu.RUnlock()

	if !validConfig(vt.cfg) || !validTileID(vt.cfg, id) {
		return Vec2{}
	}

	column := int(id % TileID(vt.cfg.Columns))
	row := int(id / TileID(vt.cfg.Columns))
	best := Vec2{}
	bestMagnitude := 0.0

	for neighborRow := row - 1; neighborRow <= row+1; neighborRow++ {
		if neighborRow < 0 || neighborRow >= vt.cfg.Rows {
			continue
		}
		for neighborColumn := column - 1; neighborColumn <= column+1; neighborColumn++ {
			if neighborColumn < 0 || neighborColumn >= vt.cfg.Columns {
				continue
			}
			neighborID := TileID(neighborRow*vt.cfg.Columns + neighborColumn)
			neighbor, ok := vt.tiles[neighborID]
			if !ok {
				continue
			}
			magnitude := vectorMagnitude(neighbor.max)
			if magnitude >= bestMagnitude {
				best = neighbor.max
				bestMagnitude = magnitude
			}
		}
	}

	return best
}

// FrameMax returns the extreme over every tile of the current frame.
func (vt *VelocityTile) FrameMax() Vec2 {
	vt.mu.RLock()
	defer vt.mu.RUnlock()

	best := Vec2{}
	bestMagnitude := 0.0
	for _, t := range vt.tiles {
		magnitude := vectorMagnitude(t.max)
		if magnitude >= bestMagnitude {
			best = t.max
			bestMagnitude = magnitude
		}
	}
	return best
}

// Radius clamps a requested blur radius to the configured limit.
func (vt *VelocityTile) Radius(clampPx float64) float64 {
	if math.IsNaN(clampPx) || clampPx <= 0 {
		return 0
	}
	if clampPx > MaxBlurRadiusPx {
		return MaxBlurRadiusPx
	}
	return clampPx
}

// Reject reports whether a sample must stay out of reconstruction.
func (vt *VelocityTile) Reject(s Sample, centerDepth float64) bool {
	if centerDepth <= 0 || math.IsNaN(centerDepth) {
		return true
	}
	if math.IsNaN(s.Depth) || math.IsInf(s.Depth, 0) {
		return true
	}
	if !finiteVector(s.Velocity) || (s.Velocity.X == 0 && s.Velocity.Y == 0) {
		return true
	}

	vt.mu.RLock()
	_, written := vt.tiles[s.Tile]
	vt.mu.RUnlock()
	if !written {
		return true
	}

	difference := math.Abs(s.Depth - centerDepth)
	limit := DepthToleranceRatio * centerDepth
	return difference > limit*(1+1e-12)
}

// Reconstruct returns the sampling position for uv at fraction t.
func (vt *VelocityTile) Reconstruct(uv Vec2, t float64) Vec2 {
	if math.IsNaN(t) || t <= 0 || !validConfig(vt.cfg) {
		return uv
	}
	if t > 1 {
		t = 1
	}

	velocity := vt.NeighborMax(vt.TileAt(uv))
	if !finiteVector(velocity) {
		return uv
	}

	magnitude := vectorMagnitude(velocity)
	radius := vt.Radius(magnitude)
	if radius == 0 {
		return uv
	}

	scale := math.Max(math.Abs(velocity.X), math.Abs(velocity.Y))
	if scale == 0 {
		return uv
	}
	unitX := velocity.X / scale
	unitY := velocity.Y / scale
	unitLength := math.Hypot(unitX, unitY)

	return Vec2{
		X: uv.X - (unitX/unitLength)*radius*t/float64(vt.cfg.Width),
		Y: uv.Y - (unitY/unitLength)*radius*t/float64(vt.cfg.Height),
	}
}

// Reset clears every tile and restarts the frame counter.
func (vt *VelocityTile) Reset() {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	vt.tiles = make(map[TileID]tile)
	vt.frame = 0
}

// FrameIndex returns the current frame counter.
func (vt *VelocityTile) FrameIndex() uint64 {
	vt.mu.RLock()
	defer vt.mu.RUnlock()
	return vt.frame
}

// TileAt maps a texture coordinate to its tile.
func (vt *VelocityTile) TileAt(uv Vec2) TileID {
	if !validConfig(vt.cfg) {
		return 0
	}

	x := uv.X
	y := uv.Y
	if math.IsNaN(x) {
		x = 0
	}
	if math.IsNaN(y) {
		y = 0
	}
	if x < 0 {
		x = 0
	} else if x > 1 {
		x = 1
	}
	if y < 0 {
		y = 0
	} else if y > 1 {
		y = 1
	}

	column := int(x * float64(vt.cfg.Columns))
	row := int(y * float64(vt.cfg.Rows))
	if column >= vt.cfg.Columns {
		column = vt.cfg.Columns - 1
	}
	if row >= vt.cfg.Rows {
		row = vt.cfg.Rows - 1
	}
	return TileID(row*vt.cfg.Columns + column)
}

// TileSize returns the fixed tile edge length.
func (vt *VelocityTile) TileSize() int { return TileSide }

func validConfig(cfg TileConfig) bool {
	if cfg.Columns <= 0 || cfg.Rows <= 0 || cfg.Width <= 0 || cfg.Height <= 0 {
		return false
	}
	return cfg.Columns <= int(^uint(0)>>1)/cfg.Rows
}

func validTileID(cfg TileConfig, id TileID) bool {
	if id < 0 {
		return false
	}
	count := int64(cfg.Columns) * int64(cfg.Rows)
	return int64(id) < count
}

func finiteVector(v Vec2) bool {
	return !math.IsNaN(v.X) && !math.IsNaN(v.Y) && !math.IsInf(v.X, 0) && !math.IsInf(v.Y, 0)
}

func vectorMagnitude(v Vec2) float64 {
	if !finiteVector(v) {
		return 0
	}
	return math.Hypot(v.X, v.Y)
}

func vectorExtreme(v []Vec2) Vec2 {
	best := Vec2{}
	bestMagnitude := 0.0
	for _, candidate := range v {
		if !finiteVector(candidate) {
			continue
		}
		magnitude := vectorMagnitude(candidate)
		if magnitude >= bestMagnitude {
			best = candidate
			bestMagnitude = magnitude
		}
	}
	return best
}
