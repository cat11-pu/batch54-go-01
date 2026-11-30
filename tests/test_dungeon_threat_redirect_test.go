package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-game-a-01"
)

func newThreatBook() *impl.ThreatBook {
	return impl.NewThreatBook(impl.ThreatConfig{DefaultQuota: 100, TransfersPerMinute: 5})
}

func TestRegisterRejectsDuplicateMember(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank", "tank"}); !errors.Is(err, impl.ErrDuplicateMember) {
		t.Fatalf("want ErrDuplicateMember, got %v", err)
	}
}

func TestAddThreatAccumulatesPerMember(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 40); err != nil {
		t.Fatalf("first add: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 30); err != nil {
		t.Fatalf("second add: %v", err)
	}
	got, ok := b.ThreatOf("enc1", "mob1", "tank")
	if !ok || got != 70 {
		t.Fatalf("want 70 true, got %d %v", got, ok)
	}
}

func TestAddThreatRejectsNonPositiveAmount(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 0); !errors.Is(err, impl.ErrInvalidAmount) {
		t.Fatalf("zero: want ErrInvalidAmount, got %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", -5); !errors.Is(err, impl.ErrInvalidAmount) {
		t.Fatalf("negative: want ErrInvalidAmount, got %v", err)
	}
}

func TestAddThreatRejectsUnknownMember(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "ghost", 10); !errors.Is(err, impl.ErrUnknownMember) {
		t.Fatalf("want ErrUnknownMember, got %v", err)
	}
}

func TestTransferMovesHalfAndKeepsTotal(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 100); err != nil {
		t.Fatalf("add tank: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "offtank", 16); err != nil {
		t.Fatalf("add offtank: %v", err)
	}
	res, err := b.Transfer("enc1", "mob1", "tank", "offtank", 0.5)
	if err != nil {
		t.Fatalf("transfer: %v", err)
	}
	if res.Moved != 50 || res.FromLeft != 50 || res.ToLeft != 66 || res.Owner != "offtank" {
		t.Fatalf("unexpected result: %+v", res)
	}
	var total int64
	for _, member := range []string{"tank", "offtank"} {
		n, ok := b.ThreatOf("enc1", "mob1", member)
		if !ok {
			t.Fatalf("missing member %s", member)
		}
		total += n
	}
	if total != 116 {
		t.Fatalf("want total 116, got %d", total)
	}
}

func TestTransferRejectsInvalidRatio(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 100); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := b.Transfer("enc1", "mob1", "tank", "offtank", 0); !errors.Is(err, impl.ErrInvalidRatio) {
		t.Fatalf("zero ratio: want ErrInvalidRatio, got %v", err)
	}
	if _, err := b.Transfer("enc1", "mob1", "tank", "offtank", 1.5); !errors.Is(err, impl.ErrInvalidRatio) {
		t.Fatalf("large ratio: want ErrInvalidRatio, got %v", err)
	}
}

func TestTransferRejectsUnknownMember(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 100); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := b.Transfer("enc1", "mob1", "ghost", "offtank", 0.5); !errors.Is(err, impl.ErrUnknownMember) {
		t.Fatalf("want ErrUnknownMember, got %v", err)
	}
}

func TestTransferQuotaExceededSequentially(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 100); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := b.Cap("enc1", "mob1", 40); err != nil {
		t.Fatalf("cap: %v", err)
	}
	if res, err := b.Transfer("enc1", "mob1", "tank", "offtank", 0.3); err != nil || res.Moved != 30 {
		t.Fatalf("first transfer: res=%+v err=%v", res, err)
	}
	left, err := b.QuotaLeft("enc1", "mob1")
	if err != nil || left != 10 {
		t.Fatalf("quota left: want 10, got %d err=%v", left, err)
	}
	if _, err := b.Transfer("enc1", "mob1", "tank", "offtank", 0.3); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("want ErrQuotaExceeded, got %v", err)
	}
}

func TestTransferRateLimitAndWindowAdvance(t *testing.T) {
	b := impl.NewThreatBook(impl.ThreatConfig{DefaultQuota: 1000, TransfersPerMinute: 2})
	if err := b.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "mob1", "tank", 200); err != nil {
		t.Fatalf("add: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := b.Transfer("enc1", "mob1", "tank", "offtank", 0.1); err != nil {
			t.Fatalf("transfer %d: %v", i, err)
		}
	}
	if _, err := b.Transfer("enc1", "mob1", "tank", "offtank", 0.1); !errors.Is(err, impl.ErrRateLimited) {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
	if err := b.AdvanceWindow("enc1", "mob1"); err != nil {
		t.Fatalf("advance window: %v", err)
	}
	res, err := b.Transfer("enc1", "mob1", "tank", "offtank", 0.1)
	if err != nil || res.Moved != 16 {
		t.Fatalf("after window: res=%+v err=%v", res, err)
	}
}

func TestCapRejectsNegativeLimit(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.Cap("enc1", "mob1", -1); !errors.Is(err, impl.ErrInvalidCap) {
		t.Fatalf("want ErrInvalidCap, got %v", err)
	}
}

func TestOwnerBreaksTieByMemberID(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"bravo", "alpha", "charlie"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	adds := []struct {
		member string
		amount int64
	}{{"bravo", 40}, {"alpha", 40}, {"charlie", 10}}
	for _, add := range adds {
		if err := b.AddThreat("enc1", "mob1", add.member, add.amount); err != nil {
			t.Fatalf("add %s: %v", add.member, err)
		}
	}
	owner, ok := b.Owner("enc1", "mob1")
	if !ok || owner != "alpha" {
		t.Fatalf("want alpha true, got %q %v", owner, ok)
	}
}

func TestSnapshotSortedByMobAndMember(t *testing.T) {
	b := newThreatBook()
	if err := b.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := b.AddThreat("enc1", "m2", "tank", 10); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := b.AddThreat("enc1", "m1", "tank", 20); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := b.AddThreat("enc1", "m1", "offtank", 5); err != nil {
		t.Fatalf("add: %v", err)
	}
	entries, err := b.Snapshot("enc1")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("want 3 entries, got %d", len(entries))
	}
	want := []struct {
		mob, member string
		amount      int64
	}{{"m1", "offtank", 5}, {"m1", "tank", 20}, {"m2", "tank", 10}}
	for i, w := range want {
		e := entries[i]
		if e.MobID != w.mob || e.MemberID != w.member || e.Amount != w.amount {
			t.Fatalf("entry %d: want %s/%s/%d, got %s/%s/%d", i, w.mob, w.member, w.amount, e.MobID, e.MemberID, e.Amount)
		}
	}
}

func TestSnapshotUnknownEncounter(t *testing.T) {
	b := newThreatBook()
	if _, err := b.Snapshot("missing"); !errors.Is(err, impl.ErrUnknownEncounter) {
		t.Fatalf("want ErrUnknownEncounter, got %v", err)
	}
}

func TestRestoreRoundTripKeepsThreatAndOwner(t *testing.T) {
	src := newThreatBook()
	if err := src.Register("enc1", []string{"tank", "offtank"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := src.AddThreat("enc1", "m1", "tank", 60); err != nil {
		t.Fatalf("add: %v", err)
	}
	entries, err := src.Snapshot("enc1")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	dst := newThreatBook()
	if err := dst.Restore("enc1", entries); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if n, ok := dst.ThreatOf("enc1", "m1", "tank"); !ok || n != 60 {
		t.Fatalf("restored threat: want 60 true, got %d %v", n, ok)
	}
	if owner, ok := dst.Owner("enc1", "m1"); !ok || owner != "tank" {
		t.Fatalf("restored owner: want tank true, got %q %v", owner, ok)
	}
}

func TestRestoreRejectsForeignEncounter(t *testing.T) {
	b := newThreatBook()
	entries := []impl.ThreatEntry{{EncounterID: "other", MobID: "m1", MemberID: "tank", Amount: 10}}
	if err := b.Restore("enc1", entries); !errors.Is(err, impl.ErrSnapshotInvalid) {
		t.Fatalf("want ErrSnapshotInvalid, got %v", err)
	}
}
