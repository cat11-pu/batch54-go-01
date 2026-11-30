package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-b-07"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func newTestSerializer() *impl.Serializer {
	clk := &fakeClock{now: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)}
	return impl.NewSerializer(impl.Config{TTL: 5 * time.Minute, Now: clk.Now})
}

func mustBegin(t *testing.T, s *impl.Serializer, subjectID, role string) impl.PrivilegeTicket {
	t.Helper()
	tk, err := s.Begin(impl.Subject{ID: subjectID}, impl.Change{Role: role, Action: "grant"})
	if err != nil {
		t.Fatalf("begin %s/%s: %v", subjectID, role, err)
	}
	return tk
}

func TestBeginCreatesPendingTicket(t *testing.T) {
	base := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	clk := &fakeClock{now: base}
	s := impl.NewSerializer(impl.Config{TTL: 5 * time.Minute, Now: clk.Now})
	tk, err := s.Begin(impl.Subject{ID: "u1", Roles: []string{"viewer"}}, impl.Change{Role: "ops", Action: "grant"})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if tk.ID == "" || tk.SubjectID != "u1" {
		t.Fatalf("bad ticket: %+v", tk)
	}
	if tk.State != impl.StatePending {
		t.Fatalf("state = %q, want pending", tk.State)
	}
	if tk.Version != s.RoleVersion("u1") {
		t.Fatalf("version = %d, want %d", tk.Version, s.RoleVersion("u1"))
	}
	if len(tk.Approvals) != 0 {
		t.Fatalf("approvals = %v, want empty", tk.Approvals)
	}
	if !tk.ExpiresAt.Equal(base.Add(5 * time.Minute)) {
		t.Fatalf("expires = %v, want %v", tk.ExpiresAt, base.Add(5*time.Minute))
	}
	got, ok := s.Ticket(tk.ID)
	if !ok || got.ID != tk.ID || got.Change.Role != "ops" {
		t.Fatalf("ticket lookup: %+v ok=%v", got, ok)
	}
}

func TestBeginRejectsSecondInFlightTicket(t *testing.T) {
	s := newTestSerializer()
	subj := impl.Subject{ID: "u1"}
	if _, err := s.Begin(subj, impl.Change{Role: "ops", Action: "grant"}); err != nil {
		t.Fatalf("first begin: %v", err)
	}
	_, err := s.Begin(subj, impl.Change{Role: "audit", Action: "grant"})
	if !errors.Is(err, impl.ErrPendingExists) {
		t.Fatalf("want ErrPendingExists, got %v", err)
	}
}

func TestBeginRejectsInvalidChange(t *testing.T) {
	s := newTestSerializer()
	if _, err := s.Begin(impl.Subject{ID: "u1"}, impl.Change{Role: "", Action: "grant"}); !errors.Is(err, impl.ErrInvalidChange) {
		t.Fatalf("empty role: want ErrInvalidChange, got %v", err)
	}
	if _, err := s.Begin(impl.Subject{ID: "u1"}, impl.Change{Role: "ops", Action: "escalate"}); !errors.Is(err, impl.ErrInvalidChange) {
		t.Fatalf("unknown action: want ErrInvalidChange, got %v", err)
	}
}

func TestApproveRecordsTwoDistinctApprovers(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	if _, err := s.Approve(tk.ID, impl.Subject{ID: "a1"}); err != nil {
		t.Fatalf("approve a1: %v", err)
	}
	got, err := s.Approve(tk.ID, impl.Subject{ID: "a2"})
	if err != nil {
		t.Fatalf("approve a2: %v", err)
	}
	if len(got.Approvals) != 2 || got.Approvals[0] != "a1" || got.Approvals[1] != "a2" {
		t.Fatalf("approvals = %v", got.Approvals)
	}
	if got.State != impl.StatePending {
		t.Fatalf("state = %q, want pending", got.State)
	}
}

func TestApproveRejectsSameApproverTwice(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	if _, err := s.Approve(tk.ID, impl.Subject{ID: "a1"}); err != nil {
		t.Fatalf("first approve: %v", err)
	}
	_, err := s.Approve(tk.ID, impl.Subject{ID: "a1"})
	if !errors.Is(err, impl.ErrAlreadyApproved) {
		t.Fatalf("want ErrAlreadyApproved, got %v", err)
	}
	got, ok := s.Ticket(tk.ID)
	if !ok || len(got.Approvals) != 1 {
		t.Fatalf("approvals must stay 1: %+v ok=%v", got.Approvals, ok)
	}
}

func TestApproveRejectsSelfApproval(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	_, err := s.Approve(tk.ID, impl.Subject{ID: "u1"})
	if !errors.Is(err, impl.ErrSelfApproval) {
		t.Fatalf("want ErrSelfApproval, got %v", err)
	}
	got, ok := s.Ticket(tk.ID)
	if !ok || len(got.Approvals) != 0 {
		t.Fatalf("approvals must stay empty: %+v ok=%v", got.Approvals, ok)
	}
}

func TestCommitRequiresTwoApprovals(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	if _, err := s.Approve(tk.ID, impl.Subject{ID: "a1"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := s.Commit(tk.ID, tk.Version); !errors.Is(err, impl.ErrNotApproved) {
		t.Fatalf("want ErrNotApproved, got %v", err)
	}
	if v := s.RoleVersion("u1"); v != tk.Version {
		t.Fatalf("version changed to %d", v)
	}
}

func TestCommitSucceedsAndBumpsVersion(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	for _, a := range []string{"a1", "a2"} {
		if _, err := s.Approve(tk.ID, impl.Subject{ID: a}); err != nil {
			t.Fatalf("approve %s: %v", a, err)
		}
	}
	res, err := s.Commit(tk.ID, tk.Version)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if !res.Committed || res.Version != tk.Version+1 || res.Approvals != 2 || res.TicketID != tk.ID {
		t.Fatalf("result = %+v", res)
	}
	if v := s.RoleVersion("u1"); v != tk.Version+1 {
		t.Fatalf("version = %d, want %d", v, tk.Version+1)
	}
	got, ok := s.Ticket(tk.ID)
	if !ok || got.State != impl.StateCommitted {
		t.Fatalf("ticket state = %q ok=%v", got.State, ok)
	}
}

func TestCommitRejectsUnknownTicket(t *testing.T) {
	s := newTestSerializer()
	if _, err := s.Commit("tk-missing", 1); !errors.Is(err, impl.ErrTicketNotFound) {
		t.Fatalf("want ErrTicketNotFound, got %v", err)
	}
}

func TestCancelBlocksCommit(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	for _, a := range []string{"a1", "a2"} {
		if _, err := s.Approve(tk.ID, impl.Subject{ID: a}); err != nil {
			t.Fatalf("approve %s: %v", a, err)
		}
	}
	if err := s.Cancel(tk.ID, "rollback"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := s.Commit(tk.ID, tk.Version); !errors.Is(err, impl.ErrTicketCancelled) {
		t.Fatalf("want ErrTicketCancelled, got %v", err)
	}
	if v := s.RoleVersion("u1"); v != tk.Version {
		t.Fatalf("version changed to %d", v)
	}
}

func TestCancelRejectsUnknownTicket(t *testing.T) {
	s := newTestSerializer()
	if err := s.Cancel("tk-missing", "x"); !errors.Is(err, impl.ErrTicketNotFound) {
		t.Fatalf("want ErrTicketNotFound, got %v", err)
	}
}

func TestCancelIsIdempotent(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	if err := s.Cancel(tk.ID, "first"); err != nil {
		t.Fatalf("first cancel: %v", err)
	}
	if err := s.Cancel(tk.ID, "second"); err != nil {
		t.Fatalf("second cancel must be nil, got %v", err)
	}
	got, ok := s.Ticket(tk.ID)
	if !ok || got.State != impl.StateCancelled {
		t.Fatalf("state = %q ok=%v", got.State, ok)
	}
}

func TestRecheckAcceptsFreshTicket(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	if _, err := s.Approve(tk.ID, impl.Subject{ID: "a1"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := s.Recheck(tk.ID); err != nil {
		t.Fatalf("recheck fresh ticket: %v", err)
	}
}

func TestJournalReplayRestoresPendingTicket(t *testing.T) {
	s := newTestSerializer()
	tk := mustBegin(t, s, "u1", "ops")
	for _, a := range []string{"a1", "a2"} {
		if _, err := s.Approve(tk.ID, impl.Subject{ID: a}); err != nil {
			t.Fatalf("approve %s: %v", a, err)
		}
	}
	j := s.Journal()
	if len(j) != 3 {
		t.Fatalf("journal len = %d, want 3", len(j))
	}
	for i, rec := range j {
		if rec.Seq != uint64(i+1) {
			t.Fatalf("seq[%d] = %d, want %d", i, rec.Seq, i+1)
		}
	}
	s2 := newTestSerializer()
	if err := s2.Replay(j); err != nil {
		t.Fatalf("replay: %v", err)
	}
	restored, ok := s2.Ticket(tk.ID)
	if !ok || len(restored.Approvals) != 2 || restored.State != impl.StatePending {
		t.Fatalf("restored = %+v ok=%v", restored, ok)
	}
	if _, err := s2.Commit(tk.ID, restored.Version); err != nil {
		t.Fatalf("commit after replay: %v", err)
	}
	if v := s2.RoleVersion("u1"); v != tk.Version+1 {
		t.Fatalf("version after replay commit = %d, want %d", v, tk.Version+1)
	}
}

func TestPendingReturnsOnlySubjectTickets(t *testing.T) {
	s := newTestSerializer()
	t1 := mustBegin(t, s, "u1", "ops")
	t2 := mustBegin(t, s, "u2", "audit")
	p1 := s.Pending(impl.Subject{ID: "u1"})
	if len(p1) != 1 || p1[0].ID != t1.ID {
		t.Fatalf("pending u1 = %+v", p1)
	}
	p2 := s.Pending(impl.Subject{ID: "u2"})
	if len(p2) != 1 || p2[0].ID != t2.ID {
		t.Fatalf("pending u2 = %+v", p2)
	}
	if got := s.Pending(impl.Subject{ID: "u3"}); len(got) != 0 {
		t.Fatalf("pending u3 = %+v", got)
	}
}
