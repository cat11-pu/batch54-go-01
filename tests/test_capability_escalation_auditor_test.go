package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-r4"
)

func bits(caps ...int) uint64 {
	var mask uint64
	for _, c := range caps {
		mask |= uint64(1) << uint(c)
	}
	return mask
}

func TestNewAppliesPolicyDefaults(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	if got := c.Capacity(); got != impl.DefaultMaxProcs {
		t.Fatalf("default capacity: want %d, got %d", impl.DefaultMaxProcs, got)
	}
	st := c.Stats()
	if st.Seq != 0 || st.Loads != 0 {
		t.Fatalf("fresh chain stats must be zero, got %+v", st)
	}
	if _, err := c.Get(1); !errors.Is(err, impl.ErrUnknownPID) {
		t.Fatalf("want ErrUnknownPID, got %v", err)
	}
}

func TestLoadRejectsInvalidPID(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{MaxProcs: 4})
	sets := impl.CapSets{
		Bounding:  bits(impl.CapNetRaw),
		Permitted: bits(impl.CapNetRaw),
	}
	if _, err := c.Load(0, sets); !errors.Is(err, impl.ErrInvalidPID) {
		t.Fatalf("pid 0: want ErrInvalidPID, got %v", err)
	}
	if _, err := c.Load(-9, sets); !errors.Is(err, impl.ErrInvalidPID) {
		t.Fatalf("pid -9: want ErrInvalidPID, got %v", err)
	}
}

func TestLoadRejectsEffectiveOutsidePermitted(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:  bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted: bits(impl.CapNetRaw),
		Effective: bits(impl.CapNetRaw, impl.CapNetAdmin),
	}
	if _, err := c.Load(7, sets); !errors.Is(err, impl.ErrBadSets) {
		t.Fatalf("want ErrBadSets, got %v", err)
	}
	if _, err := c.Get(7); !errors.Is(err, impl.ErrUnknownPID) {
		t.Fatalf("rejected load must not create state: %v", err)
	}
}

func TestLoadRejectsInconsistentAmbient(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:    bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted:   bits(impl.CapNetRaw),
		Effective:   bits(impl.CapNetRaw),
		Inheritable: bits(impl.CapNetRaw, impl.CapNetAdmin),
		Ambient:     bits(impl.CapNetAdmin),
	}
	if _, err := c.Load(7, sets); !errors.Is(err, impl.ErrBadSets) {
		t.Fatalf("want ErrBadSets, got %v", err)
	}
}

func TestLoadReturnsChainSnapshot(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{MaxProcs: 8})
	sets := impl.CapSets{
		Bounding:    bits(impl.CapNetRaw),
		Permitted:   bits(impl.CapNetRaw),
		Effective:   bits(impl.CapNetRaw),
		Inheritable: bits(impl.CapNetRaw),
		Ambient:     bits(impl.CapNetRaw),
	}
	ch, err := c.Load(42, sets)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if ch.PID() != 42 {
		t.Fatalf("pid: want 42, got %d", ch.PID())
	}
	if got := ch.Sets(); got != sets {
		t.Fatalf("sets: want %+v, got %+v", sets, got)
	}
	if ch.Sequence() != 1 {
		t.Fatalf("first load sequence: want 1, got %d", ch.Sequence())
	}
	again, err := c.Get(42)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if again.Sets() != sets || again.Sequence() != 1 {
		t.Fatalf("get returned divergent snapshot: %+v seq=%d", again.Sets(), again.Sequence())
	}
}

func TestSetBoundingUnknownPID(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	if err := c.SetBounding(77, bits(impl.CapNetRaw)); !errors.Is(err, impl.ErrUnknownPID) {
		t.Fatalf("want ErrUnknownPID, got %v", err)
	}
}

func TestSetBoundingCannotGrow(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:  bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted: bits(impl.CapNetRaw, impl.CapNetAdmin),
		Effective: bits(impl.CapNetAdmin),
	}
	if _, err := c.Load(1, sets); err != nil {
		t.Fatalf("load: %v", err)
	}
	err := c.SetBounding(1, bits(impl.CapNetRaw, impl.CapNetAdmin, impl.CapSysAdmin))
	if !errors.Is(err, impl.ErrBoundingRaise) {
		t.Fatalf("want ErrBoundingRaise, got %v", err)
	}
	ch, err := c.Get(1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got := ch.Sets().Bounding; got != bits(impl.CapNetRaw, impl.CapNetAdmin) {
		t.Fatalf("bounding must be unchanged, got %#x", got)
	}
}

func TestSetBoundingClampsSets(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:    bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted:   bits(impl.CapNetRaw, impl.CapNetAdmin),
		Effective:   bits(impl.CapNetAdmin),
		Inheritable: bits(impl.CapNetRaw, impl.CapNetAdmin),
	}
	if _, err := c.Load(1, sets); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := c.SetBounding(1, bits(impl.CapNetRaw)); err != nil {
		t.Fatalf("shrink bounding: %v", err)
	}
	ch, err := c.Get(1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	got := ch.Sets()
	if got.Bounding != bits(impl.CapNetRaw) {
		t.Fatalf("bounding: want net_raw, got %#x", got.Bounding)
	}
	if got.Permitted != bits(impl.CapNetRaw) {
		t.Fatalf("permitted must be clamped, got %#x", got.Permitted)
	}
	if got.Effective != 0 {
		t.Fatalf("effective must drop removed bits, got %#x", got.Effective)
	}
	if st := c.Stats(); st.Bounding != 1 {
		t.Fatalf("bounding counter: want 1, got %d", st.Bounding)
	}
}

func TestSetAmbientRejectsOutsidePermitted(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:    bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted:   bits(impl.CapNetRaw),
		Inheritable: bits(impl.CapNetRaw, impl.CapNetAdmin),
	}
	if _, err := c.Load(1, sets); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := c.SetAmbient(1, bits(impl.CapNetAdmin)); !errors.Is(err, impl.ErrBadSets) {
		t.Fatalf("want ErrBadSets, got %v", err)
	}
	if err := c.SetAmbient(1, bits(impl.CapNetRaw)); err != nil {
		t.Fatalf("set ambient: %v", err)
	}
	ch, err := c.Get(1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got := ch.Sets().Ambient; got != bits(impl.CapNetRaw) {
		t.Fatalf("ambient: want net_raw, got %#x", got)
	}
}

func TestExecRaisesPermittedFromFileCaps(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:  bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted: bits(impl.CapNetRaw),
		Effective: bits(impl.CapNetRaw),
	}
	if _, err := c.Load(1, sets); err != nil {
		t.Fatalf("load: %v", err)
	}
	ch, err := c.Get(1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	out, err := c.ComputeExec(ch, impl.FileCaps{Permitted: bits(impl.CapNetAdmin)})
	if err != nil {
		t.Fatalf("compute exec: %v", err)
	}
	if out.Permitted != bits(impl.CapNetRaw, impl.CapNetAdmin) {
		t.Fatalf("permitted: want net_raw|net_admin, got %#x", out.Permitted)
	}
	if out.Effective != bits(impl.CapNetRaw) {
		t.Fatalf("effective without file effective bit: want net_raw, got %#x", out.Effective)
	}
	if out.Bounding != bits(impl.CapNetRaw, impl.CapNetAdmin) {
		t.Fatalf("bounding must survive exec, got %#x", out.Bounding)
	}
}

func TestExecEffectiveFileCaps(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:  bits(impl.CapNetRaw, impl.CapSetuid, impl.CapChown),
		Permitted: bits(impl.CapNetRaw),
		Effective: bits(impl.CapNetRaw),
	}
	if _, err := c.Load(1, sets); err != nil {
		t.Fatalf("load: %v", err)
	}
	ch, err := c.Get(1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	out, err := c.ComputeExec(ch, impl.FileCaps{
		Permitted: bits(impl.CapSetuid, impl.CapChown),
		Effective: true,
	})
	if err != nil {
		t.Fatalf("compute exec: %v", err)
	}
	want := bits(impl.CapNetRaw, impl.CapSetuid, impl.CapChown)
	if out.Permitted != want {
		t.Fatalf("permitted: want %#x, got %#x", want, out.Permitted)
	}
	if out.Effective != want {
		t.Fatalf("effective: want %#x, got %#x", want, out.Effective)
	}
}

func TestExecMasksFileCapsOutsideBounding(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{})
	sets := impl.CapSets{
		Bounding:  bits(impl.CapNetRaw),
		Permitted: bits(impl.CapNetRaw),
		Effective: bits(impl.CapNetRaw),
	}
	if _, err := c.Load(1, sets); err != nil {
		t.Fatalf("load: %v", err)
	}
	ch, err := c.Get(1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	out, err := c.ComputeExec(ch, impl.FileCaps{
		Permitted: bits(impl.CapSysAdmin, impl.CapNetRaw),
		Effective: true,
	})
	if err != nil {
		t.Fatalf("compute exec: %v", err)
	}
	if out.Permitted != bits(impl.CapNetRaw) {
		t.Fatalf("file caps outside bounding must be dropped, got %#x", out.Permitted)
	}
	if out.Effective != bits(impl.CapNetRaw) {
		t.Fatalf("effective outside bounding must be dropped, got %#x", out.Effective)
	}
}

func TestCheckExecBlocksDenyMaskGain(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{DenyMask: bits(impl.CapSysAdmin)})
	sets := impl.CapSets{
		Bounding: bits(impl.CapSysAdmin, impl.CapNetAdmin),
	}
	if _, err := c.Load(1, sets); err != nil {
		t.Fatalf("load: %v", err)
	}
	ch, err := c.Get(1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if err := c.CheckExec(ch, impl.FileCaps{Permitted: bits(impl.CapSysAdmin)}); !errors.Is(err, impl.ErrEscalation) {
		t.Fatalf("want ErrEscalation, got %v", err)
	}
	if err := c.CheckExec(ch, impl.FileCaps{Permitted: bits(impl.CapNetAdmin)}); err != nil {
		t.Fatalf("non denied gain: %v", err)
	}
	st := c.Stats()
	if st.Blocked != 1 || st.Execs != 2 {
		t.Fatalf("stats: want blocked=1 execs=2, got %+v", st)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	c := impl.NewCapabilityChain(impl.CapPolicy{MaxProcs: 4})
	setsA := impl.CapSets{
		Bounding:    bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted:   bits(impl.CapNetRaw),
		Effective:   bits(impl.CapNetRaw),
		Inheritable: bits(impl.CapNetRaw),
	}
	setsB := impl.CapSets{
		Bounding:  bits(impl.CapNetRaw, impl.CapNetAdmin),
		Permitted: bits(impl.CapNetRaw, impl.CapNetAdmin),
		Effective: bits(impl.CapNetAdmin),
	}
	if _, err := c.Load(1, setsA); err != nil {
		t.Fatalf("load 1: %v", err)
	}
	if _, err := c.Load(2, setsB); err != nil {
		t.Fatalf("load 2: %v", err)
	}
	if err := c.SetBounding(2, bits(impl.CapNetRaw)); err != nil {
		t.Fatalf("shrink bounding: %v", err)
	}
	before := c.Stats()
	data, err := c.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("snapshot must not be empty")
	}
	c2 := impl.NewCapabilityChain(impl.CapPolicy{MaxProcs: 1})
	if err := c2.Restore(data); err != nil {
		t.Fatalf("restore: %v", err)
	}
	ch1, err := c2.Get(1)
	if err != nil {
		t.Fatalf("get 1 after restore: %v", err)
	}
	if ch1.Sets() != setsA {
		t.Fatalf("restored sets 1: want %+v, got %+v", setsA, ch1.Sets())
	}
	ch2, err := c2.Get(2)
	if err != nil {
		t.Fatalf("get 2 after restore: %v", err)
	}
	if got := ch2.Sets(); got.Bounding != bits(impl.CapNetRaw) || got.Permitted != bits(impl.CapNetRaw) || got.Effective != 0 {
		t.Fatalf("restored sets 2: got %+v", got)
	}
	st := c2.Stats()
	if st.Seq != before.Seq {
		t.Fatalf("sequence: want %d, got %d", before.Seq, st.Seq)
	}
	if st.Restores != 1 {
		t.Fatalf("restore counter: want 1, got %d", st.Restores)
	}
	if err := c2.SetBounding(1, bits(impl.CapNetRaw)); err != nil {
		t.Fatalf("set bounding after restore: %v", err)
	}
	if got := c2.Stats().Seq; got != before.Seq+1 {
		t.Fatalf("sequence after mutation: want %d, got %d", before.Seq+1, got)
	}
}

func TestConcurrentLoadCapacityLimit(t *testing.T) {
	const limit = 8
	c := impl.NewCapabilityChain(impl.CapPolicy{MaxProcs: limit})
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, full, other := 0, 0, 0
	for i := 1; i <= 32; i++ {
		wg.Add(1)
		go func(pid int) {
			defer wg.Done()
			sets := impl.CapSets{
				Bounding:  bits(impl.CapNetRaw),
				Permitted: bits(impl.CapNetRaw),
			}
			_, err := c.Load(pid, sets)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, impl.ErrTableFull):
				full++
			default:
				other++
			}
		}(i)
	}
	wg.Wait()
	if ok != limit || full != 32-limit || other != 0 {
		t.Fatalf("load outcome: want ok=%d full=%d other=0, got ok=%d full=%d other=%d", limit, 32-limit, ok, full, other)
	}
	if got := c.Stats().Loads; got != limit {
		t.Fatalf("load counter: want %d, got %d", limit, got)
	}
}
