# 副本组队的职责配额、装等门槛与周期锁定

## 题面

游戏里的副本组队玩法上线当天，客服收到三类投诉：一支队伍凑出了四名输出，坦克和治疗各只有一名，战斗一开就被首领一波带走；一名装等只有 100 的玩家点进 120 装等的副本，系统直接把他塞进了队伍，其他四名玩家原地退出；还有玩家本周已经打过这个副本，锁定还没到期又被编进了新队伍，周常奖励被算成两次。

这些逻辑都在 `gsb/batch54-go-game-a-19` 的 `dungeon_role_matcher.go`，包名 `task`，主类型 `RoleSlot`，组队流程由 `RoleMatcher` 承担。目前 `Queue`、`Form`、`Lock`、`Eligible`、`Cancel`、`Backfill` 返回的都是零值，副本门口一个队伍都组不出来，需要把配额、门槛与锁定补齐。调用方按以下签名使用：`NewRoleMatcher(cfg MatchConfig) *RoleMatcher`、`RegisterDungeon(info DungeonInfo) error`、`Queue(playerID, dungeonID string, role Role, ilvl int) (QueueEntry, error)`、`Form(dungeonID string) (Group, error)`、`Lock(playerID, dungeonID string, until time.Time) error`、`Eligible(playerID, dungeonID string) (bool, string)`、`Cancel(playerID string) error`、`Backfill(groupID string, playerID string) error`、`Group(groupID string) (Group, bool)`、`Queued(dungeonID string) []QueueEntry`、`Pending(playerID string) bool`、`Snapshot() (MatchState, error)`、`Restore(s MatchState) error`。

需要落地的行为：

1. `RegisterDungeon`：`ID` 为空、`MinILvl` 为负、任一职责配额为负都返回 `ErrInvalidDungeon`；同一 `ID` 重复注册返回 `ErrDungeonExists`，旧配置保持不变。
2. `Queue`：`playerID` 为空返回 `ErrInvalidPlayer`；副本未注册返回 `ErrUnknownDungeon`；`role` 不是 `tank`、`healer`、`dps` 之一返回 `ErrInvalidRole`；`ilvl` 低于 `MinILvl` 返回 `ErrItemLevelTooLow`。这几种拒绝都不能改动等待队列。
3. 同一玩家在同一个副本里只能有一条等待记录，重复入队返回 `ErrAlreadyQueued`，职责与装等保持首次入队时的值；同一玩家可以同时排不同副本，但每个副本各有一条记录。
4. `Eligible` 返回是否可进本与原因码：可进入为 `ok`，装等不足为 `ilvl`，锁定期内为 `locked`，已在本副本排队为 `queued`，已被编进本副本的队伍为 `ingroup`。
5. `Lock`：`until` 不晚于当前时刻返回 `ErrInvalidLock`；同一玩家同一副本已有未到期锁定时再次加锁返回 `ErrLockExists`；锁定期内 `Queue` 同副本返回 `ErrLocked`，返回的 `QueueEntry` 用 `LockedUntil` 带出到期时刻。
6. `Form` 按职责配额从等待队列取人：先坦克、再治疗、最后输出，同一职责按入队序号从小到大；配额没凑齐返回 `ErrNoGroup`，此时队列内容保持原样。
7. 组队成功时 `GroupID` 非空，`Slots` 按坦克、治疗、输出的顺序排列，每条 `RoleSlot` 带上玩家的 `Role`、`PlayerID` 与 `ILvl`；被编进队伍的玩家从等待队列移除，`Queued` 不再返回他们。
8. 一个玩家在同一时刻只能属于一个队伍：他已经被某个队伍占用时，另一个副本的 `Form` 不得再把他编进去。
9. `Form` 必须跳过仍在锁定期的玩家，不能把锁定中的玩家编进同一副本。
10. `Cancel` 移除该玩家在所有副本里的等待记录，队列里没有他时返回 `ErrNotQueued`；`Pending` 报告该玩家是否还在任何队列中。
11. `Backfill(groupID, playerID)`：队伍不存在返回 `ErrUnknownGroup`；玩家不在等待队列、职责与空缺不符、或已属于某个队伍都返回 `ErrBackfillRejected`，成功时补进空缺职责位，队伍人数不超过配额。
12. `Group` 返回队伍副本，外部修改返回的 `Slots` 不影响内部记录；`Snapshot` 与 `Restore` 必须保留等待队列、已组队伍、锁定记录与入队序号，重建后 `Queued` 与 `Eligible` 与导出前一致。

硬约束：多个副本入口会并发调用 `Queue` 与 `Form`，同一玩家的入队判定与队伍占用必须在同一临界区完成，八个请求同时为同一玩家入队只能有一条记录，两个副本同时组队不能把同一玩家放进两个队伍。职责配额、队伍人数上限、装等门槛都是硬限制，不能靠重复入队或补位绕过。对同一玩家重复 `Cancel`、对同一队伍重复 `Backfill` 必须返回确定错误码，不能重复加人。

验收：`go test ./... -count=1` 的 15 条测试必须全部通过；不得修改、跳过测试，不得按固定输入写死；并发与快照恢复自行验证；只做本地实现。模块路径 `gsb/batch54-go-game-a-19`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-19`
- 实现文件：`dungeon_role_matcher.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`RoleSlot`
