# batch54-go-game-a-14

- 模块路径：`gsb/batch54-go-game-a-14`
- 包名：`task`
- 实现文件：`auction_unsold_resolver.go`
- 入口类型：`ListingCase`

## 题面

拍卖行到期结算连着三天对不上账：一批保留价一千的挂单，最高出价正好一千，被系统判成流拍，买家白等一夜，卖家也拿不到钱；有几张挂单到期后连着点了两次结算，托管装备被退了两份，凭空复制出多件物品；还有卖家连续降价重挂，单子越挂越多，仓库里的同一件装备被挂到了五个单子上。这些挂单的成交价还会同步到全服排行，玩家在拍卖界面看到的数字和榜单必须一致。代码在 gsb/batch54-go-game-a-14 下的 auction_unsold_resolver.go，包名 task，入口类型 ListingCase，现在要把到期裁定、流拍退回与降价重挂补齐。

需要保留的公开接口如下，签名必须与调用方一致：

NewListingCase(cfg CaseConfig) *ListingCase
Open(listingID, sellerID string, reserve int64, endsAt time.Time, escrow ItemRef) error
Bid(listingID, bidderID string, amount int64) error
Close(listingID string, at time.Time) (CloseResult, error)
Relist(listingID string, discountPct int, newEndsAt time.Time) (Listing, error)
ReturnEscrow(listingID string) error
History(sellerID string, limit int) ([]Listing, error)
Get(listingID string) (Listing, error)
Bids(listingID string) ([]BidRecord, error)
SetFeeRate(permille int) error
Active() []string

Listing 保留 ListingID、SellerID、Reserve、EndsAt、Escrow、Status、HighestBid、WinnerID、RelistCount、FinalPrice、Fee、Returned；CloseResult 保留 ListingID、Sold、WinnerID、Price、Fee、Returned、AlreadyClosed；BidRecord 保留 BidderID 与 Amount；CaseConfig 保留 MaxRelists 与 FeePermille。

裁定行为需要满足下面这些点：

一、Open 遇到重复的挂单编号返回 ErrListingExists，保留价不大于零返回 ErrInvalidReserve，托管物品编号为空或数量不大于零返回 ErrInvalidItem。
二、Bid 对不存在的挂单返回 ErrUnknownListing，对已结束的挂单返回 ErrListingClosed，卖家自己出价返回 ErrSellerBid。
三、Bid 的出价必须严格高于当前最高价，否则返回 ErrBidTooLow，被拒绝的出价不能写进出价记录。
四、Close 在挂单到期之前调用返回 ErrNotEnded；到期后最高出价不低于保留价即判定成交，成交价取最高出价，成交费按 FinalPrice 乘 FeePermille 再除以一千计算并向下取整。
五、最高出价恰好等于保留价也必须成交，不能判成流拍，也不能少收成交费。
六、最高出价低于保留价或根本没人出价时判为流拍：不产生成交费，不写赢家，托管物品转为待退回状态。
七、同一张挂单重复 Close 只能生效一次，第二次返回 AlreadyClosed 为真的结果，托管物品不能被退回两次，成交费也不能重复计。
八、ReturnEscrow 只对已流拍的挂单有效，成交挂单返回 ErrEscrowNotReturnable，已经退过的返回 ErrAlreadyReturned。
九、Relist 只接受已流拍且托管物品已退回的挂单，否则分别返回 ErrListingNotClosed 与 ErrEscrowHeld；折扣必须在 0 到 90 之间，否则返回 ErrInvalidDiscount。
十、重挂生成的新单编号是原编号加 -rN，N 为重挂序号；新保留价等于原保留价乘折扣后的金额向下取整，新单状态为进行中。
十一、重挂次数受 CaseConfig 里的 MaxRelists 限制，超过上限必须返回 ErrRelistLimit，不能继续生成新单。
十二、History 按结束时间从晚到早返回卖家的挂单，limit 大于零时最多返回 limit 条；Get 对不存在的编号返回 ErrUnknownListing；Bids 按提交顺序返回出价记录；Active 返回仍在进行中的挂单编号；SetFeeRate 只接受零到一千之间的千分比，否则返回 ErrInvalidFeeRate。

硬约束有两类：同一张挂单会被多个出价请求并发命中，最高价与赢家必须始终保持一致，不能出现后到的低价覆盖先前的高价；到期裁定与退回必须幂等，重复触发不能复制托管物品。

验收方式：在仓库根目录执行 go test ./...，15 条测试必须全部通过；不得修改或跳过测试，也不得针对固定输入写死返回值；并发与重复裁定行为请自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
go test ./... -count=1
```

测试文件位于 `tests/test_auction_unsold_resolver_test.go`，通过 `impl "gsb/batch54-go-game-a-14"` 导入被测包。
