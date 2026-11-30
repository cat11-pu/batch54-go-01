package task

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	impl "gsb/batch54-go-game-c-16"
)

func baseConfig() impl.PushConfig {
	return impl.PushConfig{
		BaseDelay:     time.Second,
		Factor:        2,
		Cap:           8 * time.Second,
		JitterPercent: 0,
		MaxRetries:    5,
		RingBytes:     impl.MinRingBytes,
	}
}

func newSession(t *testing.T) *impl.PushSession {
	t.Helper()
	s := impl.NewPushSession()
	if s == nil {
		t.Fatalf("NewPushSession returned nil")
	}
	return s
}

func mkFrame(seq uint64, pts int64, key bool, size int) impl.EncodedFrame {
	return impl.EncodedFrame{Seq: seq, PTS: pts, DTS: pts, Keyframe: key, Data: make([]byte, size)}
}

func TestStartValidatesConfig(t *testing.T) {
	s := newSession(t)
	bad := []impl.PushConfig{
		{},
		{BaseDelay: time.Second, Factor: 2, Cap: 8 * time.Second, MaxRetries: 5, RingBytes: 1024},
		{BaseDelay: time.Second, Factor: 0.5, Cap: 8 * time.Second, MaxRetries: 5, RingBytes: impl.MinRingBytes},
		{BaseDelay: time.Second, Factor: 2, Cap: 8 * time.Second, MaxRetries: 0, RingBytes: impl.MinRingBytes},
		{BaseDelay: time.Second, Factor: 2, Cap: 8 * time.Second, JitterPercent: 80, MaxRetries: 5, RingBytes: impl.MinRingBytes},
		{BaseDelay: 2 * time.Second, Factor: 2, Cap: time.Second, MaxRetries: 5, RingBytes: impl.MinRingBytes},
	}
	for i, cfg := range bad {
		if err := s.Start(cfg); !errors.Is(err, impl.ErrInvalidConfig) {
			t.Fatalf("config %d: want ErrInvalidConfig, got %v", i, err)
		}
	}
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start with valid config: %v", err)
	}
	if got := s.State(); got != impl.StateStreaming {
		t.Fatalf("want state %q, got %q", impl.StateStreaming, got)
	}
}

func TestStartTwiceRejected(t *testing.T) {
	s := newSession(t)
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := s.Start(baseConfig()); !errors.Is(err, impl.ErrAlreadyStarted) {
		t.Fatalf("want ErrAlreadyStarted, got %v", err)
	}
	if got := s.State(); got != impl.StateStreaming {
		t.Fatalf("want streaming after rejected restart, got %q", got)
	}
	if got := s.Stats().State; got != impl.StateStreaming {
		t.Fatalf("want stats state streaming, got %q", got)
	}
}

func TestOnDisconnectBeforeStart(t *testing.T) {
	s := newSession(t)
	if _, err := s.OnDisconnect("network reset"); !errors.Is(err, impl.ErrNotStreaming) {
		t.Fatalf("want ErrNotStreaming, got %v", err)
	}
	if got := s.State(); got != impl.StateIdle {
		t.Fatalf("want idle state, got %q", got)
	}
}

func TestOnDisconnectBackoffSequence(t *testing.T) {
	s := newSession(t)
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start: %v", err)
	}
	wantDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	for i, want := range wantDelays {
		plan, err := s.OnDisconnect("rtmp timeout")
		if err != nil {
			t.Fatalf("disconnect %d: %v", i, err)
		}
		if !plan.Reconnect {
			t.Fatalf("disconnect %d: want reconnect", i)
		}
		if plan.Attempt != i+1 {
			t.Fatalf("disconnect %d: want attempt %d, got %d", i, i+1, plan.Attempt)
		}
		if plan.Delay != want {
			t.Fatalf("disconnect %d: want delay %v, got %v", i, want, plan.Delay)
		}
	}
	if got := s.Stats().Retries; got != 3 {
		t.Fatalf("want 3 retries recorded, got %d", got)
	}
}

func TestOnDisconnectMaxRetriesExhausted(t *testing.T) {
	s := newSession(t)
	cfg := baseConfig()
	cfg.MaxRetries = 2
	if err := s.Start(cfg); err != nil {
		t.Fatalf("start: %v", err)
	}
	if plan, err := s.OnDisconnect("x"); err != nil || !plan.Reconnect {
		t.Fatalf("first disconnect: want reconnect, got %+v err=%v", plan, err)
	}
	if plan, err := s.OnDisconnect("x"); err != nil || !plan.Reconnect {
		t.Fatalf("second disconnect: want reconnect, got %+v err=%v", plan, err)
	}
	plan, err := s.OnDisconnect("x")
	if err != nil {
		t.Fatalf("third disconnect: %v", err)
	}
	if plan.Reconnect {
		t.Fatalf("want reconnect false after exceeding retries, got %+v", plan)
	}
	if got := s.State(); got != impl.StateStopped {
		t.Fatalf("want stopped state, got %q", got)
	}
}

func TestOnDisconnectJitterApplied(t *testing.T) {
	s := newSession(t)
	cfg := baseConfig()
	cfg.JitterPercent = 20
	if err := s.Start(cfg); err != nil {
		t.Fatalf("start: %v", err)
	}
	plan, err := s.OnDisconnect("jitter")
	if err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if plan.Delay != 1200*time.Millisecond {
		t.Fatalf("want jittered delay 1.2s, got %v", plan.Delay)
	}
}

func TestOnConnectedWithoutDisconnect(t *testing.T) {
	s := newSession(t)
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, err := s.OnConnected("sess-1"); !errors.Is(err, impl.ErrNotReconnecting) {
		t.Fatalf("want ErrNotReconnecting, got %v", err)
	}
}

func TestOnConnectedResetsRetriesAndResendsHeaders(t *testing.T) {
	s := newSession(t)
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := s.Enqueue(mkFrame(1, 0, true, 100)); err != nil {
		t.Fatalf("enqueue idr: %v", err)
	}
	if got := s.DrainReady(); len(got) != 1 {
		t.Fatalf("want 1 drained frame, got %d", len(got))
	}
	if _, err := s.OnDisconnect("lost"); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if err := s.Enqueue(mkFrame(2, 40, true, 100)); err != nil {
		t.Fatalf("enqueue during outage: %v", err)
	}
	action, err := s.OnConnected("sess-1")
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if action.SessionID != "sess-1" {
		t.Fatalf("want session sess-1, got %q", action.SessionID)
	}
	if !action.ResendSequenceHeader {
		t.Fatalf("want sequence header resent")
	}
	if action.FromSeq != 2 || action.Frames != 1 {
		t.Fatalf("want resume from seq 2 with 1 frame, got %d/%d", action.FromSeq, action.Frames)
	}
	if got := s.Stats().Retries; got != 0 {
		t.Fatalf("want retries reset to 0, got %d", got)
	}
	if got := s.State(); got != impl.StateStreaming {
		t.Fatalf("want streaming after connect, got %q", got)
	}
}

func TestEnqueueRejectsOversizeFrame(t *testing.T) {
	s := newSession(t)
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := s.Enqueue(mkFrame(1, 0, true, impl.MinRingBytes+1)); !errors.Is(err, impl.ErrFrameTooLarge) {
		t.Fatalf("want ErrFrameTooLarge, got %v", err)
	}
	if err := s.Enqueue(mkFrame(2, 40, true, 0)); !errors.Is(err, impl.ErrInvalidFrame) {
		t.Fatalf("want ErrInvalidFrame, got %v", err)
	}
	if n := s.QueuedFrames(); n != 0 {
		t.Fatalf("want empty ring, got %d", n)
	}
}

func TestEnqueueEvictsOldestAndCountsDropped(t *testing.T) {
	s := newSession(t)
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := s.Enqueue(mkFrame(uint64(i+1), int64(i*40), true, 1500)); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	if n := s.QueuedFrames(); n != 2 {
		t.Fatalf("want 2 frames kept, got %d", n)
	}
	stats := s.Stats()
	if stats.Dropped != 1 {
		t.Fatalf("want 1 dropped frame, got %d", stats.Dropped)
	}
	if stats.QueuedBytes != 3000 {
		t.Fatalf("want 3000 queued bytes, got %d", stats.QueuedBytes)
	}
}

func TestEnqueueRejectsTimestampRewind(t *testing.T) {
	s := newSession(t)
	if err := s.Start(baseConfig()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := s.Enqueue(mkFrame(1, 1000, true, 100)); err != nil {
		t.Fatalf("enqueue 1000: %v", err)
	}
	if err := s.Enqueue(mkFrame(2, 900, true, 100)); !errors.Is(err, impl.ErrTimestampRewind) {
		t.Fatalf("want ErrTimestampRewind, got %v", err)
	}
	if err := s.Enqueue(mkFrame(3, 1000, true, 100)); err != nil {
		t.Fatalf("equal pts must be accepted: %v", err)
	}
	if n := s.QueuedFrames(); n != 2 {
		t.Fatalf("want 2 frames queued, got %d", n)
	}
}

func TestDrainReadySkipsUntilKeyframe(t *testing.T) {
	s := newSession(t)
	cfg := baseConfig()
	cfg.RingBytes = 1 << 20
	if err := s.Start(cfg); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := s.Enqueue(mkFrame(1, 0, true, 100)); err != nil {
		t.Fatalf("enqueue idr: %v", err)
	}
	if err := s.Enqueue(mkFrame(2, 40, false, 100)); err != nil {
		t.Fatalf("enqueue p2: %v", err)
	}
	if err := s.Enqueue(mkFrame(3, 80, false, 100)); err != nil {
		t.Fatalf("enqueue p3: %v", err)
	}
	got := s.DrainReady()
	if len(got) != 3 {
		t.Fatalf("want 3 frames drained, got %d", len(got))
	}
	if got[0].Seq != 1 || got[2].Seq != 3 {
		t.Fatalf("want seq order 1..3, got %d..%d", got[0].Seq, got[2].Seq)
	}
	if n := s.Stats().Sent; n != 3 {
		t.Fatalf("want 3 sent, got %d", n)
	}
	if err := s.Enqueue(mkFrame(4, 120, false, 100)); err != nil {
		t.Fatalf("enqueue p4: %v", err)
	}
	if got := s.DrainReady(); len(got) != 0 {
		t.Fatalf("want no frame while head is not a keyframe, got %d", len(got))
	}
	if n := s.Stats().Dropped; n != 1 {
		t.Fatalf("want 1 dropped mid-gop frame, got %d", n)
	}
	if n := s.QueuedFrames(); n != 0 {
		t.Fatalf("want empty ring, got %d", n)
	}
	if _, err := s.OnDisconnect("lost"); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if got := s.DrainReady(); len(got) != 0 {
		t.Fatalf("want no drain while reconnecting, got %d", len(got))
	}
}

func TestSetRingCapValidation(t *testing.T) {
	s := newSession(t)
	cfg := baseConfig()
	cfg.RingBytes = 8192
	if err := s.Start(cfg); err != nil {
		t.Fatalf("start: %v", err)
	}
	for i := 0; i < 4; i++ {
		if err := s.Enqueue(mkFrame(uint64(i+1), int64(i*40), true, 1500)); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	if n := s.QueuedFrames(); n != 4 {
		t.Fatalf("want 4 queued frames, got %d", n)
	}
	if err := s.SetRingCap(1024); !errors.Is(err, impl.ErrInvalidRingCap) {
		t.Fatalf("want ErrInvalidRingCap, got %v", err)
	}
	if err := s.SetRingCap(impl.MinRingBytes); err != nil {
		t.Fatalf("shrink ring: %v", err)
	}
	stats := s.Stats()
	if stats.QueuedBytes > impl.MinRingBytes {
		t.Fatalf("want queued bytes <= %d, got %d", impl.MinRingBytes, stats.QueuedBytes)
	}
	if stats.QueuedBytes != 3000 || stats.Queued != 2 {
		t.Fatalf("want 2 frames/3000 bytes kept, got %d/%d", stats.Queued, stats.QueuedBytes)
	}
	if stats.Dropped != 2 {
		t.Fatalf("want 2 dropped frames, got %d", stats.Dropped)
	}
}

func TestSnapshotRestoreKeepsRing(t *testing.T) {
	s := newSession(t)
	cfg := baseConfig()
	cfg.RingBytes = 1 << 20
	if err := s.Start(cfg); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := s.Enqueue(mkFrame(1, 0, true, 100)); err != nil {
		t.Fatalf("enqueue idr: %v", err)
	}
	if err := s.Enqueue(mkFrame(2, 40, false, 100)); err != nil {
		t.Fatalf("enqueue p2: %v", err)
	}
	snap := s.Snapshot()
	if len(snap.Ring) != 2 {
		t.Fatalf("want 2 frames in snapshot, got %d", len(snap.Ring))
	}
	if got := s.DrainReady(); len(got) != 2 {
		t.Fatalf("want 2 drained, got %d", len(got))
	}
	if err := s.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if n := s.QueuedFrames(); n != 2 {
		t.Fatalf("want 2 frames after restore, got %d", n)
	}
	if n := s.Stats().Sent; n != 0 {
		t.Fatalf("want sent reset after restore, got %d", n)
	}
	if got := s.State(); got != impl.StateStreaming {
		t.Fatalf("want streaming after restore, got %q", got)
	}
	got := s.DrainReady()
	if len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 2 {
		t.Fatalf("want replay of seq 1,2, got %+v", got)
	}
}

func TestConcurrentEnqueueAndDrain(t *testing.T) {
	s := newSession(t)
	cfg := baseConfig()
	cfg.RingBytes = 1 << 20
	if err := s.Start(cfg); err != nil {
		t.Fatalf("start: %v", err)
	}
	const frames = 60
	for i := 0; i < frames; i++ {
		if err := s.Enqueue(mkFrame(uint64(i+1), int64(i*40), true, 100)); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	var total int64
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				got := s.DrainReady()
				if len(got) == 0 {
					return
				}
				atomic.AddInt64(&total, int64(len(got)))
			}
		}()
	}
	wg.Wait()
	if total != frames {
		t.Fatalf("want %d frames drained in total, got %d", frames, total)
	}
	if n := s.Stats().Sent; n != frames {
		t.Fatalf("want %d sent, got %d", frames, n)
	}
	if n := s.QueuedFrames(); n != 0 {
		t.Fatalf("want empty ring, got %d", n)
	}
}
