package task

import (
	"encoding/binary"
	"errors"
	"hash/fnv"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-10"
)

func rawEvent(key string, payload []byte) []byte {
	raw := make([]byte, 4+len(key)+len(payload))
	binary.BigEndian.PutUint32(raw[:4], uint32(len(key)))
	copy(raw[4:], key)
	copy(raw[4+len(key):], payload)
	return raw
}

func testSampler() *impl.Sampler {
	return impl.NewSampler(impl.SamplerConfig{
		MaxCPUs:       4,
		PerCPUQueue:   8,
		BudgetPerSec:  100,
		DedupWindow:   time.Second,
		DedupCapacity: 16,
	})
}

func TestDigestParsesValidRecord(t *testing.T) {
	s := testSampler()
	raw := rawEvent("syscall", []byte("openat"))
	got, err := s.Digest(raw)
	if err != nil {
		t.Fatalf("Digest: %v", err)
	}
	h := fnv.New64a()
	_, _ = h.Write(raw)
	if got.Key != "syscall" || got.Len != len(raw) || got.Hash != h.Sum64() {
		t.Fatalf("want key=syscall len=%d hash=%d, got %+v", len(raw), h.Sum64(), got)
	}
}

func TestDigestRejectsMalformedRecord(t *testing.T) {
	s := testSampler()
	cases := [][]byte{
		{0x00, 0x00},
		{0x00, 0x00, 0x00, 0x00},
		rawEvent("short", []byte("x"))[:6],
	}
	for i, raw := range cases {
		if _, err := s.Digest(raw); !errors.Is(err, impl.ErrMalformedRecord) {
			t.Fatalf("case %d: want ErrMalformedRecord, got %v", i, err)
		}
	}
}

func TestSubmitAcceptsAndDrainReturnsSample(t *testing.T) {
	s := testSampler()
	now := time.Unix(1000, 0)
	v, err := s.Submit(0, rawEvent("syscall", []byte("openat")), now)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !v.Accepted || v.Reason != impl.ReasonNone || v.Key != "syscall" {
		t.Fatalf("want accepted syscall, got %+v", v)
	}
	samples := s.Drain(now)
	if len(samples) != 1 {
		t.Fatalf("want 1 sample, got %d", len(samples))
	}
	if samples[0].CPU != 0 || samples[0].Key != "syscall" || string(samples[0].Payload) != "openat" {
		t.Fatalf("unexpected sample: %+v", samples[0])
	}
	if samples[0].Seq != 1 {
		t.Fatalf("want first sequence 1, got %d", samples[0].Seq)
	}
}

func TestSubmitRejectsInvalidCPU(t *testing.T) {
	s := testSampler()
	raw := rawEvent("k", []byte("v"))
	if _, err := s.Submit(-1, raw, time.Unix(2000, 0)); !errors.Is(err, impl.ErrInvalidCPU) {
		t.Fatalf("want ErrInvalidCPU for -1, got %v", err)
	}
	if _, err := s.Submit(4, raw, time.Unix(2000, 0)); !errors.Is(err, impl.ErrInvalidCPU) {
		t.Fatalf("want ErrInvalidCPU for 4, got %v", err)
	}
}

func TestSubmitRejectsMalformedRecord(t *testing.T) {
	s := testSampler()
	if _, err := s.Submit(0, []byte{0x00, 0x00, 0x00, 0x00}, time.Unix(3000, 0)); !errors.Is(err, impl.ErrMalformedRecord) {
		t.Fatalf("want ErrMalformedRecord, got %v", err)
	}
}

func TestSetBudgetLimitsAcceptedEvents(t *testing.T) {
	s := testSampler()
	if err := s.SetBudget(2); err != nil {
		t.Fatalf("SetBudget: %v", err)
	}
	now := time.Unix(4000, 0)
	for i, key := range []string{"a", "b"} {
		v, err := s.Submit(0, rawEvent(key, []byte("x")), now)
		if err != nil || !v.Accepted {
			t.Fatalf("event %d: accepted=%v err=%v", i, v.Accepted, err)
		}
	}
	v, err := s.Submit(0, rawEvent("c", []byte("x")), now)
	if err != nil {
		t.Fatalf("third Submit: %v", err)
	}
	if v.Accepted || v.Reason != impl.ReasonBudget {
		t.Fatalf("want budget drop, got %+v", v)
	}
	if got := len(s.Drain(now)); got != 2 {
		t.Fatalf("want 2 queued samples, got %d", got)
	}
}

func TestBudgetResetsNextSecond(t *testing.T) {
	s := testSampler()
	if err := s.SetBudget(1); err != nil {
		t.Fatalf("SetBudget: %v", err)
	}
	now := time.Unix(5000, 0)
	if v, err := s.Submit(0, rawEvent("a", []byte("x")), now); err != nil || !v.Accepted {
		t.Fatalf("first: accepted=%v err=%v", v.Accepted, err)
	}
	if v, err := s.Submit(0, rawEvent("b", []byte("x")), now); err != nil || v.Accepted {
		t.Fatalf("second in same second must drop, got %+v err=%v", v, err)
	}
	if v, err := s.Submit(0, rawEvent("c", []byte("x")), now.Add(time.Second)); err != nil || !v.Accepted {
		t.Fatalf("new second must accept, got %+v err=%v", v, err)
	}
}

func TestSetBudgetRejectsNegativeValue(t *testing.T) {
	s := testSampler()
	if err := s.SetBudget(-1); !errors.Is(err, impl.ErrInvalidBudget) {
		t.Fatalf("want ErrInvalidBudget, got %v", err)
	}
	if err := s.SetBudget(0); err != nil {
		t.Fatalf("zero budget must mean unlimited: %v", err)
	}
	now := time.Unix(6000, 0)
	for i := 0; i < 5; i++ {
		v, err := s.Submit(0, rawEvent(string(rune('a'+i)), []byte("x")), now)
		if err != nil || !v.Accepted {
			t.Fatalf("unlimited submit %d: %+v err=%v", i, v, err)
		}
	}
}

func TestDrainEmptiesQueue(t *testing.T) {
	s := testSampler()
	now := time.Unix(7000, 0)
	if v, err := s.Submit(0, rawEvent("k", []byte("v")), now); err != nil || !v.Accepted {
		t.Fatalf("Submit: %+v err=%v", v, err)
	}
	if got := len(s.Drain(now)); got != 1 {
		t.Fatalf("want 1 sample, got %d", got)
	}
	if got := len(s.Drain(now)); got != 0 {
		t.Fatalf("second drain must be empty, got %d", got)
	}
	if got := s.QueueLen(); got != 0 {
		t.Fatalf("want queue length 0, got %d", got)
	}
}

func TestDrainOrdersByCPUThenArrival(t *testing.T) {
	s := testSampler()
	now := time.Unix(8000, 0)
	if _, err := s.Submit(1, rawEvent("beta", []byte("x")), now); err != nil {
		t.Fatalf("submit beta: %v", err)
	}
	if _, err := s.Submit(0, rawEvent("alpha", []byte("x")), now); err != nil {
		t.Fatalf("submit alpha: %v", err)
	}
	if _, err := s.Submit(1, rawEvent("gamma", []byte("x")), now); err != nil {
		t.Fatalf("submit gamma: %v", err)
	}
	samples := s.Drain(now)
	if len(samples) != 3 {
		t.Fatalf("want 3 samples, got %d", len(samples))
	}
	wantKeys := []string{"alpha", "beta", "gamma"}
	wantCPUs := []int{0, 1, 1}
	for i := range samples {
		if samples[i].Key != wantKeys[i] || samples[i].CPU != wantCPUs[i] {
			t.Fatalf("sample %d: want %s/cpu%d, got %s/cpu%d", i, wantKeys[i], wantCPUs[i], samples[i].Key, samples[i].CPU)
		}
	}
}

func TestPerCPUQueueCapacityDropsNewEvents(t *testing.T) {
	s := impl.NewSampler(impl.SamplerConfig{
		MaxCPUs:       4,
		PerCPUQueue:   2,
		BudgetPerSec:  0,
		DedupWindow:   time.Second,
		DedupCapacity: 16,
	})
	now := time.Unix(9000, 0)
	for i, key := range []string{"a", "b"} {
		if v, err := s.Submit(0, rawEvent(key, []byte("x")), now); err != nil || !v.Accepted {
			t.Fatalf("submit %d: %+v err=%v", i, v, err)
		}
	}
	v, err := s.Submit(0, rawEvent("c", []byte("x")), now)
	if err != nil {
		t.Fatalf("third submit: %v", err)
	}
	if v.Accepted || v.Reason != impl.ReasonQueueFull {
		t.Fatalf("want queue_full drop, got %+v", v)
	}
	if got := len(s.Drain(now)); got != 2 {
		t.Fatalf("want 2 preserved samples, got %d", got)
	}
}

func TestNoteLostRejectsInvalidCPU(t *testing.T) {
	s := testSampler()
	if err := s.NoteLost(-1, 5); !errors.Is(err, impl.ErrInvalidCPU) {
		t.Fatalf("want ErrInvalidCPU, got %v", err)
	}
	if err := s.NoteLost(0, 5); err != nil {
		t.Fatalf("valid NoteLost: %v", err)
	}
}

func TestSetPriorityRejectsInvalidValues(t *testing.T) {
	s := testSampler()
	if err := s.SetPriority("k", -1); !errors.Is(err, impl.ErrInvalidPriority) {
		t.Fatalf("want ErrInvalidPriority for -1, got %v", err)
	}
	if err := s.SetPriority("k", 4); !errors.Is(err, impl.ErrInvalidPriority) {
		t.Fatalf("want ErrInvalidPriority for 4, got %v", err)
	}
	if err := s.SetPriority("k", 2); err != nil {
		t.Fatalf("valid priority must be accepted: %v", err)
	}
}

func TestStatsCountsAcceptedAndDropped(t *testing.T) {
	s := testSampler()
	now := time.Unix(10000, 0)
	if v, err := s.Submit(0, rawEvent("k", []byte("v")), now); err != nil || !v.Accepted {
		t.Fatalf("valid submit: %+v err=%v", v, err)
	}
	if _, err := s.Submit(0, []byte{0x00}, now); !errors.Is(err, impl.ErrMalformedRecord) {
		t.Fatalf("want malformed error, got %v", err)
	}
	st := s.Stats()
	if st.Accepted != 1 || st.Dropped != 1 || st.Queued != 1 {
		t.Fatalf("want accepted=1 dropped=1 queued=1, got %+v", st)
	}
}

func TestDrainAssignsIncreasingSequence(t *testing.T) {
	s := testSampler()
	now := time.Unix(11000, 0)
	if _, err := s.Submit(0, rawEvent("a", []byte("x")), now); err != nil {
		t.Fatalf("submit a: %v", err)
	}
	if _, err := s.Submit(1, rawEvent("b", []byte("x")), now); err != nil {
		t.Fatalf("submit b: %v", err)
	}
	samples := s.Drain(now)
	if len(samples) != 2 {
		t.Fatalf("want 2 samples, got %d", len(samples))
	}
	if samples[0].Seq != 1 || samples[1].Seq != 2 {
		t.Fatalf("want seq 1,2 got %d,%d", samples[0].Seq, samples[1].Seq)
	}
}
