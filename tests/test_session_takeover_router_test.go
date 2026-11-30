package task

import (
	"errors"
	"sort"
	"strconv"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-a-23"
)

func routerCfg() impl.RouterConfig {
	return impl.RouterConfig{MaxPending: 32}
}

func mustClaim(t *testing.T, e *impl.EpochClaim, session, gateway, token string) impl.ClaimResult {
	t.Helper()
	res, err := e.Claim(session, gateway, token)
	if err != nil {
		t.Fatalf("claim %s on %s: %v", session, gateway, err)
	}
	if res.Session != impl.SessionID(session) {
		t.Fatalf("claim result session = %q, want %q", res.Session, session)
	}
	return res
}

func mustPush(t *testing.T, e *impl.EpochClaim, session, payload string) uint64 {
	t.Helper()
	seq, err := e.Push(session, payload)
	if err != nil {
		t.Fatalf("push %q to %s: %v", payload, session, err)
	}
	if seq == 0 {
		t.Fatalf("push %q returned seq 0", payload)
	}
	return seq
}

func TestClaimCreatesEpochOne(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	res := mustClaim(t, e, "s1", "g1", "tok-1")
	if res.Epoch != 1 || res.Gateway != "g1" || !res.Created {
		t.Fatalf("claim result = %+v, want epoch 1 gateway g1 created", res)
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Epoch != 1 || st.Gateway != "g1" || st.Pending != 0 || st.Acked != 0 || st.Released {
		t.Fatalf("state = %+v, want epoch 1 gateway g1 with empty pending", st)
	}
	if epoch, ok := e.Epoch("s1"); !ok || epoch != 1 {
		t.Fatalf("epoch = %d ok=%v, want 1", epoch, ok)
	}
	ss := e.Sessions()
	if len(ss) != 1 || ss[0] != "s1" {
		t.Fatalf("sessions = %v, want [s1]", ss)
	}
}

func TestClaimNewTokenIncrementsEpoch(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	res := mustClaim(t, e, "s1", "g2", "tok-2")
	if res.Epoch != 2 || res.Gateway != "g2" || res.Created {
		t.Fatalf("second claim = %+v, want epoch 2 gateway g2 not created", res)
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Epoch != 2 || st.Gateway != "g2" {
		t.Fatalf("state = %+v, want epoch 2 gateway g2", st)
	}
	if ss := e.Sessions(); len(ss) != 1 {
		t.Fatalf("sessions = %v, want a single session", ss)
	}
}

func TestFenceCurrentEpochAccepted(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	if err := e.Fence("s1", 1); err != nil {
		t.Fatalf("fence current epoch: %v", err)
	}
	mustClaim(t, e, "s1", "g2", "tok-2")
	if err := e.Fence("s1", 2); err != nil {
		t.Fatalf("fence epoch 2: %v", err)
	}
}

func TestFenceFutureEpochRejected(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	if err := e.Fence("s1", 5); !errors.Is(err, impl.ErrFutureEpoch) {
		t.Fatalf("future fence: want ErrFutureEpoch, got %v", err)
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Epoch != 1 || st.Gateway != "g1" {
		t.Fatalf("state = %+v, want the original epoch 1 claim", st)
	}
}

func TestPushAndPendingOrder(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	if seq := mustPush(t, e, "s1", "a"); seq != 1 {
		t.Fatalf("first seq = %d, want 1", seq)
	}
	if seq := mustPush(t, e, "s1", "b"); seq != 2 {
		t.Fatalf("second seq = %d, want 2", seq)
	}
	if seq := mustPush(t, e, "s1", "c"); seq != 3 {
		t.Fatalf("third seq = %d, want 3", seq)
	}
	got, err := e.Pending("s1", 10)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("pending = %d, want 3", len(got))
	}
	for i, want := range []string{"a", "b", "c"} {
		if got[i].Seq != uint64(i+1) || got[i].Payload != want || got[i].Session != "s1" {
			t.Fatalf("pending[%d] = %+v, want seq %d payload %q", i, got[i], i+1, want)
		}
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Pending != 3 || st.Acked != 0 {
		t.Fatalf("state = %+v, want pending 3 acked 0", st)
	}
}

func TestPendingHonoursLimit(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	for _, payload := range []string{"a", "b", "c"} {
		mustPush(t, e, "s1", payload)
	}
	got, err := e.Pending("s1", 2)
	if err != nil {
		t.Fatalf("pending limit 2: %v", err)
	}
	if len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 2 {
		t.Fatalf("pending limit 2 = %+v, want seq 1 and 2", got)
	}
	if zero, err := e.Pending("s1", 0); err != nil || len(zero) != 0 {
		t.Fatalf("pending limit 0 = %+v err=%v, want empty", zero, err)
	}
	if neg, err := e.Pending("s1", -1); err != nil || len(neg) != 0 {
		t.Fatalf("pending limit -1 = %+v err=%v, want empty", neg, err)
	}
	if full, err := e.Pending("s1", 10); err != nil || len(full) != 3 {
		t.Fatalf("pending limit 10 = %+v err=%v, want 3 entries", full, err)
	}
}

func TestAckRemovesFromPending(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	for _, payload := range []string{"a", "b", "c"} {
		mustPush(t, e, "s1", payload)
	}
	if err := e.Ack("s1", 2); err != nil {
		t.Fatalf("ack seq 2: %v", err)
	}
	got, err := e.Pending("s1", 10)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 3 {
		t.Fatalf("pending = %+v, want seq 1 and 3", got)
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Pending != 2 {
		t.Fatalf("pending count = %d, want 2", st.Pending)
	}
	if err := e.Ack("s1", 1); err != nil {
		t.Fatalf("ack seq 1: %v", err)
	}
	st, err = e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Acked != 2 || st.Pending != 1 {
		t.Fatalf("state = %+v, want acked 2 pending 1", st)
	}
	if err := e.Ack("s1", 3); err != nil {
		t.Fatalf("ack seq 3: %v", err)
	}
	st, err = e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Acked != 3 || st.Pending != 0 {
		t.Fatalf("state = %+v, want acked 3 pending 0", st)
	}
}

func TestReleaseClearsPending(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	mustPush(t, e, "s1", "a")
	mustPush(t, e, "s1", "b")
	if err := e.Release("s1"); err != nil {
		t.Fatalf("release: %v", err)
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if !st.Released || st.Pending != 0 {
		t.Fatalf("state = %+v, want released with empty pending", st)
	}
	if got, err := e.Pending("s1", 10); err != nil || len(got) != 0 {
		t.Fatalf("pending after release = %+v err=%v, want empty", got, err)
	}
	if err := e.Release("s1"); err != nil {
		t.Fatalf("second release: %v", err)
	}
}

func TestUnknownSessionErrors(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	if _, err := e.State("missing"); !errors.Is(err, impl.ErrUnknownSession) {
		t.Fatalf("state: want ErrUnknownSession, got %v", err)
	}
	if _, err := e.Pending("missing", 10); !errors.Is(err, impl.ErrUnknownSession) {
		t.Fatalf("pending: want ErrUnknownSession, got %v", err)
	}
	if err := e.Fence("missing", 1); !errors.Is(err, impl.ErrUnknownSession) {
		t.Fatalf("fence: want ErrUnknownSession, got %v", err)
	}
	if _, err := e.Push("missing", "a"); !errors.Is(err, impl.ErrUnknownSession) {
		t.Fatalf("push: want ErrUnknownSession, got %v", err)
	}
	if err := e.Ack("missing", 1); !errors.Is(err, impl.ErrUnknownSession) {
		t.Fatalf("ack: want ErrUnknownSession, got %v", err)
	}
	if err := e.Release("missing"); !errors.Is(err, impl.ErrUnknownSession) {
		t.Fatalf("release: want ErrUnknownSession, got %v", err)
	}
	if _, ok := e.Epoch("missing"); ok {
		t.Fatalf("epoch reported ok for an unknown session")
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	mustPush(t, e, "s1", "a")
	mustPush(t, e, "s1", "b")
	if err := e.Ack("s1", 1); err != nil {
		t.Fatalf("ack: %v", err)
	}
	snap := e.Snapshot()
	if len(snap) != 1 || snap[0].Session != "s1" || snap[0].Epoch != 1 {
		t.Fatalf("snapshot = %+v, want a single epoch 1 record", snap)
	}

	restored := impl.NewEpochClaim(routerCfg())
	if err := restored.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	st, err := restored.State("s1")
	if err != nil {
		t.Fatalf("state after restore: %v", err)
	}
	if st.Epoch != 1 || st.Gateway != "g1" || st.Acked != 1 || st.Pending != 1 {
		t.Fatalf("restored state = %+v, want epoch 1 gateway g1 acked 1 pending 1", st)
	}
	got, err := restored.Pending("s1", 10)
	if err != nil {
		t.Fatalf("pending after restore: %v", err)
	}
	if len(got) != 1 || got[0].Seq != 2 || got[0].Payload != "b" {
		t.Fatalf("restored pending = %+v, want seq 2 payload b", got)
	}
	if ss := restored.Sessions(); len(ss) != 1 || ss[0] != "s1" {
		t.Fatalf("sessions after restore = %v, want [s1]", ss)
	}
}

func TestSnapshotIsCopy(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	mustPush(t, e, "s1", "a")
	snap := e.Snapshot()
	if len(snap) != 1 || len(snap[0].Envelopes) != 1 {
		t.Fatalf("snapshot = %+v, want one record with one envelope", snap)
	}
	snap[0].Epoch = 99
	snap[0].Gateway = "hacked"
	snap[0].Envelopes[0].Payload = "hacked"
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Epoch != 1 || st.Gateway != "g1" {
		t.Fatalf("state = %+v, want epoch 1 gateway g1 after mutating the snapshot", st)
	}
	got, err := e.Pending("s1", 10)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(got) != 1 || got[0].Payload != "a" {
		t.Fatalf("pending = %+v, want payload a after mutating the snapshot", got)
	}
}

func TestSessionsSorted(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s3", "g1", "t3")
	mustClaim(t, e, "s1", "g1", "t1")
	mustClaim(t, e, "s2", "g1", "t2")
	got := e.Sessions()
	want := []impl.SessionID{"s1", "s2", "s3"}
	if len(got) != len(want) {
		t.Fatalf("sessions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sessions = %v, want %v", got, want)
		}
	}
}

func TestConcurrentPushUniqueSeq(t *testing.T) {
	e := impl.NewEpochClaim(impl.RouterConfig{MaxPending: 64})
	mustClaim(t, e, "s1", "g1", "tok-1")
	const workers = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	seqs := make([]uint64, 0, workers)
	failures := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			seq, err := e.Push("s1", "p"+strconv.Itoa(i))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures++
				return
			}
			seqs = append(seqs, seq)
		}(i)
	}
	wg.Wait()
	if failures != 0 {
		t.Fatalf("failed pushes = %d, want 0", failures)
	}
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	for i, seq := range seqs {
		if seq != uint64(i+1) {
			t.Fatalf("seqs = %v, want the contiguous range 1..%d", seqs, workers)
		}
	}
	got, err := e.Pending("s1", 100)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(got) != workers {
		t.Fatalf("pending = %d, want %d", len(got), workers)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Seq >= got[i].Seq {
			t.Fatalf("pending is not ordered by seq: %+v", got)
		}
	}
}

func TestRestoreRejectsBadRecord(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	bad := []impl.SessionRecord{{Session: "s9", Epoch: 0, Gateway: "g9"}}
	if err := e.Restore(bad); !errors.Is(err, impl.ErrBadRecord) {
		t.Fatalf("bad record: want ErrBadRecord, got %v", err)
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Epoch != 1 || st.Gateway != "g1" {
		t.Fatalf("state = %+v, want the original session to stay intact", st)
	}
	if ss := e.Sessions(); len(ss) != 1 || ss[0] != "s1" {
		t.Fatalf("sessions = %v, want [s1]", ss)
	}
}

func TestStateReportsGatewayAndAck(t *testing.T) {
	e := impl.NewEpochClaim(routerCfg())
	mustClaim(t, e, "s1", "g1", "tok-1")
	mustPush(t, e, "s1", "a")
	mustPush(t, e, "s1", "b")
	if err := e.Ack("s1", 1); err != nil {
		t.Fatalf("ack: %v", err)
	}
	st, err := e.State("s1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st.Epoch != 1 || st.Gateway != "g1" || st.Acked != 1 || st.Pending != 1 || st.Released {
		t.Fatalf("state = %+v, want epoch 1 gateway g1 acked 1 pending 1", st)
	}
	got, err := e.Pending("s1", 10)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(got) != 1 || got[0].Seq != 2 {
		t.Fatalf("pending = %+v, want only seq 2", got)
	}
}
