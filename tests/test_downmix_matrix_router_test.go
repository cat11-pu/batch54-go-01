package task

import (
	"errors"
	"math"
	"testing"

	impl "gsb/batch54-go-game-c-04"
)

func near(got, want float64) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d < 1e-3
}

func constRow(v float32, n int) []float32 {
	row := make([]float32, n)
	for i := range row {
		row[i] = v
	}
	return row
}

func outputRows(n, size int) [][]float32 {
	rows := make([][]float32, n)
	for i := range rows {
		rows[i] = make([]float32, size)
	}
	return rows
}

func TestConfigureLayoutValidation(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L", "X"}}, impl.Layout{Channels: []string{"L", "R"}}); !errors.Is(err, impl.ErrUnknownChannel) {
		t.Fatalf("unknown input channel: want ErrUnknownChannel, got %v", err)
	}
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L", "L"}}, impl.Layout{Channels: []string{"L"}}); !errors.Is(err, impl.ErrDuplicateChannel) {
		t.Fatalf("duplicate channel: want ErrDuplicateChannel, got %v", err)
	}
	nine := []string{"L", "R", "C", "LFE", "Ls", "Rs", "Lb", "Rb", "L"}
	if err := m.ConfigureLayout(impl.Layout{Channels: nine}, impl.Layout{Channels: []string{"L", "R"}}); !errors.Is(err, impl.ErrChannelCount) {
		t.Fatalf("nine inputs: want ErrChannelCount, got %v", err)
	}
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L"}}, impl.Layout{Channels: nil}); !errors.Is(err, impl.ErrChannelCount) {
		t.Fatalf("empty output layout: want ErrChannelCount, got %v", err)
	}
}

func TestSetCoefficientRejectsUnknownChannel(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L"}}, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := m.SetCoefficient("C", "L", 0.5); !errors.Is(err, impl.ErrUnknownChannel) {
		t.Fatalf("want ErrUnknownChannel, got %v", err)
	}
}

func TestSetCoefficientRange(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L"}}, impl.Layout{Channels: []string{"L"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := m.SetCoefficient("L", "L", 4.5); !errors.Is(err, impl.ErrCoefficientRange) {
		t.Fatalf("coefficient 4.5: want ErrCoefficientRange, got %v", err)
	}
	if err := m.SetCoefficient("L", "L", -4.5); !errors.Is(err, impl.ErrCoefficientRange) {
		t.Fatalf("coefficient -4.5: want ErrCoefficientRange, got %v", err)
	}
}

func TestProcessBlockBeforeConfigure(t *testing.T) {
	m := impl.NewDownmixMatrix()
	in := [][]float32{constRow(1, 4)}
	out := outputRows(1, 4)
	if err := m.ProcessBlock(in, out); !errors.Is(err, impl.ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
}

func TestProcessBlockRejectsShape(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L", "R"}}, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	three := [][]float32{constRow(0, 4), constRow(0, 4), constRow(0, 4)}
	if err := m.ProcessBlock(three, outputRows(2, 4)); !errors.Is(err, impl.ErrBlockShape) {
		t.Fatalf("three input rows: want ErrBlockShape, got %v", err)
	}
	uneven := [][]float32{constRow(0, 4), constRow(0, 5)}
	if err := m.ProcessBlock(uneven, outputRows(2, 4)); !errors.Is(err, impl.ErrBlockShape) {
		t.Fatalf("uneven rows: want ErrBlockShape, got %v", err)
	}
}

func TestProcessBlockRejectsEmptyRows(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L"}}, impl.Layout{Channels: []string{"L"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	in := [][]float32{{}}
	out := [][]float32{{}}
	if err := m.ProcessBlock(in, out); !errors.Is(err, impl.ErrBlockShape) {
		t.Fatalf("empty rows: want ErrBlockShape, got %v", err)
	}
}

func TestDefaultStereoPassThrough(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L", "R"}}, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	in := [][]float32{constRow(0.5, 4), constRow(-0.25, 4)}
	out := outputRows(2, 4)
	if err := m.ProcessBlock(in, out); err != nil {
		t.Fatalf("process: %v", err)
	}
	for i := 0; i < 4; i++ {
		if !near(float64(out[0][i]), 0.5) {
			t.Fatalf("left %d: got %v want 0.5", i, out[0][i])
		}
		if !near(float64(out[1][i]), -0.25) {
			t.Fatalf("right %d: got %v want -0.25", i, out[1][i])
		}
	}
}

func TestDefaultFiveZeroToStereo(t *testing.T) {
	m := impl.NewDownmixMatrix()
	in := impl.Layout{Channels: []string{"L", "R", "C", "Ls", "Rs"}}
	if err := m.ConfigureLayout(in, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	src := [][]float32{constRow(0, 4), constRow(0, 4), constRow(1, 4), constRow(0, 4), constRow(0, 4)}
	out := outputRows(2, 4)
	if err := m.ProcessBlock(src, out); err != nil {
		t.Fatalf("process: %v", err)
	}
	for i := 0; i < 4; i++ {
		if !near(float64(out[0][i]), 0.7071) {
			t.Fatalf("left %d: got %v want 0.7071", i, out[0][i])
		}
		if !near(float64(out[1][i]), 0.7071) {
			t.Fatalf("right %d: got %v want 0.7071", i, out[1][i])
		}
	}
}

func TestCoefficientOverrideApplies(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L"}}, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := m.SetCoefficient("L", "R", 0.5); err != nil {
		t.Fatalf("set coefficient: %v", err)
	}
	src := [][]float32{constRow(0.8, 3)}
	out := outputRows(2, 3)
	if err := m.ProcessBlock(src, out); err != nil {
		t.Fatalf("process: %v", err)
	}
	for i := 0; i < 3; i++ {
		if !near(float64(out[0][i]), 0.8) {
			t.Fatalf("left %d: got %v want 0.8", i, out[0][i])
		}
		if !near(float64(out[1][i]), 0.4) {
			t.Fatalf("right %d: got %v want 0.4", i, out[1][i])
		}
	}
}

func TestRowNormalizationCapsGain(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L", "C"}}, impl.Layout{Channels: []string{"L"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := m.SetCoefficient("C", "L", 2.5); err != nil {
		t.Fatalf("set coefficient: %v", err)
	}
	src := [][]float32{constRow(0.25, 4), constRow(0.25, 4)}
	out := outputRows(1, 4)
	if err := m.ProcessBlock(src, out); err != nil {
		t.Fatalf("process: %v", err)
	}
	for i := 0; i < 4; i++ {
		if !near(float64(out[0][i]), 0.75) {
			t.Fatalf("normalised sample %d: got %v want 0.75", i, out[0][i])
		}
	}
}

func TestLfeGainAppliesToLfeChannel(t *testing.T) {
	m := impl.NewDownmixMatrix()
	in := impl.Layout{Channels: []string{"L", "R", "LFE"}}
	if err := m.ConfigureLayout(in, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := m.SetLfeGain(-6); err != nil {
		t.Fatalf("set lfe gain: %v", err)
	}
	src := [][]float32{constRow(0, 4), constRow(0, 4), constRow(1, 4)}
	out := outputRows(2, 4)
	if err := m.ProcessBlock(src, out); err != nil {
		t.Fatalf("process: %v", err)
	}
	want := math.Pow(10, -6.0/20.0)
	for i := 0; i < 4; i++ {
		if !near(float64(out[0][i]), want) {
			t.Fatalf("left %d: got %v want %v", i, out[0][i], want)
		}
		if !near(float64(out[1][i]), want) {
			t.Fatalf("right %d: got %v want %v", i, out[1][i], want)
		}
	}
}

func TestDialnormApplies(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L", "R"}}, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := m.SetDialnorm(-27); err != nil {
		t.Fatalf("set dialnorm: %v", err)
	}
	src := [][]float32{constRow(1, 4), constRow(0, 4)}
	out := outputRows(2, 4)
	if err := m.ProcessBlock(src, out); err != nil {
		t.Fatalf("process: %v", err)
	}
	want := math.Pow(10, -4.0/20.0)
	for i := 0; i < 4; i++ {
		if !near(float64(out[0][i]), want) {
			t.Fatalf("left %d: got %v want %v", i, out[0][i], want)
		}
	}
}

func TestLatencySamplesSurround(t *testing.T) {
	m := impl.NewDownmixMatrix()
	in := impl.Layout{Channels: []string{"L", "R", "C", "LFE", "Ls", "Rs"}}
	if err := m.ConfigureLayout(in, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure 5.1: %v", err)
	}
	if got := m.LatencySamples(); got != 24 {
		t.Fatalf("5.1 latency: got %d want 24", got)
	}
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L", "R"}}, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure stereo: %v", err)
	}
	if got := m.LatencySamples(); got != 0 {
		t.Fatalf("stereo latency: got %d want 0", got)
	}
}

func TestSnapshotRestoreCoefficients(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.ConfigureLayout(impl.Layout{Channels: []string{"L"}}, impl.Layout{Channels: []string{"L", "R"}}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if err := m.SetCoefficient("L", "R", 0.5); err != nil {
		t.Fatalf("set coefficient: %v", err)
	}
	snap := m.Snapshot()
	if err := m.SetCoefficient("L", "R", 0); err != nil {
		t.Fatalf("clear coefficient: %v", err)
	}
	if err := m.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	out := outputRows(2, 2)
	if err := m.ProcessBlock([][]float32{constRow(1, 2)}, out); err != nil {
		t.Fatalf("process: %v", err)
	}
	for i := 0; i < 2; i++ {
		if !near(float64(out[1][i]), 0.5) {
			t.Fatalf("right %d after restore: got %v want 0.5", i, out[1][i])
		}
	}
}

func TestRestoreRejectsBadVersion(t *testing.T) {
	m := impl.NewDownmixMatrix()
	if err := m.Restore(impl.DownmixSnapshot{Version: 3}); !errors.Is(err, impl.ErrSnapshotVersion) {
		t.Fatalf("want ErrSnapshotVersion, got %v", err)
	}
}
