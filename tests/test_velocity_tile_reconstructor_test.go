package task

import (
	"errors"
	"math"
	"testing"

	impl "gsb/batch54-go-game-b-18"
)

func gridConfig() impl.TileConfig {
	return impl.TileConfig{Columns: 4, Rows: 4, Width: 400, Height: 300}
}

func fullTile(first ...impl.Vec2) []impl.Vec2 {
	out := make([]impl.Vec2, impl.TileSamples)
	copy(out, first)
	return out
}

func nearVec(a, b impl.Vec2) bool {
	return math.Abs(a.X-b.X) <= 1e-12 && math.Abs(a.Y-b.Y) <= 1e-12
}

func TestTileSizeAndMapping(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if got := vt.TileSize(); got != impl.TileSide {
		t.Fatalf("tile size = %d, want %d", got, impl.TileSide)
	}
	if got := vt.TileAt(impl.Vec2{X: 0.3, Y: 0.3}); got != impl.TileID(5) {
		t.Fatalf("tile at (0.3,0.3) = %d, want 5", got)
	}
	if got := vt.FrameIndex(); got != 0 {
		t.Fatalf("frame index = %d, want 0", got)
	}
}

func TestWriteTileRejectsWrongLength(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	short := make([]impl.Vec2, impl.TileSamples-1)
	if err := vt.WriteTile(0, short); !errors.Is(err, impl.ErrTileSize) {
		t.Fatalf("short tile err = %v, want ErrTileSize", err)
	}
	if err := vt.WriteTile(0, fullTile()); err != nil {
		t.Fatalf("full tile err = %v, want nil", err)
	}
}

func TestWriteTileRejectsOutOfRangeID(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(-1, fullTile()); !errors.Is(err, impl.ErrTileID) {
		t.Fatalf("id -1 err = %v, want ErrTileID", err)
	}
	if err := vt.WriteTile(16, fullTile()); !errors.Is(err, impl.ErrTileID) {
		t.Fatalf("id 16 err = %v, want ErrTileID", err)
	}
}

func TestWriteTileLastWriteWins(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(0, fullTile(impl.Vec2{X: 1, Y: 0})); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if err := vt.WriteTile(0, fullTile(impl.Vec2{X: 0, Y: 3})); err != nil {
		t.Fatalf("second write: %v", err)
	}
	if got := vt.TileMax(0); !nearVec(got, impl.Vec2{X: 0, Y: 3}) {
		t.Fatalf("tile max = %+v, want (0,3)", got)
	}
}

func TestTileMaxPicksMagnitudeExtreme(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(5, fullTile(
		impl.Vec2{X: 3, Y: 4},
		impl.Vec2{X: -5, Y: 0},
		impl.Vec2{X: 2, Y: -2},
	)); err != nil {
		t.Fatalf("write tile: %v", err)
	}
	if got := vt.TileMax(5); !nearVec(got, impl.Vec2{X: -5, Y: 0}) {
		t.Fatalf("tile max = %+v, want (-5,0)", got)
	}
}

func TestBeginFrameClearsTiles(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(5, fullTile(impl.Vec2{X: 2, Y: 0})); err != nil {
		t.Fatalf("write tile: %v", err)
	}
	if err := vt.BeginFrame(); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	if got := vt.TileMax(5); got != (impl.Vec2{}) {
		t.Fatalf("tile max after begin frame = %+v, want zero", got)
	}
	if got := vt.FrameIndex(); got != 1 {
		t.Fatalf("frame index = %d, want 1", got)
	}
}

func TestNeighborMaxAggregates3x3(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	writes := []struct {
		id impl.TileID
		v  impl.Vec2
	}{
		{1, impl.Vec2{X: 0, Y: -5}},
		{2, impl.Vec2{X: 3, Y: 0}},
		{5, impl.Vec2{X: 2, Y: 0}},
		{14, impl.Vec2{X: 20, Y: 0}},
	}
	for _, w := range writes {
		if err := vt.WriteTile(w.id, fullTile(w.v)); err != nil {
			t.Fatalf("write tile %d: %v", w.id, err)
		}
	}
	if got := vt.NeighborMax(5); !nearVec(got, impl.Vec2{X: 0, Y: -5}) {
		t.Fatalf("neighbor max = %+v, want (0,-5)", got)
	}
}

func TestFrameMaxIncludesAllTiles(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	writes := []struct {
		id impl.TileID
		v  impl.Vec2
	}{
		{1, impl.Vec2{X: 0, Y: -5}},
		{2, impl.Vec2{X: 3, Y: 0}},
		{5, impl.Vec2{X: 2, Y: 0}},
		{14, impl.Vec2{X: 20, Y: 0}},
	}
	for _, w := range writes {
		if err := vt.WriteTile(w.id, fullTile(w.v)); err != nil {
			t.Fatalf("write tile %d: %v", w.id, err)
		}
	}
	if got := vt.FrameMax(); !nearVec(got, impl.Vec2{X: 20, Y: 0}) {
		t.Fatalf("frame max = %+v, want (20,0)", got)
	}
}

func TestNeighborMaxAtGridEdge(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	writes := []struct {
		id impl.TileID
		v  impl.Vec2
	}{
		{0, impl.Vec2{X: 1, Y: 0}},
		{1, impl.Vec2{X: 0, Y: 2}},
		{5, impl.Vec2{X: 4, Y: 0}},
	}
	for _, w := range writes {
		if err := vt.WriteTile(w.id, fullTile(w.v)); err != nil {
			t.Fatalf("write tile %d: %v", w.id, err)
		}
	}
	if got := vt.NeighborMax(0); !nearVec(got, impl.Vec2{X: 4, Y: 0}) {
		t.Fatalf("edge neighbor max = %+v, want (4,0)", got)
	}
}

func TestRadiusSmallValues(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if got := vt.Radius(12); got != 12 {
		t.Fatalf("radius(12) = %v, want 12", got)
	}
	if got := vt.Radius(0); got != 0 {
		t.Fatalf("radius(0) = %v, want 0", got)
	}
	if got := vt.Radius(-4); got != 0 {
		t.Fatalf("radius(-4) = %v, want 0", got)
	}
}

func TestRejectSameDepthAndEmptyTile(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(5, fullTile(impl.Vec2{X: 4, Y: 0})); err != nil {
		t.Fatalf("write tile: %v", err)
	}
	same := impl.Sample{
		UV:       impl.Vec2{X: 0.3, Y: 0.3},
		Velocity: impl.Vec2{X: 4, Y: 0},
		Depth:    0.202,
		Tile:     5,
	}
	if vt.Reject(same, 0.2) {
		t.Fatalf("sample with 1%% depth delta was rejected")
	}
	unwritten := impl.Sample{
		UV:       impl.Vec2{X: 0.6, Y: 0.3},
		Velocity: impl.Vec2{X: 1, Y: 0},
		Depth:    0.2,
		Tile:     6,
	}
	if !vt.Reject(unwritten, 0.2) {
		t.Fatalf("sample from an unwritten tile was accepted")
	}
}

func TestRejectZeroVelocity(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(5, fullTile(impl.Vec2{X: 4, Y: 0})); err != nil {
		t.Fatalf("write tile: %v", err)
	}
	s := impl.Sample{UV: impl.Vec2{X: 0.3, Y: 0.3}, Velocity: impl.Vec2{}, Depth: 0.2, Tile: 5}
	if !vt.Reject(s, 0.2) {
		t.Fatalf("zero velocity sample was accepted")
	}
}

func TestRejectNonPositiveCenterDepth(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(5, fullTile(impl.Vec2{X: 4, Y: 0})); err != nil {
		t.Fatalf("write tile: %v", err)
	}
	s := impl.Sample{UV: impl.Vec2{X: 0.3, Y: 0.3}, Velocity: impl.Vec2{X: 1, Y: 0}, Depth: 0.2, Tile: 5}
	if !vt.Reject(s, 0) {
		t.Fatalf("sample with zero center depth was accepted")
	}
	if !vt.Reject(s, -0.5) {
		t.Fatalf("sample with negative center depth was accepted")
	}
}

func TestReconstructMovesAgainstVelocity(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(5, fullTile(impl.Vec2{X: 8, Y: 0})); err != nil {
		t.Fatalf("write tile: %v", err)
	}
	uv := impl.Vec2{X: 0.3, Y: 0.3}
	got := vt.Reconstruct(uv, 0.5)
	want := impl.Vec2{X: 0.3 - 4.0/400.0, Y: 0.3}
	if !nearVec(got, want) {
		t.Fatalf("reconstruct(0.5) = %+v, want %+v", got, want)
	}
}

func TestReconstructClampsTimeFraction(t *testing.T) {
	vt := impl.NewVelocityTile(gridConfig())
	if err := vt.WriteTile(5, fullTile(impl.Vec2{X: 8, Y: 0})); err != nil {
		t.Fatalf("write tile: %v", err)
	}
	uv := impl.Vec2{X: 0.3, Y: 0.3}
	if got := vt.Reconstruct(uv, -0.25); !nearVec(got, uv) {
		t.Fatalf("reconstruct(-0.25) = %+v, want %+v", got, uv)
	}
	want := impl.Vec2{X: 0.3 - 8.0/400.0, Y: 0.3}
	if got := vt.Reconstruct(uv, 2.0); !nearVec(got, want) {
		t.Fatalf("reconstruct(2.0) = %+v, want %+v", got, want)
	}
}
