package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-c-10"
)

func newLadder(maxConceal int) *impl.UnderrunCompensationLadder {
	return impl.NewUnderrunCompensationLadder(impl.LadderConfig{
		Ladder:         []impl.ConcealKind{impl.ConcealSilence, impl.ConcealRepeatLast, impl.ConcealFadeOut},
		RecoveryBlocks: 2,
		MaxConceal:     maxConceal,
	})
}

func TestBeginBlockRejectsNonPositiveNeed(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(0, 0); !errors.Is(err, impl.ErrInvalidBlock) {
		t.Fatalf("want ErrInvalidBlock, got %v", err)
	}
}

func TestBeginBlockRejectsNegativeFill(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(-1, 100); !errors.Is(err, impl.ErrInvalidBlock) {
		t.Fatalf("want ErrInvalidBlock, got %v", err)
	}
}

func TestBeginBlockRejectsNestedBlock(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(100, 100); err != nil {
		t.Fatalf("first begin: %v", err)
	}
	if err := l.BeginBlock(100, 100); !errors.Is(err, impl.ErrBlockOpen) {
		t.Fatalf("want ErrBlockOpen, got %v", err)
	}
}

func TestEndBlockWithoutBegin(t *testing.T) {
	l := newLadder(512)
	if err := l.EndBlock(true); !errors.Is(err, impl.ErrNoBlock) {
		t.Fatalf("want ErrNoBlock, got %v", err)
	}
}

func TestPlanRejectsZeroShortfall(t *testing.T) {
	l := newLadder(512)
	if _, err := l.Plan(0); !errors.Is(err, impl.ErrInvalidShortfall) {
		t.Fatalf("want ErrInvalidShortfall, got %v", err)
	}
}

func TestPlanUsesFirstLadderKind(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(90, 100); err != nil {
		t.Fatalf("begin: %v", err)
	}
	plan, err := l.Plan(10)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.Kind != impl.ConcealSilence || plan.Samples != 10 || plan.Clipped {
		t.Fatalf("want silence/10/unclipped, got %+v", plan)
	}
}

func TestPlanUsesSecondKindOnSecondUnderrun(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(90, 100); err != nil {
		t.Fatalf("begin 1: %v", err)
	}
	if err := l.EndBlock(true); err != nil {
		t.Fatalf("end 1: %v", err)
	}
	if err := l.BeginBlock(80, 100); err != nil {
		t.Fatalf("begin 2: %v", err)
	}
	if got := l.Consecutive(); got != 2 {
		t.Fatalf("want 2 consecutive underruns, got %d", got)
	}
	plan, err := l.Plan(20)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.Kind != impl.ConcealRepeatLast || plan.Samples != 20 {
		t.Fatalf("want repeat-last/20, got %+v", plan)
	}
}

func TestPlanClampsToMaxConceal(t *testing.T) {
	l := newLadder(256)
	if err := l.BeginBlock(0, 1000); err != nil {
		t.Fatalf("begin: %v", err)
	}
	plan, err := l.Plan(1000)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.Samples != 256 || !plan.Clipped {
		t.Fatalf("want clamped to 256, got %+v", plan)
	}
}

func TestSetLadderRejectsEmpty(t *testing.T) {
	l := newLadder(512)
	if err := l.SetLadder(nil); !errors.Is(err, impl.ErrInvalidLadder) {
		t.Fatalf("want ErrInvalidLadder, got %v", err)
	}
}

func TestSetLadderRejectsUnknownKind(t *testing.T) {
	l := newLadder(512)
	bad := []impl.ConcealKind{impl.ConcealSilence, impl.ConcealKind(7)}
	if err := l.SetLadder(bad); !errors.Is(err, impl.ErrInvalidLadder) {
		t.Fatalf("want ErrInvalidLadder, got %v", err)
	}
}

func TestSetRecoveryBlocksRejectsNegative(t *testing.T) {
	l := newLadder(512)
	if err := l.SetRecoveryBlocks(-1); !errors.Is(err, impl.ErrInvalidRecovery) {
		t.Fatalf("want ErrInvalidRecovery, got %v", err)
	}
}

func TestSpansRecordsSingleBlock(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(40, 100); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.EndBlock(true); err != nil {
		t.Fatalf("end: %v", err)
	}
	spans := l.Spans()
	if len(spans) != 1 {
		t.Fatalf("want 1 span, got %d", len(spans))
	}
	want := impl.UnderrunSpan{StartBlock: 1, EndBlock: 1, Samples: 60}
	if spans[0] != want {
		t.Fatalf("want %+v, got %+v", want, spans[0])
	}
}

func TestResetStreamClearsSpans(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(40, 100); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.EndBlock(true); err != nil {
		t.Fatalf("end: %v", err)
	}
	if err := l.ResetStream(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if spans := l.Spans(); len(spans) != 0 {
		t.Fatalf("want 0 spans after reset, got %d", len(spans))
	}
	if got := l.Consecutive(); got != 0 {
		t.Fatalf("want 0 consecutive after reset, got %d", got)
	}
	if l.Degraded() {
		t.Fatalf("reset must clear degraded state")
	}
}

func TestRecoveryNeedsConfiguredHealthyBlocks(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(50, 100); err != nil {
		t.Fatalf("begin underrun: %v", err)
	}
	if err := l.EndBlock(true); err != nil {
		t.Fatalf("end underrun: %v", err)
	}
	if !l.Degraded() || l.Consecutive() != 1 {
		t.Fatalf("want degraded with 1 underrun")
	}
	if err := l.BeginBlock(100, 100); err != nil {
		t.Fatalf("begin healthy 1: %v", err)
	}
	if err := l.EndBlock(true); err != nil {
		t.Fatalf("end healthy 1: %v", err)
	}
	if got := l.Consecutive(); got != 1 {
		t.Fatalf("one healthy block must not clear the state, got %d", got)
	}
	if !l.Degraded() {
		t.Fatalf("still degraded after one healthy block")
	}
	if err := l.BeginBlock(100, 100); err != nil {
		t.Fatalf("begin healthy 2: %v", err)
	}
	if err := l.EndBlock(true); err != nil {
		t.Fatalf("end healthy 2: %v", err)
	}
	if got := l.Consecutive(); got != 0 {
		t.Fatalf("want 0 consecutive after recovery, got %d", got)
	}
	if l.Degraded() {
		t.Fatalf("recovery must clear degraded state")
	}
}

func TestSnapshotRestoreKeepsSpanAndConsecutive(t *testing.T) {
	l := newLadder(512)
	if err := l.BeginBlock(40, 100); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := l.EndBlock(true); err != nil {
		t.Fatalf("end: %v", err)
	}
	snap := l.Snapshot()
	fresh := impl.NewUnderrunCompensationLadder(impl.LadderConfig{})
	if err := fresh.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	spans := fresh.Spans()
	if len(spans) != 1 || spans[0].Samples != 60 {
		t.Fatalf("want restored span with 60 samples, got %+v", spans)
	}
	if got := fresh.Consecutive(); got != 1 {
		t.Fatalf("want 1 consecutive after restore, got %d", got)
	}
	if !fresh.Degraded() {
		t.Fatalf("want degraded after restore")
	}
}
