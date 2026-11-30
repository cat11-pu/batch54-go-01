package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-c-06"
)

func resolverWithProfiles(t *testing.T) *impl.ColorMatrix {
	t.Helper()
	m := impl.NewColorMatrix()
	for _, p := range []impl.Primaries{impl.PrimariesBT709, impl.PrimariesBT601, impl.PrimariesBT2020} {
		if err := m.RegisterProfile(impl.ColorProfile{Primaries: p, Transfer: impl.TransferSDR}); err != nil {
			t.Fatalf("register %v: %v", p, err)
		}
	}
	return m
}

func meta709(r impl.Range) impl.FrameMeta {
	return impl.FrameMeta{Primaries: impl.PrimariesBT709, Transfer: impl.TransferSDR, Range: r}
}

func meta601(r impl.Range) impl.FrameMeta {
	return impl.FrameMeta{Primaries: impl.PrimariesBT601, Transfer: impl.TransferSDR, Range: r}
}

func meta2020(r impl.Range) impl.FrameMeta {
	return impl.FrameMeta{Primaries: impl.PrimariesBT2020, Transfer: impl.TransferSDR, Range: r}
}

func TestRegisterProfileRejectsInvalidMeta(t *testing.T) {
	m := impl.NewColorMatrix()
	if err := m.RegisterProfile(impl.ColorProfile{Primaries: impl.Primaries(0), Transfer: impl.TransferSDR}); !errors.Is(err, impl.ErrInvalidProfile) {
		t.Fatalf("primaries 0: want ErrInvalidProfile, got %v", err)
	}
	if err := m.RegisterProfile(impl.ColorProfile{Primaries: impl.PrimariesBT709, Transfer: impl.Transfer(9)}); !errors.Is(err, impl.ErrInvalidProfile) {
		t.Fatalf("transfer 9: want ErrInvalidProfile, got %v", err)
	}
	if err := m.RegisterProfile(impl.ColorProfile{Primaries: impl.PrimariesBT709, Transfer: impl.TransferSDR}); err != nil {
		t.Fatalf("register bt709: %v", err)
	}
	if err := m.RegisterProfile(impl.ColorProfile{Primaries: impl.PrimariesBT709, Transfer: impl.TransferSDR}); !errors.Is(err, impl.ErrDuplicateProfile) {
		t.Fatalf("duplicate profile: want ErrDuplicateProfile, got %v", err)
	}
}

func TestSetCacheCapacityRange(t *testing.T) {
	m := impl.NewColorMatrix()
	if err := m.SetCacheCapacity(0); !errors.Is(err, impl.ErrCacheCapacity) {
		t.Fatalf("capacity 0: want ErrCacheCapacity, got %v", err)
	}
	if err := m.SetCacheCapacity(65); !errors.Is(err, impl.ErrCacheCapacity) {
		t.Fatalf("capacity 65: want ErrCacheCapacity, got %v", err)
	}
	if err := m.SetCacheCapacity(4); err != nil {
		t.Fatalf("capacity 4: %v", err)
	}
}

func TestBeginFrameRejectsNonIncreasing(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(5); err != nil {
		t.Fatalf("begin frame 5: %v", err)
	}
	if err := m.BeginFrame(5); !errors.Is(err, impl.ErrFrameOrder) {
		t.Fatalf("repeat frame 5: want ErrFrameOrder, got %v", err)
	}
	if err := m.BeginFrame(4); !errors.Is(err, impl.ErrFrameOrder) {
		t.Fatalf("frame 4: want ErrFrameOrder, got %v", err)
	}
	if err := m.BeginFrame(6); err != nil {
		t.Fatalf("frame 6: %v", err)
	}
	if got := m.CurrentFrame(); got != 6 {
		t.Fatalf("current frame: got %d want 6", got)
	}
}

func TestResolveUnregisteredProfile(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	unknown := impl.FrameMeta{Primaries: impl.Primaries(77), Transfer: impl.TransferSDR, Range: impl.RangeLimited}
	if _, _, err := m.Resolve(unknown); !errors.Is(err, impl.ErrUnregistered) {
		t.Fatalf("want ErrUnregistered, got %v", err)
	}
}

func TestConvertBlockRequiresFrame(t *testing.T) {
	m := resolverWithProfiles(t)
	y := []uint8{16}
	u := []uint8{128}
	v := []uint8{128}
	dst := make([]uint8, 3)
	if err := m.ConvertBlock(y, u, v, dst); !errors.Is(err, impl.ErrNoFrame) {
		t.Fatalf("want ErrNoFrame, got %v", err)
	}
}

func TestConvertBlockRejectsShape(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	if _, _, err := m.Resolve(meta709(impl.RangeLimited)); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	y := []uint8{16, 16}
	u := []uint8{128}
	v := []uint8{128, 128}
	if err := m.ConvertBlock(y, u, v, make([]uint8, 6)); !errors.Is(err, impl.ErrBlockShape) {
		t.Fatalf("short chroma: want ErrBlockShape, got %v", err)
	}
	u = []uint8{128, 128}
	if err := m.ConvertBlock(y, u, v, make([]uint8, 5)); !errors.Is(err, impl.ErrBlockShape) {
		t.Fatalf("short dst: want ErrBlockShape, got %v", err)
	}
}

func TestFullRangeNeutralBlock(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	_, rng, err := m.Resolve(meta709(impl.RangeFull))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if rng != impl.RangeFull {
		t.Fatalf("effective range: got %v want full", rng)
	}
	dst := make([]uint8, 3)
	if err := m.ConvertBlock([]uint8{100}, []uint8{128}, []uint8{128}, dst); err != nil {
		t.Fatalf("convert: %v", err)
	}
	if dst[0] != 100 || dst[1] != 100 || dst[2] != 100 {
		t.Fatalf("full range neutral: got %v want [100 100 100]", dst)
	}
}

func TestLimitedRangeBlackLevel(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	_, rng, err := m.Resolve(meta709(impl.RangeLimited))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if rng != impl.RangeLimited {
		t.Fatalf("effective range: got %v want limited", rng)
	}
	dst := make([]uint8, 3)
	if err := m.ConvertBlock([]uint8{16}, []uint8{128}, []uint8{128}, dst); err != nil {
		t.Fatalf("convert: %v", err)
	}
	if dst[0] != 0 || dst[1] != 0 || dst[2] != 0 {
		t.Fatalf("limited black: got %v want [0 0 0]", dst)
	}
}

func TestLimitedRangeWhiteLevel(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	if _, _, err := m.Resolve(meta709(impl.RangeLimited)); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	dst := make([]uint8, 3)
	if err := m.ConvertBlock([]uint8{235}, []uint8{128}, []uint8{128}, dst); err != nil {
		t.Fatalf("convert: %v", err)
	}
	if dst[0] != 255 || dst[1] != 255 || dst[2] != 255 {
		t.Fatalf("limited white: got %v want [255 255 255]", dst)
	}
}

func TestChromaClipsAtWhite(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	if _, _, err := m.Resolve(meta709(impl.RangeFull)); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	dst := make([]uint8, 3)
	if err := m.ConvertBlock([]uint8{128}, []uint8{128}, []uint8{255}, dst); err != nil {
		t.Fatalf("convert: %v", err)
	}
	if dst[0] != 255 {
		t.Fatalf("clipped red: got %d want 255", dst[0])
	}
	if dst[2] != 128 {
		t.Fatalf("blue channel: got %d want 128", dst[2])
	}
}

func TestStatsCountsHitAndMiss(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	if _, _, err := m.Resolve(meta709(impl.RangeLimited)); err != nil {
		t.Fatalf("first resolve: %v", err)
	}
	if _, _, err := m.Resolve(meta709(impl.RangeLimited)); err != nil {
		t.Fatalf("second resolve: %v", err)
	}
	st := m.Stats()
	if st.Misses != 1 {
		t.Fatalf("misses: got %d want 1", st.Misses)
	}
	if st.Hits != 1 {
		t.Fatalf("hits: got %d want 1", st.Hits)
	}
	if st.Cached != 1 {
		t.Fatalf("cached: got %d want 1", st.Cached)
	}
}

func TestCacheEviction(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.SetCacheCapacity(2); err != nil {
		t.Fatalf("set capacity: %v", err)
	}
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	for _, meta := range []impl.FrameMeta{meta709(impl.RangeLimited), meta601(impl.RangeLimited), meta2020(impl.RangeLimited)} {
		if _, _, err := m.Resolve(meta); err != nil {
			t.Fatalf("resolve %v: %v", meta.Primaries, err)
		}
	}
	st := m.Stats()
	if st.Cached != 2 {
		t.Fatalf("cached: got %d want 2", st.Cached)
	}
	if st.Evictions != 1 {
		t.Fatalf("evictions: got %d want 1", st.Evictions)
	}
	if st.Misses != 3 {
		t.Fatalf("misses: got %d want 3", st.Misses)
	}
}

func TestFallbackCountsWhenRegistered(t *testing.T) {
	m := impl.NewColorMatrix()
	if err := m.RegisterProfile(impl.ColorProfile{Primaries: impl.PrimariesBT709, Transfer: impl.TransferSDR, Fallback: true}); err != nil {
		t.Fatalf("register fallback: %v", err)
	}
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	unknown := impl.FrameMeta{Primaries: impl.Primaries(99), Transfer: impl.TransferSDR, Range: impl.RangeLimited}
	if _, _, err := m.Resolve(unknown); err != nil {
		t.Fatalf("fallback resolve: %v", err)
	}
	if got := m.Stats().Fallbacks; got != 1 {
		t.Fatalf("fallbacks: got %d want 1", got)
	}
}

func TestSnapshotRestoreCacheSize(t *testing.T) {
	m := resolverWithProfiles(t)
	if err := m.BeginFrame(1); err != nil {
		t.Fatalf("begin frame: %v", err)
	}
	if _, _, err := m.Resolve(meta709(impl.RangeLimited)); err != nil {
		t.Fatalf("resolve 709: %v", err)
	}
	if _, _, err := m.Resolve(meta601(impl.RangeLimited)); err != nil {
		t.Fatalf("resolve 601: %v", err)
	}
	if got := m.CachedProfiles(); got != 2 {
		t.Fatalf("cached before snapshot: got %d want 2", got)
	}
	snap := m.Snapshot()
	if _, _, err := m.Resolve(meta2020(impl.RangeLimited)); err != nil {
		t.Fatalf("resolve 2020: %v", err)
	}
	if got := m.CachedProfiles(); got != 3 {
		t.Fatalf("cached after third resolve: got %d want 3", got)
	}
	if err := m.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := m.CachedProfiles(); got != 2 {
		t.Fatalf("cached after restore: got %d want 2", got)
	}
}

func TestRestoreRejectsBadVersion(t *testing.T) {
	m := impl.NewColorMatrix()
	if err := m.Restore(impl.ResolverSnapshot{Version: 5}); !errors.Is(err, impl.ErrSnapshotVersion) {
		t.Fatalf("want ErrSnapshotVersion, got %v", err)
	}
}
