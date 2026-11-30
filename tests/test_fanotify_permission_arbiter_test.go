package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-03"
)

func mustArb(t *testing.T) *impl.PermissionArbiter {
	t.Helper()
	a := impl.NewPermissionArbiter()
	if a == nil {
		t.Fatal("nil arbiter")
	}
	return a
}

func registerGroup(t *testing.T, a *impl.PermissionArbiter, g impl.GroupID, mask uint64) {
	t.Helper()
	if err := a.Register(g, mask); err != nil {
		t.Fatalf("Register(%d): %v", g, err)
	}
}

func submitEvent(t *testing.T, a *impl.PermissionArbiter, g impl.GroupID, ev impl.PermissionEvent) impl.EventID {
	t.Helper()
	id, err := a.Submit(g, ev)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	return id
}

func TestRegisterRejectsDuplicateGroup(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	if err := a.Register(1, impl.MaskAccessPerm); !errors.Is(err, impl.ErrGroupExists) {
		t.Fatalf("want ErrGroupExists, got %v", err)
	}
}

func TestRegisterRejectsZeroMask(t *testing.T) {
	a := mustArb(t)
	if err := a.Register(1, 0); !errors.Is(err, impl.ErrBadMask) {
		t.Fatalf("want ErrBadMask for zero mask, got %v", err)
	}
	if err := a.Register(2, 0x00000004); !errors.Is(err, impl.ErrBadMask) {
		t.Fatalf("want ErrBadMask for unknown bit, got %v", err)
	}
}

func TestSubmitRejectsUnknownGroup(t *testing.T) {
	a := mustArb(t)
	_, err := a.Submit(9, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/etc/passwd"})
	if !errors.Is(err, impl.ErrUnknownGroup) {
		t.Fatalf("want ErrUnknownGroup, got %v", err)
	}
}

func TestSubmitRejectsUnregisteredMask(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	_, err := a.Submit(1, impl.PermissionEvent{Mask: impl.MaskAccessPerm, Object: "/etc/passwd"})
	if !errors.Is(err, impl.ErrMaskNotPermitted) {
		t.Fatalf("want ErrMaskNotPermitted, got %v", err)
	}
}

func TestSubmitAssignsIncreasingIDs(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm|impl.MaskAccessPerm)
	id1 := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/a"})
	id2 := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskAccessPerm, Object: "/bin/b"})
	if id1 == 0 || id2 == 0 {
		t.Fatalf("zero event id: %d %d", id1, id2)
	}
	if id2 <= id1 {
		t.Fatalf("event ids not increasing: %d then %d", id1, id2)
	}
	if got := a.Pending(1); got != 2 {
		t.Fatalf("want 2 pending, got %d", got)
	}
}

func TestRespondInQueueOrderDrainsInOrder(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	id1 := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/first"})
	id2 := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/second"})
	if err := a.Respond(1, id1, true); err != nil {
		t.Fatalf("Respond first: %v", err)
	}
	if err := a.Respond(1, id2, false); err != nil {
		t.Fatalf("Respond second: %v", err)
	}
	verdicts, err := a.Drain(1, 0)
	if err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if len(verdicts) != 2 || verdicts[0] != impl.VerdictAllowed || verdicts[1] != impl.VerdictDenied {
		t.Fatalf("unexpected verdict order: %v", verdicts)
	}
	if got := a.Pending(1); got != 0 {
		t.Fatalf("queue not drained, pending %d", got)
	}
}

func TestSubmitRejectsWhenQueueFull(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	for i := 0; i < impl.QueueCapacity; i++ {
		submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/bulk"})
	}
	_, err := a.Submit(1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/overflow"})
	if !errors.Is(err, impl.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull, got %v", err)
	}
	if got := a.Pending(1); got != impl.QueueCapacity {
		t.Fatalf("queue damaged on overflow: pending %d", got)
	}
}

func TestRespondRejectsUnknownEvent(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	id := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/a"})
	if err := a.Respond(1, id+100, true); !errors.Is(err, impl.ErrUnknownEvent) {
		t.Fatalf("want ErrUnknownEvent, got %v", err)
	}
}

func TestRespondRejectsDuplicateDecision(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	id := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/a"})
	if err := a.Respond(1, id, true); err != nil {
		t.Fatalf("first Respond: %v", err)
	}
	if err := a.Respond(1, id, false); !errors.Is(err, impl.ErrAlreadyDecided) {
		t.Fatalf("want ErrAlreadyDecided, got %v", err)
	}
}

func TestPendingCountsQueuedEvents(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	id := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/a"})
	submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/b"})
	submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/c"})
	if err := a.Respond(1, id, true); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if got := a.Pending(1); got != 3 {
		t.Fatalf("decided but undrained events must stay pending, got %d", got)
	}
	verdicts, err := a.Drain(1, 0)
	if err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if len(verdicts) != 3 {
		t.Fatalf("want 3 verdicts, got %d", len(verdicts))
	}
	if got := a.Pending(1); got != 0 {
		t.Fatalf("want 0 pending after drain, got %d", got)
	}
}

func TestDrainRejectsEmptyQueue(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	if _, err := a.Drain(1, 0); !errors.Is(err, impl.ErrNoPending) {
		t.Fatalf("want ErrNoPending, got %v", err)
	}
}

func TestDrainRejectsUnknownGroup(t *testing.T) {
	a := mustArb(t)
	if _, err := a.Drain(7, 0); !errors.Is(err, impl.ErrUnknownGroup) {
		t.Fatalf("want ErrUnknownGroup, got %v", err)
	}
}

func TestSetDefaultRejectsInvalidVerdict(t *testing.T) {
	a := mustArb(t)
	if err := a.SetDefault(impl.VerdictNone); !errors.Is(err, impl.ErrBadVerdict) {
		t.Fatalf("want ErrBadVerdict, got %v", err)
	}
	if err := a.SetDefault(impl.VerdictAllowed); err != nil {
		t.Fatalf("SetDefault(Allowed): %v", err)
	}
}

func TestRevokeClearsGroupRegistration(t *testing.T) {
	a := mustArb(t)
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/a"})
	if err := a.Revoke(1); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if got := a.Pending(1); got != 0 {
		t.Fatalf("want 0 pending after revoke, got %d", got)
	}
	_, err := a.Submit(1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/bin/b"})
	if !errors.Is(err, impl.ErrUnknownGroup) {
		t.Fatalf("want ErrUnknownGroup after revoke, got %v", err)
	}
	if err := a.Register(1, impl.MaskOpenPerm); err != nil {
		t.Fatalf("re-register: %v", err)
	}
	if err := a.Revoke(9); !errors.Is(err, impl.ErrUnknownGroup) {
		t.Fatalf("want ErrUnknownGroup revoking unknown group, got %v", err)
	}
}

func TestAggregateMergesRecordedVerdicts(t *testing.T) {
	a := mustArb(t)
	if got := a.Aggregate("/bin/unknown"); got != impl.VerdictNone {
		t.Fatalf("want VerdictNone for unrecorded object, got %v", got)
	}
	registerGroup(t, a, 1, impl.MaskOpenPerm)
	id := submitEvent(t, a, 1, impl.PermissionEvent{Mask: impl.MaskOpenPerm, Object: "/opt/app"})
	if err := a.Respond(1, id, true); err != nil {
		t.Fatalf("Respond: %v", err)
	}
	if got := a.Aggregate("/opt/app"); got != impl.VerdictAllowed {
		t.Fatalf("want VerdictAllowed, got %v", got)
	}
}
