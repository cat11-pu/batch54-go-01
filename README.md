# batch54-go-game-a-15

- 模块路径：`gsb/batch54-go-game-a-15`
- 包名：`task`
- 实现文件：`trade_escrow_lock.go`
- 入口类型：`EscrowHold`

## 题面

玩家交易功能上线第一周就炸了：有人把同一把橙武同时挂进两笔交易，两笔都显示托管成功，交换完成后双方各拿到一把，凭空多出一件装备；还有人先点了确认，又往托管清单里塞了一件白装，对面没刷新页面，交换照常完成，白装凭空消失；超时释放的定时任务和交换请求撞在同一秒，装备既完成了交换又被退回，玩家直接截图来投诉。周末跨服对局结束后，玩家会集中互换装备，托管量是平时的几十倍。代码在 gsb/batch54-go-game-a-15 下的 trade_escrow_lock.go，包名 task，入口类型 EscrowHold，现在要把托管锁、双方确认与超时释放补完。

需要保留的公开接口如下，签名必须与调用方一致：

NewEscrowHold(cfg HoldConfig) *EscrowHold
Open(tradeID, a, b string) error
SetDeadline(tradeID string, at time.Time) error
Deposit(tradeID, playerID string, items []ItemRef) error
Confirm(tradeID, playerID string) error
Swap(tradeID string) (SwapResult, error)
Cancel(tradeID, reason string) error
Expire(now time.Time) []string
Items(tradeID, playerID string) ([]ItemRef, error)
State(tradeID string) (TradeState, error)
OpenTrades() []string

TradeState 保留 TradeID、PlayerA、PlayerB、Status、Deadline、Version、AConfirmed、BConfirmed、ItemCount；SwapResult 保留 TradeID、Swapped、Version、ToA、ToB、Total；HoldConfig 保留 DefaultTTL。

托管行为需要满足下面这些点：

一、Open 遇到重复交易编号返回 ErrTradeExists；双方编号相同或任意一方为空返回 ErrSamePlayer。
二、Deposit 对不存在的交易返回 ErrUnknownTrade，对非参与方返回 ErrNotParty，对已经结束的交易返回 ErrTradeClosed；清单为空或物品编号为空、数量不大于零返回 ErrEmptyDeposit。
三、物品一旦托管就进入锁定状态，同一件物品不能同时进入两笔交易，后一次托管返回 ErrItemLocked，且不能影响先得到锁的那笔交易。
四、一方确认之后再往自己的清单里追加物品，该方的确认必须立即失效，交易回到未确认状态，此时 Swap 返回 ErrConfirmRevoked 而不是直接交换。
五、Confirm 只接受参与方，重复确认保持幂等；确认状态要和托管清单的版本对应，清单变了旧确认就不算数。
六、双方都确认之后 Swap 才能原子交换：甲方拿到乙方托管的全部物品，乙方拿到甲方的全部物品，结果里的 ToA、ToB 与 Total 要和托管清单一致。
七、同一笔交易只能交换一次，第二次 Swap 返回 ErrAlreadySwapped，物品总数不能增加。
八、Expire 与 Swap 撞在同一时刻只能有一方生效：要么完成交换，要么整笔释放，物品总数保持不变，不能出现既交换又释放的复制。
九、Cancel 对不存在的交易返回 ErrUnknownTrade，对已结束的交易返回 ErrTradeClosed；取消后托管物品整笔释放，后续 Swap 返回 ErrTradeClosed。
十、Expire 释放所有截止时间不晚于 now 且仍在进行中的交易，按编号升序返回释放的交易编号，已经交换或取消的交易不受影响。
十一、Items 只允许参与方读取，返回的是副本，调用方改动不影响托管清单；State 对不存在的交易返回 ErrUnknownTrade。
十二、OpenTrades 按编号升序返回仍在进行中的交易；SetDeadline 只接受非零时间，否则返回 ErrInvalidDeadline。

硬约束有两类：同一件物品会被并发托管到多笔交易，锁定判定必须原子，物品不能同时出现在两笔交易里；交换、取消、超时释放三条路径互斥，任何时刻一笔交易只能落到一个终态，物品总数在整个过程中恒定。

验收方式：在仓库根目录执行 go test ./...，15 条测试必须全部通过；不得修改或跳过测试，也不得针对固定输入写死返回值；并发与超时行为请自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
go test ./... -count=1
```

测试文件位于 `tests/test_trade_escrow_lock_test.go`，通过 `impl "gsb/batch54-go-game-a-15"` 导入被测包。
