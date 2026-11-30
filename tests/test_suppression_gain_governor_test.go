package task

import (
	"errors"
	"math"
	"testing"

	impl "gsb/batch54-go-game-c-02"
)

func almostEqual(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 1e-4
}

func fillFloat(n int, v float32) []float32 {
	out := make([]float32, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func TestNewGovernorDefaults(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if got := g.BandCount(); got != 16 {
		t.Fatalf("band count: got %d want 16", got)
	}
	if got := g.FrameCount(); got != 0 {
		t.Fatalf("frame count: got %d want 0", got)
	}
	gains := g.CurrentGains()
	if len(gains) != 16 {
		t.Fatalf("current gains len: got %d want 16", len(gains))
	}
	for i, v := range gains {
		if !almostEqual(float64(v), -12) {
			t.Fatalf("band %d: got %v want -12", i, v)
		}
	}
}

func TestSetBandCountValidatesRange(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.SetBandCount(7); !errors.Is(err, impl.ErrBandCount) {
		t.Fatalf("want ErrBandCount for 7, got %v", err)
	}
	if err := g.SetBandCount(65); !errors.Is(err, impl.ErrBandCount) {
		t.Fatalf("want ErrBandCount for 65, got %v", err)
	}
	if err := g.SetBandCount(8); err != nil {
		t.Fatalf("set band count 8: %v", err)
	}
	if got := g.BandCount(); got != 8 {
		t.Fatalf("band count after resize: got %d want 8", got)
	}
	if err := g.SetBandCount(64); err != nil {
		t.Fatalf("set band count 64: %v", err)
	}
}

func TestPushGainsRejectsLengthMismatch(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if _, err := g.PushGains(make([]float32, 15), make([]float32, 15)); !errors.Is(err, impl.ErrLengthMismatch) {
		t.Fatalf("want ErrLengthMismatch for 15 bands, got %v", err)
	}
	if _, err := g.PushGains(make([]float32, 16), make([]float32, 17)); !errors.Is(err, impl.ErrLengthMismatch) {
		t.Fatalf("want ErrLengthMismatch for mismatched slices, got %v", err)
	}
}

func TestPushGainsRejectsSpeechProbRange(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	noise := fillFloat(16, -40)
	if _, err := g.PushGains(noise, fillFloat(16, 1.5)); !errors.Is(err, impl.ErrInvalidProb) {
		t.Fatalf("want ErrInvalidProb for 1.5, got %v", err)
	}
	if _, err := g.PushGains(noise, fillFloat(16, -0.01)); !errors.Is(err, impl.ErrInvalidProb) {
		t.Fatalf("want ErrInvalidProb for -0.01, got %v", err)
	}
}

func TestPushGainsReturnsOneGainPerBand(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	gains, err := g.PushGains(fillFloat(16, -40), make([]float32, 16))
	if err != nil {
		t.Fatalf("push gains: %v", err)
	}
	if len(gains) != 16 {
		t.Fatalf("gains len: got %d want 16", len(gains))
	}
	for i, v := range gains {
		if !almostEqual(float64(v), -12) {
			t.Fatalf("band %d gain: got %v want -12", i, v)
		}
	}
}

func TestPushGainsAppliesRateLimit(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.SetMaxStep(3); err != nil {
		t.Fatalf("set max step: %v", err)
	}
	speech := fillFloat(16, 0.9)
	gains, err := g.PushGains(fillFloat(16, -40), speech)
	if err != nil {
		t.Fatalf("first push: %v", err)
	}
	if !almostEqual(float64(gains[0]), -9) {
		t.Fatalf("after one block: got %v want -9", gains[0])
	}
	gains, err = g.PushGains(fillFloat(16, -40), speech)
	if err != nil {
		t.Fatalf("second push: %v", err)
	}
	if !almostEqual(float64(gains[0]), -6) {
		t.Fatalf("after two blocks: got %v want -6", gains[0])
	}
}

func TestPushGainsDecaysAfterSpeechExit(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.SetMaxStep(3); err != nil {
		t.Fatalf("set max step: %v", err)
	}
	if _, err := g.PushGains(fillFloat(16, -40), fillFloat(16, 0.9)); err != nil {
		t.Fatalf("speech block: %v", err)
	}
	gains, err := g.PushGains(fillFloat(16, -40), fillFloat(16, 0.1))
	if err != nil {
		t.Fatalf("silence block: %v", err)
	}
	if !almostEqual(float64(gains[0]), -12) {
		t.Fatalf("after speech exit: got %v want -12", gains[0])
	}
}

func TestSetGainFloorValidatesRange(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.SetGainFloor(-61); !errors.Is(err, impl.ErrInvalidFloor) {
		t.Fatalf("want ErrInvalidFloor for -61, got %v", err)
	}
	if err := g.SetGainFloor(0.5); !errors.Is(err, impl.ErrInvalidFloor) {
		t.Fatalf("want ErrInvalidFloor for 0.5, got %v", err)
	}
	if err := g.SetGainFloor(-20); err != nil {
		t.Fatalf("set floor -20: %v", err)
	}
	gains, err := g.PushGains(fillFloat(16, -40), make([]float32, 16))
	if err != nil {
		t.Fatalf("push with floor: %v", err)
	}
	if !almostEqual(float64(gains[0]), -20) {
		t.Fatalf("band 0 with floor -20: got %v want -20", gains[0])
	}
}

func TestSetPresetSelectsFloor(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.SetPreset(impl.PresetHigh); err != nil {
		t.Fatalf("set preset high: %v", err)
	}
	gains, err := g.PushGains(fillFloat(16, -40), make([]float32, 16))
	if err != nil {
		t.Fatalf("push under high preset: %v", err)
	}
	if !almostEqual(float64(gains[0]), -18) {
		t.Fatalf("high preset floor: got %v want -18", gains[0])
	}
	if err := g.SetPreset(impl.Preset(42)); !errors.Is(err, impl.ErrInvalidPreset) {
		t.Fatalf("want ErrInvalidPreset, got %v", err)
	}
}

func TestSetHysteresisValidatesOrder(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.SetHysteresis(0.6, 0.4); !errors.Is(err, impl.ErrHysteresisOrder) {
		t.Fatalf("want ErrHysteresisOrder, got %v", err)
	}
	if err := g.SetHysteresis(0.2, 0.8); err != nil {
		t.Fatalf("set hysteresis: %v", err)
	}
	gains, err := g.PushGains(fillFloat(16, -40), fillFloat(16, 0.85))
	if err != nil {
		t.Fatalf("push above high bound: %v", err)
	}
	if !almostEqual(float64(gains[0]), -9) {
		t.Fatalf("speech target with step 3: got %v want -9", gains[0])
	}
}

func TestSetMaxStepValidatesRange(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.SetMaxStep(0); !errors.Is(err, impl.ErrInvalidStep) {
		t.Fatalf("want ErrInvalidStep for 0, got %v", err)
	}
	if err := g.SetMaxStep(25); !errors.Is(err, impl.ErrInvalidStep) {
		t.Fatalf("want ErrInvalidStep for 25, got %v", err)
	}
	if err := g.SetMaxStep(6); err != nil {
		t.Fatalf("set max step 6: %v", err)
	}
	gains, err := g.PushGains(fillFloat(16, -40), fillFloat(16, 0.9))
	if err != nil {
		t.Fatalf("push with step 6: %v", err)
	}
	if !almostEqual(float64(gains[0]), -6) {
		t.Fatalf("step 6 from -12: got %v want -6", gains[0])
	}
}

func TestBypassForcesUnityGains(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetHigh})
	if err := g.Bypass(true); err != nil {
		t.Fatalf("enable bypass: %v", err)
	}
	gains, err := g.PushGains(fillFloat(16, -40), make([]float32, 16))
	if err != nil {
		t.Fatalf("push under bypass: %v", err)
	}
	if len(gains) != 16 {
		t.Fatalf("gains len: got %d want 16", len(gains))
	}
	for i, v := range gains {
		if !almostEqual(float64(v), 1) {
			t.Fatalf("band %d under bypass: got %v want 1", i, v)
		}
	}
}

func TestFrameCountAndReset(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	for i := 0; i < 3; i++ {
		if _, err := g.PushGains(fillFloat(16, -40), make([]float32, 16)); err != nil {
			t.Fatalf("push %d: %v", i, err)
		}
	}
	if got := g.FrameCount(); got != 3 {
		t.Fatalf("frame count: got %d want 3", got)
	}
	if err := g.Reset(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if got := g.FrameCount(); got != 0 {
		t.Fatalf("frame count after reset: got %d want 0", got)
	}
	gains := g.CurrentGains()
	if len(gains) != 16 {
		t.Fatalf("gains len after reset: got %d want 16", len(gains))
	}
	if !almostEqual(float64(gains[0]), -12) {
		t.Fatalf("envelope after reset: got %v want -12", gains[0])
	}
}

func TestOnTransientRejectsInvalidEnergy(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.OnTransient(math.NaN()); !errors.Is(err, impl.ErrInvalidEnergy) {
		t.Fatalf("want ErrInvalidEnergy for NaN, got %v", err)
	}
	if err := g.OnTransient(math.Inf(1)); !errors.Is(err, impl.ErrInvalidEnergy) {
		t.Fatalf("want ErrInvalidEnergy for +Inf, got %v", err)
	}
}

func TestRestoreRejectsBadVersion(t *testing.T) {
	g := impl.NewSuppressionBand(impl.GovernorConfig{BandCount: 16, Preset: impl.PresetMid})
	if err := g.Restore(impl.GovernorSnapshot{Version: 9}); !errors.Is(err, impl.ErrSnapshotVersion) {
		t.Fatalf("want ErrSnapshotVersion, got %v", err)
	}
}
