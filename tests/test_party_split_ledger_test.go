package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-08"
)

type ledgerClock struct {
	now time.Time
}

func (c *ledgerClock) Now() time.Time { return c.now }

func newLedger() *impl.PartyShare {
	clock := &ledgerClock{now: time.Unix(1700000000, 0).UTC()}
	return impl.NewPartyShare(8, clock.Now)
}

func mustJoin(t *testing.T, s *impl.PartyShare, partyID, memberID string) {
	t.Helper()
	if err := s.Join(partyID, memberID); err != nil {
		t.Fatalf("join %s/%s: %v", partyID, memberID, err)
	}
}

func mustWeight(t *testing.T, s *impl.PartyShare, partyID, memberID string, weight int) {
	t.Helper()
	if err := s.SetWeight(partyID, memberID, weight); err != nil {
		t.Fatalf("weight %s/%s=%d: %v", partyID, memberID, weight, err)
	}
}

func mustPot(t *testing.T, s *impl.PartyShare, partyID, kind string, amount int64) {
	t.Helper()
	if err := s.AddPot(partyID, kind, amount); err != nil {
		t.Fatalf("pot %s/%s=%d: %v", partyID, kind, amount, err)
	}
}

func mustDistribute(t *testing.T, s *impl.PartyShare, partyID, roundID string) []impl.ShareLine {
	t.Helper()
	lines, err := s.Distribute(partyID, roundID)
	if err != nil {
		t.Fatalf("distribute %s/%s: %v", partyID, roundID, err)
	}
	return lines
}

func shareIndex(lines []impl.ShareLine) map[string]impl.ShareLine {
	out := make(map[string]impl.ShareLine, len(lines))
	for _, line := range lines {
		out[line.MemberID+"/"+line.Kind] = line
	}
	return out
}

func TestJoinRejectsDuplicateMember(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	if err := s.Join("party-1", "p1"); !errors.Is(err, impl.ErrMemberExists) {
		t.Fatalf("want ErrMemberExists, got %v", err)
	}
}

func TestSetWeightRejectsNegative(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	if err := s.SetWeight("party-1", "p1", -2); !errors.Is(err, impl.ErrInvalidWeight) {
		t.Fatalf("want ErrInvalidWeight, got %v", err)
	}
}

func TestSetWeightRejectsUnknownMember(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	if err := s.SetWeight("party-1", "p2", 3); !errors.Is(err, impl.ErrUnknownMember) {
		t.Fatalf("want ErrUnknownMember, got %v", err)
	}
}

func TestAddPotRejectsUnknownKind(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	if err := s.AddPot("party-1", "gem", 10); !errors.Is(err, impl.ErrInvalidKind) {
		t.Fatalf("want ErrInvalidKind, got %v", err)
	}
}

func TestAddPotRejectsNonPositiveAmount(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	if err := s.AddPot("party-1", impl.PotGold, 0); !errors.Is(err, impl.ErrInvalidAmount) {
		t.Fatalf("want ErrInvalidAmount, got %v", err)
	}
}

func TestDistributeRejectsEmptyRoundID(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustWeight(t, s, "party-1", "p1", 1)
	mustPot(t, s, "party-1", impl.PotGold, 10)
	if _, err := s.Distribute("party-1", ""); !errors.Is(err, impl.ErrInvalidRound) {
		t.Fatalf("want ErrInvalidRound, got %v", err)
	}
}

func TestDistributeRejectsNoRecipients(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustWeight(t, s, "party-1", "p1", 0)
	mustPot(t, s, "party-1", impl.PotGold, 100)
	if _, err := s.Distribute("party-1", "r1"); !errors.Is(err, impl.ErrNoRecipients) {
		t.Fatalf("want ErrNoRecipients, got %v", err)
	}
}

func TestDistributeEqualWeights(t *testing.T) {
	s := newLedger()
	for _, id := range []string{"p1", "p2", "p3", "p4"} {
		mustJoin(t, s, "party-1", id)
		mustWeight(t, s, "party-1", id, 1)
	}
	mustPot(t, s, "party-1", impl.PotGold, 100)
	lines := mustDistribute(t, s, "party-1", "r1")
	if len(lines) != 4 {
		t.Fatalf("want 4 lines, got %d", len(lines))
	}
	for _, line := range lines {
		if line.Amount != 25 || line.Kind != impl.PotGold || line.RoundID != "r1" {
			t.Fatalf("unexpected line: %+v", line)
		}
	}
}

func TestDistributeWeightedShares(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustJoin(t, s, "party-1", "p2")
	mustWeight(t, s, "party-1", "p1", 1)
	mustWeight(t, s, "party-1", "p2", 3)
	mustPot(t, s, "party-1", impl.PotGold, 400)
	lines := shareIndex(mustDistribute(t, s, "party-1", "r1"))
	if got := lines["p1/gold"].Amount; got != 100 {
		t.Fatalf("p1 want 100, got %d", got)
	}
	if got := lines["p2/gold"].Amount; got != 300 {
		t.Fatalf("p2 want 300, got %d", got)
	}
}

func TestDistributeSkipsZeroWeight(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustJoin(t, s, "party-1", "p2")
	mustWeight(t, s, "party-1", "p1", 1)
	mustWeight(t, s, "party-1", "p2", 0)
	mustPot(t, s, "party-1", impl.PotGold, 90)
	lines := mustDistribute(t, s, "party-1", "r1")
	if len(lines) != 1 {
		t.Fatalf("zero weight member must not receive a line, got %d lines", len(lines))
	}
	if lines[0].MemberID != "p1" || lines[0].Amount != 90 {
		t.Fatalf("unexpected line: %+v", lines[0])
	}
}

func TestDistributeSeparatesKinds(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustJoin(t, s, "party-1", "p2")
	mustWeight(t, s, "party-1", "p1", 1)
	mustWeight(t, s, "party-1", "p2", 1)
	mustPot(t, s, "party-1", impl.PotGold, 100)
	mustPot(t, s, "party-1", impl.PotExp, 40)
	lines := shareIndex(mustDistribute(t, s, "party-1", "r1"))
	if len(lines) != 4 {
		t.Fatalf("want 4 lines, got %d", len(lines))
	}
	if got := lines["p1/gold"].Amount; got != 50 {
		t.Fatalf("p1 gold want 50, got %d", got)
	}
	if got := lines["p2/exp"].Amount; got != 20 {
		t.Fatalf("p2 exp want 20, got %d", got)
	}
}

func TestPendingHoldsOfflineShare(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustJoin(t, s, "party-1", "p2")
	mustWeight(t, s, "party-1", "p1", 1)
	mustWeight(t, s, "party-1", "p2", 1)
	if err := s.SetOffline("p2", true); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	mustPot(t, s, "party-1", impl.PotGold, 100)
	mustDistribute(t, s, "party-1", "r1")
	if got := s.Balance("p1"); got != 50 {
		t.Fatalf("online p1 want 50, got %d", got)
	}
	if got := s.Balance("p2"); got != 0 {
		t.Fatalf("offline p2 must not be credited, got %d", got)
	}
	pending, err := s.Pending("party-1")
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(pending) != 1 || pending[0].MemberID != "p2" || pending[0].Amount != 50 {
		t.Fatalf("unexpected pending lines: %+v", pending)
	}
}

func TestDeliverCreditsPendingShare(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p2")
	mustWeight(t, s, "party-1", "p2", 1)
	if err := s.SetOffline("p2", true); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	mustPot(t, s, "party-1", impl.PotGold, 50)
	mustDistribute(t, s, "party-1", "r1")
	pending, err := s.Pending("party-1")
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending: %v %+v", err, pending)
	}
	bogus := impl.ShareLine{RoundID: "missing", PartyID: "party-1", MemberID: "p2", Kind: impl.PotGold, Amount: 1}
	if err := s.Deliver("p2", bogus); !errors.Is(err, impl.ErrUnknownLine) {
		t.Fatalf("want ErrUnknownLine, got %v", err)
	}
	if err := s.Deliver("p2", pending[0]); err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if got := s.Balance("p2"); got != 50 {
		t.Fatalf("want 50 after deliver, got %d", got)
	}
	if err := s.Deliver("p2", pending[0]); !errors.Is(err, impl.ErrAlreadyDelivered) {
		t.Fatalf("want ErrAlreadyDelivered, got %v", err)
	}
	if got := s.Balance("p2"); got != 50 {
		t.Fatalf("double delivery must not credit twice, got %d", got)
	}
}

func TestAuditReturnsRoundLines(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustJoin(t, s, "party-1", "p2")
	mustWeight(t, s, "party-1", "p1", 1)
	mustWeight(t, s, "party-1", "p2", 1)
	mustPot(t, s, "party-1", impl.PotGold, 100)
	mustDistribute(t, s, "party-1", "r9")
	lines, err := s.Audit("r9")
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("want 2 audited lines, got %d", len(lines))
	}
	index := shareIndex(lines)
	if got := index["p1/gold"].Amount; got != 50 {
		t.Fatalf("p1 audit amount want 50, got %d", got)
	}
}

func TestSnapshotRestoreKeepsBalance(t *testing.T) {
	s := newLedger()
	mustJoin(t, s, "party-1", "p1")
	mustJoin(t, s, "party-1", "p2")
	mustWeight(t, s, "party-1", "p1", 1)
	mustWeight(t, s, "party-1", "p2", 1)
	mustPot(t, s, "party-1", impl.PotGold, 100)
	mustDistribute(t, s, "party-1", "r1")
	state := s.Snapshot()
	restored := impl.NewPartyShare(8, time.Now)
	if err := restored.Restore(state); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := restored.Balance("p1"); got != 50 {
		t.Fatalf("want 50 after restore, got %d", got)
	}
}
