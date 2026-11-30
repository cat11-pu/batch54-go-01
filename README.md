# batch54-go-game-a-07

模块路径：`gsb/batch54-go-game-a-07`
包名：`task`
源文件：`loot_rights_assigner.go`

## 题面

周三深夜公会团本出了分配事故：同一件史诗戒指掉了两次，第一次队长开了需求贪婪，三名队员同时点贪婪且点数相同，系统却让三人各自拿到一份，物品被复制三份；第二次有人点需求、也有人点贪婪，结算时贪婪最高分拿走了物品；还有一次全队放弃后掉落挂在拾取列表里，超过时限仍能被领取，团队仓库里同一件物品被回收两次。当晚一共涉及十几件掉落，公会说分配规则再对不上，下一周的团本就不开了。

请修复 gsb/batch54-go-game-a-07 中的 loot_rights_assigner.go，包名 task，核心类型 LootClaim，拾取权、竞价顺序、裁决结果与领取状态都记录在该类型内。关键入口：
NewLootClaim(clock func() time.Time) *LootClaim
Open(dropID, itemID string, candidates []string, mode LootMode, ttl time.Duration) error
Need(dropID, playerID string, roll int) error
Greed(dropID, playerID string, roll int) error
Pass(dropID, playerID string) error
Resolve(dropID string) (Winner, error)
Claim(dropID, playerID string) error
Expire(now time.Time) []string
Bids(dropID string) ([]BidView, error)
Pending() []string

行为要求：
① Open 校验掉落编号、候选名单与时限：空掉落编号返回 ErrInvalidDrop，候选为空或含空成员返回 ErrNoCandidates，时限不大于零返回 ErrInvalidTTL，同一掉落重复开启返回 ErrDropExists。
② 只有候选名单内的成员可以竞价或放弃，其他人返回 ErrNotCandidate；已经放弃的成员再次竞价返回 ErrPassed。
③ 每名成员对同一掉落只能出价一次，先需求后贪婪或先贪婪后需求都返回 ErrAlreadyBid。
④ 点数必须在 1 到 100 之间，越界返回 ErrInvalidRoll。
⑤ 竞价记录按入队顺序保留，Bids 返回的序号从 1 连续递增，不因裁决改变。
⑥ 没有任何出价时 Resolve 返回 ErrNoBids；裁决完成后重复 Resolve 必须返回同一胜者，不能重新抽签。
⑦ 存在需求出价时，贪婪出价无论点数多高都不能胜出；只在需求档内比较点数。
⑧ 同一档内点数高者胜；点数完全相同时按入队先后裁决，先入队者胜，结果必须稳定且不依赖遍历顺序。
⑨ 只有已裁决的胜者可以 Claim；非胜者返回 ErrNotWinner，裁决之前领取返回 ErrNotResolved。
⑩ 同一掉落只能被领取一次，第二次返回 ErrAlreadyClaimed。
⑪ 掉落超过时限后领取必须返回 ErrExpired；Expire 只回收一次，返回过的掉落编号不得再次出现，物品回到队伍池。
⑫ Snapshot 与 Restore 往返保留候选、出价顺序、裁决结果与领取状态，恢复后再次 Resolve 结果不变。

硬约束：同一次掉落的并发出价与裁决必须原子，不能出现两人同时胜出或同一物品发放两次；放弃、裁决、领取存在严格先后顺序，后到的操作必须被拒绝；快照恢复后计时以绝对截止时刻为准。

验收：go test ./... 的 15 条全部通过；不得修改或跳过用例，不得针对固定输入写死；并发与恢复场景自行验证；只做本地实现，不引入第三方依赖。

## 运行

```bash
go test ./... -count=1
```
