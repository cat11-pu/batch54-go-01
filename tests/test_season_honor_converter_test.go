package task

import (
	"errors"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-10"
)

type honorClock struct {
	now time.Time
}

func (c *honorClock) Now() time.Time { return c.now }

func (c *honorClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newConverter() (*impl.HonorConverter, *honorClock) {
	clock := &honorClock{now: time.Unix(1700000000, 0).UTC()}
	return impl.NewHonorConverter(impl.HonorConfig{
		HonorCap:     10000,
		TierStep:     1000,
		MaxTier:      5,
		ReissueAfter: 72 * time.Hour,
	}, clock.Now), clock
}

func mustConvert(t *testing.T, h *impl.HonorConverter, seasonID, playerID string, rating int, honor int64) impl.HonorAward {
	t.Helper()
	award, err := h.Convert(seasonID, playerID, rating, honor)
	if err != nil {
		t.Fatalf("convert %s/%s: %v", seasonID, playerID, err)
	}
	return award
}

func mustClose(t *testing.T, h *impl.HonorConverter, seasonID string, at time.Time) {
	t.Helper()
	if err := h.Close(seasonID, at); err != nil {
		t.Fatalf("close %s: %v", seasonID, err)
	}
}

func TestConvertRejectsEmptyPlayer(t *testing.T) {
	h, _ := newConverter()
	_, err := h.Convert("s1", "", 100, 0)
	if !errors.Is(err, impl.ErrInvalidPlayer) {
		t.Fatalf("want ErrInvalidPlayer, got %v", err)
	}
}

func TestConvertRejectsNegativeHonor(t *testing.T) {
	h, _ := newConverter()
	_, err := h.Convert("s1", "p1", 100, -5)
	if !errors.Is(err, impl.ErrInvalidHonor) {
		t.Fatalf("want ErrInvalidHonor, got %v", err)
	}
}

func TestConvertRejectsRatingTooHigh(t *testing.T) {
	h, _ := newConverter()
	_, err := h.Convert("s1", "p1", 6000, 100)
	if !errors.Is(err, impl.ErrInvalidRating) {
		t.Fatalf("want ErrInvalidRating, got %v", err)
	}
}

func TestConvertComputesPointsAndTier(t *testing.T) {
	h, _ := newConverter()
	award := mustConvert(t, h, "s1", "p1", 100, 500)
	if award.Points != 250 {
		t.Fatalf("want 250 points, got %d", award.Points)
	}
	if award.Tier != 1 {
		t.Fatalf("want tier 1, got %d", award.Tier)
	}
	if award.AwardID == "" {
		t.Fatal("award id must be assigned")
	}
}

func TestConvertKeepsHigherTier(t *testing.T) {
	h, _ := newConverter()
	first := mustConvert(t, h, "s1", "p1", 1000, 0)
	if first.Points != 2000 || first.Tier != 3 {
		t.Fatalf("unexpected first award: %+v", first)
	}
	second := mustConvert(t, h, "s1", "p1", 100, 0)
	if second.Points != 2000 {
		t.Fatalf("points must not drop, got %d", second.Points)
	}
	if second.Tier != 3 {
		t.Fatalf("tier must not drop, got %d", second.Tier)
	}
}

func TestTierOfFirstTier(t *testing.T) {
	h, _ := newConverter()
	if got := h.TierOf(0); got != 1 {
		t.Fatalf("want tier 1, got %d", got)
	}
	if got := h.TierOf(999); got != 1 {
		t.Fatalf("want tier 1, got %d", got)
	}
}

func TestTierOfMidTier(t *testing.T) {
	h, _ := newConverter()
	if got := h.TierOf(2500); got != 3 {
		t.Fatalf("want tier 3, got %d", got)
	}
}

func TestTierOfCapsAtMaxTier(t *testing.T) {
	h, _ := newConverter()
	if got := h.TierOf(1000000); got != 5 {
		t.Fatalf("want tier 5, got %d", got)
	}
}

func TestIssueRequiresSealedSeason(t *testing.T) {
	h, _ := newConverter()
	award := mustConvert(t, h, "s1", "p1", 100, 0)
	if _, err := h.Issue(award.AwardID); !errors.Is(err, impl.ErrSeasonNotClosed) {
		t.Fatalf("want ErrSeasonNotClosed, got %v", err)
	}
}

func TestCloseSealsSeason(t *testing.T) {
	h, clock := newConverter()
	mustConvert(t, h, "s1", "p1", 100, 0)
	mustClose(t, h, "s1", clock.Now())
	if !h.Sealed("s1") {
		t.Fatal("season must be sealed after Close")
	}
}

func TestCloseTwiceRejected(t *testing.T) {
	h, clock := newConverter()
	mustConvert(t, h, "s1", "p1", 100, 0)
	mustClose(t, h, "s1", clock.Now())
	if err := h.Close("s1", clock.Now()); !errors.Is(err, impl.ErrSeasonClosed) {
		t.Fatalf("want ErrSeasonClosed, got %v", err)
	}
}

func TestIssueMarksAwardIssued(t *testing.T) {
	h, clock := newConverter()
	award := mustConvert(t, h, "s1", "p1", 100, 0)
	mustClose(t, h, "s1", clock.Now())
	res, err := h.Issue(award.AwardID)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !res.Issued || res.Duplicate {
		t.Fatalf("want first issue, got %+v", res)
	}
	if res.Tier != 1 {
		t.Fatalf("want tier 1, got %d", res.Tier)
	}
}

func TestIssueRejectsUnknownAward(t *testing.T) {
	h, _ := newConverter()
	if _, err := h.Issue("award-404"); !errors.Is(err, impl.ErrUnknownAward) {
		t.Fatalf("want ErrUnknownAward, got %v", err)
	}
}

func TestReissueRejectsZeroLimit(t *testing.T) {
	h, _ := newConverter()
	if _, err := h.Reissue("s1", 0); !errors.Is(err, impl.ErrReissueLimit) {
		t.Fatalf("want ErrReissueLimit, got %v", err)
	}
}

func TestReissueRespectsLimit(t *testing.T) {
	h, clock := newConverter()
	mustConvert(t, h, "s1", "p1", 100, 0)
	mustConvert(t, h, "s1", "p2", 200, 0)
	mustClose(t, h, "s1", clock.Now())
	clock.Advance(73 * time.Hour)
	ids, err := h.Reissue("s1", 1)
	if err != nil {
		t.Fatalf("reissue: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("want 1 reissued award, got %d", len(ids))
	}
	if ids[0] != "award-1" {
		t.Fatalf("want award-1, got %s", ids[0])
	}
}
