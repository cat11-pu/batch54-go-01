package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-a-13"
)

func newBatch() *impl.ClaimBatch {
	return impl.NewClaimBatch(impl.BatchConfig{TotalSlots: 20})
}

func mail(mailID, playerID, category string, itemIDs ...string) impl.Mail {
	attachments := make([]impl.ItemRef, 0, len(itemIDs))
	for _, id := range itemIDs {
		attachments = append(attachments, impl.ItemRef{ItemID: id, Name: "补给-" + id, Count: 1})
	}
	return impl.Mail{MailID: mailID, PlayerID: playerID, Category: category, Attachments: attachments}
}

func mustAddMail(t *testing.T, b *impl.ClaimBatch, m impl.Mail) {
	t.Helper()
	if err := b.AddMail(m); err != nil {
		t.Fatalf("add mail %s: %v", m.MailID, err)
	}
}

func TestAddMailRejectsDuplicate(t *testing.T) {
	b := newBatch()
	m := mail("m1", "p1", "reward", "i1")
	mustAddMail(t, b, m)
	if err := b.AddMail(m); !errors.Is(err, impl.ErrDuplicateMail) {
		t.Fatalf("want ErrDuplicateMail, got %v", err)
	}
}

func TestAddMailRejectsEmptyAttachments(t *testing.T) {
	b := newBatch()
	if err := b.AddMail(impl.Mail{MailID: "m1", PlayerID: "p1", Category: "system"}); !errors.Is(err, impl.ErrInvalidMail) {
		t.Fatalf("no attachments: want ErrInvalidMail, got %v", err)
	}
	if err := b.AddMail(impl.Mail{MailID: "", PlayerID: "p1", Category: "system", Attachments: []impl.ItemRef{{ItemID: "i1", Count: 1}}}); !errors.Is(err, impl.ErrInvalidMail) {
		t.Fatalf("empty mail id: want ErrInvalidMail, got %v", err)
	}
}

func TestSelectFiltersByCategory(t *testing.T) {
	b := newBatch()
	mustAddMail(t, b, mail("m1", "p1", "reward", "i1"))
	mustAddMail(t, b, mail("m2", "p1", "system", "i2"))
	mustAddMail(t, b, mail("m3", "p1", "reward", "i3"))

	ids, err := b.Select("p1", impl.Filter{Category: "reward"})
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	if len(ids) != 2 || ids[0] != "m1" || ids[1] != "m3" {
		t.Fatalf("want [m1 m3], got %v", ids)
	}
}

func TestSelectRejectsUnknownPlayer(t *testing.T) {
	b := newBatch()
	if _, err := b.Select("ghost", impl.Filter{}); !errors.Is(err, impl.ErrUnknownPlayer) {
		t.Fatalf("want ErrUnknownPlayer, got %v", err)
	}
}

func TestRunRejectsEmptySelection(t *testing.T) {
	b := newBatch()
	if _, err := b.Run("batch-1", nil); !errors.Is(err, impl.ErrEmptySelection) {
		t.Fatalf("want ErrEmptySelection, got %v", err)
	}
}

func TestRunRejectsUnknownMail(t *testing.T) {
	b := newBatch()
	if _, err := b.Run("batch-1", []string{"missing"}); !errors.Is(err, impl.ErrUnknownMail) {
		t.Fatalf("want ErrUnknownMail, got %v", err)
	}
}

func TestRunRejectsMixedPlayers(t *testing.T) {
	b := newBatch()
	mustAddMail(t, b, mail("m1", "p1", "reward", "i1"))
	mustAddMail(t, b, mail("m2", "p2", "reward", "i2"))
	if _, err := b.Run("batch-1", []string{"m1", "m2"}); !errors.Is(err, impl.ErrMixedPlayers) {
		t.Fatalf("want ErrMixedPlayers, got %v", err)
	}
}

func TestRunClaimsAttachmentsIntoMailbox(t *testing.T) {
	b := newBatch()
	mustAddMail(t, b, mail("m1", "p1", "reward", "i1", "i2"))
	mustAddMail(t, b, mail("m2", "p1", "reward", "i3"))

	report, err := b.Run("batch-1", []string{"m1", "m2"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if report.Selected != 2 || report.Claimed != 2 || report.Skipped != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if !report.Complete || len(report.Failures) != 0 {
		t.Fatalf("batch should be complete: %+v", report)
	}
	box, err := b.Mailbox("p1")
	if err != nil {
		t.Fatalf("mailbox: %v", err)
	}
	if len(box) != 3 {
		t.Fatalf("want 3 items in mailbox, got %d", len(box))
	}
	if box[0].ItemID != "i1" || box[1].ItemID != "i2" || box[2].ItemID != "i3" {
		t.Fatalf("mailbox order mismatch: %+v", box)
	}
}

func TestReportRejectsUnknownBatch(t *testing.T) {
	b := newBatch()
	if _, err := b.Report("batch-missing"); !errors.Is(err, impl.ErrUnknownBatch) {
		t.Fatalf("want ErrUnknownBatch, got %v", err)
	}
}

func TestResumeRejectsUnknownBatch(t *testing.T) {
	b := newBatch()
	if _, err := b.Resume("batch-missing"); !errors.Is(err, impl.ErrUnknownBatch) {
		t.Fatalf("want ErrUnknownBatch, got %v", err)
	}
}

func TestResumeAfterCompleteKeepsCounts(t *testing.T) {
	b := newBatch()
	mustAddMail(t, b, mail("m1", "p1", "reward", "i1", "i2"))
	mustAddMail(t, b, mail("m2", "p1", "reward", "i3"))
	if _, err := b.Run("batch-1", []string{"m1", "m2"}); err != nil {
		t.Fatalf("run: %v", err)
	}

	report, err := b.Resume("batch-1")
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if report.Claimed != 2 || !report.Complete {
		t.Fatalf("resume must not reclaim: %+v", report)
	}
	box, err := b.Mailbox("p1")
	if err != nil {
		t.Fatalf("mailbox: %v", err)
	}
	if len(box) != 3 {
		t.Fatalf("mailbox size changed after resume: %d", len(box))
	}
}

func TestCancelRejectsUnknownBatch(t *testing.T) {
	b := newBatch()
	if err := b.Cancel("batch-missing"); !errors.Is(err, impl.ErrUnknownBatch) {
		t.Fatalf("want ErrUnknownBatch, got %v", err)
	}
}

func TestCancelBlocksResume(t *testing.T) {
	b := newBatch()
	mustAddMail(t, b, mail("m1", "p1", "reward", "i1"))
	if _, err := b.Run("batch-1", []string{"m1"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if err := b.Cancel("batch-1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := b.Resume("batch-1"); !errors.Is(err, impl.ErrBatchCancelled) {
		t.Fatalf("want ErrBatchCancelled, got %v", err)
	}
}

func TestCapacityReflectsUsedAndRemaining(t *testing.T) {
	b := newBatch()
	mustAddMail(t, b, mail("m1", "p1", "reward", "i1", "i2"))
	mustAddMail(t, b, mail("m2", "p1", "reward", "i3"))
	if _, err := b.Run("batch-1", []string{"m1", "m2"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	info, err := b.Capacity("p1")
	if err != nil {
		t.Fatalf("capacity: %v", err)
	}
	if info.Total != 20 || info.Used != 3 || info.Remaining != 17 {
		t.Fatalf("unexpected capacity: %+v", info)
	}
}

func TestConcurrentRunRejectsSecondActiveBatch(t *testing.T) {
	b := newBatch()
	mustAddMail(t, b, mail("m1", "p1", "reward", "i1"))
	mustAddMail(t, b, mail("m2", "p1", "reward", "i2"))

	errs := make(chan error, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, id := range []string{"m1", "m2"} {
		wg.Add(1)
		go func(mailID string) {
			defer wg.Done()
			<-start
			_, err := b.Run("batch-race", []string{mailID})
			errs <- err
		}(id)
	}
	close(start)
	wg.Wait()
	close(errs)

	var ok, conflict int
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, impl.ErrBatchExists):
			conflict++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("want exactly one winner and one ErrBatchExists, got ok=%d conflict=%d", ok, conflict)
	}
}
