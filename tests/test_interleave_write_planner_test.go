package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-c-12"
)

func newWriter(t *testing.T, cfg impl.InterleaveConfig) *impl.InterleaveChunk {
	t.Helper()
	w := impl.NewInterleaveWriter(cfg)
	if w == nil {
		t.Fatalf("NewInterleaveWriter returned nil")
	}
	return w
}

func TestAddTrackRegistersAndReportsQueued(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("video", 90000); err != nil {
		t.Fatalf("add track video: %v", err)
	}
	if n := w.TrackCount(); n != 1 {
		t.Fatalf("want 1 track, got %d", n)
	}
	ids := w.TrackIDs()
	if len(ids) != 1 || ids[0] != "video" {
		t.Fatalf("want ids [video], got %v", ids)
	}
	queued, ok := w.TrackQueued("video")
	if !ok || queued != 0 {
		t.Fatalf("want queued 0 present, got %d/%v", queued, ok)
	}
	if err := w.AddTrack("video", 90000); !errors.Is(err, impl.ErrTrackExists) {
		t.Fatalf("want ErrTrackExists, got %v", err)
	}
}

func TestAddTrackRejectsInvalidTimescale(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("", 1000); !errors.Is(err, impl.ErrInvalidTrack) {
		t.Fatalf("empty id: want ErrInvalidTrack, got %v", err)
	}
	if err := w.AddTrack("audio", 0); !errors.Is(err, impl.ErrInvalidTimescale) {
		t.Fatalf("zero timescale: want ErrInvalidTimescale, got %v", err)
	}
	if err := w.AddTrack("audio", impl.MaxTimescale+1); !errors.Is(err, impl.ErrInvalidTimescale) {
		t.Fatalf("huge timescale: want ErrInvalidTimescale, got %v", err)
	}
	if err := w.AddTrack("audio", impl.MaxTimescale); err != nil {
		t.Fatalf("add audio: %v", err)
	}
	if n := w.TrackCount(); n != 1 {
		t.Fatalf("want 1 track after valid add, got %d", n)
	}
}

func TestAddTrackEnforcesTrackLimit(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 2, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.AddTrack("b", 1000); err != nil {
		t.Fatalf("add b: %v", err)
	}
	if err := w.AddTrack("c", 1000); !errors.Is(err, impl.ErrTrackLimit) {
		t.Fatalf("want ErrTrackLimit, got %v", err)
	}
	if n := w.TrackCount(); n != 2 {
		t.Fatalf("want 2 tracks, got %d", n)
	}
}

func TestPushChunkRejectsUnknownTrack(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	err := w.PushChunk("ghost", impl.Chunk{Track: "ghost", DTS: 0, Size: 10})
	if !errors.Is(err, impl.ErrUnknownTrack) {
		t.Fatalf("want ErrUnknownTrack, got %v", err)
	}
	if n := w.BytesBuffered(); n != 0 {
		t.Fatalf("want 0 buffered bytes, got %d", n)
	}
}

func TestPushChunkRejectsInvalidSize(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 0, Size: 0}); !errors.Is(err, impl.ErrInvalidChunk) {
		t.Fatalf("zero size: want ErrInvalidChunk, got %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 0, Size: -8}); !errors.Is(err, impl.ErrInvalidChunk) {
		t.Fatalf("negative size: want ErrInvalidChunk, got %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 0, Size: 100}); err != nil {
		t.Fatalf("valid push: %v", err)
	}
	if queued, ok := w.TrackQueued("a"); !ok || queued != 1 {
		t.Fatalf("want 1 queued, got %d/%v", queued, ok)
	}
}

func TestPushChunkRejectsDTSRegression(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 2000, Size: 10}); err != nil {
		t.Fatalf("push 2000: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 2000, Size: 10}); err != nil {
		t.Fatalf("push equal dts: %v", err)
	}
	err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 1999, Size: 10})
	if !errors.Is(err, impl.ErrDTSSkew) {
		t.Fatalf("want ErrDTSSkew, got %v", err)
	}
	if queued, _ := w.TrackQueued("a"); queued != 2 {
		t.Fatalf("want 2 queued after rejection, got %d", queued)
	}
}

func TestPushChunkRejectsTotalOverflow(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 4096, TotalBytes: 1000})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 0, Size: 600}); err != nil {
		t.Fatalf("first push: %v", err)
	}
	err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 10, Size: 600})
	if !errors.Is(err, impl.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull, got %v", err)
	}
	if n := w.BytesBuffered(); n != 600 {
		t.Fatalf("want 600 buffered bytes, got %d", n)
	}
}

func TestPushChunkRejectsInterleaveDepth(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{
		MaxTracks:         4,
		PerTrackBytes:     1 << 20,
		TotalBytes:        4 << 20,
		InterleaveDepthMS: 1000,
		MaxGapMS:          100000,
	})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 0, Size: 10}); err != nil {
		t.Fatalf("push dts 0: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 1500, Size: 10}); !errors.Is(err, impl.ErrInterleaveDepth) {
		t.Fatalf("want ErrInterleaveDepth for 1500, got %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 1000, Size: 10}); err != nil {
		t.Fatalf("push dts 1000: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 2001, Size: 10}); !errors.Is(err, impl.ErrInterleaveDepth) {
		t.Fatalf("want ErrInterleaveDepth for 2001, got %v", err)
	}
	if queued, _ := w.TrackQueued("a"); queued != 2 {
		t.Fatalf("want 2 queued, got %d", queued)
	}
}

func TestPushChunkRejectsGapExceeded(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{
		MaxTracks:         4,
		PerTrackBytes:     1 << 20,
		TotalBytes:        4 << 20,
		InterleaveDepthMS: 100000,
		MaxGapMS:          500,
	})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 0, Size: 10}); err != nil {
		t.Fatalf("push dts 0: %v", err)
	}
	first, ok := w.NextWrite()
	if !ok || first.DTS != 0 {
		t.Fatalf("want first chunk dts 0, got %+v/%v", first, ok)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 600, Size: 10}); !errors.Is(err, impl.ErrGapExceeded) {
		t.Fatalf("want ErrGapExceeded, got %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 500, Size: 10}); err != nil {
		t.Fatalf("push dts 500: %v", err)
	}
	second, ok := w.NextWrite()
	if !ok || second.DTS != 500 {
		t.Fatalf("want second chunk dts 500, got %+v/%v", second, ok)
	}
}

func TestNextWriteOrdersByConvertedDTS(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{
		MaxTracks:         4,
		PerTrackBytes:     1 << 20,
		TotalBytes:        4 << 20,
		InterleaveDepthMS: 5000,
		MaxGapMS:          100000,
	})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.AddTrack("b", 90000); err != nil {
		t.Fatalf("add b: %v", err)
	}
	pushes := []struct {
		track string
		dts   uint64
	}{
		{"a", 3000},
		{"a", 4000},
		{"b", 90000},
		{"b", 135000},
	}
	for _, p := range pushes {
		if err := w.PushChunk(p.track, impl.Chunk{Track: p.track, DTS: p.dts, Size: 100}); err != nil {
			t.Fatalf("push %s@%d: %v", p.track, p.dts, err)
		}
	}
	want := []struct {
		track string
		dts   uint64
	}{
		{"b", 90000},
		{"b", 135000},
		{"a", 3000},
		{"a", 4000},
	}
	for i := 0; i < len(want); i++ {
		got, ok := w.NextWrite()
		if !ok {
			t.Fatalf("write %d: want chunk, got none", i)
		}
		if got.Track != want[i].track || got.DTS != want[i].dts {
			t.Fatalf("write %d: want %s@%d, got %s@%d", i, want[i].track, want[i].dts, got.Track, got.DTS)
		}
	}
	if _, ok := w.NextWrite(); ok {
		t.Fatalf("want empty after draining, got extra chunk")
	}
	if n := w.WrittenCount(); n != 4 {
		t.Fatalf("want 4 written, got %d", n)
	}
}

func TestHeadDTSExactDivision(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("a", 90000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.AddTrack("b", 48000); err != nil {
		t.Fatalf("add b: %v", err)
	}
	if err := w.PushChunk("a", impl.Chunk{Track: "a", DTS: 180000, Size: 10}); err != nil {
		t.Fatalf("push a: %v", err)
	}
	if err := w.PushChunk("b", impl.Chunk{Track: "b", DTS: 72000, Size: 10}); err != nil {
		t.Fatalf("push b: %v", err)
	}
	got, ok := w.HeadDTS("a")
	if !ok || got != 2000 {
		t.Fatalf("want head a 2000, got %d/%v", got, ok)
	}
	got, ok = w.HeadDTS("b")
	if !ok || got != 1500 {
		t.Fatalf("want head b 1500, got %d/%v", got, ok)
	}
	if _, ok := w.HeadDTS("ghost"); ok {
		t.Fatalf("want no head for unknown track")
	}
}

func TestFlushDrainsInGlobalOrder(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.AddTrack("b", 1000); err != nil {
		t.Fatalf("add b: %v", err)
	}
	for _, p := range []struct {
		track string
		dts   uint64
	}{
		{"a", 100},
		{"a", 300},
		{"b", 200},
		{"b", 400},
	} {
		if err := w.PushChunk(p.track, impl.Chunk{Track: p.track, DTS: p.dts, Size: 10}); err != nil {
			t.Fatalf("push %s@%d: %v", p.track, p.dts, err)
		}
	}
	peek, ok := w.Peek()
	if !ok || peek.Track != "a" || peek.DTS != 100 {
		t.Fatalf("want peek a@100, got %+v/%v", peek, ok)
	}
	if again, _ := w.Peek(); again.Track != peek.Track || again.DTS != peek.DTS {
		t.Fatalf("peek must be stable, got %+v then %+v", peek, again)
	}
	if queued, _ := w.TrackQueued("a"); queued != 2 {
		t.Fatalf("peek changed queue, want 2 got %d", queued)
	}
	got := w.Flush()
	if len(got) != 4 {
		t.Fatalf("want 4 chunks from flush, got %d", len(got))
	}
	wantTracks := []string{"a", "b", "a", "b"}
	wantDTS := []uint64{100, 200, 300, 400}
	for i := range got {
		if got[i].Track != wantTracks[i] || got[i].DTS != wantDTS[i] {
			t.Fatalf("flush %d: want %s@%d, got %s@%d", i, wantTracks[i], wantDTS[i], got[i].Track, got[i].DTS)
		}
	}
	if n := w.BytesBuffered(); n != 0 {
		t.Fatalf("want 0 bytes after flush, got %d", n)
	}
	if n := w.WrittenCount(); n != 4 {
		t.Fatalf("want 4 written after flush, got %d", n)
	}
	if _, ok := w.NextWrite(); ok {
		t.Fatalf("want empty queue after flush")
	}
}

func TestSnapshotRestorePreservesOrder(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	if err := w.AddTrack("a", 1000); err != nil {
		t.Fatalf("add a: %v", err)
	}
	if err := w.AddTrack("b", 1000); err != nil {
		t.Fatalf("add b: %v", err)
	}
	for _, p := range []struct {
		track string
		dts   uint64
	}{
		{"a", 100},
		{"a", 200},
		{"b", 150},
	} {
		if err := w.PushChunk(p.track, impl.Chunk{Track: p.track, DTS: p.dts, Size: 10}); err != nil {
			t.Fatalf("push %s@%d: %v", p.track, p.dts, err)
		}
	}
	snap := w.Snapshot()
	if len(snap.Tracks) != 2 {
		t.Fatalf("want 2 tracks in snapshot, got %d", len(snap.Tracks))
	}
	first, ok := w.NextWrite()
	if !ok || first.Track != "a" || first.DTS != 100 {
		t.Fatalf("want first write a@100, got %+v/%v", first, ok)
	}
	if err := w.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if n := w.WrittenCount(); n != 0 {
		t.Fatalf("want 0 written after restore, got %d", n)
	}
	again, ok := w.NextWrite()
	if !ok || again.Track != "a" || again.DTS != 100 {
		t.Fatalf("want replay a@100, got %+v/%v", again, ok)
	}
	if n := w.BytesBuffered(); n != 20 {
		t.Fatalf("want 20 buffered bytes after replay, got %d", n)
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{MaxTracks: 4, PerTrackBytes: 1 << 20, TotalBytes: 4 << 20})
	bad := impl.InterleaveSnapshot{
		Tracks: []impl.TrackState{{
			ID:        "a",
			Timescale: 0,
			Order:     0,
			Chunks:    []impl.Chunk{{Track: "a", DTS: 0, Size: 10}},
			Bytes:     10,
		}},
		TotalBytes: 10,
		DepthMS:    500,
		MaxGapMS:   2000,
	}
	if err := w.Restore(bad); !errors.Is(err, impl.ErrSnapshotCorrupt) {
		t.Fatalf("want ErrSnapshotCorrupt, got %v", err)
	}
	good := impl.InterleaveSnapshot{
		Tracks: []impl.TrackState{{
			ID:        "x",
			Timescale: 1000,
			Order:     0,
			Chunks:    []impl.Chunk{{Track: "x", DTS: 0, Size: 10}},
			Bytes:     10,
		}},
		TotalBytes: 10,
		DepthMS:    500,
		MaxGapMS:   2000,
	}
	if err := w.Restore(good); err != nil {
		t.Fatalf("restore good snapshot: %v", err)
	}
	if n := w.TrackCount(); n != 1 {
		t.Fatalf("want 1 track after restore, got %d", n)
	}
	if n := w.BytesBuffered(); n != 10 {
		t.Fatalf("want 10 buffered bytes, got %d", n)
	}
}

func TestConcurrentPushAcrossTracks(t *testing.T) {
	w := newWriter(t, impl.InterleaveConfig{
		MaxTracks:         8,
		PerTrackBytes:     1 << 20,
		TotalBytes:        8 << 20,
		InterleaveDepthMS: 1 << 20,
		MaxGapMS:          1 << 20,
	})
	tracks := []string{"v0", "v1", "a0", "a1"}
	for _, name := range tracks {
		if err := w.AddTrack(name, 1000); err != nil {
			t.Fatalf("add %s: %v", name, err)
		}
	}
	var wg sync.WaitGroup
	for i, name := range tracks {
		wg.Add(1)
		go func(idx int, track string) {
			defer wg.Done()
			for k := 0; k < 25; k++ {
				c := impl.Chunk{Track: track, DTS: uint64(idx*1000 + k*10), Duration: 10, Size: 100}
				if err := w.PushChunk(track, c); err != nil {
					return
				}
			}
		}(i, name)
	}
	wg.Wait()
	if n := w.BytesBuffered(); n != 10000 {
		t.Fatalf("want 10000 buffered bytes, got %d", n)
	}
	if n := w.TrackCount(); n != 4 {
		t.Fatalf("want 4 tracks, got %d", n)
	}
	if n := w.WrittenCount(); n != 0 {
		t.Fatalf("want 0 written, got %d", n)
	}
}
