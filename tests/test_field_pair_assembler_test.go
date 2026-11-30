package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-c-05"
)

func newAssembler(policy impl.OrphanPolicy) *impl.FieldPair {
	return impl.NewFieldPair(impl.AssemblerConfig{
		Tolerance: time.Millisecond,
		Policy:    policy,
	})
}

func top(pts int64) impl.Field    { return impl.Field{PTS: pts} }
func bottom(pts int64) impl.Field { return impl.Field{PTS: pts, Bottom: true} }

func TestPushFieldRejectsNegativePTS(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(impl.Field{PTS: -1}); !errors.Is(err, impl.ErrInvalidPTS) {
		t.Fatalf("want ErrInvalidPTS, got %v", err)
	}
}

func TestPushFieldRejectsBackwardPTS(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(top(1000)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	if err := a.PushField(bottom(1010)); err != nil {
		t.Fatalf("push bottom: %v", err)
	}
	if err := a.PushField(top(900)); !errors.Is(err, impl.ErrPTSOrder) {
		t.Fatalf("want ErrPTSOrder, got %v", err)
	}
}

func TestSetPairToleranceRange(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.SetPairTolerance(0); !errors.Is(err, impl.ErrToleranceRange) {
		t.Fatalf("zero tolerance: want ErrToleranceRange, got %v", err)
	}
	if err := a.SetPairTolerance(200 * time.Millisecond); !errors.Is(err, impl.ErrToleranceRange) {
		t.Fatalf("200ms tolerance: want ErrToleranceRange, got %v", err)
	}
	if err := a.SetPairTolerance(10 * time.Millisecond); err != nil {
		t.Fatalf("10ms tolerance: %v", err)
	}
}

func TestSetOrphanPolicyRejectsUnknown(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.SetOrphanPolicy(impl.OrphanPolicy(7)); !errors.Is(err, impl.ErrOrphanPolicy) {
		t.Fatalf("want ErrOrphanPolicy, got %v", err)
	}
	if err := a.SetOrphanPolicy(impl.OrphanRepeat); err != nil {
		t.Fatalf("set repeat policy: %v", err)
	}
}

func TestPushFieldPendingCount(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(top(1000)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	if got := a.PendingFields(); got != 1 {
		t.Fatalf("pending fields: got %d want 1", got)
	}
	if _, ok := a.NextFrame(); ok {
		t.Fatalf("next frame: got a frame, want none")
	}
	if got := a.FrameCount(); got != 0 {
		t.Fatalf("frame count: got %d want 0", got)
	}
}

func TestPairTopThenBottom(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(top(1000)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	if err := a.PushField(bottom(1008)); err != nil {
		t.Fatalf("push bottom: %v", err)
	}
	f, ok := a.NextFrame()
	if !ok {
		t.Fatalf("want a frame")
	}
	if f.PTS != 1004 {
		t.Fatalf("frame pts: got %d want 1004", f.PTS)
	}
	if f.Top.PTS != 1000 || f.Bottom.PTS != 1008 {
		t.Fatalf("field pts: got top %d bottom %d", f.Top.PTS, f.Bottom.PTS)
	}
	if f.Synthesized {
		t.Fatalf("frame must not be synthesized")
	}
}

func TestPairBottomThenTop(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(bottom(1000)); err != nil {
		t.Fatalf("push bottom: %v", err)
	}
	if err := a.PushField(top(1010)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	f, ok := a.NextFrame()
	if !ok {
		t.Fatalf("want a frame")
	}
	if f.PTS != 1005 {
		t.Fatalf("frame pts: got %d want 1005", f.PTS)
	}
	if f.Top.PTS != 1010 || f.Bottom.PTS != 1000 {
		t.Fatalf("field pts: got top %d bottom %d", f.Top.PTS, f.Bottom.PTS)
	}
}

func TestPairMidpointTruncates(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(top(1001)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	if err := a.PushField(bottom(1004)); err != nil {
		t.Fatalf("push bottom: %v", err)
	}
	f, ok := a.NextFrame()
	if !ok {
		t.Fatalf("want a frame")
	}
	if f.PTS != 1002 {
		t.Fatalf("frame pts: got %d want 1002", f.PTS)
	}
}

func TestNextFrameFIFO(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	for _, pts := range []int64{1000, 1008, 1100, 1108} {
		f := top(pts)
		if pts%100 != 0 {
			f = bottom(pts)
		}
		if err := a.PushField(f); err != nil {
			t.Fatalf("push %d: %v", pts, err)
		}
	}
	first, ok := a.NextFrame()
	if !ok || first.PTS != 1004 {
		t.Fatalf("first frame: got %d ok=%v want 1004", first.PTS, ok)
	}
	second, ok := a.NextFrame()
	if !ok || second.PTS != 1104 {
		t.Fatalf("second frame: got %d ok=%v want 1104", second.PTS, ok)
	}
}

func TestFarApartFieldsStayPending(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(top(1000)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	if err := a.PushField(bottom(9000)); err != nil {
		t.Fatalf("push far bottom: %v", err)
	}
	if got := a.PendingFields(); got != 1 {
		t.Fatalf("pending fields: got %d want 1", got)
	}
	if _, ok := a.NextFrame(); ok {
		t.Fatalf("next frame: got a frame, want none")
	}
}

func TestFlushRepeatEmitsSynthesizedFrame(t *testing.T) {
	a := newAssembler(impl.OrphanRepeat)
	if err := a.PushField(top(1000)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	a.Flush()
	if got := a.PendingFields(); got != 0 {
		t.Fatalf("pending after flush: got %d want 0", got)
	}
	f, ok := a.NextFrame()
	if !ok {
		t.Fatalf("want a synthesized frame")
	}
	if !f.Synthesized {
		t.Fatalf("frame must be synthesized")
	}
	if f.PTS != 1000 {
		t.Fatalf("frame pts: got %d want 1000", f.PTS)
	}
}

func TestFlushAfterCompletePairIsNoop(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(top(1000)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	if err := a.PushField(bottom(1008)); err != nil {
		t.Fatalf("push bottom: %v", err)
	}
	if _, ok := a.NextFrame(); !ok {
		t.Fatalf("want a frame")
	}
	if dropped := a.Flush(); dropped != 0 {
		t.Fatalf("flush dropped: got %d want 0", dropped)
	}
	if got := a.PendingFields(); got != 0 {
		t.Fatalf("pending after flush: got %d want 0", got)
	}
	if got := a.FrameCount(); got != 1 {
		t.Fatalf("frame count: got %d want 1", got)
	}
}

func TestSnapshotRestorePendingField(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.PushField(top(1000)); err != nil {
		t.Fatalf("push top: %v", err)
	}
	snap := a.Snapshot()
	if err := a.PushField(bottom(1008)); err != nil {
		t.Fatalf("push bottom: %v", err)
	}
	if _, ok := a.NextFrame(); !ok {
		t.Fatalf("want a frame before restore")
	}
	if err := a.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := a.PendingFields(); got != 1 {
		t.Fatalf("pending after restore: got %d want 1", got)
	}
	if _, ok := a.NextFrame(); ok {
		t.Fatalf("next frame after restore: got a frame, want none")
	}
}

func TestFrameCountTracksOutputs(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	for _, pair := range [][2]int64{{1000, 1008}, {1100, 1108}} {
		if err := a.PushField(top(pair[0])); err != nil {
			t.Fatalf("push top %d: %v", pair[0], err)
		}
		if err := a.PushField(bottom(pair[1])); err != nil {
			t.Fatalf("push bottom %d: %v", pair[1], err)
		}
	}
	if got := a.FrameCount(); got != 2 {
		t.Fatalf("frame count: got %d want 2", got)
	}
	if got := a.LastFramePTS(); got != 0 {
		t.Fatalf("last pts before pop: got %d want 0", got)
	}
	if _, ok := a.NextFrame(); !ok {
		t.Fatalf("want first frame")
	}
	second, ok := a.NextFrame()
	if !ok {
		t.Fatalf("want second frame")
	}
	if got := a.LastFramePTS(); got != second.PTS {
		t.Fatalf("last pts: got %d want %d", got, second.PTS)
	}
}

func TestRestoreRejectsBadVersion(t *testing.T) {
	a := newAssembler(impl.OrphanDrop)
	if err := a.Restore(impl.AssemblerSnapshot{Version: 3}); !errors.Is(err, impl.ErrSnapshotVersion) {
		t.Fatalf("want ErrSnapshotVersion, got %v", err)
	}
}
