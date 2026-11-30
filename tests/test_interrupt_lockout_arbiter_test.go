package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-05"
)

var lockoutBase = time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)

func newLockout(now func() time.Time) *impl.CastLockout {
	return impl.NewCastLockout(impl.LockoutConfig{
		HardLockout: 4 * time.Second,
		SoftShorten: 1500 * time.Millisecond,
		Now:         now,
	})
}

func fixedNow() func() time.Time {
	return func() time.Time { return lockoutBase }
}

func TestBeginDuplicateCastRejected(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); !errors.Is(err, impl.ErrCastExists) {
		t.Fatalf("want ErrCastExists, got %v", err)
	}
}

func TestBeginRejectsPastEnd(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(-time.Second)); !errors.Is(err, impl.ErrInvalidCast) {
		t.Fatalf("want ErrInvalidCast, got %v", err)
	}
}

func TestInterruptUnknownCast(t *testing.T) {
	l := newLockout(fixedNow())
	if _, err := l.Interrupt("missing", "src", impl.KindHard); !errors.Is(err, impl.ErrCastNotFound) {
		t.Fatalf("want ErrCastNotFound, got %v", err)
	}
}

func TestHardInterruptAppliesAndLocks(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	res, err := l.Interrupt("c1", "src1", impl.KindHard)
	if err != nil {
		t.Fatalf("interrupt: %v", err)
	}
	if !res.Applied || res.Lockout != 4*time.Second {
		t.Fatalf("unexpected result: %+v", res)
	}
	locked, until := l.Locked("boss", "fire")
	if !locked || !until.Equal(lockoutBase.Add(4*time.Second)) {
		t.Fatalf("want locked until %v, got %v %v", lockoutBase.Add(4*time.Second), locked, until)
	}
}

func TestHardInterruptOnEndedCast(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.Cancel("c1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := l.Interrupt("c1", "src1", impl.KindHard); !errors.Is(err, impl.ErrCastEnded) {
		t.Fatalf("want ErrCastEnded, got %v", err)
	}
}

func TestSoftInterruptInterruptsNormalCast(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	res, err := l.Interrupt("c1", "src2", impl.KindSoft)
	if err != nil {
		t.Fatalf("interrupt: %v", err)
	}
	if !res.Applied {
		t.Fatalf("want applied, got %+v", res)
	}
	rec, ok := l.Record("c1")
	if !ok || !rec.Interrupted || rec.SourceID != "src2" {
		t.Fatalf("unexpected record: %+v ok=%v", rec, ok)
	}
	left, err := l.Remaining("c1", lockoutBase)
	if err != nil || left != 0 {
		t.Fatalf("want remaining 0, got %v err=%v", left, err)
	}
}

func TestImmuneWindowRightOpen(t *testing.T) {
	l := newLockout(fixedNow())
	until := lockoutBase.Add(3 * time.Second)
	if err := l.Immune("boss", "fire", until); err != nil {
		t.Fatalf("immune: %v", err)
	}
	inside, err := l.IsImmune("boss", "fire", lockoutBase.Add(time.Second))
	if err != nil || !inside {
		t.Fatalf("want immune inside, got %v err=%v", inside, err)
	}
	atEdge, err := l.IsImmune("boss", "fire", until)
	if err != nil || atEdge {
		t.Fatalf("want not immune at edge, got %v err=%v", atEdge, err)
	}
}

func TestImmuneRejectsPastDeadline(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Immune("boss", "fire", lockoutBase.Add(-time.Second)); !errors.Is(err, impl.ErrInvalidWindow) {
		t.Fatalf("want ErrInvalidWindow, got %v", err)
	}
}

func TestLockedExpiresOnTick(t *testing.T) {
	now := lockoutBase
	l := newLockout(func() time.Time { return now })
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := l.Interrupt("c1", "src1", impl.KindHard); err != nil {
		t.Fatalf("interrupt: %v", err)
	}
	now = lockoutBase.Add(3 * time.Second)
	if locked, _ := l.Locked("boss", "fire"); !locked {
		t.Fatal("want still locked before expiry")
	}
	now = lockoutBase.Add(4 * time.Second)
	l.Tick(now)
	if locked, until := l.Locked("boss", "fire"); locked || !until.IsZero() {
		t.Fatalf("want unlocked zero time, got %v %v", locked, until)
	}
}

func TestTickReturnsLockoutExpiry(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := l.Interrupt("c1", "src1", impl.KindHard); err != nil {
		t.Fatalf("interrupt: %v", err)
	}
	expired := l.Tick(lockoutBase.Add(4 * time.Second))
	if len(expired) != 1 {
		t.Fatalf("want 1 expiry, got %d", len(expired))
	}
	if expired[0].Kind != "lockout" || expired[0].TargetID != "boss" || expired[0].School != "fire" {
		t.Fatalf("unexpected expiry: %+v", expired[0])
	}
}

func TestTickReturnsImmuneExpiry(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Immune("boss", "frost", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("immune: %v", err)
	}
	expired := l.Tick(lockoutBase.Add(3 * time.Second))
	if len(expired) != 1 || expired[0].Kind != "immune" {
		t.Fatalf("unexpected expiries: %+v", expired)
	}
}

func TestRecordReflectsCastState(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	rec, ok := l.Record("c1")
	if !ok {
		t.Fatal("want record present")
	}
	if rec.CastID != "c1" || rec.CasterID != "boss" || rec.School != "fire" || rec.Interrupted || rec.Ended {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestRemainingReportsWindow(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(2500*time.Millisecond)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	left, err := l.Remaining("c1", lockoutBase.Add(time.Second))
	if err != nil || left != 1500*time.Millisecond {
		t.Fatalf("want 1500ms, got %v err=%v", left, err)
	}
}

func TestActiveListsOpenCastsSorted(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c2", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin c2: %v", err)
	}
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin c1: %v", err)
	}
	active := l.Active(lockoutBase.Add(time.Second))
	if len(active) != 2 || active[0] != "c1" || active[1] != "c2" {
		t.Fatalf("unexpected active list: %v", active)
	}
	if err := l.Cancel("c1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	active = l.Active(lockoutBase.Add(time.Second))
	if len(active) != 1 || active[0] != "c2" {
		t.Fatalf("unexpected active list after cancel: %v", active)
	}
}

func TestInterruptRejectsUnknownKind(t *testing.T) {
	l := newLockout(fixedNow())
	if err := l.Begin("c1", "boss", "fire", lockoutBase.Add(3*time.Second)); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := l.Interrupt("c1", "src1", impl.InterruptKind("arcane")); !errors.Is(err, impl.ErrInvalidKind) {
		t.Fatalf("want ErrInvalidKind, got %v", err)
	}
}
