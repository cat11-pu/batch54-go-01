package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-13"
)

func legalDispatch() impl.Dispatch {
	return impl.Dispatch{
		ThreadsX:    256,
		ThreadsY:    1,
		ThreadsZ:    1,
		SharedBytes: 4096,
		Parts:       []impl.GroupRange{{GroupsX: 16, GroupsY: 1, GroupsZ: 1}},
	}
}

func TestWaveAlignedKeepsMultiples(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	if got := planner.WaveAligned(128); got != 128 {
		t.Fatalf("WaveAligned(128) = %d, want 128", got)
	}
	if got := planner.WaveAligned(64); got != 64 {
		t.Fatalf("WaveAligned(64) = %d, want 64", got)
	}
	if got := planner.WaveAligned(256); got != 256 {
		t.Fatalf("WaveAligned(256) = %d, want 256", got)
	}
}

func TestWorkgroupSizeClampsToDeviceLimit(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	x, y, z := planner.WorkgroupSize(impl.Limits{MaxThreads: 1536, MaxShared: 32768})
	if x != 1024 || y != 1 || z != 1 {
		t.Fatalf("WorkgroupSize(1536) = (%d,%d,%d), want (1024,1,1)", x, y, z)
	}
	x, y, z = planner.WorkgroupSize(impl.Limits{MaxThreads: 768, MaxShared: 32768})
	if x != 768 || y != 1 || z != 1 {
		t.Fatalf("WorkgroupSize(768) = (%d,%d,%d), want (768,1,1)", x, y, z)
	}
}

func TestWorkgroupSizeDefaultsToWaveMinimum(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	x, y, z := planner.WorkgroupSize(impl.Limits{})
	if x != 32 || y != 1 || z != 1 {
		t.Fatalf("WorkgroupSize(zero limits) = (%d,%d,%d), want (32,1,1)", x, y, z)
	}
}

func TestPlanBuildsSmallJob(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{
		WorkgroupX:  256,
		WorkgroupY:  1,
		WorkgroupZ:  1,
		SharedBytes: 4096,
	})
	job := impl.Job{
		Name:        "reduce",
		Threads:     256,
		SharedBytes: 4096,
		Elements:    4096,
		Limits:      impl.Limits{MaxThreads: 1024, MaxShared: 32768},
	}
	d, err := planner.Plan(job)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if d.ThreadsX != 256 || d.ThreadsY != 1 || d.ThreadsZ != 1 {
		t.Fatalf("threads = (%d,%d,%d), want (256,1,1)", d.ThreadsX, d.ThreadsY, d.ThreadsZ)
	}
	if d.SharedBytes != 4096 {
		t.Fatalf("SharedBytes = %d, want 4096", d.SharedBytes)
	}
	if len(d.Parts) != 1 {
		t.Fatalf("parts = %d, want 1", len(d.Parts))
	}
	if d.Parts[0].GroupsX != 16 || d.Parts[0].GroupsY != 1 || d.Parts[0].GroupsZ != 1 {
		t.Fatalf("part = %+v, want groups (16,1,1)", d.Parts[0])
	}
	if got := d.TotalGroups(); got != 16 {
		t.Fatalf("TotalGroups = %d, want 16", got)
	}
	if got := d.TotalThreads(); got != 4096 {
		t.Fatalf("TotalThreads = %d, want 4096", got)
	}
}

func TestPlanRejectsOversizedThreads(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	_, err := planner.Plan(impl.Job{
		Threads:     2048,
		SharedBytes: 1024,
		Elements:    1024,
		Limits:      impl.Limits{MaxThreads: 2048, MaxShared: 32768},
	})
	if !errors.Is(err, impl.ErrGroupSize) {
		t.Fatalf("Plan oversized threads: want ErrGroupSize, got %v", err)
	}
}

func TestPlanRejectsSharedOverLimit(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	_, err := planner.Plan(impl.Job{
		Threads:     256,
		SharedBytes: 40000,
		Elements:    1024,
		Limits:      impl.Limits{MaxThreads: 1024, MaxShared: 32768},
	})
	if !errors.Is(err, impl.ErrSharedLimit) {
		t.Fatalf("Plan shared over limit: want ErrSharedLimit, got %v", err)
	}
}

func TestPlanRejectsNonPositiveElements(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	_, err := planner.Plan(impl.Job{
		Threads:     256,
		SharedBytes: 1024,
		Elements:    0,
		Limits:      impl.Limits{MaxThreads: 1024, MaxShared: 32768},
	})
	if !errors.Is(err, impl.ErrNoElements) {
		t.Fatalf("Plan zero elements: want ErrNoElements, got %v", err)
	}
}

func TestValidateAcceptsLegalDispatch(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	if err := planner.Validate(legalDispatch()); err != nil {
		t.Fatalf("Validate legal dispatch: %v", err)
	}
}

func TestValidateRejectsZeroThreads(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	d := legalDispatch()
	d.ThreadsX = 0
	if err := planner.Validate(d); !errors.Is(err, impl.ErrGroupSize) {
		t.Fatalf("Validate zero threads: want ErrGroupSize, got %v", err)
	}
}

func TestValidateRejectsTooManyThreads(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	d := legalDispatch()
	d.ThreadsX = 2048
	if err := planner.Validate(d); !errors.Is(err, impl.ErrGroupSize) {
		t.Fatalf("Validate oversized threads: want ErrGroupSize, got %v", err)
	}
}

func TestValidateRejectsExcessShared(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	d := legalDispatch()
	d.SharedBytes = 40000
	if err := planner.Validate(d); !errors.Is(err, impl.ErrSharedLimit) {
		t.Fatalf("Validate shared over limit: want ErrSharedLimit, got %v", err)
	}
}

func TestSplitSingleChunk(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{
		WorkgroupX: 256,
		WorkgroupY: 1,
		WorkgroupZ: 1,
	})
	parts := planner.Split(1000)
	if len(parts) != 1 {
		t.Fatalf("Split(1000) returned %d dispatches, want 1", len(parts))
	}
	d := parts[0]
	if len(d.Parts) != 1 || d.Parts[0].GroupsX != 1000 {
		t.Fatalf("Split(1000) parts = %+v, want one part with 1000 groups", d.Parts)
	}
	if got := d.TotalThreads(); got != 256000 {
		t.Fatalf("Split(1000) TotalThreads = %d, want 256000", got)
	}
}

func TestResetStatsClearsCounters(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{})
	good := impl.Job{Threads: 256, SharedBytes: 1024, Elements: 256}
	if _, err := planner.Plan(good); err != nil {
		t.Fatalf("Plan good job: %v", err)
	}
	if got := planner.Stats().Plans; got != 1 {
		t.Fatalf("Stats().Plans = %d, want 1", got)
	}
	bad := impl.Job{Threads: 256, SharedBytes: 40000, Elements: 256}
	if _, err := planner.Plan(bad); !errors.Is(err, impl.ErrSharedLimit) {
		t.Fatalf("Plan bad job: want ErrSharedLimit, got %v", err)
	}
	if got := planner.Stats().Rejected; got != 1 {
		t.Fatalf("Stats().Rejected = %d, want 1", got)
	}
	planner.ResetStats()
	if st := planner.Stats(); st.Plans != 0 || st.Rejected != 0 || st.Adjusted != 0 || st.Splits != 0 {
		t.Fatalf("Stats after reset = %+v, want all zero", st)
	}
}

func TestConcurrentPlansAreIndependent(t *testing.T) {
	planner := impl.NewDispatchJob(impl.DispatchConfig{
		WorkgroupX:  256,
		WorkgroupY:  1,
		WorkgroupZ:  1,
		SharedBytes: 1024,
	})
	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := planner.Plan(impl.Job{Threads: 256, SharedBytes: 1024, Elements: 1024})
			if err != nil {
				errs <- err
				return
			}
			if d.TotalGroups() != 4 {
				errs <- errors.New("unexpected total groups")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Plan: %v", err)
	}
	if got := planner.Stats().Plans; got != workers {
		t.Fatalf("Stats().Plans = %d, want %d", got, workers)
	}
}

func TestDispatchTotals(t *testing.T) {
	d := impl.Dispatch{
		ThreadsX:    256,
		ThreadsY:    1,
		ThreadsZ:    1,
		SharedBytes: 1024,
		Parts: []impl.GroupRange{
			{GroupsX: 1000, GroupsY: 1, GroupsZ: 1},
			{GroupsX: 24, GroupsY: 1, GroupsZ: 1},
		},
	}
	if got := d.TotalGroups(); got != 1024 {
		t.Fatalf("TotalGroups = %d, want 1024", got)
	}
	if got := d.TotalThreads(); got != 262144 {
		t.Fatalf("TotalThreads = %d, want 262144", got)
	}
}
