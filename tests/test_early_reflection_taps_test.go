package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-c-03"
)

func closeTo(got, want float32) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d < 1e-6
}

func room4m(taps int, predelay, absorption float64) impl.RoomSpec {
	return impl.RoomSpec{
		Width:      4,
		Height:     4,
		Depth:      4,
		Taps:       taps,
		PredelayMS: predelay,
		Absorption: absorption,
	}
}

func TestSetRoomRejectsInvalidDimension(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetRoom(impl.RoomSpec{Width: 0, Height: 4, Depth: 4, Taps: 8, PredelayMS: 10, Absorption: 0.5}); !errors.Is(err, impl.ErrRoomSpec) {
		t.Fatalf("zero width: want ErrRoomSpec, got %v", err)
	}
	if err := tap.SetRoom(impl.RoomSpec{Width: 101, Height: 4, Depth: 4, Taps: 8, PredelayMS: 10, Absorption: 0.5}); !errors.Is(err, impl.ErrRoomSpec) {
		t.Fatalf("oversized width: want ErrRoomSpec, got %v", err)
	}
	if err := tap.SetRoom(impl.RoomSpec{Width: 4, Height: -1, Depth: 4, Taps: 8, PredelayMS: 10, Absorption: 0.5}); !errors.Is(err, impl.ErrRoomSpec) {
		t.Fatalf("negative height: want ErrRoomSpec, got %v", err)
	}
}

func TestSetRoomRejectsTapCountOutOfRange(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetRoom(room4m(65, 10, 0.5)); !errors.Is(err, impl.ErrTapCount) {
		t.Fatalf("tap count 65: want ErrTapCount, got %v", err)
	}
	if err := tap.SetRoom(room4m(-1, 10, 0.5)); !errors.Is(err, impl.ErrTapCount) {
		t.Fatalf("tap count -1: want ErrTapCount, got %v", err)
	}
	if err := tap.SetRoom(room4m(64, 10, 0.5)); err != nil {
		t.Fatalf("tap count 64: %v", err)
	}
}

func TestSetRoomRejectsPredelayOverBudget(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetRoom(room4m(8, 250, 0.5)); !errors.Is(err, impl.ErrRoomSpec) {
		t.Fatalf("predelay 250ms: want ErrRoomSpec, got %v", err)
	}
	if err := tap.SetRoom(room4m(8, 200, 0.5)); err != nil {
		t.Fatalf("predelay 200ms: %v", err)
	}
}

func TestSetSampleRateRejectsOutOfRange(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(4000); !errors.Is(err, impl.ErrSampleRate) {
		t.Fatalf("rate 4000: want ErrSampleRate, got %v", err)
	}
	if err := tap.SetSampleRate(192001); !errors.Is(err, impl.ErrSampleRate) {
		t.Fatalf("rate 192001: want ErrSampleRate, got %v", err)
	}
	if err := tap.SetSampleRate(44100); err != nil {
		t.Fatalf("rate 44100: %v", err)
	}
}

func TestTapCountAutoDefaultAndExplicit(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(48000); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	if err := tap.SetRoom(room4m(0, 10, 0.5)); err != nil {
		t.Fatalf("set room with auto taps: %v", err)
	}
	if got := tap.TapCount(); got != 8 {
		t.Fatalf("auto tap count: got %d want 8", got)
	}
	if err := tap.SetRoom(room4m(12, 10, 0.5)); err != nil {
		t.Fatalf("set room with 12 taps: %v", err)
	}
	if got := tap.TapCount(); got != 12 {
		t.Fatalf("explicit tap count: got %d want 12", got)
	}
}

func TestAddSourceValidation(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.AddSource("", 0.5); !errors.Is(err, impl.ErrInvalidSourceID) {
		t.Fatalf("empty id: want ErrInvalidSourceID, got %v", err)
	}
	if err := tap.AddSource("vox", -0.1); !errors.Is(err, impl.ErrSendRange) {
		t.Fatalf("send -0.1: want ErrSendRange, got %v", err)
	}
	if err := tap.AddSource("vox", 1.5); !errors.Is(err, impl.ErrSendRange) {
		t.Fatalf("send 1.5: want ErrSendRange, got %v", err)
	}
	if err := tap.AddSource("vox", 1.0); err != nil {
		t.Fatalf("add vox: %v", err)
	}
	if err := tap.AddSource("vox", 0.5); !errors.Is(err, impl.ErrDuplicateSource) {
		t.Fatalf("duplicate id: want ErrDuplicateSource, got %v", err)
	}
	if got := tap.SourceCount(); got != 1 {
		t.Fatalf("source count: got %d want 1", got)
	}
}

func TestRemoveSourceUnknownAndCount(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.RemoveSource("ghost"); !errors.Is(err, impl.ErrUnknownSource) {
		t.Fatalf("unknown id: want ErrUnknownSource, got %v", err)
	}
	if err := tap.AddSource("a", 0.5); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := tap.AddSource("b", 0.25); err != nil {
		t.Fatalf("add b: %v", err)
	}
	if got := tap.SourceCount(); got != 2 {
		t.Fatalf("source count: got %d want 2", got)
	}
	list := tap.Sources()
	if len(list) != 2 || list[0] != "a" || list[1] != "b" {
		t.Fatalf("sources: got %v want [a b]", list)
	}
	if err := tap.RemoveSource("a"); err != nil {
		t.Fatalf("remove a: %v", err)
	}
	if got := tap.SourceCount(); got != 1 {
		t.Fatalf("source count after remove: got %d want 1", got)
	}
	list = tap.Sources()
	if len(list) != 1 || list[0] != "b" {
		t.Fatalf("sources after remove: got %v want [b]", list)
	}
}

func TestRenderRequiresRoomConfig(t *testing.T) {
	tap := impl.NewReflectionTap()
	in := make([]float32, 8)
	out := make([]float32, 8)
	if err := tap.Render(in, out); !errors.Is(err, impl.ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
}

func TestRenderRejectsOutLengthMismatch(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(48000); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	if err := tap.SetRoom(room4m(8, 10, 0.5)); err != nil {
		t.Fatalf("set room: %v", err)
	}
	if err := tap.AddSource("vox", 1.0); err != nil {
		t.Fatalf("add source: %v", err)
	}
	if err := tap.Render(make([]float32, 8), make([]float32, 4)); !errors.Is(err, impl.ErrBlockMismatch) {
		t.Fatalf("want ErrBlockMismatch, got %v", err)
	}
}

func TestRenderDryOnlyWithoutSources(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(48000); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	if err := tap.SetRoom(room4m(8, 5, 0.5)); err != nil {
		t.Fatalf("set room: %v", err)
	}
	in := make([]float32, 64)
	out := make([]float32, 64)
	for i := range in {
		in[i] = float32(i) * 0.01
	}
	if err := tap.Render(in, out); err != nil {
		t.Fatalf("render: %v", err)
	}
	for i := range out {
		if out[i] != in[i] {
			t.Fatalf("sample %d: got %v want dry %v", i, out[i], in[i])
		}
	}
}

func TestRenderTapGainsAndDelays(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(34300); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	if err := tap.SetRoom(room4m(4, 10, 0.5)); err != nil {
		t.Fatalf("set room: %v", err)
	}
	if err := tap.AddSource("vox", 1.0); err != nil {
		t.Fatalf("add source: %v", err)
	}
	in := make([]float32, 4096)
	out := make([]float32, 4096)
	in[0] = 1
	if err := tap.Render(in, out); err != nil {
		t.Fatalf("render: %v", err)
	}
	want := map[int]float32{0: 1, 343: 0.5, 1143: 0.25, 1943: 0.125, 2743: 0.0625}
	nonZero := 0
	for i, v := range out {
		if v != 0 {
			nonZero++
		}
		if w, ok := want[i]; ok {
			if !closeTo(v, w) {
				t.Fatalf("sample %d: got %v want %v", i, v, w)
			}
		}
	}
	if nonZero != len(want) {
		t.Fatalf("non-zero samples: got %d want %d", nonZero, len(want))
	}
}

func TestRenderDelayLinePersistsAcrossBlocks(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(34300); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	if err := tap.SetRoom(room4m(2, 10, 0.5)); err != nil {
		t.Fatalf("set room: %v", err)
	}
	if err := tap.AddSource("vox", 1.0); err != nil {
		t.Fatalf("add source: %v", err)
	}
	const block = 128
	first := make([]float32, block)
	first[0] = 1
	tail := make([]float32, block)
	out := make([]float32, block)
	if err := tap.Render(first, out); err != nil {
		t.Fatalf("render impulse: %v", err)
	}
	if !closeTo(out[0], 1) {
		t.Fatalf("dry sample: got %v want 1", out[0])
	}
	// First tap lands 343 samples after the impulse, i.e. block 2 index 215.
	if err := tap.Render(tail, out); err != nil {
		t.Fatalf("render block 2: %v", err)
	}
	if !closeTo(out[215], 0.5) {
		t.Fatalf("tap 1 sample: got %v want 0.5", out[215])
	}
	// Second tap lands 1143 samples after the impulse, i.e. block 9 index 119.
	for i := 2; i < 9; i++ {
		if err := tap.Render(tail, out); err != nil {
			t.Fatalf("render block %d: %v", i+1, err)
		}
	}
	if err := tap.Render(tail, out); err != nil {
		t.Fatalf("render block 9: %v", err)
	}
	if !closeTo(out[119], 0.25) {
		t.Fatalf("tap 2 sample: got %v want 0.25", out[119])
	}
}

func TestRenderFollowsSampleRateChange(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(34300); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	if err := tap.SetRoom(room4m(2, 10, 0.5)); err != nil {
		t.Fatalf("set room: %v", err)
	}
	if err := tap.AddSource("vox", 1.0); err != nil {
		t.Fatalf("add source: %v", err)
	}
	in := make([]float32, 4096)
	out := make([]float32, 4096)
	in[0] = 1
	if err := tap.Render(in, out); err != nil {
		t.Fatalf("render at 34300: %v", err)
	}
	if !closeTo(out[343], 0.5) {
		t.Fatalf("34300 tap: got %v want 0.5", out[343])
	}
	if err := tap.SetSampleRate(68600); err != nil {
		t.Fatalf("set rate 68600: %v", err)
	}
	out = make([]float32, 4096)
	if err := tap.Render(in, out); err != nil {
		t.Fatalf("render at 68600: %v", err)
	}
	if !closeTo(out[686], 0.5) {
		t.Fatalf("68600 tap: got %v want 0.5", out[686])
	}
}

func TestSnapshotRestoreDelayLines(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.SetSampleRate(34300); err != nil {
		t.Fatalf("set rate: %v", err)
	}
	if err := tap.SetRoom(room4m(2, 10, 0.5)); err != nil {
		t.Fatalf("set room: %v", err)
	}
	if err := tap.AddSource("vox", 1.0); err != nil {
		t.Fatalf("add source: %v", err)
	}
	const block = 128
	impulse := make([]float32, block)
	impulse[0] = 1
	silence := make([]float32, block)
	out := make([]float32, block)
	if err := tap.Render(impulse, out); err != nil {
		t.Fatalf("render impulse: %v", err)
	}
	snap := tap.Snapshot()
	if err := tap.Render(silence, out); err != nil {
		t.Fatalf("render after snapshot: %v", err)
	}
	if !closeTo(out[215], 0.5) {
		t.Fatalf("tail before restore: got %v want 0.5", out[215])
	}
	if err := tap.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	out = make([]float32, block)
	if err := tap.Render(silence, out); err != nil {
		t.Fatalf("render after restore: %v", err)
	}
	if !closeTo(out[215], 0.5) {
		t.Fatalf("tail after restore: got %v want 0.5", out[215])
	}
	if out[0] != 0 {
		t.Fatalf("sample 0 after restore: got %v want 0", out[0])
	}
}

func TestRestoreRejectsBadVersion(t *testing.T) {
	tap := impl.NewReflectionTap()
	if err := tap.Restore(impl.TapSnapshot{Version: 3}); !errors.Is(err, impl.ErrSnapshotVersion) {
		t.Fatalf("want ErrSnapshotVersion, got %v", err)
	}
}
