package task

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	impl "gsb/batch54-go-game-c-15"
)

func newIndex(t *testing.T, cfg impl.IndexConfig) *impl.PeakPosting {
	t.Helper()
	p := impl.NewFingerprintIndex(cfg)
	if p == nil {
		t.Fatalf("NewFingerprintIndex returned nil")
	}
	return p
}

func pair(hash uint32, offset int32) impl.PeakPair {
	return impl.PeakPair{Hash: hash, Offset: offset}
}

func peakSet(anchor int32, pairs ...impl.PeakPair) impl.PeakSet {
	return impl.PeakSet{AnchorTime: anchor, Pairs: pairs}
}

func TestAddRejectsInvalidMedia(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	if err := p.Add("", peakSet(0, pair(1, 0))); !errors.Is(err, impl.ErrInvalidMedia) {
		t.Fatalf("empty media: want ErrInvalidMedia, got %v", err)
	}
	if err := p.Add("m1", impl.PeakSet{AnchorTime: 0}); !errors.Is(err, impl.ErrEmptyFingerprint) {
		t.Fatalf("empty fingerprint: want ErrEmptyFingerprint, got %v", err)
	}
	big := make([]impl.PeakPair, impl.MaxPairs+1)
	for i := range big {
		big[i] = impl.PeakPair{Hash: uint32(i), Offset: 0}
	}
	if err := p.Add("m1", impl.PeakSet{AnchorTime: 0, Pairs: big}); !errors.Is(err, impl.ErrFingerprintTooBig) {
		t.Fatalf("oversized fingerprint: want ErrFingerprintTooBig, got %v", err)
	}
	if err := p.Add("m1", peakSet(100, pair(1, 0), pair(2, 10))); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if n := p.MediaCount(); n != 1 {
		t.Fatalf("want 1 media, got %d", n)
	}
}

func TestAddRejectsDuplicateMedia(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	if err := p.Add("m1", peakSet(100, pair(1, 0), pair(2, 10), pair(3, 20))); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if err := p.Add("m1", peakSet(100, pair(9, 0))); !errors.Is(err, impl.ErrMediaExists) {
		t.Fatalf("want ErrMediaExists, got %v", err)
	}
	if n := p.PostingCount(); n != 3 {
		t.Fatalf("want 3 postings, got %d", n)
	}
}

func TestAddIndexesAllPostings(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	fp := peakSet(100, pair(0xA, 0), pair(0xB, 10), pair(0xC, 20), pair(0xD, 30), pair(0xE, 40))
	if err := p.Add("m1", fp); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if n := p.PostingCount(); n != 5 {
		t.Fatalf("want 5 postings, got %d", n)
	}
	if n := p.MediaCount(); n != 1 {
		t.Fatalf("want 1 media, got %d", n)
	}
	if !p.HasMedia("m1") {
		t.Fatalf("want m1 indexed")
	}
	if p.HasMedia("m2") {
		t.Fatalf("want m2 absent")
	}
}

func TestQueryExactMatchReturnsFullConfidence(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	fp := peakSet(100, pair(0x11, 0), pair(0x22, 10), pair(0x33, 20))
	if err := p.Add("m1", fp); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	cands, err := p.Query(fp, 10)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(cands) != 1 {
		t.Fatalf("want 1 candidate, got %d", len(cands))
	}
	if cands[0].MediaID != "m1" {
		t.Fatalf("want m1, got %s", cands[0].MediaID)
	}
	if cands[0].Votes != 3 {
		t.Fatalf("want 3 votes, got %d", cands[0].Votes)
	}
	if cands[0].OffsetMS != 0 {
		t.Fatalf("want offset 0, got %d", cands[0].OffsetMS)
	}
	if cands[0].Confidence != 1.0 {
		t.Fatalf("want confidence 1.0, got %v", cands[0].Confidence)
	}
}

func TestQueryReportsTimeShift(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	fp := peakSet(100, pair(0x41, 0), pair(0x42, 10), pair(0x43, 20))
	if err := p.Add("m1", fp); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	shifted, err := p.Query(peakSet(70, pair(0x41, 0), pair(0x42, 10), pair(0x43, 20)), 10)
	if err != nil {
		t.Fatalf("query shifted: %v", err)
	}
	if len(shifted) != 1 || shifted[0].OffsetMS != 30 || shifted[0].Votes != 3 {
		t.Fatalf("want 1 candidate offset 30 votes 3, got %+v", shifted)
	}
	rounded, err := p.Query(peakSet(65, pair(0x41, 0), pair(0x42, 10), pair(0x43, 20)), 10)
	if err != nil {
		t.Fatalf("query rounded: %v", err)
	}
	if len(rounded) != 1 || rounded[0].OffsetMS != 30 {
		t.Fatalf("want bucket start 30 for shift 35, got %+v", rounded)
	}
}

func TestQueryRespectsMinVotes(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 3})
	if err := p.Add("m1", peakSet(100, pair(0x51, 0), pair(0x52, 10), pair(0x53, 20), pair(0x54, 30))); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	weak, err := p.Query(peakSet(100, pair(0x51, 0), pair(0x52, 10), pair(0xFF, 0)), 10)
	if err != nil {
		t.Fatalf("query weak: %v", err)
	}
	if len(weak) != 0 {
		t.Fatalf("want 2 votes filtered out, got %+v", weak)
	}
	strong, err := p.Query(peakSet(100, pair(0x51, 0), pair(0x52, 10), pair(0x53, 20)), 10)
	if err != nil {
		t.Fatalf("query strong: %v", err)
	}
	if len(strong) != 1 || strong[0].Votes != 3 {
		t.Fatalf("want 1 candidate with 3 votes, got %+v", strong)
	}
}

func TestQuerySortsByVotesThenMediaID(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	if err := p.Add("m1", peakSet(100, pair(0x61, 0), pair(0x62, 10), pair(0x63, 20))); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if err := p.Add("m2", peakSet(100, pair(0x61, 0))); err != nil {
		t.Fatalf("add m2: %v", err)
	}
	if err := p.Add("m3", peakSet(100, pair(0x61, 0))); err != nil {
		t.Fatalf("add m3: %v", err)
	}
	cands, err := p.Query(peakSet(100, pair(0x61, 0), pair(0x62, 10), pair(0x63, 20)), 10)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(cands) != 3 {
		t.Fatalf("want 3 candidates, got %d", len(cands))
	}
	wantOrder := []string{"m1", "m2", "m3"}
	for i, id := range wantOrder {
		if cands[i].MediaID != id {
			t.Fatalf("candidate %d: want %s, got %s", i, id, cands[i].MediaID)
		}
	}
	if cands[0].Votes != 3 || cands[1].Votes != 1 || cands[2].Votes != 1 {
		t.Fatalf("unexpected votes: %+v", cands)
	}
}

func TestQueryHonorsTopK(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	for _, id := range []string{"m1", "m2", "m3"} {
		if err := p.Add(id, peakSet(100, pair(0x71, 0))); err != nil {
			t.Fatalf("add %s: %v", id, err)
		}
	}
	q := peakSet(100, pair(0x71, 0))
	cands, err := p.Query(q, 2)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(cands) != 2 {
		t.Fatalf("want 2 candidates, got %d", len(cands))
	}
	if _, err := p.Query(q, 0); !errors.Is(err, impl.ErrInvalidTopK) {
		t.Fatalf("want ErrInvalidTopK, got %v", err)
	}
}

func TestQueryRejectsBadInput(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	if _, err := p.Query(impl.PeakSet{AnchorTime: 0}, 5); !errors.Is(err, impl.ErrEmptyFingerprint) {
		t.Fatalf("empty query: want ErrEmptyFingerprint, got %v", err)
	}
	if _, err := p.Query(peakSet(0, pair(1, 0)), -1); !errors.Is(err, impl.ErrInvalidTopK) {
		t.Fatalf("negative top-k: want ErrInvalidTopK, got %v", err)
	}
	if n := p.MediaCount(); n != 0 {
		t.Fatalf("want empty index, got %d media", n)
	}
}

func TestRemoveDropsMedia(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	fp := peakSet(100, pair(0x81, 0), pair(0x82, 10), pair(0x83, 20))
	if err := p.Add("m1", fp); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if n := p.Remove("m1"); n != 3 {
		t.Fatalf("want 3 removed postings, got %d", n)
	}
	if p.HasMedia("m1") {
		t.Fatalf("want m1 gone")
	}
	if n := p.PostingCount(); n != 0 {
		t.Fatalf("want 0 postings, got %d", n)
	}
	cands, err := p.Query(fp, 5)
	if err != nil {
		t.Fatalf("query after remove: %v", err)
	}
	if len(cands) != 0 {
		t.Fatalf("want no candidates, got %+v", cands)
	}
	if n := p.Remove("m1"); n != 0 {
		t.Fatalf("want 0 for missing media, got %d", n)
	}
}

func TestIndexCapEvictsOldestMedia(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 10, MinVotes: 1})
	if err := p.Add("m1", peakSet(100, pair(1, 0), pair(2, 10), pair(3, 20), pair(4, 30), pair(5, 40), pair(6, 50))); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if err := p.Add("m2", peakSet(200, pair(11, 0), pair(12, 10), pair(13, 20), pair(14, 30), pair(15, 40), pair(16, 50))); err != nil {
		t.Fatalf("add m2: %v", err)
	}
	if p.HasMedia("m1") {
		t.Fatalf("want oldest media evicted")
	}
	if !p.HasMedia("m2") {
		t.Fatalf("want newest media kept")
	}
	if n := p.PostingCount(); n != 6 {
		t.Fatalf("want 6 postings, got %d", n)
	}
	small := newIndex(t, impl.IndexConfig{IndexCap: 4, MinVotes: 1})
	if err := small.Add("m3", peakSet(0, pair(21, 0), pair(22, 1), pair(23, 2), pair(24, 3), pair(25, 4))); !errors.Is(err, impl.ErrIndexFull) {
		t.Fatalf("want ErrIndexFull, got %v", err)
	}
	if n := small.PostingCount(); n != 0 {
		t.Fatalf("want nothing stored on failure, got %d", n)
	}
}

func TestTuningValidation(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	if err := p.SetIndexCap(0); !errors.Is(err, impl.ErrInvalidCap) {
		t.Fatalf("want ErrInvalidCap, got %v", err)
	}
	if err := p.SetMinVotes(0); !errors.Is(err, impl.ErrInvalidVotes) {
		t.Fatalf("want ErrInvalidVotes, got %v", err)
	}
	if err := p.SetDecayAfter(0); !errors.Is(err, impl.ErrInvalidDecay) {
		t.Fatalf("want ErrInvalidDecay, got %v", err)
	}
	if err := p.SetIndexCap(1024); err != nil {
		t.Fatalf("set cap: %v", err)
	}
	if err := p.SetMinVotes(4); err != nil {
		t.Fatalf("set min votes: %v", err)
	}
	snap := p.Snapshot()
	if snap.Cap != 1024 || snap.MinVotes != 4 {
		t.Fatalf("want cap 1024 votes 4 in snapshot, got %d/%d", snap.Cap, snap.MinVotes)
	}
}

func TestDecayRemovesStaleMedia(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1, DecayAfter: time.Hour})
	if err := p.Add("m1", peakSet(100, pair(0x91, 0), pair(0x92, 10), pair(0x93, 20))); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if n := p.Decay(time.Now().Add(2 * time.Hour)); n != 1 {
		t.Fatalf("want 1 decayed media, got %d", n)
	}
	if p.HasMedia("m1") {
		t.Fatalf("want m1 decayed")
	}
	if n := p.PostingCount(); n != 0 {
		t.Fatalf("want 0 postings after decay, got %d", n)
	}
	if n := p.Decay(time.Now()); n != 0 {
		t.Fatalf("want 0 decayed on empty index, got %d", n)
	}
}

func TestSnapshotRestoreKeepsIndex(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 256, MinVotes: 1})
	fp := peakSet(100, pair(0xA1, 0), pair(0xA2, 10), pair(0xA3, 20))
	if err := p.Add("m1", fp); err != nil {
		t.Fatalf("add m1: %v", err)
	}
	if err := p.Add("m2", peakSet(200, pair(0xB1, 0), pair(0xB2, 10))); err != nil {
		t.Fatalf("add m2: %v", err)
	}
	snap := p.Snapshot()
	if len(snap.Media) != 2 {
		t.Fatalf("want 2 media in snapshot, got %d", len(snap.Media))
	}
	if n := p.Remove("m1"); n != 3 {
		t.Fatalf("want 3 removed, got %d", n)
	}
	if err := p.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if n := p.MediaCount(); n != 2 {
		t.Fatalf("want 2 media after restore, got %d", n)
	}
	if n := p.PostingCount(); n != 5 {
		t.Fatalf("want 5 postings after restore, got %d", n)
	}
	cands, err := p.Query(fp, 5)
	if err != nil {
		t.Fatalf("query after restore: %v", err)
	}
	if len(cands) != 1 || cands[0].MediaID != "m1" {
		t.Fatalf("want m1 candidate after restore, got %+v", cands)
	}
}

func TestConcurrentAddAndQuery(t *testing.T) {
	p := newIndex(t, impl.IndexConfig{IndexCap: 1024, MinVotes: 1})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(base uint32) {
			defer wg.Done()
			id := string(rune('a' + int(base/10)))
			fp := peakSet(50, pair(base, 0), pair(base+1, 10))
			_ = p.Add(id, fp)
		}(uint32(i * 10))
	}
	wg.Wait()
	if n := p.MediaCount(); n != 8 {
		t.Fatalf("want 8 media, got %d", n)
	}
	if n := p.PostingCount(); n != 16 {
		t.Fatalf("want 16 postings, got %d", n)
	}
	var hits int32
	var wg2 sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg2.Add(1)
		go func(base uint32) {
			defer wg2.Done()
			cands, err := p.Query(peakSet(50, pair(base, 0), pair(base+1, 10)), 3)
			if err != nil {
				return
			}
			if len(cands) > 0 {
				atomic.AddInt32(&hits, 1)
			}
		}(uint32(i * 10))
	}
	wg2.Wait()
	if hits != 8 {
		t.Fatalf("want 8 concurrent hits, got %d", hits)
	}
}
