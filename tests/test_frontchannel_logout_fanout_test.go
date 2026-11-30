package task

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-01"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newFanout(clock *testClock) *impl.LogoutFanout {
	return impl.NewLogoutFanout(impl.NewMemoryStore(), clock.Now)
}

func mustRegister(t *testing.T, f *impl.LogoutFanout, sid string, rps ...string) {
	t.Helper()
	if err := f.RegisterSession(sid, rps); err != nil {
		t.Fatalf("register %q: %v", sid, err)
	}
}

func mustIssue(t *testing.T, f *impl.LogoutFanout, sid string) impl.LogoutToken {
	t.Helper()
	tok, err := f.Issue(sid)
	if err != nil {
		t.Fatalf("issue %q: %v", sid, err)
	}
	return tok
}

func mustFanout(t *testing.T, f *impl.LogoutFanout, sid string) impl.DeliveryReport {
	t.Helper()
	rep, err := f.Fanout(sid)
	if err != nil {
		t.Fatalf("fanout %q: %v", sid, err)
	}
	return rep
}

func TestRegisterSessionRejectsEmptySID(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	err := f.RegisterSession("", []string{"rp-a"})
	if !errors.Is(err, impl.ErrInvalidSession) {
		t.Fatalf("want ErrInvalidSession, got %v", err)
	}
}

func TestRegisterSessionRejectsDuplicate(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a")
	err := f.RegisterSession("sid-1", []string{"rp-b"})
	if !errors.Is(err, impl.ErrSessionExists) {
		t.Fatalf("want ErrSessionExists, got %v", err)
	}
}

func TestRegisterSessionRejectsEmptyRP(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	err := f.RegisterSession("sid-1", []string{"rp-a", ""})
	if !errors.Is(err, impl.ErrInvalidRP) {
		t.Fatalf("want ErrInvalidRP, got %v", err)
	}
}

func TestRegisterSessionNormalizesRPs(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-c", "rp-a", "rp-c", "rp-b")
	got := f.RPs("sid-1")
	want := []string{"rp-a", "rp-b", "rp-c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
}

func TestRegisterSessionAcceptsThirtyTwoRPs(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	rps := make([]string, 0, 32)
	for i := 0; i < 32; i++ {
		rps = append(rps, fmt.Sprintf("rp-%02d", i))
	}
	if err := f.RegisterSession("sid-1", rps); err != nil {
		t.Fatalf("register 32 rps: %v", err)
	}
	if got := len(f.RPs("sid-1")); got != 32 {
		t.Fatalf("want 32 rps, got %d", got)
	}
}

func TestIssueRequiresRegisteredSession(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	_, err := f.Issue("missing")
	if !errors.Is(err, impl.ErrSessionNotFound) {
		t.Fatalf("want ErrSessionNotFound, got %v", err)
	}
}

func TestIssueFillsTokenFields(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-c", "rp-a", "rp-b")
	tok := mustIssue(t, f, "sid-1")
	if tok.Issuer != impl.LogoutIssuer {
		t.Fatalf("issuer: want %q, got %q", impl.LogoutIssuer, tok.Issuer)
	}
	if tok.Subject != "sid-1" || tok.SessionID != "sid-1" {
		t.Fatalf("sub/sid: want sid-1, got sub=%q sid=%q", tok.Subject, tok.SessionID)
	}
	wantAud := []string{"rp-a", "rp-b", "rp-c"}
	if !reflect.DeepEqual(tok.Audience, wantAud) {
		t.Fatalf("aud: want %v, got %v", wantAud, tok.Audience)
	}
	if tok.JTI == "" {
		t.Fatal("jti must not be empty")
	}
	if !tok.IssuedAt.Equal(now) {
		t.Fatalf("iat: want %v, got %v", now, tok.IssuedAt)
	}
}

func TestFanoutRequiresIssuedToken(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a")
	_, err := f.Fanout("sid-1")
	if !errors.Is(err, impl.ErrTokenNotIssued) {
		t.Fatalf("want ErrTokenNotIssued, got %v", err)
	}
}

func TestFanoutTransitionsToPending(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a", "rp-b", "rp-c")
	tok := mustIssue(t, f, "sid-1")
	rep := mustFanout(t, f, "sid-1")
	if rep.SessionID != "sid-1" || rep.JTI != tok.JTI {
		t.Fatalf("report identity: got sid=%q jti=%q", rep.SessionID, rep.JTI)
	}
	if rep.Delivered != 3 || rep.Pending != 3 || rep.Completed {
		t.Fatalf("want delivered=3 pending=3 completed=false, got %+v", rep)
	}
	st, err := f.State("sid-1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st != impl.SessionStateFanout {
		t.Fatalf("want %q, got %q", impl.SessionStateFanout, st)
	}
}

func TestRepeatedFanoutOnlyDeliversUnacked(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a", "rp-b", "rp-c")
	tok := mustIssue(t, f, "sid-1")
	mustFanout(t, f, "sid-1")
	if err := f.Ack("rp-a", tok.JTI); err != nil {
		t.Fatalf("ack rp-a: %v", err)
	}
	rep := mustFanout(t, f, "sid-1")
	if rep.Delivered != 2 || rep.Pending != 2 {
		t.Fatalf("want delivered=2 pending=2, got %+v", rep)
	}
	pending := f.Pending("sid-1")
	if len(pending) != 2 {
		t.Fatalf("want 2 pending, got %d", len(pending))
	}
	if pending[0].RPID != "rp-b" || pending[1].RPID != "rp-c" {
		t.Fatalf("pending order: got %q %q", pending[0].RPID, pending[1].RPID)
	}
	if pending[0].Attempts != 2 {
		t.Fatalf("rp-b attempts: want 2, got %d", pending[0].Attempts)
	}
	for _, d := range pending {
		if d.RPID == "rp-a" {
			t.Fatal("acked rp-a must not appear in pending")
		}
	}
}

func TestAckRejectsWrongJTI(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a")
	tok := mustIssue(t, f, "sid-1")
	mustFanout(t, f, "sid-1")
	err := f.Ack("rp-a", "other-"+tok.JTI)
	if !errors.Is(err, impl.ErrTokenMismatch) {
		t.Fatalf("want ErrTokenMismatch, got %v", err)
	}
}

func TestConcurrentFanoutDeliversOnce(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a", "rp-b", "rp-c", "rp-d")
	tok := mustIssue(t, f, "sid-1")

	type outcome struct {
		rep impl.DeliveryReport
		err error
	}
	out := make(chan outcome, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rep, err := f.Fanout("sid-1")
			out <- outcome{rep: rep, err: err}
		}()
	}
	wg.Wait()
	close(out)

	delivered := 0
	for o := range out {
		if o.err != nil {
			t.Fatalf("fanout: %v", o.err)
		}
		if o.rep.JTI != tok.JTI {
			t.Fatalf("jti mismatch: want %q, got %q", tok.JTI, o.rep.JTI)
		}
		delivered += o.rep.Delivered
	}
	if delivered != 4 {
		t.Fatalf("two concurrent fanout must deliver 4 in total, got %d", delivered)
	}
	if got := len(f.Pending("sid-1")); got != 4 {
		t.Fatalf("want 4 pending, got %d", got)
	}
}

func TestAckAllCompletesSession(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a", "rp-b")
	tok := mustIssue(t, f, "sid-1")
	mustFanout(t, f, "sid-1")
	if err := f.Ack("rp-a", tok.JTI); err != nil {
		t.Fatalf("ack rp-a: %v", err)
	}
	if err := f.Ack("rp-b", tok.JTI); err != nil {
		t.Fatalf("ack rp-b: %v", err)
	}
	st, err := f.State("sid-1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st != impl.SessionStateComplete {
		t.Fatalf("want %q, got %q", impl.SessionStateComplete, st)
	}
	if _, err := f.Issue("sid-1"); !errors.Is(err, impl.ErrSessionClosed) {
		t.Fatalf("want ErrSessionClosed, got %v", err)
	}
}

func TestExpireAfterWindowCompletesPending(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	clock := &testClock{now: now}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a", "rp-b")
	mustIssue(t, f, "sid-1")
	mustFanout(t, f, "sid-1")

	clock.now = now.Add(299 * time.Second)
	if got := f.Expire(clock.now); len(got) != 0 {
		t.Fatalf("299s: want none expired, got %v", got)
	}
	clock.now = now.Add(300 * time.Second)
	got := f.Expire(clock.now)
	if len(got) != 1 || got[0] != "sid-1" {
		t.Fatalf("300s: want [sid-1], got %v", got)
	}
	st, err := f.State("sid-1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st != impl.SessionStateComplete {
		t.Fatalf("want %q, got %q", impl.SessionStateComplete, st)
	}
	if got := f.Expire(clock.now); len(got) != 0 {
		t.Fatalf("second expire: want none, got %v", got)
	}
}

func TestSnapshotRestorePreservesPending(t *testing.T) {
	clock := &testClock{now: time.Unix(1700000000, 0).UTC()}
	f := newFanout(clock)
	mustRegister(t, f, "sid-1", "rp-a", "rp-b")
	tok := mustIssue(t, f, "sid-1")
	mustFanout(t, f, "sid-1")
	if err := f.Ack("rp-a", tok.JTI); err != nil {
		t.Fatalf("ack rp-a: %v", err)
	}
	snap, err := f.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	other := newFanout(clock)
	if err := other.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	st, err := other.State("sid-1")
	if err != nil {
		t.Fatalf("state after restore: %v", err)
	}
	if st != impl.SessionStateFanout {
		t.Fatalf("want %q, got %q", impl.SessionStateFanout, st)
	}
	pending := other.Pending("sid-1")
	if len(pending) != 1 || pending[0].RPID != "rp-b" {
		t.Fatalf("want only rp-b pending, got %+v", pending)
	}
	if err := other.Ack("rp-b", tok.JTI); err != nil {
		t.Fatalf("ack rp-b after restore: %v", err)
	}
	st, err = other.State("sid-1")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if st != impl.SessionStateComplete {
		t.Fatalf("want %q, got %q", impl.SessionStateComplete, st)
	}
}
