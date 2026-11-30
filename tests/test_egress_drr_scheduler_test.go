package task

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-22"
)

func schedCfg() impl.SchedulerConfig {
	return impl.SchedulerConfig{
		MaxClasses:    8,
		MaxClassBytes: 1 << 20,
		IdleWindow:    2 * time.Second,
		PoolLimit:     1 << 20,
	}
}

func pkt(id string, size int) impl.Packet {
	return impl.Packet{ID: id, Size: size}
}

func mustRegister(t *testing.T, s *impl.Scheduler, class string, quantum int) {
	t.Helper()
	if err := s.Register(class, quantum); err != nil {
		t.Fatalf("register %s: %v", class, err)
	}
}

func mustEnqueue(t *testing.T, s *impl.Scheduler, class string, p impl.Packet, now time.Time) {
	t.Helper()
	if err := s.Enqueue(class, p, now); err != nil {
		t.Fatalf("enqueue %s/%s: %v", class, p.ID, err)
	}
}

func TestRegisterRejectsBadQuantumAndDuplicate(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	if err := s.Register("", 100); !errors.Is(err, impl.ErrBadClass) {
		t.Fatalf("empty class: want ErrBadClass, got %v", err)
	}
	if err := s.Register("A", 0); !errors.Is(err, impl.ErrBadQuantum) {
		t.Fatalf("zero quantum: want ErrBadQuantum, got %v", err)
	}
	mustRegister(t, s, "A", 100)
	if err := s.Register("A", 200); !errors.Is(err, impl.ErrClassExists) {
		t.Fatalf("duplicate class: want ErrClassExists, got %v", err)
	}
	if got := s.Classes(); len(got) != 1 || got[0] != "A" {
		t.Fatalf("classes = %v, want [A]", got)
	}
}

func TestRegisterEnforcesClassLimit(t *testing.T) {
	cfg := schedCfg()
	cfg.MaxClasses = 2
	s := impl.NewScheduler(cfg)
	mustRegister(t, s, "A", 100)
	mustRegister(t, s, "B", 100)
	if err := s.Register("C", 100); !errors.Is(err, impl.ErrTooManyClasses) {
		t.Fatalf("third class: want ErrTooManyClasses, got %v", err)
	}
	if got := s.Classes(); len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Fatalf("classes = %v, want [A B]", got)
	}
	if st := s.Stats(); st.Classes != 2 {
		t.Fatalf("stats = %+v, want 2 classes", st)
	}
}

func TestEnqueueRejectsUnknownClass(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	if err := s.Enqueue("A", pkt("p1", 10), time.Now()); !errors.Is(err, impl.ErrUnknownClass) {
		t.Fatalf("unknown class: want ErrUnknownClass, got %v", err)
	}
	mustRegister(t, s, "A", 100)
	if err := s.Enqueue("B", pkt("p2", 10), time.Now()); !errors.Is(err, impl.ErrUnknownClass) {
		t.Fatalf("unregistered class: want ErrUnknownClass, got %v", err)
	}
	if st := s.Stats(); st.Enqueued != 0 || st.Queued != 0 {
		t.Fatalf("rejected enqueue changed the scheduler: %+v", st)
	}
}

func TestEnqueueRejectsBadPacket(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	now := time.Now()
	if err := s.Enqueue("A", pkt("", 10), now); !errors.Is(err, impl.ErrBadPacket) {
		t.Fatalf("empty id: want ErrBadPacket, got %v", err)
	}
	if err := s.Enqueue("A", pkt("p1", 0), now); !errors.Is(err, impl.ErrBadPacket) {
		t.Fatalf("zero size: want ErrBadPacket, got %v", err)
	}
	if err := s.Enqueue("A", pkt("p2", -5), now); !errors.Is(err, impl.ErrBadPacket) {
		t.Fatalf("negative size: want ErrBadPacket, got %v", err)
	}
	if st := s.Stats(); st.Enqueued != 0 || st.QueuedBytes != 0 {
		t.Fatalf("rejected packets changed the queue: %+v", st)
	}
}

func TestEnqueueRejectsQueueOverflow(t *testing.T) {
	cfg := schedCfg()
	cfg.MaxClassBytes = 100
	s := impl.NewScheduler(cfg)
	mustRegister(t, s, "A", 100)
	now := time.Now()
	mustEnqueue(t, s, "A", pkt("p1", 60), now)
	if err := s.Enqueue("A", pkt("p2", 60), now); !errors.Is(err, impl.ErrClassQueueFull) {
		t.Fatalf("over the byte cap: want ErrClassQueueFull, got %v", err)
	}
	if st := s.Stats(); st.Queued != 1 || st.QueuedBytes != 60 {
		t.Fatalf("stats = %+v, want one packet of 60 bytes", st)
	}
	mustEnqueue(t, s, "A", pkt("p3", 40), now)
	if st := s.Stats(); st.Queued != 2 || st.QueuedBytes != 100 {
		t.Fatalf("stats = %+v, want 100 queued bytes", st)
	}
}

func TestSetQuantumAndWeightValidation(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	if err := s.SetQuantum("A", 100); !errors.Is(err, impl.ErrUnknownClass) {
		t.Fatalf("unknown quantum: want ErrUnknownClass, got %v", err)
	}
	mustRegister(t, s, "A", 100)
	if err := s.SetQuantum("A", 0); !errors.Is(err, impl.ErrBadQuantum) {
		t.Fatalf("zero quantum: want ErrBadQuantum, got %v", err)
	}
	if err := s.SetWeight("A", 0); !errors.Is(err, impl.ErrBadWeight) {
		t.Fatalf("zero weight: want ErrBadWeight, got %v", err)
	}
	if err := s.SetWeight("A", 65); !errors.Is(err, impl.ErrBadWeight) {
		t.Fatalf("weight 65: want ErrBadWeight, got %v", err)
	}
	if err := s.SetWeight("A", 2); err != nil {
		t.Fatalf("valid weight: %v", err)
	}
	if err := s.SetWeight("B", 2); !errors.Is(err, impl.ErrUnknownClass) {
		t.Fatalf("unknown class weight: want ErrUnknownClass, got %v", err)
	}
}

func TestDequeueRoundRobin(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	mustRegister(t, s, "B", 100)
	now := time.Now()
	mustEnqueue(t, s, "A", pkt("a1", 100), now)
	mustEnqueue(t, s, "A", pkt("a2", 100), now)
	mustEnqueue(t, s, "B", pkt("b1", 100), now)
	mustEnqueue(t, s, "B", pkt("b2", 100), now)
	order := []struct {
		class string
		id    string
	}{
		{"A", "a1"},
		{"B", "b1"},
		{"A", "a2"},
		{"B", "b2"},
	}
	for _, want := range order {
		p, class, err := s.Dequeue(now)
		if err != nil {
			t.Fatalf("dequeue: %v", err)
		}
		if class != want.class || p.ID != want.id {
			t.Fatalf("dequeue = %s/%s, want %s/%s", class, p.ID, want.class, want.id)
		}
	}
	if _, _, err := s.Dequeue(now); !errors.Is(err, impl.ErrNoPacket) {
		t.Fatalf("drained scheduler: want ErrNoPacket, got %v", err)
	}
}

func TestDequeueSkipsEmptyClass(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	mustRegister(t, s, "B", 100)
	now := time.Now()
	mustEnqueue(t, s, "B", pkt("b1", 40), now)
	p, class, err := s.Dequeue(now)
	if err != nil {
		t.Fatalf("dequeue: %v", err)
	}
	if class != "B" || p.ID != "b1" {
		t.Fatalf("dequeue = %s/%s, want B/b1", class, p.ID)
	}
}

func TestDequeueNoPacket(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	p, class, err := s.Dequeue(time.Now())
	if !errors.Is(err, impl.ErrNoPacket) {
		t.Fatalf("empty scheduler: want ErrNoPacket, got %v", err)
	}
	if p.ID != "" || class != "" {
		t.Fatalf("empty dequeue returned %s/%s", class, p.ID)
	}
}

func TestDequeueCarriesPositiveDeficit(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 1000)
	now := time.Now()
	mustEnqueue(t, s, "A", pkt("p1", 400), now)
	mustEnqueue(t, s, "A", pkt("p2", 800), now)
	if p, _, err := s.Dequeue(now); err != nil || p.ID != "p1" {
		t.Fatalf("first dequeue = %+v err=%v, want p1", p, err)
	}
	if got := s.Deficit("A"); got != 600 {
		t.Fatalf("deficit = %d, want 600 after sending 400 from a 1000 quantum", got)
	}
	if p, _, err := s.Dequeue(now); err != nil || p.ID != "p2" {
		t.Fatalf("second dequeue = %+v err=%v, want p2", p, err)
	}
	if got := s.Deficit("A"); got != 800 {
		t.Fatalf("deficit = %d, want 800 after the second round", got)
	}
}

func TestWeightScalesQuantum(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	if err := s.SetWeight("A", 2); err != nil {
		t.Fatalf("set weight: %v", err)
	}
	now := time.Now()
	mustEnqueue(t, s, "A", pkt("p1", 200), now)
	if p, _, err := s.Dequeue(now); err != nil || p.ID != "p1" {
		t.Fatalf("dequeue = %+v err=%v, want p1", p, err)
	}
	if got := s.Deficit("A"); got != 0 {
		t.Fatalf("deficit = %d, want 0 for a 200 byte packet with weight 2 and quantum 100", got)
	}
}

func TestDequeueReportsClassAndStats(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	mustRegister(t, s, "B", 100)
	now := time.Now()
	mustEnqueue(t, s, "B", pkt("b1", 50), now)
	p, class, err := s.Dequeue(now)
	if err != nil {
		t.Fatalf("dequeue: %v", err)
	}
	if class != "B" || p.ID != "b1" {
		t.Fatalf("dequeue = %s/%s, want B/b1", class, p.ID)
	}
	st := s.Stats()
	if st.Enqueued != 1 || st.Dequeued != 1 || st.Queued != 0 || st.QueuedBytes != 0 {
		t.Fatalf("stats = %+v, want one enqueued and one dequeued packet", st)
	}
}

func TestStatsCounts(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	now := time.Now()
	mustEnqueue(t, s, "A", pkt("p1", 10), now)
	mustEnqueue(t, s, "A", pkt("p2", 20), now)
	mustEnqueue(t, s, "A", pkt("p3", 30), now)
	for i := 0; i < 2; i++ {
		if _, _, err := s.Dequeue(now); err != nil {
			t.Fatalf("dequeue %d: %v", i, err)
		}
	}
	st := s.Stats()
	if st.Enqueued != 3 || st.Dequeued != 2 || st.Queued != 1 || st.QueuedBytes != 30 {
		t.Fatalf("stats = %+v, want 3 enqueued, 2 dequeued, 1 left of 30 bytes", st)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	mustRegister(t, s, "A", 100)
	now := time.Now()
	mustEnqueue(t, s, "A", pkt("p1", 10), now)
	mustEnqueue(t, s, "A", pkt("p2", 20), now)
	if p, _, err := s.Dequeue(now); err != nil || p.ID != "p1" {
		t.Fatalf("first dequeue = %+v err=%v, want p1", p, err)
	}
	state, err := s.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	restored := impl.NewScheduler(schedCfg())
	if err := restored.Restore(state); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := restored.Classes(); len(got) != 1 || got[0] != "A" {
		t.Fatalf("classes after restore = %v, want [A]", got)
	}
	p, class, err := restored.Dequeue(now)
	if err != nil || class != "A" || p.ID != "p2" {
		t.Fatalf("dequeue after restore = %s/%s err=%v, want A/p2", class, p.ID, err)
	}
	bad := impl.SchedState{Classes: []impl.DeficitClass{{Name: "X", Quantum: 0, Weight: 1}}}
	if err := restored.Restore(bad); !errors.Is(err, impl.ErrBadState) {
		t.Fatalf("broken state: want ErrBadState, got %v", err)
	}
	if got := restored.Classes(); len(got) != 1 || got[0] != "A" {
		t.Fatalf("rejected restore changed the scheduler: %v", got)
	}
}

func TestConcurrentDequeueDeliversEachPacketOnce(t *testing.T) {
	s := impl.NewScheduler(schedCfg())
	classes := []string{"A", "B", "C", "D"}
	for _, class := range classes {
		mustRegister(t, s, class, 100000)
	}
	now := time.Now()
	const perClass = 20
	for _, class := range classes {
		for i := 0; i < perClass; i++ {
			mustEnqueue(t, s, class, pkt(class+"-"+strconv.Itoa(i), 64), now)
		}
	}
	seen := make(map[string]bool, len(classes)*perClass)
	var mu sync.Mutex
	var wg sync.WaitGroup
	failures := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				p, _, err := s.Dequeue(now)
				if err != nil {
					if !errors.Is(err, impl.ErrNoPacket) {
						mu.Lock()
						failures++
						mu.Unlock()
					}
					return
				}
				mu.Lock()
				if seen[p.ID] {
					failures++
				}
				seen[p.ID] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if failures != 0 {
		t.Fatalf("failures = %d, want 0", failures)
	}
	if len(seen) != len(classes)*perClass {
		t.Fatalf("delivered = %d packets, want %d", len(seen), len(classes)*perClass)
	}
	if st := s.Stats(); st.Queued != 0 || st.QueuedBytes != 0 || st.Dequeued != uint64(len(classes)*perClass) {
		t.Fatalf("stats = %+v, want an empty queue after draining", st)
	}
}
