package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-c-14"
)

func newSequencer(t *testing.T) *impl.WatermarkTile {
	t.Helper()
	w := impl.NewWatermarkTile()
	if w == nil {
		t.Fatalf("NewWatermarkTile returned nil")
	}
	return w
}

func TestSetGridValidation(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(0, 4); !errors.Is(err, impl.ErrInvalidGrid) {
		t.Fatalf("zero rows: want ErrInvalidGrid, got %v", err)
	}
	if err := w.SetGrid(4, impl.MaxGridSide+1); !errors.Is(err, impl.ErrInvalidGrid) {
		t.Fatalf("huge cols: want ErrInvalidGrid, got %v", err)
	}
	if err := w.SetGrid(-1, 4); !errors.Is(err, impl.ErrInvalidGrid) {
		t.Fatalf("negative rows: want ErrInvalidGrid, got %v", err)
	}
	if err := w.SetGrid(4, 6); err != nil {
		t.Fatalf("set grid 4x6: %v", err)
	}
	rows, cols := w.Grid()
	if rows != 4 || cols != 6 {
		t.Fatalf("want grid 4x6, got %dx%d", rows, cols)
	}
	if n := w.TileCount(); n != 24 {
		t.Fatalf("want 24 tiles, got %d", n)
	}
}

func TestSetViewerStoresSeed(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetViewer("alice", 0xABCD); err != nil {
		t.Fatalf("set viewer alice: %v", err)
	}
	seed, ok := w.ViewerSeed("alice")
	if !ok || seed != 0xABCD {
		t.Fatalf("want seed 0xABCD, got %#x/%v", seed, ok)
	}
	if got := w.ActiveViewer(); got != "alice" {
		t.Fatalf("want active alice, got %q", got)
	}
	if err := w.SetViewer("bob", 7); err != nil {
		t.Fatalf("set viewer bob: %v", err)
	}
	if got := w.ActiveViewer(); got != "bob" {
		t.Fatalf("want active bob, got %q", got)
	}
	seed, ok = w.ViewerSeed("alice")
	if !ok || seed != 0xABCD {
		t.Fatalf("alice seed lost: got %#x/%v", seed, ok)
	}
}

func TestSetViewerRejectsEmptyID(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetViewer("", 1); !errors.Is(err, impl.ErrInvalidViewer) {
		t.Fatalf("want ErrInvalidViewer, got %v", err)
	}
	if _, ok := w.ViewerSeed(""); ok {
		t.Fatalf("want no seed for empty viewer")
	}
	if err := w.SetViewer("a", 1); err != nil {
		t.Fatalf("set viewer a: %v", err)
	}
	if got := w.ActiveViewer(); got != "a" {
		t.Fatalf("want active a, got %q", got)
	}
}

func TestMarkForRequiresViewer(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if _, err := w.MarkFor(0); !errors.Is(err, impl.ErrNoViewer) {
		t.Fatalf("want ErrNoViewer, got %v", err)
	}
	if n := w.MarkedCount(); n != 0 {
		t.Fatalf("want 0 marked, got %d", n)
	}
}

func TestMarkForDeterministic(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 42); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	first, err := w.MarkFor(7)
	if err != nil {
		t.Fatalf("mark 7: %v", err)
	}
	second, err := w.MarkFor(7)
	if err != nil {
		t.Fatalf("mark 7 again: %v", err)
	}
	if first != second {
		t.Fatalf("want identical specs, got %+v and %+v", first, second)
	}
	if first.Frame != 7 || first.Viewer != "v" {
		t.Fatalf("want frame 7 for v, got %+v", first)
	}
	if first.Tile.Row < 0 || first.Tile.Row >= 4 || first.Tile.Col < 0 || first.Tile.Col >= 4 {
		t.Fatalf("tile out of grid: %+v", first.Tile)
	}
	if n := w.MarkedCount(); n != 2 {
		t.Fatalf("want 2 marked, got %d", n)
	}
}

func TestMarkForOpacityInRange(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 99); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	for frame := 0; frame < 300; frame++ {
		spec, err := w.MarkFor(uint64(frame))
		if err != nil {
			t.Fatalf("mark %d: %v", frame, err)
		}
		if spec.Opacity < impl.MinOpacity-1e-9 || spec.Opacity > impl.MaxOpacity+1e-9 {
			t.Fatalf("frame %d opacity %v outside [%v,%v]", frame, spec.Opacity, impl.MinOpacity, impl.MaxOpacity)
		}
	}
}

func TestMarkForSpreadsAcrossTiles(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 0x1234); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	seen := make(map[impl.TileID]bool)
	for frame := 0; frame < 200; frame++ {
		spec, err := w.MarkFor(uint64(frame))
		if err != nil {
			t.Fatalf("mark %d: %v", frame, err)
		}
		seen[spec.Tile] = true
	}
	if len(seen) < 4 {
		t.Fatalf("want at least 4 distinct tiles over 200 frames, got %d", len(seen))
	}
}

func TestMarkForRespectsSafeArea(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(8, 8); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetSafeArea(impl.Rect{X: 32, Y: 32, W: 64, H: 64}); err != nil {
		t.Fatalf("set safe area: %v", err)
	}
	if err := w.SetViewer("v", 5); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	for frame := 0; frame < 100; frame++ {
		spec, err := w.MarkFor(uint64(frame))
		if err != nil {
			t.Fatalf("mark %d: %v", frame, err)
		}
		if spec.Tile.Row < 2 || spec.Tile.Row > 5 || spec.Tile.Col < 2 || spec.Tile.Col > 5 {
			t.Fatalf("frame %d tile %+v outside safe area", frame, spec.Tile)
		}
	}
}

func TestSetSafeAreaRejectsOutOfBounds(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(8, 8); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetSafeArea(impl.Rect{X: 0, Y: 0, W: 200, H: 32}); !errors.Is(err, impl.ErrSafeAreaOutOfBounds) {
		t.Fatalf("too wide: want ErrSafeAreaOutOfBounds, got %v", err)
	}
	if err := w.SetSafeArea(impl.Rect{X: -8, Y: 0, W: 16, H: 16}); !errors.Is(err, impl.ErrSafeAreaOutOfBounds) {
		t.Fatalf("negative origin: want ErrSafeAreaOutOfBounds, got %v", err)
	}
	if got := w.SafeArea(); got != (impl.Rect{X: 0, Y: 0, W: 128, H: 128}) {
		t.Fatalf("want untouched default safe area, got %+v", got)
	}
	want := impl.Rect{X: 16, Y: 16, W: 64, H: 64}
	if err := w.SetSafeArea(want); err != nil {
		t.Fatalf("set safe area: %v", err)
	}
	if got := w.SafeArea(); got != want {
		t.Fatalf("want safe area %+v, got %+v", want, got)
	}
}

func TestMarkForRejectsFrameRewind(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 3); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	if _, err := w.MarkFor(10); err != nil {
		t.Fatalf("mark 10: %v", err)
	}
	if _, err := w.MarkFor(9); !errors.Is(err, impl.ErrFrameRewind) {
		t.Fatalf("want ErrFrameRewind, got %v", err)
	}
	if _, err := w.MarkFor(10); err != nil {
		t.Fatalf("mark 10 again: %v", err)
	}
}

func TestExtractableSequenceMatchesMarkFor(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 0xFEED); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	seq := w.ExtractableSequence(8)
	if len(seq) != 8 {
		t.Fatalf("want 8 tiles, got %d", len(seq))
	}
	for frame := 0; frame < 8; frame++ {
		spec, err := w.MarkFor(uint64(frame))
		if err != nil {
			t.Fatalf("mark %d: %v", frame, err)
		}
		if spec.Tile != seq[frame] {
			t.Fatalf("frame %d: sequence tile %+v != mark tile %+v", frame, seq[frame], spec.Tile)
		}
	}
	if seq := w.ExtractableSequence(0); seq != nil {
		t.Fatalf("want nil for zero length, got %v", seq)
	}
}

func TestVerifyAcceptsMatchingSequence(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 0xA11CE); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	seq := w.ExtractableSequence(6)
	if len(seq) != 6 {
		t.Fatalf("want 6 tiles, got %d", len(seq))
	}
	if !w.Verify(seq, "v") {
		t.Fatalf("want extracted sequence to verify for v")
	}
}

func TestVerifyRejectsMismatchedSamples(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(4, 4); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 1); err != nil {
		t.Fatalf("set viewer v: %v", err)
	}
	if err := w.SetViewer("other", 0x9E3779B97F4A7C15); err != nil {
		t.Fatalf("set viewer other: %v", err)
	}
	if err := w.SetViewer("v", 1); err != nil {
		t.Fatalf("reactivate v: %v", err)
	}
	seq := w.ExtractableSequence(6)
	if len(seq) != 6 {
		t.Fatalf("want 6 tiles, got %d", len(seq))
	}
	bad := make([]impl.TileID, len(seq))
	copy(bad, seq)
	bad[2] = impl.TileID{Row: (seq[2].Row + 1) % 4, Col: seq[2].Col}
	if w.Verify(bad, "v") {
		t.Fatalf("want modified sample rejected")
	}
	if w.Verify(seq, "other") {
		t.Fatalf("want other viewer rejected")
	}
	if w.Verify(nil, "v") {
		t.Fatalf("want empty sample rejected")
	}
	if w.Verify(seq, "ghost") {
		t.Fatalf("want unknown viewer rejected")
	}
}

func TestSnapshotRestoreViewers(t *testing.T) {
	w := newSequencer(t)
	if err := w.SetGrid(5, 5); err != nil {
		t.Fatalf("set grid: %v", err)
	}
	if err := w.SetViewer("v", 0x55); err != nil {
		t.Fatalf("set viewer: %v", err)
	}
	if _, err := w.MarkFor(3); err != nil {
		t.Fatalf("mark 3: %v", err)
	}
	snap := w.Snapshot()
	if len(snap.Viewers) != 1 {
		t.Fatalf("want 1 viewer in snapshot, got %d", len(snap.Viewers))
	}
	if err := w.SetViewer("late", 9); err != nil {
		t.Fatalf("set viewer late: %v", err)
	}
	if err := w.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	rows, cols := w.Grid()
	if rows != 5 || cols != 5 {
		t.Fatalf("want grid 5x5 after restore, got %dx%d", rows, cols)
	}
	if got := w.ActiveViewer(); got != "v" {
		t.Fatalf("want active v after restore, got %q", got)
	}
	seed, ok := w.ViewerSeed("v")
	if !ok || seed != 0x55 {
		t.Fatalf("want seed 0x55 after restore, got %#x/%v", seed, ok)
	}
	if _, ok := w.ViewerSeed("late"); ok {
		t.Fatalf("want late viewer dropped by restore")
	}
	if n := w.MarkedCount(); n != 1 {
		t.Fatalf("want 1 marked after restore, got %d", n)
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	w := newSequencer(t)
	bad := impl.WatermarkSnapshot{Rows: 0, Cols: 4, Viewers: []impl.ViewerState{{ID: "a", Seed: 1}}}
	if err := w.Restore(bad); !errors.Is(err, impl.ErrSnapshotCorrupt) {
		t.Fatalf("zero rows: want ErrSnapshotCorrupt, got %v", err)
	}
	dup := impl.WatermarkSnapshot{Rows: 4, Cols: 4, Safe: impl.Rect{X: 0, Y: 0, W: 64, H: 64}, Viewers: []impl.ViewerState{{ID: "a", Seed: 1}, {ID: "a", Seed: 2}}}
	if err := w.Restore(dup); !errors.Is(err, impl.ErrSnapshotCorrupt) {
		t.Fatalf("duplicate viewer: want ErrSnapshotCorrupt, got %v", err)
	}
	good := impl.WatermarkSnapshot{Rows: 4, Cols: 4, Safe: impl.Rect{X: 0, Y: 0, W: 64, H: 64}, Viewers: []impl.ViewerState{{ID: "a", Seed: 7}}, Active: "a"}
	if err := w.Restore(good); err != nil {
		t.Fatalf("restore good snapshot: %v", err)
	}
	if rows, cols := w.Grid(); rows != 4 || cols != 4 {
		t.Fatalf("want grid 4x4, got %dx%d", rows, cols)
	}
	if got := w.ActiveViewer(); got != "a" {
		t.Fatalf("want active a, got %q", got)
	}
}
