package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-12"
)

func testWindow() *impl.EsnWindow {
	return impl.NewWindow(impl.WindowConfig{
		Size:         64,
		SoftBytes:    1 << 40,
		HardBytes:    1 << 50,
		SoftLifetime: time.Hour,
		HardLifetime: 24 * time.Hour,
	})
}

func TestCheckAcceptsFirstSequence(t *testing.T) {
	w := testWindow()
	seq, err := w.Check(1, time.Unix(1000, 0))
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if seq != 1 || w.Highest() != 1 {
		t.Fatalf("want seq 1 and highest 1, got seq=%d highest=%d", seq, w.Highest())
	}
}

func TestCheckReturnsSameEpochSequence(t *testing.T) {
	w := testWindow()
	now := time.Unix(2000, 0)
	if _, err := w.Check(1, now); err != nil {
		t.Fatalf("first Check: %v", err)
	}
	seq, err := w.Check(4, now)
	if err != nil {
		t.Fatalf("second Check: %v", err)
	}
	if seq != 4 || w.Highest() != 4 {
		t.Fatalf("want seq 4 and highest 4, got seq=%d highest=%d", seq, w.Highest())
	}
}

func TestCheckRejectsDuplicate(t *testing.T) {
	w := testWindow()
	now := time.Unix(3000, 0)
	if _, err := w.Check(3, now); err != nil {
		t.Fatalf("first Check: %v", err)
	}
	if _, err := w.Check(3, now); !errors.Is(err, impl.ErrReplay) {
		t.Fatalf("want ErrReplay, got %v", err)
	}
	if got := w.ReplayCount(); got != 1 {
		t.Fatalf("want replay count 1, got %d", got)
	}
}

func TestCheckRejectsZeroSequence(t *testing.T) {
	w := testWindow()
	if _, err := w.Check(0, time.Unix(4000, 0)); !errors.Is(err, impl.ErrInvalidSeq) {
		t.Fatalf("want ErrInvalidSeq, got %v", err)
	}
}

func TestCheckRejectsTooOldSequence(t *testing.T) {
	w := impl.NewWindow(impl.WindowConfig{
		Size:         4,
		SoftBytes:    1 << 40,
		HardBytes:    1 << 50,
		SoftLifetime: time.Hour,
		HardLifetime: 24 * time.Hour,
	})
	now := time.Unix(5000, 0)
	if _, err := w.Check(1, now); err != nil {
		t.Fatalf("Check 1: %v", err)
	}
	if _, err := w.Check(6, now); err != nil {
		t.Fatalf("Check 6: %v", err)
	}
	if _, err := w.Check(2, now); !errors.Is(err, impl.ErrReplay) {
		t.Fatalf("want ErrReplay for sequence below window, got %v", err)
	}
}

func TestAdvanceMovesHighest(t *testing.T) {
	w := testWindow()
	if err := w.Advance(10); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if got := w.Highest(); got != 10 {
		t.Fatalf("want highest 10, got %d", got)
	}
	seq, err := w.Check(11, time.Unix(6000, 0))
	if err != nil || seq != 11 {
		t.Fatalf("want Check 11 after advance, got seq=%d err=%v", seq, err)
	}
}

func TestAdvanceRejectsStaleSequence(t *testing.T) {
	w := testWindow()
	if err := w.Advance(10); err != nil {
		t.Fatalf("Advance 10: %v", err)
	}
	if err := w.Advance(5); !errors.Is(err, impl.ErrStaleSequence) {
		t.Fatalf("want ErrStaleSequence, got %v", err)
	}
}

func TestSetWindowSizeRejectsTooSmallValues(t *testing.T) {
	w := testWindow()
	if err := w.SetWindowSize(2); !errors.Is(err, impl.ErrInvalidWindowSize) {
		t.Fatalf("want ErrInvalidWindowSize, got %v", err)
	}
	if err := w.SetWindowSize(8); err != nil {
		t.Fatalf("valid window size must be accepted: %v", err)
	}
}

func TestAddBytesAccumulates(t *testing.T) {
	w := testWindow()
	if err := w.AddBytes(100); err != nil {
		t.Fatalf("AddBytes 100: %v", err)
	}
	if err := w.AddBytes(50); err != nil {
		t.Fatalf("AddBytes 50: %v", err)
	}
	life, err := w.Lifetime()
	if err != nil {
		t.Fatalf("Lifetime: %v", err)
	}
	if life.Bytes != 150 {
		t.Fatalf("want 150 bytes, got %d", life.Bytes)
	}
}

func TestAddBytesRejectsNegativeValue(t *testing.T) {
	w := testWindow()
	if err := w.AddBytes(-1); !errors.Is(err, impl.ErrInvalidBytes) {
		t.Fatalf("want ErrInvalidBytes, got %v", err)
	}
}

func TestLifetimeInitialState(t *testing.T) {
	w := testWindow()
	life, err := w.Lifetime()
	if err != nil {
		t.Fatalf("Lifetime: %v", err)
	}
	if life.SAID != "default" || life.Bytes != 0 || life.SoftExpired || life.HardExpired || life.NeedRekey {
		t.Fatalf("unexpected initial lifetime state: %+v", life)
	}
}

func TestResetStartsFreshWindow(t *testing.T) {
	w := testWindow()
	now := time.Unix(7000, 0)
	if _, err := w.Check(5, now); err != nil {
		t.Fatalf("Check 5: %v", err)
	}
	if err := w.Reset("sa2"); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	seq, err := w.Check(1, now)
	if err != nil || seq != 1 {
		t.Fatalf("want fresh Check 1, got seq=%d err=%v", seq, err)
	}
	if got := w.Highest(); got != 1 {
		t.Fatalf("want highest 1 after reset, got %d", got)
	}
	life, err := w.Lifetime()
	if err != nil {
		t.Fatalf("Lifetime: %v", err)
	}
	if life.SAID != "sa2" {
		t.Fatalf("want SAID sa2, got %q", life.SAID)
	}
}

func TestSnapshotRestorePreservesReplayState(t *testing.T) {
	w := testWindow()
	now := time.Unix(8000, 0)
	if _, err := w.Check(1, now); err != nil {
		t.Fatalf("Check 1: %v", err)
	}
	if _, err := w.Check(3, now); err != nil {
		t.Fatalf("Check 3: %v", err)
	}
	state, err := w.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored := testWindow()
	if err := restored.Restore(state); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if got := restored.Highest(); got != 3 {
		t.Fatalf("want restored highest 3, got %d", got)
	}
	if _, err := restored.Check(3, now); !errors.Is(err, impl.ErrReplay) {
		t.Fatalf("restored window must reject duplicate, got %v", err)
	}
	if got := restored.ReplayCount(); got != 1 {
		t.Fatalf("want replay count 1 after restore, got %d", got)
	}
}

func TestRestoreRejectsInvalidState(t *testing.T) {
	w := testWindow()
	bad := impl.WindowState{SAID: "x", Size: 64, Highest: 10}
	if err := w.Restore(bad); !errors.Is(err, impl.ErrInvalidState) {
		t.Fatalf("want ErrInvalidState, got %v", err)
	}
}

func TestReplayCountIncrements(t *testing.T) {
	w := testWindow()
	now := time.Unix(9000, 0)
	if _, err := w.Check(1, now); err != nil {
		t.Fatalf("Check 1: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := w.Check(1, now); !errors.Is(err, impl.ErrReplay) {
			t.Fatalf("replay attempt %d: want ErrReplay, got %v", i, err)
		}
	}
	if got := w.ReplayCount(); got != 2 {
		t.Fatalf("want replay count 2, got %d", got)
	}
}
