package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-07"
)

type lootClock struct {
	now time.Time
}

func (c *lootClock) Now() time.Time { return c.now }

func (c *lootClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newLootClaim() (*impl.LootClaim, *lootClock) {
	clock := &lootClock{now: time.Unix(1700000000, 0).UTC()}
	return impl.NewLootClaim(clock.Now), clock
}

func mustOpen(t *testing.T, l *impl.LootClaim, dropID, itemID string, candidates []string) {
	t.Helper()
	if err := l.Open(dropID, itemID, candidates, impl.LootNeedGreed, time.Minute); err != nil {
		t.Fatalf("open %s: %v", dropID, err)
	}
}

func mustBid(t *testing.T, l *impl.LootClaim, need bool, dropID, playerID string, roll int) {
	t.Helper()
	var err error
	if need {
		err = l.Need(dropID, playerID, roll)
	} else {
		err = l.Greed(dropID, playerID, roll)
	}
	if err != nil {
		t.Fatalf("bid %s/%s roll %d: %v", dropID, playerID, roll, err)
	}
}

func TestOpenRejectsEmptyDropID(t *testing.T) {
	l, _ := newLootClaim()
	err := l.Open("", "item-1", []string{"p1"}, impl.LootNeedGreed, time.Minute)
	if !errors.Is(err, impl.ErrInvalidDrop) {
		t.Fatalf("want ErrInvalidDrop, got %v", err)
	}
}

func TestOpenRejectsNoCandidates(t *testing.T) {
	l, _ := newLootClaim()
	err := l.Open("drop-1", "item-1", nil, impl.LootNeedGreed, time.Minute)
	if !errors.Is(err, impl.ErrNoCandidates) {
		t.Fatalf("want ErrNoCandidates, got %v", err)
	}
}

func TestOpenRejectsDuplicateDrop(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1"})
	err := l.Open("drop-1", "item-2", []string{"p2"}, impl.LootNeedGreed, time.Minute)
	if !errors.Is(err, impl.ErrDropExists) {
		t.Fatalf("want ErrDropExists, got %v", err)
	}
}

func TestNeedRejectsNonCandidate(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1", "p2"})
	err := l.Need("drop-1", "p3", 50)
	if !errors.Is(err, impl.ErrNotCandidate) {
		t.Fatalf("want ErrNotCandidate, got %v", err)
	}
}

func TestNeedRejectsInvalidRoll(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1"})
	err := l.Need("drop-1", "p1", 0)
	if !errors.Is(err, impl.ErrInvalidRoll) {
		t.Fatalf("want ErrInvalidRoll, got %v", err)
	}
}

func TestNeedRejectsDuplicateBid(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1"})
	mustBid(t, l, true, "drop-1", "p1", 50)
	err := l.Greed("drop-1", "p1", 60)
	if !errors.Is(err, impl.ErrAlreadyBid) {
		t.Fatalf("want ErrAlreadyBid, got %v", err)
	}
}

func TestPassRejectsNonCandidate(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1"})
	err := l.Pass("drop-1", "p9")
	if !errors.Is(err, impl.ErrNotCandidate) {
		t.Fatalf("want ErrNotCandidate, got %v", err)
	}
}

func TestBidsListRecordedBids(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1", "p2", "p3"})
	mustBid(t, l, false, "drop-1", "p1", 10)
	mustBid(t, l, false, "drop-1", "p2", 20)
	mustBid(t, l, false, "drop-1", "p3", 30)
	bids, err := l.Bids("drop-1")
	if err != nil {
		t.Fatalf("bids: %v", err)
	}
	if len(bids) != 3 {
		t.Fatalf("want 3 bids, got %d", len(bids))
	}
	for i, want := range []string{"p1", "p2", "p3"} {
		if bids[i].PlayerID != want || bids[i].Seq != i+1 {
			t.Fatalf("bid %d want %s seq %d, got %+v", i, want, i+1, bids[i])
		}
	}
}

func TestResolvePicksHighestGreedRoll(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1", "p2"})
	mustBid(t, l, false, "drop-1", "p1", 10)
	mustBid(t, l, false, "drop-1", "p2", 90)
	winner, err := l.Resolve("drop-1")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if winner.PlayerID != "p2" || winner.Roll != 90 || winner.Kind != impl.BidGreed {
		t.Fatalf("unexpected winner: %+v", winner)
	}
}

func TestResolvePicksHighestNeedRoll(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1", "p2"})
	mustBid(t, l, true, "drop-1", "p1", 5)
	mustBid(t, l, true, "drop-1", "p2", 40)
	winner, err := l.Resolve("drop-1")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if winner.PlayerID != "p2" || winner.Roll != 40 || winner.Kind != impl.BidNeed {
		t.Fatalf("unexpected winner: %+v", winner)
	}
}

func TestResolveWithoutBids(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1"})
	if _, err := l.Resolve("drop-1"); !errors.Is(err, impl.ErrNoBids) {
		t.Fatalf("want ErrNoBids, got %v", err)
	}
}

func TestResolveIsIdempotent(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1", "p2"})
	mustBid(t, l, false, "drop-1", "p1", 70)
	mustBid(t, l, false, "drop-1", "p2", 20)
	first, err := l.Resolve("drop-1")
	if err != nil {
		t.Fatalf("first resolve: %v", err)
	}
	second, err := l.Resolve("drop-1")
	if err != nil {
		t.Fatalf("second resolve: %v", err)
	}
	if first != second {
		t.Fatalf("resolve must be idempotent: first %+v second %+v", first, second)
	}
	if first.PlayerID != "p1" {
		t.Fatalf("want p1, got %s", first.PlayerID)
	}
}

func TestClaimRejectsNonWinner(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1", "p2"})
	mustBid(t, l, false, "drop-1", "p1", 80)
	mustBid(t, l, false, "drop-1", "p2", 30)
	if _, err := l.Resolve("drop-1"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := l.Claim("drop-1", "p2"); !errors.Is(err, impl.ErrNotWinner) {
		t.Fatalf("want ErrNotWinner, got %v", err)
	}
}

func TestClaimWinnerSucceedsOnce(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1"})
	mustBid(t, l, true, "drop-1", "p1", 55)
	if _, err := l.Resolve("drop-1"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := l.Claim("drop-1", "p1"); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if err := l.Claim("drop-1", "p1"); !errors.Is(err, impl.ErrAlreadyClaimed) {
		t.Fatalf("want ErrAlreadyClaimed, got %v", err)
	}
}

func TestClaimRequiresResolve(t *testing.T) {
	l, _ := newLootClaim()
	mustOpen(t, l, "drop-1", "item-1", []string{"p1"})
	mustBid(t, l, false, "drop-1", "p1", 40)
	if err := l.Claim("drop-1", "p1"); !errors.Is(err, impl.ErrNotResolved) {
		t.Fatalf("want ErrNotResolved, got %v", err)
	}
}
