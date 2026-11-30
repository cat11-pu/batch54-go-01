package task

import (
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
	// ErrListingExists 表示挂单编号已经存在。
	ErrListingExists = errors.New("listing exists")
	// ErrUnknownListing 表示挂单编号不存在。
	ErrUnknownListing = errors.New("unknown listing")
	// ErrInvalidReserve 表示保留价不合法。
	ErrInvalidReserve = errors.New("invalid reserve")
	// ErrInvalidItem 表示托管物品不完整。
	ErrInvalidItem = errors.New("invalid item")
	// ErrInvalidDiscount 表示重挂折扣不合法。
	ErrInvalidDiscount = errors.New("invalid discount")
	// ErrListingClosed 表示挂单已经结束，不能再出价。
	ErrListingClosed = errors.New("listing closed")
	// ErrNotEnded 表示还没到挂单结束时间。
	ErrNotEnded = errors.New("listing not ended")
	// ErrSellerBid 表示卖家不能给自己出价。
	ErrSellerBid = errors.New("seller cannot bid")
	// ErrBidTooLow 表示出价不高于当前最高价。
	ErrBidTooLow = errors.New("bid too low")
	// ErrRelistLimit 表示重挂次数已经达到上限。
	ErrRelistLimit = errors.New("relist limit reached")
	// ErrListingNotClosed 表示挂单还在进行中，不能重挂。
	ErrListingNotClosed = errors.New("listing not closed")
	// ErrEscrowHeld 表示托管物品还没取回，不能重挂。
	ErrEscrowHeld = errors.New("escrow still held")
	// ErrEscrowNotReturnable 表示当前挂单结果不支持退回托管物品。
	ErrEscrowNotReturnable = errors.New("escrow not returnable")
	// ErrAlreadyReturned 表示托管物品已经退回。
	ErrAlreadyReturned = errors.New("escrow already returned")
	// ErrInvalidFeeRate 表示成交费率不合法。
	ErrInvalidFeeRate = errors.New("invalid fee rate")
)

// 挂单状态取值。
const (
	StatusOpen   = "open"
	StatusSold   = "sold"
	StatusUnsold = "unsold"
)

// ItemRef 是托管在挂单上的物品。
type ItemRef struct {
	ItemID string
	Name   string
	Qty    int
}

// CaseConfig 是构造 ListingCase 时携带的规则配置。
type CaseConfig struct {
	MaxRelists  int
	FeePermille int
}

// Listing 是一张拍卖挂单的完整快照。
type Listing struct {
	ListingID   string
	SellerID    string
	Reserve     int64
	EndsAt      time.Time
	Escrow      ItemRef
	Status      string
	HighestBid  int64
	WinnerID    string
	RelistCount int
	FinalPrice  int64
	Fee         int64
	Returned    bool
}

// BidRecord 是一条出价记录。
type BidRecord struct {
	BidderID string
	Amount   int64
}

// CloseResult 是到期裁定的结果。
type CloseResult struct {
	ListingID     string
	Sold          bool
	WinnerID      string
	Price         int64
	Fee           int64
	Returned      bool
	AlreadyClosed bool
}

type listingState struct {
	listing Listing
	bids    []BidRecord
	rootID  string
	spawned bool
}

// ListingCase 处理拍卖到期时的成交裁定、流拍退回与降价重挂。
type ListingCase struct {
	cfg         CaseConfig
	mu          sync.Mutex
	listings    map[string]*listingState
	order       []string
	rootRelists map[string]int
}

// NewListingCase 构造一个 ListingCase。
func NewListingCase(cfg CaseConfig) *ListingCase {
	return &ListingCase{
		cfg:         cfg,
		listings:    make(map[string]*listingState),
		rootRelists: make(map[string]int),
	}
}

// Open 登记一张带托管物品的拍卖挂单。
func (l *ListingCase) Open(listingID, sellerID string, reserve int64, endsAt time.Time, escrow ItemRef) error {
	if reserve <= 0 {
		return ErrInvalidReserve
	}
	if escrow.ItemID == "" || escrow.Qty <= 0 {
		return ErrInvalidItem
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if _, ok := l.listings[listingID]; ok {
		return ErrListingExists
	}

	state := &listingState{
		listing: Listing{
			ListingID:   listingID,
			SellerID:    sellerID,
			Reserve:     reserve,
			EndsAt:      endsAt,
			Escrow:      escrow,
			Status:      StatusOpen,
			RelistCount: 0,
		},
		rootID: listingID,
	}
	l.listings[listingID] = state
	l.order = append(l.order, listingID)
	return nil
}

// Bid 记录一次出价。
func (l *ListingCase) Bid(listingID, bidderID string, amount int64) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	state, ok := l.listings[listingID]
	if !ok {
		return ErrUnknownListing
	}
	if state.listing.Status != StatusOpen {
		return ErrListingClosed
	}
	if bidderID == state.listing.SellerID {
		return ErrSellerBid
	}
	if amount <= state.listing.HighestBid {
		return ErrBidTooLow
	}

	state.bids = append(state.bids, BidRecord{BidderID: bidderID, Amount: amount})
	state.listing.HighestBid = amount
	state.listing.WinnerID = bidderID
	return nil
}

// Close 在到期后裁定成交或流拍。
func (l *ListingCase) Close(listingID string, at time.Time) (CloseResult, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	state, ok := l.listings[listingID]
	if !ok {
		return CloseResult{}, ErrUnknownListing
	}

	if state.listing.Status != StatusOpen {
		return l.closeResult(state), nil
	}
	if at.Before(state.listing.EndsAt) {
		return CloseResult{}, ErrNotEnded
	}

	if state.listing.HighestBid >= state.listing.Reserve {
		price := state.listing.HighestBid
		fee := price * int64(l.cfg.FeePermille) / 1000
		state.listing.Status = StatusSold
		state.listing.FinalPrice = price
		state.listing.Fee = fee
	} else {
		state.listing.Status = StatusUnsold
		state.listing.FinalPrice = 0
		state.listing.Fee = 0
		state.listing.WinnerID = ""
	}

	result := l.closeResult(state)
	result.AlreadyClosed = false
	return result, nil
}

// Relist 按原保留价的折扣生成一张新挂单。
func (l *ListingCase) Relist(listingID string, discountPct int, newEndsAt time.Time) (Listing, error) {
	if discountPct < 0 || discountPct > 90 {
		return Listing{}, ErrInvalidDiscount
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	state, ok := l.listings[listingID]
	if !ok {
		return Listing{}, ErrUnknownListing
	}
	if state.listing.Status == StatusOpen {
		return Listing{}, ErrListingNotClosed
	}
	if !state.listing.Returned {
		return Listing{}, ErrEscrowHeld
	}
	if state.spawned {
		return Listing{}, ErrEscrowHeld
	}
	chainCount := l.rootRelists[state.rootID]
	if chainCount >= l.cfg.MaxRelists {
		return Listing{}, ErrRelistLimit
	}

	newCount := chainCount + 1
	newID := state.rootID + "-r" + strconv.Itoa(newCount)
	if _, exists := l.listings[newID]; exists {
		return Listing{}, ErrListingExists
	}

	newReserve := state.listing.Reserve * int64(100-discountPct) / 100
	newListing := Listing{
		ListingID:   newID,
		SellerID:    state.listing.SellerID,
		Reserve:     newReserve,
		EndsAt:      newEndsAt,
		Escrow:      state.listing.Escrow,
		Status:      StatusOpen,
		RelistCount: newCount,
	}
	l.listings[newID] = &listingState{
		listing: newListing,
		rootID:  state.rootID,
	}
	l.order = append(l.order, newID)
	l.rootRelists[state.rootID] = newCount
	state.spawned = true
	return newListing, nil
}

// ReturnEscrow 把流拍挂单的托管物品退回卖家。
func (l *ListingCase) ReturnEscrow(listingID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	state, ok := l.listings[listingID]
	if !ok {
		return ErrUnknownListing
	}
	if state.listing.Status != StatusUnsold {
		if state.listing.Returned {
			return ErrAlreadyReturned
		}
		return ErrEscrowNotReturnable
	}
	if state.listing.Returned {
		return ErrAlreadyReturned
	}

	state.listing.Returned = true
	return nil
}

// History 返回卖家的挂单记录。
func (l *ListingCase) History(sellerID string, limit int) ([]Listing, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	var result []Listing
	for _, id := range l.order {
		state := l.listings[id]
		if state.listing.SellerID == sellerID {
			result = append(result, state.listing)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].EndsAt.Equal(result[j].EndsAt) {
			return result[i].ListingID < result[j].ListingID
		}
		return result[i].EndsAt.After(result[j].EndsAt)
	})
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

// Get 返回单张挂单的当前快照。
func (l *ListingCase) Get(listingID string) (Listing, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	state, ok := l.listings[listingID]
	if !ok {
		return Listing{}, ErrUnknownListing
	}
	return state.listing, nil
}

// Bids 返回挂单上的出价记录。
func (l *ListingCase) Bids(listingID string) ([]BidRecord, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	state, ok := l.listings[listingID]
	if !ok {
		return nil, ErrUnknownListing
	}
	return append([]BidRecord(nil), state.bids...), nil
}

// SetFeeRate 调整成交费率，单位是千分比。
func (l *ListingCase) SetFeeRate(permille int) error {
	if permille < 0 || permille > 1000 {
		return ErrInvalidFeeRate
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg.FeePermille = permille
	return nil
}

// Active 返回仍在进行中的挂单编号。
func (l *ListingCase) Active() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	active := make([]string, 0)
	for _, id := range l.order {
		if l.listings[id].listing.Status == StatusOpen {
			active = append(active, id)
		}
	}
	return active
}

func (l *ListingCase) closeResult(state *listingState) CloseResult {
	return CloseResult{
		ListingID:     state.listing.ListingID,
		Sold:          state.listing.Status == StatusSold,
		WinnerID:      state.listing.WinnerID,
		Price:         state.listing.FinalPrice,
		Fee:           state.listing.Fee,
		Returned:      state.listing.Returned,
		AlreadyClosed: state.listing.Status != StatusOpen,
	}
}
