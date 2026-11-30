package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-12"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newLedger() (*impl.LoginLinkLedger, *testClock) {
	clk := &testClock{now: time.Date(2026, 11, 2, 9, 30, 0, 0, time.UTC)}
	return impl.NewLoginLinkLedger(clk.Now), clk
}

func deliver(t *testing.T, ledger *impl.LoginLinkLedger, account string, epoch int) impl.LoginLink {
	t.Helper()
	link, err := ledger.Issue(account, epoch, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := ledger.Queue(link.ID); err != nil {
		t.Fatalf("queue: %v", err)
	}
	if err := ledger.Receipt(link.ID, "delivered"); err != nil {
		t.Fatalf("receipt: %v", err)
	}
	return link
}

func TestIssueBindsEpochAndChannel(t *testing.T) {
	ledger, clk := newLedger()
	link, err := ledger.Issue("acme", 3, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if link.ID != "ll-acme-0001" {
		t.Fatalf("want id ll-acme-0001, got %q", link.ID)
	}
	if link.Epoch != 3 || link.Channel != "email" || link.State != "created" {
		t.Fatalf("unexpected link: %+v", link)
	}
	if !link.CreatedAt.Equal(clk.now) {
		t.Fatalf("want created at %v, got %v", clk.now, link.CreatedAt)
	}
}

func TestIssueSequencePerAccount(t *testing.T) {
	ledger, _ := newLedger()
	first, err := ledger.Issue("acme", 1, "sms")
	if err != nil {
		t.Fatalf("first issue: %v", err)
	}
	second, err := ledger.Issue("acme", 1, "sms")
	if err != nil {
		t.Fatalf("second issue: %v", err)
	}
	other, err := ledger.Issue("beta", 1, "sms")
	if err != nil {
		t.Fatalf("other issue: %v", err)
	}
	if first.ID != "ll-acme-0001" || second.ID != "ll-acme-0002" {
		t.Fatalf("unexpected acme ids: %q %q", first.ID, second.ID)
	}
	if other.ID != "ll-beta-0001" {
		t.Fatalf("want ll-beta-0001, got %q", other.ID)
	}
}

func TestQueueThenDeliver(t *testing.T) {
	ledger, _ := newLedger()
	link, err := ledger.Issue("acme", 2, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := ledger.Queue(link.ID); err != nil {
		t.Fatalf("queue: %v", err)
	}
	if state, err := ledger.Status(link.ID); err != nil || state != "queued" {
		t.Fatalf("want queued, got %q err=%v", state, err)
	}
	if err := ledger.Receipt(link.ID, "delivered"); err != nil {
		t.Fatalf("receipt delivered: %v", err)
	}
	if state, err := ledger.Status(link.ID); err != nil || state != "delivered" {
		t.Fatalf("want delivered, got %q err=%v", state, err)
	}
}

func TestReceiptBouncedVoidsLink(t *testing.T) {
	ledger, _ := newLedger()
	link, err := ledger.Issue("acme", 2, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := ledger.Queue(link.ID); err != nil {
		t.Fatalf("queue: %v", err)
	}
	if err := ledger.Receipt(link.ID, "bounced"); err != nil {
		t.Fatalf("receipt bounced: %v", err)
	}
	if state, err := ledger.Status(link.ID); err != nil || state != "voided" {
		t.Fatalf("want voided, got %q err=%v", state, err)
	}
	if _, err := ledger.Consume(link.ID, 2); !errors.Is(err, impl.ErrLinkVoided) {
		t.Fatalf("want ErrLinkVoided, got %v", err)
	}
}

func TestReceiptRejectsUnknownStatus(t *testing.T) {
	ledger, _ := newLedger()
	link, err := ledger.Issue("acme", 2, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := ledger.Queue(link.ID); err != nil {
		t.Fatalf("queue: %v", err)
	}
	if err := ledger.Receipt(link.ID, "lost"); !errors.Is(err, impl.ErrInvalidStatus) {
		t.Fatalf("want ErrInvalidStatus, got %v", err)
	}
	if state, err := ledger.Status(link.ID); err != nil || state != "queued" {
		t.Fatalf("want queued unchanged, got %q err=%v", state, err)
	}
}

func TestConsumeRequiresDelivered(t *testing.T) {
	ledger, _ := newLedger()
	link, err := ledger.Issue("acme", 2, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := ledger.Consume(link.ID, 2); !errors.Is(err, impl.ErrInvalidState) {
		t.Fatalf("want ErrInvalidState, got %v", err)
	}
}

func TestConsumeReturnsSession(t *testing.T) {
	ledger, clk := newLedger()
	link := deliver(t, ledger, "acme", 3)
	session, err := ledger.Consume(link.ID, 3)
	if err != nil {
		t.Fatalf("consume: %v", err)
	}
	if session.AccountID != "acme" || session.Epoch != 3 {
		t.Fatalf("unexpected session: %+v", session)
	}
	if session.Token != "sess-ll-acme-0001-3" {
		t.Fatalf("want sess-ll-acme-0001-3, got %q", session.Token)
	}
	if !session.IssuedAt.Equal(clk.now) {
		t.Fatalf("want issued at %v, got %v", clk.now, session.IssuedAt)
	}
	if state, err := ledger.Status(link.ID); err != nil || state != "consumed" {
		t.Fatalf("want consumed, got %q err=%v", state, err)
	}
	if got := ledger.Outstanding("acme"); got != 0 {
		t.Fatalf("want 0 outstanding, got %d", got)
	}
}

func TestConsumeTwiceFails(t *testing.T) {
	ledger, _ := newLedger()
	link := deliver(t, ledger, "acme", 1)
	if _, err := ledger.Consume(link.ID, 1); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if _, err := ledger.Consume(link.ID, 1); !errors.Is(err, impl.ErrLinkConsumed) {
		t.Fatalf("want ErrLinkConsumed, got %v", err)
	}
}

func TestConsumeConcurrentOnlyOnce(t *testing.T) {
	ledger, _ := newLedger()
	link := deliver(t, ledger, "acme", 1)
	const workers = 6
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	unexpected := []error{}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := ledger.Consume(link.ID, 1)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				success++
			case !errors.Is(err, impl.ErrLinkConsumed):
				unexpected = append(unexpected, err)
			}
		}()
	}
	wg.Wait()
	if len(unexpected) != 0 {
		t.Fatalf("unexpected errors: %v", unexpected)
	}
	if success != 1 {
		t.Fatalf("want exactly 1 success, got %d", success)
	}
	if got := ledger.Outstanding("acme"); got != 0 {
		t.Fatalf("want 0 outstanding, got %d", got)
	}
}

func TestOpenBeforeDeliveryRejected(t *testing.T) {
	ledger, _ := newLedger()
	link, err := ledger.Issue("acme", 4, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := ledger.Open(link.ID); !errors.Is(err, impl.ErrInvalidState) {
		t.Fatalf("want ErrInvalidState, got %v", err)
	}
}

func TestResendThrottlesAfterThree(t *testing.T) {
	ledger, clk := newLedger()
	if _, err := ledger.Issue("acme", 1, "email"); err != nil {
		t.Fatalf("issue: %v", err)
	}
	for i := 0; i < impl.MaxResendsPerHour; i++ {
		if _, err := ledger.Resend("acme"); err != nil {
			t.Fatalf("resend %d: %v", i, err)
		}
	}
	if _, err := ledger.Resend("acme"); !errors.Is(err, impl.ErrResendThrottled) {
		t.Fatalf("want ErrResendThrottled, got %v", err)
	}
	clk.now = clk.now.Add(impl.ResendWindow + time.Second)
	if _, err := ledger.Resend("acme"); err != nil {
		t.Fatalf("resend after window: %v", err)
	}
}

func TestResendCreatesDistinctLink(t *testing.T) {
	ledger, _ := newLedger()
	first, err := ledger.Issue("acme", 2, "email")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	resent, err := ledger.Resend("acme")
	if err != nil {
		t.Fatalf("resend: %v", err)
	}
	if resent.ID == first.ID || resent.ID != "ll-acme-0002" {
		t.Fatalf("want fresh id ll-acme-0002, got %q", resent.ID)
	}
	if resent.Epoch != 2 || resent.State != "created" {
		t.Fatalf("unexpected resent link: %+v", resent)
	}
	if got := ledger.Outstanding("acme"); got != 2 {
		t.Fatalf("want 2 outstanding, got %d", got)
	}
}

func TestSnapshotRestoreKeepsDeliveredLink(t *testing.T) {
	ledger, _ := newLedger()
	link := deliver(t, ledger, "acme", 5)
	snap, err := ledger.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	other, _ := newLedger()
	if err := other.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if state, err := other.Status(link.ID); err != nil || state != "delivered" {
		t.Fatalf("want delivered after restore, got %q err=%v", state, err)
	}
	if got := other.Outstanding("acme"); got != 1 {
		t.Fatalf("want 1 outstanding, got %d", got)
	}
	session, err := other.Consume(link.ID, 5)
	if err != nil {
		t.Fatalf("consume after restore: %v", err)
	}
	if session.Token != "sess-ll-acme-0001-5" {
		t.Fatalf("unexpected token %q", session.Token)
	}
}

func TestRestoreRejectsConsumedRollback(t *testing.T) {
	ledger, _ := newLedger()
	link := deliver(t, ledger, "acme", 1)
	snap, err := ledger.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err := ledger.Consume(link.ID, 1); err != nil {
		t.Fatalf("consume: %v", err)
	}
	if err := ledger.Restore(snap); !errors.Is(err, impl.ErrStateRollback) {
		t.Fatalf("want ErrStateRollback, got %v", err)
	}
	if state, err := ledger.Status(link.ID); err != nil || state != "consumed" {
		t.Fatalf("want consumed preserved, got %q err=%v", state, err)
	}
}

func TestVoidBlocksConsume(t *testing.T) {
	ledger, _ := newLedger()
	link := deliver(t, ledger, "acme", 2)
	if err := ledger.Void(link.ID); err != nil {
		t.Fatalf("void: %v", err)
	}
	if state, err := ledger.Status(link.ID); err != nil || state != "voided" {
		t.Fatalf("want voided, got %q err=%v", state, err)
	}
	if _, err := ledger.Consume(link.ID, 2); !errors.Is(err, impl.ErrLinkVoided) {
		t.Fatalf("want ErrLinkVoided, got %v", err)
	}
}
