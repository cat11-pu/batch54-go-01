package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-17"
)

func mustRegister(t *testing.T, b *impl.Broker, pid uint32) impl.NotifyTicket {
	t.Helper()
	tk, err := b.Register(pid)
	if err != nil {
		t.Fatalf("Register(%d): %v", pid, err)
	}
	return tk
}

func TestNewBrokerDefaultQueueDepth(t *testing.T) {
	if got := impl.NewBroker(impl.BrokerConfig{}).QueueDepth(); got != 16 {
		t.Fatalf("want default depth 16, got %d", got)
	}
	if got := impl.NewBroker(impl.BrokerConfig{QueueDepth: 4}).QueueDepth(); got != 4 {
		t.Fatalf("want depth 4, got %d", got)
	}
}

func TestRegisterTwiceReturnsListenerBusy(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	if _, err := b.Register(100); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	if _, err := b.Register(100); !errors.Is(err, impl.ErrListenerBusy) {
		t.Fatalf("want ErrListenerBusy, got %v", err)
	}
}

func TestListenerReportsRegistered(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	mustRegister(t, b, 100)
	id, ok := b.Listener(100)
	if !ok || id == 0 {
		t.Fatalf("want registered listener, got id=%d ok=%v", id, ok)
	}
	if _, ok := b.Listener(200); ok {
		t.Fatalf("pid 200 must not have a listener")
	}
}

func TestTicketCarriesPIDAndID(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	tk := mustRegister(t, b, 100)
	if tk.PID() != 100 {
		t.Fatalf("want pid 100, got %d", tk.PID())
	}
	if tk.ID() == 0 {
		t.Fatalf("want non-zero ticket id")
	}
}

func TestDeliverUnregisteredReturnsNoListener(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	if _, err := b.Deliver(404, impl.Request{Syscall: "openat"}); !errors.Is(err, impl.ErrNoListener) {
		t.Fatalf("want ErrNoListener, got %v", err)
	}
}

func TestDeliverThenWaitReturnsRequest(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	tk := mustRegister(t, b, 100)
	id, err := b.Deliver(100, impl.Request{Syscall: "openat", Args: [6]uint64{3, 0, 0, 0, 0, 0}})
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	req, err := b.Wait(tk.ID(), 100*time.Millisecond)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if req.ID != id || req.Syscall != "openat" || req.Args[0] != 3 {
		t.Fatalf("unexpected request: %+v", req)
	}
}

func TestWaitReturnsQueueInFIFOOrder(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	tk := mustRegister(t, b, 100)
	if _, err := b.Deliver(100, impl.Request{Syscall: "read"}); err != nil {
		t.Fatalf("Deliver read: %v", err)
	}
	if _, err := b.Deliver(100, impl.Request{Syscall: "write"}); err != nil {
		t.Fatalf("Deliver write: %v", err)
	}
	first, err := b.Wait(tk.ID(), 100*time.Millisecond)
	if err != nil {
		t.Fatalf("first Wait: %v", err)
	}
	second, err := b.Wait(tk.ID(), 100*time.Millisecond)
	if err != nil {
		t.Fatalf("second Wait: %v", err)
	}
	if first.Syscall != "read" || second.Syscall != "write" {
		t.Fatalf("want read then write, got %q then %q", first.Syscall, second.Syscall)
	}
}

func TestWaitTimesOutOnEmptyQueue(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	tk := mustRegister(t, b, 100)
	if _, err := b.Wait(tk.ID(), 20*time.Millisecond); !errors.Is(err, impl.ErrTimeout) {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
}

func TestPendingTracksOutstanding(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	mustRegister(t, b, 100)
	first, err := b.Deliver(100, impl.Request{Syscall: "read"})
	if err != nil {
		t.Fatalf("Deliver first: %v", err)
	}
	if _, err := b.Deliver(100, impl.Request{Syscall: "write"}); err != nil {
		t.Fatalf("Deliver second: %v", err)
	}
	if got := b.Pending(); got != 2 {
		t.Fatalf("want pending 2, got %d", got)
	}
	if err := b.Reply(first, impl.ActionAllow); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	if got := b.Pending(); got != 1 {
		t.Fatalf("want pending 1, got %d", got)
	}
}

func TestReplyUnknownIDReturnsInvalidID(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	if err := b.Reply(424242, impl.ActionAllow); !errors.Is(err, impl.ErrInvalidID) {
		t.Fatalf("want ErrInvalidID, got %v", err)
	}
}

func TestReplyConsumesOutstandingID(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	tk := mustRegister(t, b, 100)
	id, err := b.Deliver(100, impl.Request{Syscall: "openat"})
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if _, err := b.Wait(tk.ID(), 100*time.Millisecond); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if err := b.Reply(id, impl.ActionAllow); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	if _, ok := b.Resolve(id); ok {
		t.Fatalf("replied id must not resolve")
	}
	if got := b.Pending(); got != 0 {
		t.Fatalf("want pending 0, got %d", got)
	}
}

func TestInjectFDRecordsTargetFD(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	tk := mustRegister(t, b, 100)
	id, err := b.Deliver(100, impl.Request{Syscall: "openat"})
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if _, err := b.Wait(tk.ID(), 100*time.Millisecond); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if err := b.InjectFD(id, 9, 4); err != nil {
		t.Fatalf("InjectFD: %v", err)
	}
	fds, err := b.InjectedFDs(id)
	if err != nil {
		t.Fatalf("InjectedFDs: %v", err)
	}
	if len(fds) != 1 || fds[0] != 4 {
		t.Fatalf("want [4], got %v", fds)
	}
	if err := b.Reply(id, impl.ActionAllow); err != nil {
		t.Fatalf("Reply: %v", err)
	}
}

func TestInjectFDUnknownIDReturnsInvalidID(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	if err := b.InjectFD(999, 1, 2); !errors.Is(err, impl.ErrInvalidID) {
		t.Fatalf("want ErrInvalidID, got %v", err)
	}
}

func TestQueueDepthLimitReturnsQueueFull(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{QueueDepth: 2})
	mustRegister(t, b, 100)
	if _, err := b.Deliver(100, impl.Request{Syscall: "read"}); err != nil {
		t.Fatalf("first Deliver: %v", err)
	}
	if _, err := b.Deliver(100, impl.Request{Syscall: "write"}); err != nil {
		t.Fatalf("second Deliver: %v", err)
	}
	if _, err := b.Deliver(100, impl.Request{Syscall: "close"}); !errors.Is(err, impl.ErrQueueFull) {
		t.Fatalf("want ErrQueueFull, got %v", err)
	}
}

func TestCancelRemovesListener(t *testing.T) {
	b := impl.NewBroker(impl.BrokerConfig{})
	mustRegister(t, b, 100)
	if err := b.Cancel(100); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if _, ok := b.Listener(100); ok {
		t.Fatalf("listener must be gone after Cancel")
	}
}
