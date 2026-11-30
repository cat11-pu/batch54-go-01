package task

import (
	"errors"
	"math"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-c-01"
)

func shiftConfig() impl.ShiftConfig {
	return impl.ShiftConfig{WindowSize: 1024, SearchRadius: 128, MaxPending: 4096}
}

func configuredFrame(t *testing.T) *impl.ShiftFrame {
	t.Helper()
	s := impl.NewShiftFrame()
	if err := s.Configure(shiftConfig()); err != nil {
		t.Fatalf("configure: %v", err)
	}
	return s
}

func TestNewUnconfiguredRejectsIO(t *testing.T) {
	s := impl.NewShiftFrame()
	if err := s.Write([]int16{1, 2, 3}); !errors.Is(err, impl.ErrNotConfigured) {
		t.Fatalf("write before configure err = %v, want ErrNotConfigured", err)
	}
	if _, err := s.Read(make([]int16, 8)); !errors.Is(err, impl.ErrNotConfigured) {
		t.Fatalf("read before configure err = %v, want ErrNotConfigured", err)
	}
	if got := s.PendingSamples(); got != 0 {
		t.Fatalf("pending before configure = %d, want 0", got)
	}
}

func TestConfigureValidConfig(t *testing.T) {
	s := impl.NewShiftFrame()
	if err := s.Configure(shiftConfig()); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if got := s.WindowSize(); got != 1024 {
		t.Fatalf("window size = %d, want 1024", got)
	}
	if got := s.PendingSamples(); got != 0 {
		t.Fatalf("pending after configure = %d, want 0", got)
	}
}

func TestConfigureRejectsNonPowerOfTwoWindow(t *testing.T) {
	s := impl.NewShiftFrame()
	cfg := shiftConfig()
	cfg.WindowSize = 1000
	if err := s.Configure(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("window 1000 err = %v, want ErrInvalidConfig", err)
	}
}

func TestConfigureRejectsWindowOutOfRange(t *testing.T) {
	s := impl.NewShiftFrame()
	cfg := shiftConfig()
	cfg.WindowSize = 32
	if err := s.Configure(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("window 32 err = %v, want ErrInvalidConfig", err)
	}
	cfg.WindowSize = 8192
	if err := s.Configure(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("window 8192 err = %v, want ErrInvalidConfig", err)
	}
}

func TestConfigureRejectsSearchRadius(t *testing.T) {
	s := impl.NewShiftFrame()
	cfg := shiftConfig()
	cfg.SearchRadius = 0
	if err := s.Configure(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("radius 0 err = %v, want ErrInvalidConfig", err)
	}
	cfg.SearchRadius = 257
	if err := s.Configure(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("radius 257 err = %v, want ErrInvalidConfig", err)
	}
	cfg.SearchRadius = 256
	if err := s.Configure(cfg); err != nil {
		t.Fatalf("radius 256 err = %v, want nil", err)
	}
}

func TestConfigureRejectsPendingCap(t *testing.T) {
	s := impl.NewShiftFrame()
	cfg := shiftConfig()
	cfg.MaxPending = 0
	if err := s.Configure(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("max pending 0 err = %v, want ErrInvalidConfig", err)
	}
	cfg.MaxPending = -5
	if err := s.Configure(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("max pending -5 err = %v, want ErrInvalidConfig", err)
	}
}

func TestWriteAccumulatesPending(t *testing.T) {
	s := configuredFrame(t)
	if err := s.Write(make([]int16, 300)); err != nil {
		t.Fatalf("write 300: %v", err)
	}
	if got := s.PendingSamples(); got != 300 {
		t.Fatalf("pending after 300 = %d, want 300", got)
	}
	if err := s.Write(make([]int16, 200)); err != nil {
		t.Fatalf("write 200: %v", err)
	}
	if got := s.PendingSamples(); got != 500 {
		t.Fatalf("pending after 500 = %d, want 500", got)
	}
}

func TestWriteRejectsOverCapacity(t *testing.T) {
	s := configuredFrame(t)
	if err := s.Write(make([]int16, 400)); err != nil {
		t.Fatalf("write 400: %v", err)
	}
	if err := s.Write(make([]int16, 4000)); !errors.Is(err, impl.ErrBufferFull) {
		t.Fatalf("over capacity err = %v, want ErrBufferFull", err)
	}
	if got := s.PendingSamples(); got != 400 {
		t.Fatalf("pending after rejected write = %d, want 400", got)
	}
}

func TestReadEmptyOutputReturnsZero(t *testing.T) {
	s := configuredFrame(t)
	n, err := s.Read(make([]int16, 64))
	if err != nil {
		t.Fatalf("read empty: %v", err)
	}
	if n != 0 {
		t.Fatalf("read empty returned %d, want 0", n)
	}
	n, err = s.Read(nil)
	if err != nil || n != 0 {
		t.Fatalf("read nil dst = (%d,%v), want (0,nil)", n, err)
	}
}

func TestReadProducesSamplesAfterWindow(t *testing.T) {
	s := configuredFrame(t)
	if err := s.Write(make([]int16, 2048)); err != nil {
		t.Fatalf("write 2048: %v", err)
	}
	dst := make([]int16, 1024)
	n, err := s.Read(dst)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if n <= 0 || n > len(dst) {
		t.Fatalf("read returned %d, want within (0,%d]", n, len(dst))
	}
	if got := s.PendingSamples(); got >= 2048 {
		t.Fatalf("pending after read = %d, want less than 2048", got)
	}
}

func TestSetRatioValidatesRange(t *testing.T) {
	s := configuredFrame(t)
	if err := s.SetRatio(13); !errors.Is(err, impl.ErrRatioOutOfRange) {
		t.Fatalf("ratio 13 err = %v, want ErrRatioOutOfRange", err)
	}
	if err := s.SetRatio(-12.5); !errors.Is(err, impl.ErrRatioOutOfRange) {
		t.Fatalf("ratio -12.5 err = %v, want ErrRatioOutOfRange", err)
	}
	if err := s.SetRatio(math.NaN()); !errors.Is(err, impl.ErrRatioOutOfRange) {
		t.Fatalf("ratio NaN err = %v, want ErrRatioOutOfRange", err)
	}
	if err := s.SetRatio(12); err != nil {
		t.Fatalf("ratio 12 err = %v, want nil", err)
	}
	if err := s.SetRatio(-12); err != nil {
		t.Fatalf("ratio -12 err = %v, want nil", err)
	}
}

func TestPitchFactorFromSemitones(t *testing.T) {
	if got := impl.PitchFactor(12); math.Abs(got-2) > 1e-12 {
		t.Fatalf("pitch factor(12) = %v, want 2", got)
	}
	if got := impl.PitchFactor(-12); math.Abs(got-0.5) > 1e-12 {
		t.Fatalf("pitch factor(-12) = %v, want 0.5", got)
	}
	if got := impl.PitchFactor(0); math.Abs(got-1) > 1e-12 {
		t.Fatalf("pitch factor(0) = %v, want 1", got)
	}
}

func TestRatioAppliesWhenIdle(t *testing.T) {
	s := configuredFrame(t)
	if got := s.Ratio(); got != 0 {
		t.Fatalf("initial ratio = %v, want 0", got)
	}
	if err := s.SetRatio(5); err != nil {
		t.Fatalf("set ratio 5: %v", err)
	}
	if got := s.Ratio(); got != 5 {
		t.Fatalf("ratio after set = %v, want 5", got)
	}
}

func TestSnapshotRestorePending(t *testing.T) {
	s := configuredFrame(t)
	if err := s.Write(make([]int16, 300)); err != nil {
		t.Fatalf("write 300: %v", err)
	}
	snap := s.Snapshot()
	if snap.Pending != 300 || snap.WindowSize != 1024 || snap.Ratio != 0 {
		t.Fatalf("snapshot = %+v, want pending 300 window 1024 ratio 0", snap)
	}
	if err := s.Write(make([]int16, 200)); err != nil {
		t.Fatalf("write 200: %v", err)
	}
	if err := s.SetRatio(3); err != nil {
		t.Fatalf("set ratio 3: %v", err)
	}
	if err := s.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := s.PendingSamples(); got != 300 {
		t.Fatalf("pending after restore = %d, want 300", got)
	}
	if got := s.Ratio(); got != 0 {
		t.Fatalf("ratio after restore = %v, want 0", got)
	}
	bad := snap
	bad.Ratio = 99
	if err := s.Restore(bad); !errors.Is(err, impl.ErrInvalidSnapshot) {
		t.Fatalf("restore(bad ratio) err = %v, want ErrInvalidSnapshot", err)
	}
	bad = snap
	bad.Pending = -1
	if err := s.Restore(bad); !errors.Is(err, impl.ErrInvalidSnapshot) {
		t.Fatalf("restore(negative pending) err = %v, want ErrInvalidSnapshot", err)
	}
}

func TestConcurrentWriteAccumulates(t *testing.T) {
	s := configuredFrame(t)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			errs[slot] = s.Write(make([]int16, 64))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("write %d failed: %v", i, err)
		}
	}
	if got := s.PendingSamples(); got != 512 {
		t.Fatalf("pending after concurrent writes = %d, want 512", got)
	}
}
