package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-game-a-14"
)

var auctionBase = time.Date(2026, 6, 8, 20, 0, 0, 0, time.UTC)

func newCase() *impl.ListingCase {
	return impl.NewListingCase(impl.CaseConfig{MaxRelists: 2, FeePermille: 50})
}

func openListing(t *testing.T, lc *impl.ListingCase, listingID, sellerID string, reserve int64, endsAt time.Time) {
	t.Helper()
	escrow := impl.ItemRef{ItemID: "item-" + listingID, Name: "拍卖品", Qty: 1}
	if err := lc.Open(listingID, sellerID, reserve, endsAt, escrow); err != nil {
		t.Fatalf("open %s: %v", listingID, err)
	}
}

func TestOpenRejectsDuplicateListing(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	escrow := impl.ItemRef{ItemID: "item-x", Name: "拍卖品", Qty: 1}
	if err := lc.Open("L1", "seller-b", 500, auctionBase.Add(time.Hour), escrow); !errors.Is(err, impl.ErrListingExists) {
		t.Fatalf("want ErrListingExists, got %v", err)
	}
}

func TestOpenRejectsNonPositiveReserve(t *testing.T) {
	lc := newCase()
	escrow := impl.ItemRef{ItemID: "item-x", Name: "拍卖品", Qty: 1}
	if err := lc.Open("L1", "seller-a", 0, auctionBase.Add(time.Hour), escrow); !errors.Is(err, impl.ErrInvalidReserve) {
		t.Fatalf("zero reserve: want ErrInvalidReserve, got %v", err)
	}
	if err := lc.Open("L2", "seller-a", -1, auctionBase.Add(time.Hour), escrow); !errors.Is(err, impl.ErrInvalidReserve) {
		t.Fatalf("negative reserve: want ErrInvalidReserve, got %v", err)
	}
}

func TestOpenRejectsEmptyEscrow(t *testing.T) {
	lc := newCase()
	if err := lc.Open("L1", "seller-a", 1000, auctionBase.Add(time.Hour), impl.ItemRef{}); !errors.Is(err, impl.ErrInvalidItem) {
		t.Fatalf("empty escrow: want ErrInvalidItem, got %v", err)
	}
}

func TestBidRejectsSellerBid(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if err := lc.Bid("L1", "seller-a", 1500); !errors.Is(err, impl.ErrSellerBid) {
		t.Fatalf("want ErrSellerBid, got %v", err)
	}
}

func TestBidRejectsNotHigherThanCurrent(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if err := lc.Bid("L1", "buyer-a", 1200); err != nil {
		t.Fatalf("first bid: %v", err)
	}
	if err := lc.Bid("L1", "buyer-b", 1200); !errors.Is(err, impl.ErrBidTooLow) {
		t.Fatalf("equal bid: want ErrBidTooLow, got %v", err)
	}
	if err := lc.Bid("L1", "buyer-b", 900); !errors.Is(err, impl.ErrBidTooLow) {
		t.Fatalf("lower bid: want ErrBidTooLow, got %v", err)
	}
}

func TestBidRejectsClosedListing(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if _, err := lc.Close("L1", auctionBase.Add(24*time.Hour)); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := lc.Bid("L1", "buyer-a", 2000); !errors.Is(err, impl.ErrListingClosed) {
		t.Fatalf("want ErrListingClosed, got %v", err)
	}
}

func TestCloseRejectsBeforeEndsAt(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if _, err := lc.Close("L1", auctionBase.Add(time.Hour)); !errors.Is(err, impl.ErrNotEnded) {
		t.Fatalf("want ErrNotEnded, got %v", err)
	}
}

func TestCloseSellsAboveReserve(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if err := lc.Bid("L1", "buyer-a", 1200); err != nil {
		t.Fatalf("bid: %v", err)
	}
	result, err := lc.Close("L1", auctionBase.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if !result.Sold || result.Price != 1200 || result.Fee != 60 || result.WinnerID != "buyer-a" {
		t.Fatalf("unexpected close result: %+v", result)
	}
}

func TestCloseUnsoldBelowReserve(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if err := lc.Bid("L1", "buyer-a", 900); err != nil {
		t.Fatalf("bid: %v", err)
	}
	result, err := lc.Close("L1", auctionBase.Add(24*time.Hour))
	if err != nil {
		t.Fatalf("close: %v", err)
	}
	if result.Sold || result.Fee != 0 || result.WinnerID != "" || result.Price != 0 {
		t.Fatalf("want unsold without fee, got %+v", result)
	}
}

func TestReturnEscrowRejectsSoldListing(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if err := lc.Bid("L1", "buyer-a", 1500); err != nil {
		t.Fatalf("bid: %v", err)
	}
	if _, err := lc.Close("L1", auctionBase.Add(24*time.Hour)); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := lc.ReturnEscrow("L1"); !errors.Is(err, impl.ErrEscrowNotReturnable) {
		t.Fatalf("want ErrEscrowNotReturnable, got %v", err)
	}
}

func TestReturnEscrowMarksReturned(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if _, err := lc.Close("L1", auctionBase.Add(24*time.Hour)); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := lc.ReturnEscrow("L1"); err != nil {
		t.Fatalf("return escrow: %v", err)
	}
	listing, err := lc.Get("L1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !listing.Returned || listing.Status != impl.StatusUnsold {
		t.Fatalf("want returned unsold listing, got %+v", listing)
	}
}

func TestRelistCreatesDiscountedListing(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if _, err := lc.Close("L1", auctionBase.Add(24*time.Hour)); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := lc.ReturnEscrow("L1"); err != nil {
		t.Fatalf("return escrow: %v", err)
	}
	relisted, err := lc.Relist("L1", 10, auctionBase.Add(48*time.Hour))
	if err != nil {
		t.Fatalf("relist: %v", err)
	}
	if relisted.ListingID != "L1-r1" {
		t.Fatalf("want relisted id L1-r1, got %q", relisted.ListingID)
	}
	if relisted.Reserve != 900 || relisted.Status != impl.StatusOpen || relisted.RelistCount != 1 {
		t.Fatalf("unexpected relisted listing: %+v", relisted)
	}
	stored, err := lc.Get("L1-r1")
	if err != nil {
		t.Fatalf("get relisted: %v", err)
	}
	if stored.Reserve != 900 {
		t.Fatalf("stored reserve mismatch: %+v", stored)
	}
}

func TestRelistRejectsActiveListing(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))
	if _, err := lc.Relist("L1", 10, auctionBase.Add(48*time.Hour)); !errors.Is(err, impl.ErrListingNotClosed) {
		t.Fatalf("want ErrListingNotClosed, got %v", err)
	}
}

func TestHistorySortedByEndsAtDesc(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(10*time.Hour))
	openListing(t, lc, "L2", "seller-a", 2000, auctionBase.Add(30*time.Hour))

	history, err := lc.History("seller-a", 0)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("want 2 listings, got %d", len(history))
	}
	if history[0].ListingID != "L2" || history[1].ListingID != "L1" {
		t.Fatalf("history not sorted by endsAt desc: %+v", history)
	}
}

func TestConcurrentBidsKeepHighest(t *testing.T) {
	lc := newCase()
	openListing(t, lc, "L1", "seller-a", 1000, auctionBase.Add(24*time.Hour))

	const total = 20
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 1; i <= total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_ = lc.Bid("L1", bidderName(i), int64(i)*100)
		}(i)
	}
	close(start)
	wg.Wait()

	listing, err := lc.Get("L1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if listing.HighestBid != int64(total)*100 {
		t.Fatalf("want highest bid %d, got %d", total*100, listing.HighestBid)
	}
	if listing.WinnerID != bidderName(total) {
		t.Fatalf("want winner %s, got %s", bidderName(total), listing.WinnerID)
	}
}

func bidderName(i int) string {
	return "bidder-" + string(rune('a'+i-1))
}
