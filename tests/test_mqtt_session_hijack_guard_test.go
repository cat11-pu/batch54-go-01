package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-r2"
)

func mustResume(t *testing.T, g *impl.SessionGuard, clientID, sessionID string) impl.SessionState {
	t.Helper()
	state, err := g.Resume(clientID, sessionID, false)
	if err != nil {
		t.Fatalf("Resume(%q, %q): %v", clientID, sessionID, err)
	}
	return state
}

func mustEnqueue(t *testing.T, g *impl.SessionGuard, clientID string, packetID uint16, at time.Time) {
	t.Helper()
	msg := impl.QueuedMessage{PacketID: packetID, Topic: "telemetry", Payload: []byte("data"), QoS: 1, EnqueuedAt: at}
	if err := g.Enqueue(clientID, msg); err != nil {
		t.Fatalf("Enqueue(%q, %d): %v", clientID, packetID, err)
	}
}

func TestResumeCreatesSession(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	state, err := g.Resume("client-a", "sess-1", false)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if state.ClientID != "client-a" || state.SessionID != "sess-1" {
		t.Fatalf("state = %+v, want client-a/sess-1", state)
	}
	if state.CleanStart || state.Queued != 0 || state.Inflight != 0 {
		t.Fatalf("state = %+v, want clean start false and empty queues", state)
	}
	if got := g.Stats().Sessions; got != 1 {
		t.Fatalf("Stats.Sessions = %d, want 1", got)
	}
	again := mustResume(t, g, "client-a", "sess-1")
	if again.Queued != 0 || again.Inflight != 0 {
		t.Fatalf("repeated Resume = %+v, want empty queues", again)
	}
	if got := g.Stats().Sessions; got != 1 {
		t.Fatalf("Stats.Sessions = %d, want 1", got)
	}
}

func TestResumeKeepsQueuedMessages(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	mustResume(t, g, "client-a", "sess-1")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 1, now.Add(-2*time.Minute))
	mustEnqueue(t, g, "client-a", 2, now.Add(-time.Minute))
	state := mustResume(t, g, "client-a", "sess-1")
	if state.SessionID != "sess-1" || state.Queued != 2 || state.Inflight != 0 {
		t.Fatalf("resumed state = %+v, want sess-1 with 2 queued", state)
	}
	if got := g.Stats().Queued; got != 2 {
		t.Fatalf("Stats.Queued = %d, want 2", got)
	}
}

func TestResumeRejectsForeignSessionID(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	mustResume(t, g, "client-a", "sess-1")
	mustEnqueue(t, g, "client-a", 1, time.Now())
	if _, err := g.Resume("client-a", "sess-2", false); !errors.Is(err, impl.ErrSessionOwnership) {
		t.Fatalf("want ErrSessionOwnership, got %v", err)
	}
	if got := g.Stats().HijackRejected; got != 1 {
		t.Fatalf("Stats.HijackRejected = %d, want 1", got)
	}
	if got := g.Stats().Sessions; got != 1 {
		t.Fatalf("Stats.Sessions = %d, want 1", got)
	}
	if queued, inflight, err := g.Pending("client-a"); err != nil || queued != 1 || inflight != 0 {
		t.Fatalf("Pending = %d/%d err=%v, want 1/0", queued, inflight, err)
	}
}

func TestEnqueueRequiresSession(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	msg := impl.QueuedMessage{PacketID: 1, Topic: "telemetry", EnqueuedAt: time.Now()}
	if err := g.Enqueue("client-ghost", msg); !errors.Is(err, impl.ErrNoSession) {
		t.Fatalf("want ErrNoSession, got %v", err)
	}
	if got := g.Stats().Sessions; got != 0 {
		t.Fatalf("Stats.Sessions = %d, want 0", got)
	}
}

func TestEnqueueRejectsZeroPacketID(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	mustResume(t, g, "client-a", "sess-1")
	msg := impl.QueuedMessage{PacketID: 0, Topic: "telemetry", EnqueuedAt: time.Now()}
	if err := g.Enqueue("client-a", msg); !errors.Is(err, impl.ErrBadPacket) {
		t.Fatalf("want ErrBadPacket, got %v", err)
	}
	if queued, inflight, err := g.Pending("client-a"); err != nil || queued != 0 || inflight != 0 {
		t.Fatalf("Pending = %d/%d err=%v, want 0/0", queued, inflight, err)
	}
}

func TestEnqueueRespectsQueueCap(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 2, TTL: time.Minute})
	mustResume(t, g, "client-a", "sess-1")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 1, now)
	mustEnqueue(t, g, "client-a", 2, now)
	msg := impl.QueuedMessage{PacketID: 3, Topic: "telemetry", EnqueuedAt: now}
	if err := g.Enqueue("client-a", msg); !errors.Is(err, impl.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull, got %v", err)
	}
	if queued, inflight, err := g.Pending("client-a"); err != nil || queued != 2 || inflight != 0 {
		t.Fatalf("Pending = %d/%d err=%v, want 2/0", queued, inflight, err)
	}
	stats := g.Stats()
	if stats.Queued != 2 {
		t.Fatalf("Stats.Queued = %d, want 2", stats.Queued)
	}
	if stats.Dropped != 1 {
		t.Fatalf("Stats.Dropped = %d, want 1", stats.Dropped)
	}
}

func TestDrainMovesQueueToInflightInOrder(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	mustResume(t, g, "client-a", "sess-1")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 5, now)
	mustEnqueue(t, g, "client-a", 6, now)
	mustEnqueue(t, g, "client-a", 7, now)
	drained, err := g.Drain("client-a")
	if err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if len(drained) != 3 {
		t.Fatalf("drained %d messages, want 3", len(drained))
	}
	for i, want := range []uint16{5, 6, 7} {
		if drained[i].PacketID != want {
			t.Fatalf("drained[%d].PacketID = %d, want %d", i, drained[i].PacketID, want)
		}
	}
	if queued, inflight, err := g.Pending("client-a"); err != nil || queued != 0 || inflight != 3 {
		t.Fatalf("Pending = %d/%d err=%v, want 0/3", queued, inflight, err)
	}
	if got := g.Stats().Inflight; got != 3 {
		t.Fatalf("Stats.Inflight = %d, want 3", got)
	}
	empty, err := g.Drain("client-a")
	if err != nil {
		t.Fatalf("second Drain: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("second Drain returned %d messages, want 0", len(empty))
	}
}

func TestAckRemovesInflightPacket(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	mustResume(t, g, "client-a", "sess-1")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 1, now)
	mustEnqueue(t, g, "client-a", 2, now)
	mustEnqueue(t, g, "client-a", 3, now)
	if _, err := g.Drain("client-a"); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if err := g.Ack("client-a", 2); err != nil {
		t.Fatalf("Ack 2: %v", err)
	}
	pending, err := g.Inflight("client-a")
	if err != nil {
		t.Fatalf("Inflight: %v", err)
	}
	if len(pending) != 2 || pending[0] != 1 || pending[1] != 3 {
		t.Fatalf("inflight = %v, want [1 3]", pending)
	}
	if err := g.Ack("client-a", 2); !errors.Is(err, impl.ErrUnknownPacket) {
		t.Fatalf("second Ack 2: want ErrUnknownPacket, got %v", err)
	}
	if err := g.Ack("client-a", 9); !errors.Is(err, impl.ErrUnknownPacket) {
		t.Fatalf("Ack 9: want ErrUnknownPacket, got %v", err)
	}
}

func TestPendingReportsCounts(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Minute})
	mustResume(t, g, "client-a", "sess-1")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 1, now)
	mustEnqueue(t, g, "client-a", 2, now)
	queued, inflight, err := g.Pending("client-a")
	if err != nil || queued != 2 || inflight != 0 {
		t.Fatalf("Pending = %d/%d err=%v, want 2/0", queued, inflight, err)
	}
	if _, err := g.Drain("client-a"); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	queued, inflight, err = g.Pending("client-a")
	if err != nil || queued != 0 || inflight != 2 {
		t.Fatalf("Pending = %d/%d err=%v, want 0/2", queued, inflight, err)
	}
	if _, _, err := g.Pending("client-ghost"); !errors.Is(err, impl.ErrNoSession) {
		t.Fatalf("Pending ghost: want ErrNoSession, got %v", err)
	}
}

func TestSweepExpiresOldQueuedMessages(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Hour})
	mustResume(t, g, "client-a", "sess-1")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 1, now.Add(-2*time.Hour))
	mustEnqueue(t, g, "client-a", 2, now.Add(-30*time.Minute))
	evicted := g.Sweep(time.Now())
	if len(evicted) != 0 {
		t.Fatalf("evicted = %v, want none", evicted)
	}
	if queued, inflight, err := g.Pending("client-a"); err != nil || queued != 1 || inflight != 0 {
		t.Fatalf("Pending = %d/%d err=%v, want 1/0", queued, inflight, err)
	}
	if got := g.Stats().Expired; got != 1 {
		t.Fatalf("Stats.Expired = %d, want 1", got)
	}
	if got := g.Stats().Sessions; got != 1 {
		t.Fatalf("Stats.Sessions = %d, want 1", got)
	}
}

func TestSweepEvictsIdleSessions(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Hour})
	mustResume(t, g, "client-a", "sess-a")
	mustResume(t, g, "client-b", "sess-b")
	mustResume(t, g, "client-c", "sess-c")
	mustEnqueue(t, g, "client-c", 9, time.Now().Add(-10*time.Minute))
	if _, err := g.Drain("client-c"); err != nil {
		t.Fatalf("Drain client-c: %v", err)
	}
	evicted := g.Sweep(time.Now().Add(2 * time.Hour))
	if len(evicted) != 2 {
		t.Fatalf("evicted %d sessions, want 2: %v", len(evicted), evicted)
	}
	if evicted[0] != "client-a" || evicted[1] != "client-b" {
		t.Fatalf("evicted = %v, want [client-a client-b]", evicted)
	}
	if got := g.Stats().Sessions; got != 1 {
		t.Fatalf("Stats.Sessions = %d, want 1", got)
	}
	if queued, inflight, err := g.Pending("client-c"); err != nil || queued != 0 || inflight != 1 {
		t.Fatalf("Pending client-c = %d/%d err=%v, want 0/1", queued, inflight, err)
	}
}

func TestStatsAggregatesCounters(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 2, TTL: time.Hour})
	mustResume(t, g, "client-a", "sess-a")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 1, now)
	mustEnqueue(t, g, "client-a", 2, now)
	msg := impl.QueuedMessage{PacketID: 3, Topic: "telemetry", EnqueuedAt: now}
	if err := g.Enqueue("client-a", msg); !errors.Is(err, impl.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull, got %v", err)
	}
	if _, err := g.Drain("client-a"); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if err := g.Ack("client-a", 1); err != nil {
		t.Fatalf("Ack: %v", err)
	}
	if _, err := g.Resume("client-a", "sess-other", false); !errors.Is(err, impl.ErrSessionOwnership) {
		t.Fatalf("want ErrSessionOwnership, got %v", err)
	}
	mustResume(t, g, "client-b", "sess-b")
	stats := g.Stats()
	if stats.Sessions != 2 {
		t.Fatalf("Stats.Sessions = %d, want 2", stats.Sessions)
	}
	if stats.Queued != 0 || stats.Inflight != 1 {
		t.Fatalf("stats queued/inflight = %d/%d, want 0/1", stats.Queued, stats.Inflight)
	}
	if stats.Duplicates != 0 {
		t.Fatalf("Stats.Duplicates = %d, want 0", stats.Duplicates)
	}
	if stats.Dropped != 1 {
		t.Fatalf("Stats.Dropped = %d, want 1", stats.Dropped)
	}
	if stats.Expired != 0 {
		t.Fatalf("Stats.Expired = %d, want 0", stats.Expired)
	}
	if stats.HijackRejected != 1 {
		t.Fatalf("Stats.HijackRejected = %d, want 1", stats.HijackRejected)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Hour})
	mustResume(t, g, "client-a", "sess-a")
	now := time.Now()
	mustEnqueue(t, g, "client-a", 1, now.Add(-5*time.Minute))
	mustEnqueue(t, g, "client-a", 2, now.Add(-4*time.Minute))
	mustEnqueue(t, g, "client-a", 3, now.Add(-3*time.Minute))
	if _, err := g.Drain("client-a"); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if err := g.Ack("client-a", 2); err != nil {
		t.Fatalf("Ack: %v", err)
	}
	mustEnqueue(t, g, "client-a", 4, now.Add(-2*time.Minute))
	before := g.Stats()
	data, err := g.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("Snapshot returned empty data")
	}
	restored := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Hour})
	if err := restored.Restore(data); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if after := restored.Stats(); after != before {
		t.Fatalf("stats after restore = %+v, want %+v", after, before)
	}
	if queued, inflight, err := restored.Pending("client-a"); err != nil || queued != 1 || inflight != 2 {
		t.Fatalf("Pending = %d/%d err=%v, want 1/2", queued, inflight, err)
	}
	inflight, err := restored.Inflight("client-a")
	if err != nil {
		t.Fatalf("Inflight: %v", err)
	}
	if len(inflight) != 2 || inflight[0] != 1 || inflight[1] != 3 {
		t.Fatalf("inflight = %v, want [1 3]", inflight)
	}
	if err := restored.Ack("client-a", 2); !errors.Is(err, impl.ErrUnknownPacket) {
		t.Fatalf("Ack restored 2: want ErrUnknownPacket, got %v", err)
	}
	drained, err := restored.Drain("client-a")
	if err != nil {
		t.Fatalf("Drain after restore: %v", err)
	}
	if len(drained) != 1 || drained[0].PacketID != 4 || drained[0].Topic != "telemetry" {
		t.Fatalf("drained after restore = %+v, want packet 4", drained)
	}
	if err := restored.Ack("client-a", 1); err != nil {
		t.Fatalf("Ack 1: %v", err)
	}
	if err := restored.Ack("client-a", 3); err != nil {
		t.Fatalf("Ack 3: %v", err)
	}
	if pending, _ := restored.Inflight("client-a"); len(pending) != 1 || pending[0] != 4 {
		t.Fatalf("inflight after acks = %v, want [4]", pending)
	}
}

func TestRestoreRejectsCorruptSnapshot(t *testing.T) {
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: 10, TTL: time.Hour})
	mustResume(t, g, "client-a", "sess-a")
	mustEnqueue(t, g, "client-a", 1, time.Now())
	if err := g.Restore(nil); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("Restore(nil): want ErrCorruptSnapshot, got %v", err)
	}
	if err := g.Restore([]byte("{broken")); !errors.Is(err, impl.ErrCorruptSnapshot) {
		t.Fatalf("Restore(broken): want ErrCorruptSnapshot, got %v", err)
	}
	if queued, inflight, err := g.Pending("client-a"); err != nil || queued != 1 || inflight != 0 {
		t.Fatalf("Pending after failed restore = %d/%d err=%v, want 1/0", queued, inflight, err)
	}
	if got := g.Stats().Sessions; got != 1 {
		t.Fatalf("Stats.Sessions = %d, want 1", got)
	}
}

func TestConcurrentEnqueueRespectsCap(t *testing.T) {
	const capPerClient = 50
	g := impl.NewSessionGuard(impl.SessionPolicy{MaxQueuedPerClient: capPerClient, TTL: time.Hour})
	mustResume(t, g, "client-a", "sess-a")
	const workers = 8
	const rounds = 10
	success := make([]int, workers)
	full := make([]int, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < rounds; j++ {
				packetID := uint16(idx*rounds + j + 1)
				msg := impl.QueuedMessage{PacketID: packetID, Topic: "telemetry", EnqueuedAt: time.Now()}
				switch err := g.Enqueue("client-a", msg); {
				case err == nil:
					success[idx]++
				case errors.Is(err, impl.ErrQueueFull):
					full[idx]++
				}
			}
		}(i)
	}
	wg.Wait()
	totalSuccess := 0
	totalFull := 0
	for i := 0; i < workers; i++ {
		totalSuccess += success[i]
		totalFull += full[i]
	}
	if totalSuccess != capPerClient {
		t.Fatalf("successful enqueues = %d, want %d", totalSuccess, capPerClient)
	}
	if totalFull != workers*rounds-capPerClient {
		t.Fatalf("queue-full rejections = %d, want %d", totalFull, workers*rounds-capPerClient)
	}
	if queued, inflight, err := g.Pending("client-a"); err != nil || queued != capPerClient || inflight != 0 {
		t.Fatalf("Pending = %d/%d err=%v, want %d/0", queued, inflight, err, capPerClient)
	}
	stats := g.Stats()
	if stats.Queued != capPerClient {
		t.Fatalf("Stats.Queued = %d, want %d", stats.Queued, capPerClient)
	}
	if stats.Dropped != workers*rounds-capPerClient {
		t.Fatalf("Stats.Dropped = %d, want %d", stats.Dropped, workers*rounds-capPerClient)
	}
}
