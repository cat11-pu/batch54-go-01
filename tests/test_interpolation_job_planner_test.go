package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-c-09"
)

func rat(n, d int64) impl.Rational {
	return impl.Rational{Num: n, Den: d}
}

func newPlanner() *impl.SynthJob {
	return impl.NewSynthJob(impl.PlannerConfig{MaxInFlight: 8, Timeout: rat(1, 24)})
}

func seedTwoFrames(t *testing.T, p *impl.SynthJob) {
	t.Helper()
	if err := p.SubmitSource(impl.SourceFrame{ID: 100, PTS: rat(0, 1)}); err != nil {
		t.Fatalf("submit 100: %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 101, PTS: rat(1, 24)}); err != nil {
		t.Fatalf("submit 101: %v", err)
	}
}

func TestConfigureRejectsInvalidRate(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(0, 1), rat(48, 1)); !errors.Is(err, impl.ErrInvalidRate) {
		t.Fatalf("zero source rate: want ErrInvalidRate, got %v", err)
	}
	if err := p.Configure(rat(24, 1), rat(24, 1)); !errors.Is(err, impl.ErrInvalidRate) {
		t.Fatalf("target not above source: want ErrInvalidRate, got %v", err)
	}
}

func TestConfigureLocksAfterSourceSubmit(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(48, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 1, PTS: rat(0, 1)}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if err := p.Configure(rat(24, 1), rat(96, 1)); !errors.Is(err, impl.ErrConfigLocked) {
		t.Fatalf("want ErrConfigLocked, got %v", err)
	}
}

func TestSubmitSourceRejectsOutOfOrderAndDuplicate(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(48, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 100, PTS: rat(1, 24)}); err != nil {
		t.Fatalf("submit first: %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 101, PTS: rat(0, 1)}); !errors.Is(err, impl.ErrOutOfOrder) {
		t.Fatalf("want ErrOutOfOrder, got %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 102, PTS: rat(1, 24)}); !errors.Is(err, impl.ErrDuplicatePTS) {
		t.Fatalf("want ErrDuplicatePTS, got %v", err)
	}
}

func TestNextSlotProducesDirectSlot(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(48, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	seedTwoFrames(t, p)
	slot, ok := p.NextSlot()
	if !ok {
		t.Fatalf("want slot 0")
	}
	if slot.Index != 0 || slot.Kind != impl.SlotDirect {
		t.Fatalf("want direct slot 0, got %+v", slot)
	}
	if slot.PTS != rat(0, 1) {
		t.Fatalf("want pts 0/1, got %+v", slot.PTS)
	}
	if slot.LeftID != 100 || slot.RightID != 100 || slot.Blend != rat(0, 1) || slot.JobID != 0 {
		t.Fatalf("unexpected direct slot %+v", slot)
	}
}

func TestNextSlotProducesSynthSlot(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(96, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	seedTwoFrames(t, p)
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want direct slot 0")
	}
	slot, ok := p.NextSlot()
	if !ok {
		t.Fatalf("want slot 1")
	}
	if slot.Index != 1 || slot.Kind != impl.SlotSynth {
		t.Fatalf("want synth slot 1, got %+v", slot)
	}
	if slot.PTS != rat(1, 96) {
		t.Fatalf("want pts 1/96, got %+v", slot.PTS)
	}
	if slot.LeftID != 100 || slot.RightID != 101 || slot.Blend != rat(1, 4) {
		t.Fatalf("want blend 1/4 between 100 and 101, got %+v", slot)
	}
	if slot.JobID != 1 {
		t.Fatalf("want job 1, got %d", slot.JobID)
	}
	if got := p.InFlight(); got != 1 {
		t.Fatalf("want 1 in flight, got %d", got)
	}
}

func TestNextSlotWaitsForLookahead(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(48, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 100, PTS: rat(0, 1)}); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("direct slot 0 should be available")
	}
	if _, ok := p.NextSlot(); ok {
		t.Fatalf("slot 1 must wait for the right source frame")
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 101, PTS: rat(1, 24)}); err != nil {
		t.Fatalf("submit right frame: %v", err)
	}
	slot, ok := p.NextSlot()
	if !ok || slot.Index != 1 {
		t.Fatalf("want slot 1 after lookahead, got %+v ok=%v", slot, ok)
	}
}

func TestInFlightLimitBlocksNewSynthSlot(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(96, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	seedTwoFrames(t, p)
	if err := p.SetInFlight(1); err != nil {
		t.Fatalf("set in flight: %v", err)
	}
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want direct slot 0")
	}
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want synth slot 1")
	}
	if _, ok := p.NextSlot(); ok {
		t.Fatalf("in-flight limit must block a new synth slot")
	}
	if err := p.Complete(1, impl.SynthFrame{JobID: 1, SlotIndex: 1}); err != nil {
		t.Fatalf("complete job 1: %v", err)
	}
	slot, ok := p.NextSlot()
	if !ok || slot.Index != 2 {
		t.Fatalf("want slot 2 after freeing capacity, got %+v ok=%v", slot, ok)
	}
}

func TestCompletePublishesSynthSlotOnce(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(48, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	seedTwoFrames(t, p)
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want direct slot 0")
	}
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want synth slot 1")
	}
	if err := p.Complete(1, impl.SynthFrame{JobID: 1, SlotIndex: 1}); err != nil {
		t.Fatalf("complete: %v", err)
	}
	pub, ok := p.Published(1)
	if !ok || pub.Kind != impl.SlotSynth || pub.JobID != 1 {
		t.Fatalf("want published synth slot 1, got %+v ok=%v", pub, ok)
	}
	if got := p.InFlight(); got != 0 {
		t.Fatalf("want 0 in flight, got %d", got)
	}
	if err := p.Complete(1, impl.SynthFrame{JobID: 1, SlotIndex: 1}); !errors.Is(err, impl.ErrUnknownJob) {
		t.Fatalf("second complete: want ErrUnknownJob, got %v", err)
	}
}

func TestCompleteRejectsUnknownJob(t *testing.T) {
	p := newPlanner()
	if err := p.Complete(99, impl.SynthFrame{JobID: 99, SlotIndex: 0}); !errors.Is(err, impl.ErrUnknownJob) {
		t.Fatalf("want ErrUnknownJob, got %v", err)
	}
}

func TestFailFallsBackToNearestSource(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(96, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	seedTwoFrames(t, p)
	for i := 0; i < 4; i++ {
		if _, ok := p.NextSlot(); !ok {
			t.Fatalf("want slot %d", i)
		}
	}
	if err := p.Fail(3, "encoder stall"); err != nil {
		t.Fatalf("fail: %v", err)
	}
	pub, ok := p.Published(3)
	if !ok {
		t.Fatalf("failed slot must still be published")
	}
	if pub.Kind != impl.SlotDirect || pub.LeftID != 101 || pub.RightID != 101 {
		t.Fatalf("want fallback to nearest source 101, got %+v", pub)
	}
	if pub.Blend != rat(0, 1) || pub.JobID != 0 {
		t.Fatalf("fallback slot must be a plain direct slot, got %+v", pub)
	}
	if got := p.InFlight(); got != 2 {
		t.Fatalf("want 2 remaining jobs, got %d", got)
	}
}

func TestSetInFlightRejectsZero(t *testing.T) {
	p := newPlanner()
	if err := p.SetInFlight(0); !errors.Is(err, impl.ErrInvalidInFlight) {
		t.Fatalf("want ErrInvalidInFlight, got %v", err)
	}
}

func TestTickExpiresJobWithFallback(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(96, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := p.SetTimeout(rat(1, 96)); err != nil {
		t.Fatalf("set timeout: %v", err)
	}
	seedTwoFrames(t, p)
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want direct slot 0")
	}
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want synth slot 1")
	}
	if n := p.Tick(rat(3, 96)); n != 1 {
		t.Fatalf("want 1 expired job, got %d", n)
	}
	pub, ok := p.Published(1)
	if !ok || pub.Kind != impl.SlotDirect || pub.LeftID != 100 {
		t.Fatalf("want fallback to left source 100, got %+v ok=%v", pub, ok)
	}
	if got := p.InFlight(); got != 0 {
		t.Fatalf("want 0 in flight after expiry, got %d", got)
	}
}

func TestSlotPTSStaysExactRational(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(30000, 1001), rat(60000, 1001)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 200, PTS: rat(0, 1)}); err != nil {
		t.Fatalf("submit 200: %v", err)
	}
	if err := p.SubmitSource(impl.SourceFrame{ID: 201, PTS: rat(1001, 30000)}); err != nil {
		t.Fatalf("submit 201: %v", err)
	}
	first, ok := p.NextSlot()
	if !ok || first.PTS != rat(0, 1) || first.Kind != impl.SlotDirect {
		t.Fatalf("want direct slot at 0/1, got %+v ok=%v", first, ok)
	}
	second, ok := p.NextSlot()
	if !ok || second.PTS != rat(1001, 60000) || second.Kind != impl.SlotSynth {
		t.Fatalf("want synth slot at 1001/60000, got %+v ok=%v", second, ok)
	}
	third, ok := p.NextSlot()
	if !ok || third.PTS != rat(1001, 30000) || third.Kind != impl.SlotDirect {
		t.Fatalf("want direct slot at 1001/30000, got %+v ok=%v", third, ok)
	}
	if third.LeftID != 201 {
		t.Fatalf("want source 201 on the exact frame slot, got %d", third.LeftID)
	}
}

func TestSetTimeoutRejectsNonPositive(t *testing.T) {
	p := newPlanner()
	if err := p.SetTimeout(rat(-1, 48)); !errors.Is(err, impl.ErrInvalidTimeout) {
		t.Fatalf("negative: want ErrInvalidTimeout, got %v", err)
	}
	if err := p.SetTimeout(rat(0, 1)); !errors.Is(err, impl.ErrInvalidTimeout) {
		t.Fatalf("zero: want ErrInvalidTimeout, got %v", err)
	}
}

func TestSnapshotRestoreKeepsInFlightJob(t *testing.T) {
	p := newPlanner()
	if err := p.Configure(rat(24, 1), rat(48, 1)); err != nil {
		t.Fatalf("configure: %v", err)
	}
	seedTwoFrames(t, p)
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want direct slot 0")
	}
	if _, ok := p.NextSlot(); !ok {
		t.Fatalf("want synth slot 1")
	}
	snap := p.Snapshot()
	restored := newPlanner()
	if err := restored.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := restored.InFlight(); got != 1 {
		t.Fatalf("want 1 in flight after restore, got %d", got)
	}
	if _, ok := restored.Published(0); !ok {
		t.Fatalf("published slot 0 must survive restore")
	}
	if err := restored.Complete(1, impl.SynthFrame{JobID: 1, SlotIndex: 1}); err != nil {
		t.Fatalf("complete restored job: %v", err)
	}
	if pub, ok := restored.Published(1); !ok || pub.Kind != impl.SlotSynth {
		t.Fatalf("want published synth slot 1 after restore, got %+v ok=%v", pub, ok)
	}
}
