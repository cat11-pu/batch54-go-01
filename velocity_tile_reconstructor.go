package task

import (
	"errors"
	"sync"
)

var (
	errNotImplemented = errors.New("not implemented")

	ErrTileID   = errors.New("tile id outside grid")
	ErrTileSize = errors.New("tile sample count mismatch")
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
	mu    sync.Mutex
	cfg   TileConfig
	frame uint64
	tiles map[TileID][]Vec2
}

// NewVelocityTile builds a tile store for cfg.
func NewVelocityTile(cfg TileConfig) *VelocityTile {
	return &VelocityTile{cfg: cfg, tiles: map[TileID][]Vec2{}}
}

// BeginFrame drops the previous frame and starts a new one.
func (vt *VelocityTile) BeginFrame() error { return errNotImplemented }

// WriteTile stores the 256 velocity samples of one tile.
func (vt *VelocityTile) WriteTile(id TileID, v []Vec2) error { return errNotImplemented }

// TileMax returns the per tile velocity extreme.
func (vt *VelocityTile) TileMax(id TileID) Vec2 { return Vec2{} }

// NeighborMax returns the extreme over the 3x3 neighbourhood of id.
func (vt *VelocityTile) NeighborMax(id TileID) Vec2 { return Vec2{} }

// FrameMax returns the extreme over every tile of the current frame.
func (vt *VelocityTile) FrameMax() Vec2 { return Vec2{} }

// Radius clamps a requested blur radius to the configured limit.
func (vt *VelocityTile) Radius(clampPx float64) float64 { return 0 }

// Reject reports whether a sample must stay out of reconstruction.
func (vt *VelocityTile) Reject(s Sample, centerDepth float64) bool { return false }

// Reconstruct returns the sampling position for uv at fraction t.
func (vt *VelocityTile) Reconstruct(uv Vec2, t float64) Vec2 { return Vec2{} }

// Reset clears every tile and restarts the frame counter.
func (vt *VelocityTile) Reset() {}

// FrameIndex returns the current frame counter.
func (vt *VelocityTile) FrameIndex() uint64 { return 0 }

// TileAt maps a texture coordinate to its tile.
func (vt *VelocityTile) TileAt(uv Vec2) TileID { return 0 }

// TileSize returns the fixed tile edge length.
func (vt *VelocityTile) TileSize() int { return 0 }
