package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-09"
)

func newCuller() *impl.TileLightList {
	return impl.NewTileLightList(impl.CullerConfig{
		Bounds: impl.Rect{MinX: 0, MinY: 0, MaxX: 64, MaxY: 32},
		Near:   0,
		Far:    24,
	})
}

func centeredLight(id uint16, z float64) impl.Light {
	return impl.Light{ID: id, Center: impl.Vec3{X: 8, Y: 8, Z: z}, Radius: 1}
}

func TestNewDefaults(t *testing.T) {
	c := impl.NewTileLightList(impl.CullerConfig{})
	if got := c.TileCount(); got != 880 {
		t.Fatalf("default tile count: want 880, got %d", got)
	}
	if got := c.Capacity(); got != 256 {
		t.Fatalf("default capacity: want 256, got %d", got)
	}
	st := c.Cull(nil)
	if st.Tiles != 880 || st.Slices != 24 || st.Considered != 0 {
		t.Fatalf("empty cull stats mismatch: %+v", st)
	}
}

func TestTileOfClamps(t *testing.T) {
	c := newCuller()
	cases := []struct {
		x, y int
		want impl.TileID
	}{
		{8, 8, impl.TileID{X: 0, Y: 0}},
		{31, 15, impl.TileID{X: 1, Y: 0}},
		{64, 32, impl.TileID{X: 3, Y: 1}},
		{-5, -5, impl.TileID{X: 0, Y: 0}},
		{999, 999, impl.TileID{X: 3, Y: 1}},
	}
	for _, tc := range cases {
		if got := c.TileOf(tc.x, tc.y); got != tc.want {
			t.Fatalf("TileOf(%d,%d): want %+v, got %+v", tc.x, tc.y, tc.want, got)
		}
	}
}

func TestSliceOfClamps(t *testing.T) {
	c := newCuller()
	cases := []struct {
		z    float64
		want int
	}{
		{-1, 0},
		{0, 0},
		{1.9, 1},
		{23.9, 23},
		{24, 23},
		{100, 23},
	}
	for _, tc := range cases {
		if got := c.SliceOf(tc.z); got != tc.want {
			t.Fatalf("SliceOf(%v): want %d, got %d", tc.z, tc.want, got)
		}
	}
}

func TestCullSingleLight(t *testing.T) {
	c := newCuller()
	st := c.Cull([]impl.Light{centeredLight(7, 5)})
	if st.Accepted != 1 || st.Rejected != 0 || st.Considered != 1 {
		t.Fatalf("stats mismatch: %+v", st)
	}
	tile := impl.TileID{X: 0, Y: 0}
	got := c.LightIndices(tile)
	if len(got) != 1 || got[0] != 7 {
		t.Fatalf("LightIndices: want [7], got %v", got)
	}
	for _, s := range []int{4, 5, 6} {
		ids := c.SliceLightIndices(tile, s)
		if len(ids) != 1 || ids[0] != 7 {
			t.Fatalf("slice %d: want [7], got %v", s, ids)
		}
	}
	if ids := c.SliceLightIndices(tile, 7); len(ids) != 0 {
		t.Fatalf("slice 7 must be empty, got %v", ids)
	}
}

func TestCullKeepsInputOrder(t *testing.T) {
	c := newCuller()
	c.Cull([]impl.Light{centeredLight(9, 5), centeredLight(3, 5), centeredLight(5, 5)})
	got := c.LightIndices(impl.TileID{X: 0, Y: 0})
	want := []uint16{9, 3, 5}
	if len(got) != len(want) {
		t.Fatalf("len: want %d, got %d (%v)", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: want %d, got %d (%v)", i, want[i], got[i], got)
		}
	}
}

func TestCullUnionDeduplicates(t *testing.T) {
	c := newCuller()
	c.Cull([]impl.Light{
		centeredLight(9, 5),
		centeredLight(3, 5),
		centeredLight(5, 5),
		centeredLight(7, 20),
	})
	got := c.LightIndices(impl.TileID{X: 0, Y: 0})
	want := []uint16{9, 3, 5, 7}
	if len(got) != len(want) {
		t.Fatalf("union: want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("union index %d: want %d, got %d (%v)", i, want[i], got[i], got)
		}
	}
}

func TestCullStatsCounts(t *testing.T) {
	c := newCuller()
	st := c.Cull([]impl.Light{
		centeredLight(1, 5),
		{ID: 2, Center: impl.Vec3{X: 100, Y: 100, Z: 5}, Radius: 1},
		{ID: 3, Center: impl.Vec3{X: 8, Y: 8, Z: 30}, Radius: 1},
	})
	if st.Considered != 3 || st.Accepted != 1 || st.Rejected != 2 {
		t.Fatalf("stats mismatch: %+v", st)
	}
	got := c.LightIndices(impl.TileID{X: 0, Y: 0})
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("accepted light mismatch: %v", got)
	}
}

func TestCullReplacesPreviousFrame(t *testing.T) {
	c := newCuller()
	c.Cull([]impl.Light{centeredLight(1, 5)})
	c.Cull([]impl.Light{centeredLight(2, 5)})
	got := c.LightIndices(impl.TileID{X: 0, Y: 0})
	if len(got) != 1 || got[0] != 2 {
		t.Fatalf("second cull must replace first: got %v", got)
	}
}

func TestLightIndicesReturnsCopy(t *testing.T) {
	c := newCuller()
	c.Cull([]impl.Light{centeredLight(7, 5)})
	first := c.LightIndices(impl.TileID{X: 0, Y: 0})
	if len(first) != 1 {
		t.Fatalf("want one light, got %v", first)
	}
	first[0] = 99
	second := c.LightIndices(impl.TileID{X: 0, Y: 0})
	if len(second) != 1 || second[0] != 7 {
		t.Fatalf("internal list mutated through returned slice: %v", second)
	}
}

func TestSliceLightIndicesRejectsInvalidSlice(t *testing.T) {
	c := newCuller()
	c.Cull([]impl.Light{centeredLight(7, 5)})
	tile := impl.TileID{X: 0, Y: 0}
	got := c.SliceLightIndices(tile, 5)
	if len(got) != 1 || got[0] != 7 {
		t.Fatalf("slice 5: want [7], got %v", got)
	}
	got[0] = 11
	if again := c.SliceLightIndices(tile, 5); again[0] != 7 {
		t.Fatalf("slice list mutated through returned slice: %v", again)
	}
	if ids := c.SliceLightIndices(tile, -1); ids != nil {
		t.Fatalf("negative slice must return nil, got %v", ids)
	}
	if ids := c.SliceLightIndices(tile, impl.SliceCount); ids != nil {
		t.Fatalf("past-end slice must return nil, got %v", ids)
	}
}

func TestSetCapacityValidates(t *testing.T) {
	c := newCuller()
	if err := c.SetCapacity(0); !errors.Is(err, impl.ErrInvalidCapacity) {
		t.Fatalf("capacity 0: want ErrInvalidCapacity, got %v", err)
	}
	if err := c.SetCapacity(1025); !errors.Is(err, impl.ErrInvalidCapacity) {
		t.Fatalf("capacity 1025: want ErrInvalidCapacity, got %v", err)
	}
	if err := c.SetCapacity(8); err != nil {
		t.Fatalf("SetCapacity(8): %v", err)
	}
	if got := c.Capacity(); got != 8 {
		t.Fatalf("capacity: want 8, got %d", got)
	}
	lights := make([]impl.Light, 9)
	for i := range lights {
		lights[i] = centeredLight(uint16(i+1), 5)
	}
	st := c.Cull(lights)
	if st.Accepted != 8 || st.Dropped != 1 {
		t.Fatalf("capacity stats: %+v", st)
	}
}

func TestSetCapacityKeepsOldOnError(t *testing.T) {
	c := newCuller()
	if err := c.SetCapacity(8); err != nil {
		t.Fatalf("SetCapacity(8): %v", err)
	}
	if err := c.SetCapacity(0); !errors.Is(err, impl.ErrInvalidCapacity) {
		t.Fatalf("want ErrInvalidCapacity, got %v", err)
	}
	if got := c.Capacity(); got != 8 {
		t.Fatalf("capacity after rejected change: want 8, got %d", got)
	}
}

func TestCullZeroRadiusLight(t *testing.T) {
	c := newCuller()
	st := c.Cull([]impl.Light{{ID: 4, Center: impl.Vec3{X: 16, Y: 16, Z: 4}, Radius: 0}})
	if st.Accepted != 1 {
		t.Fatalf("zero radius light must be accepted: %+v", st)
	}
	tile := impl.TileID{X: 1, Y: 1}
	got := c.LightIndices(tile)
	if len(got) != 1 || got[0] != 4 {
		t.Fatalf("tile (1,1): want [4], got %v", got)
	}
	if ids := c.SliceLightIndices(tile, 4); len(ids) != 1 || ids[0] != 4 {
		t.Fatalf("slice 4: want [4], got %v", ids)
	}
	if ids := c.LightIndices(impl.TileID{X: 2, Y: 2}); len(ids) != 0 {
		t.Fatalf("neighbour tile must be empty, got %v", ids)
	}
}

func TestResetRebuildsGrid(t *testing.T) {
	c := newCuller()
	c.Cull([]impl.Light{centeredLight(7, 5)})
	c.Reset(impl.Rect{MinX: 0, MinY: 0, MaxX: 32, MaxY: 16})
	if got := c.TileCount(); got != 2 {
		t.Fatalf("tile count after reset: want 2, got %d", got)
	}
	if got := c.TileOf(31, 15); got != (impl.TileID{X: 1, Y: 0}) {
		t.Fatalf("TileOf after reset: want (1,0), got %+v", got)
	}
	if ids := c.LightIndices(impl.TileID{X: 0, Y: 0}); len(ids) != 0 {
		t.Fatalf("reset must clear lists, got %v", ids)
	}
}

func TestConcurrentCullAndRead(t *testing.T) {
	c := newCuller()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id uint16) {
			defer wg.Done()
			c.Cull([]impl.Light{centeredLight(id, 5)})
			_ = c.LightIndices(impl.TileID{X: 0, Y: 0})
			_ = c.OverflowMask()
		}(uint16(i + 1))
	}
	wg.Wait()
	c.Cull([]impl.Light{centeredLight(42, 5)})
	got := c.LightIndices(impl.TileID{X: 0, Y: 0})
	if len(got) != 1 || got[0] != 42 {
		t.Fatalf("final cull must be visible: got %v", got)
	}
}
