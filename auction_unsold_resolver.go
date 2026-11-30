package task

import (
	"errors"
	"sync"
	"time"
)

var (
	errNotImplemented = errors.New("not implemented")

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
	listing     Listing
	bids        []BidRecord
	closed      bool
	escrowTaken bool
}

// ListingCase 处理拍卖到期时的成交裁定、流拍退回与降价重挂。
type ListingCase struct {
	cfg CaseConfig
	mu  sync.Mutex
}

// NewListingCase 构造一个 ListingCase。
func NewListingCase(cfg CaseConfig) *ListingCase {
	return &ListingCase{cfg: cfg}
}

// Open 登记一张带托管物品的拍卖挂单。
func (l *ListingCase) Open(listingID, sellerID string, reserve int64, endsAt time.Time, escrow ItemRef) error {
	return errNotImplemented
}

// Bid 记录一次出价。
func (l *ListingCase) Bid(listingID, bidderID string, amount int64) error {
	return errNotImplemented
}

// Close 在到期后裁定成交或流拍。
func (l *ListingCase) Close(listingID string, at time.Time) (CloseResult, error) {
	return CloseResult{}, errNotImplemented
}

// Relist 按原保留价的折扣生成一张新挂单。
func (l *ListingCase) Relist(listingID string, discountPct int, newEndsAt time.Time) (Listing, error) {
	return Listing{}, errNotImplemented
}

// ReturnEscrow 把流拍挂单的托管物品退回卖家。
func (l *ListingCase) ReturnEscrow(listingID string) error {
	return errNotImplemented
}

// History 返回卖家的挂单记录。
func (l *ListingCase) History(sellerID string, limit int) ([]Listing, error) {
	return nil, errNotImplemented
}

// Get 返回单张挂单的当前快照。
func (l *ListingCase) Get(listingID string) (Listing, error) {
	return Listing{}, errNotImplemented
}

// Bids 返回挂单上的出价记录。
func (l *ListingCase) Bids(listingID string) ([]BidRecord, error) {
	return nil, errNotImplemented
}

// SetFeeRate 调整成交费率，单位是千分比。
func (l *ListingCase) SetFeeRate(permille int) error {
	return errNotImplemented
}

// Active 返回仍在进行中的挂单编号。
func (l *ListingCase) Active() []string {
	return nil
}
