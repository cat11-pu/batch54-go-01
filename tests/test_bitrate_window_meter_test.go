package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-c-11"
)

var base = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

func newMeter(capacity int) *impl.RateWindow {
	return impl.NewRateWindow(impl.MeterConfig{CapacityPerTrack: capacity})
}

func addSample(t *testing.T, m *impl.RateWindow, track string, offset time.Duration, bytes int64) {
	t.Helper()
	s := impl.Sample{Track: track, At: base.Add(offset), Bytes: bytes, Duration: 10 * time.Millisecond}
	if err := m.AddSample(s); err != nil {
		t.Fatalf("add %s at %v: %v", track, offset, err)
	}
}

func TestAddSampleRejectsZeroDuration(t *testing.T) {
	m := newMeter(8)
	s := impl.Sample{Track: "v", At: base, Bytes: 100, Duration: 0}
	if err := m.AddSample(s); !errors.Is(err, impl.ErrZeroDuration) {
		t.Fatalf("want ErrZeroDuration, got %v", err)
	}
}

func TestAddSampleRejectsNegativeBytes(t *testing.T) {
	m := newMeter(8)
	s := impl.Sample{Track: "v", At: base, Bytes: -1, Duration: 10 * time.Millisecond}
	if err := m.AddSample(s); !errors.Is(err, impl.ErrInvalidSample) {
		t.Fatalf("want ErrInvalidSample, got %v", err)
	}
}

func TestAddSampleRejectsEmptyTrack(t *testing.T) {
	m := newMeter(8)
	s := impl.Sample{Track: "", At: base, Bytes: 100, Duration: 10 * time.Millisecond}
	if err := m.AddSample(s); !errors.Is(err, impl.ErrInvalidSample) {
		t.Fatalf("want ErrInvalidSample, got %v", err)
	}
}

func TestWindowUnknownTrack(t *testing.T) {
	m := newMeter(8)
	addSample(t, m, "v", 0, 1000)
	rate, ok := m.Window("ghost", 10*time.Second)
	if ok {
		t.Fatalf("unknown track must not report a window")
	}
	if rate != (impl.Rate{}) {
		t.Fatalf("want zero rate, got %+v", rate)
	}
}

func TestWindowRejectsUnsupportedSpan(t *testing.T) {
	m := newMeter(8)
	addSample(t, m, "v", 0, 1000)
	if _, ok := m.Window("v", 5*time.Second); ok {
		t.Fatalf("5s span is not one of the supported windows")
	}
}

func TestWindowSumsSamplesInRange(t *testing.T) {
	m := newMeter(8)
	addSample(t, m, "v", -9*time.Second, 1000)
	addSample(t, m, "v", -5*time.Second, 2000)
	addSample(t, m, "v", 0, 3000)
	rate, ok := m.Window("v", 10*time.Second)
	if !ok {
		t.Fatalf("want window")
	}
	if rate.Bytes != 6000 || rate.Samples != 3 || rate.Bps != 4800 {
		t.Fatalf("want 6000 bytes / 3 samples / 4800 bps, got %+v", rate)
	}
}

func TestWindowExcludesExpiredSamples(t *testing.T) {
	m := newMeter(8)
	addSample(t, m, "v", -11*time.Second, 500)
	addSample(t, m, "v", -1*time.Second, 1000)
	rate, ok := m.Window("v", 10*time.Second)
	if !ok {
		t.Fatalf("want window")
	}
	if rate.Bytes != 1000 || rate.Samples != 1 || rate.Bps != 800 {
		t.Fatalf("want only the fresh sample, got %+v", rate)
	}
}

func TestWindowUsesLatestTimestampAsNow(t *testing.T) {
	m := newMeter(8)
	addSample(t, m, "a", 0, 1000)
	addSample(t, m, "b", 2*time.Second, 2000)
	rate, ok := m.Window("a", 1*time.Second)
	if !ok {
		t.Fatalf("track a has samples, window must be reported")
	}
	if rate.Bytes != 0 || rate.Samples != 0 {
		t.Fatalf("track a has no sample in the latest second, got %+v", rate)
	}
}

func TestWindowRespectsCapacity(t *testing.T) {
	m := newMeter(2)
	addSample(t, m, "v", -2*time.Second, 100)
	addSample(t, m, "v", -1*time.Second, 200)
	addSample(t, m, "v", 0, 300)
	rate, ok := m.Window("v", 60*time.Second)
	if !ok {
		t.Fatalf("want window")
	}
	if rate.Bytes != 500 || rate.Samples != 2 {
		t.Fatalf("ring must keep the two newest samples, got %+v", rate)
	}
}

func TestAggregateSumsAcrossTracks(t *testing.T) {
	m := newMeter(8)
	addSample(t, m, "a", -100*time.Millisecond, 1000)
	addSample(t, m, "b", 0, 2000)
	rate := m.Aggregate()
	if rate.Bytes != 3000 || rate.Samples != 2 || rate.Bps != 24000 {
		t.Fatalf("want 3000 bytes / 2 samples / 24000 bps, got %+v", rate)
	}
}

func TestSetTargetRejectsNegative(t *testing.T) {
	m := newMeter(8)
	if err := m.SetTarget("v", -1); !errors.Is(err, impl.ErrInvalidTarget) {
		t.Fatalf("want ErrInvalidTarget, got %v", err)
	}
}

func TestCheckTripsOnHighDeviation(t *testing.T) {
	m := newMeter(8)
	if err := m.SetTarget("v", 8000); err != nil {
		t.Fatalf("set target: %v", err)
	}
	if err := m.SetAlarmBand(0.2, 0.5); err != nil {
		t.Fatalf("set band: %v", err)
	}
	addSample(t, m, "v", 0, 3000)
	alarm, ok := m.Check("v", 1*time.Second)
	if !ok {
		t.Fatalf("target track must be checkable")
	}
	if alarm.Bps != 24000 || alarm.Ratio != 2 || !alarm.Active {
		t.Fatalf("want 24000 bps ratio 2 active, got %+v", alarm)
	}
}

func TestCheckClearsWithinLowBand(t *testing.T) {
	m := newMeter(8)
	if err := m.SetTarget("v", 8000); err != nil {
		t.Fatalf("set target: %v", err)
	}
	if err := m.SetAlarmBand(0.2, 0.5); err != nil {
		t.Fatalf("set band: %v", err)
	}
	addSample(t, m, "v", 0, 3000)
	if alarm, _ := m.Check("v", 1*time.Second); !alarm.Active {
		t.Fatalf("want alarm to trip first")
	}
	addSample(t, m, "v", 1500*time.Millisecond, 1000)
	alarm, ok := m.Check("v", 1*time.Second)
	if !ok {
		t.Fatalf("want check")
	}
	if alarm.Bps != 8000 || alarm.Ratio != 0 || alarm.Active {
		t.Fatalf("want 8000 bps ratio 0 cleared, got %+v", alarm)
	}
}

func TestResetClearsTrack(t *testing.T) {
	m := newMeter(8)
	addSample(t, m, "v", 0, 1000)
	if err := m.SetTarget("v", 8000); err != nil {
		t.Fatalf("set target: %v", err)
	}
	if err := m.Reset("v"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, ok := m.Window("v", 1*time.Second); ok {
		t.Fatalf("reset track must not report a window")
	}
}

func TestSnapshotRestoreKeepsAlarmState(t *testing.T) {
	m := newMeter(8)
	if err := m.SetTarget("v", 8000); err != nil {
		t.Fatalf("set target: %v", err)
	}
	if err := m.SetAlarmBand(0.2, 0.5); err != nil {
		t.Fatalf("set band: %v", err)
	}
	addSample(t, m, "v", 0, 3000)
	if alarm, _ := m.Check("v", 1*time.Second); !alarm.Active {
		t.Fatalf("want alarm to trip first")
	}
	addSample(t, m, "v", 1500*time.Millisecond, 1250)
	if alarm, _ := m.Check("v", 1*time.Second); !alarm.Active || alarm.Ratio != 0.25 {
		t.Fatalf("want sticky alarm at ratio 0.25, got %+v", alarm)
	}
	snap := m.Snapshot()
	fresh := newMeter(8)
	if err := fresh.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	rate, ok := fresh.Window("v", 1*time.Second)
	if !ok || rate.Bytes != 1250 {
		t.Fatalf("want restored window with 1250 bytes, got %+v ok=%v", rate, ok)
	}
	alarm, ok := fresh.Check("v", 1*time.Second)
	if !ok {
		t.Fatalf("restored track must stay checkable")
	}
	if !alarm.Active || alarm.Ratio != 0.25 {
		t.Fatalf("want sticky alarm preserved at ratio 0.25, got %+v", alarm)
	}
}
