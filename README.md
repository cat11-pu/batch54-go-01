# 战场控制点的 tick 计分、连占加成与胜负阈值

## 题面

战场赛季上线后，计分模块接连报障：有对局在同一时间线上重复结算了三次，比分面板一分钟内跳了三回；有队伍连下五个控制点，加成倍率一路涨到 2.0，全场经济瞬间失衡；还有一场双方同分、各控两个点，系统按阵营编号判了 A 方获胜，复盘录像被玩家逐帧质疑。

相关逻辑都在 `gsb/batch54-go-game-a-20` 的 `battleground_score_ticker.go`，包名 `task`，核心类型 `ScoreTick`。现在 `Capture`、`Tick`、`Multiplier`、`Score`、`Threshold`、`Finish` 返回的都是零值，战场比分一动不动，需要把 tick 计分与胜负判定补齐。调用方按以下签名使用：`NewScoreTick(cfg TickerConfig) *ScoreTick`、`Capture(nodeID, faction string, at time.Time) error`、`Tick(now time.Time) ([]ScoreDelta, error)`、`Multiplier(faction string) float64`、`Score(faction string) int64`、`Threshold() int64`、`Finish(now time.Time) (Result, bool)`、`Owner(nodeID string) (string, bool)`、`Nodes(faction string) []string`、`LastTick() time.Time`、`Snapshot() (TickerState, error)`、`Restore(st TickerState) error`。

需要落地的行为：

1. `Capture`：`nodeID` 为空返回 `ErrInvalidNode`；`faction` 不是 `A` 或 `B` 返回 `ErrInvalidFaction`；对局已结束返回 `ErrMatchOver`；这三种拒绝都不能改变控制点归属。
2. `Capture` 成功时记录归属与占领时刻；同一阵营重复占领同一个点返回空错误但不改写占领时刻，对方占领同一个点时归属切换。
3. `Tick` 每次结算一个 tick 区间的分数：`Raw` 等于该阵营控制点数乘 `PointsPerNode`，`Delta` 等于 `Raw` 乘当前倍率后向下取整，结算后累加进 `Score`。
4. 同一时刻重复调用 `Tick` 必须返回空 delta 且分数不变；时间倒退（早于上一次 tick）返回 `ErrTimeWarp`。
5. 没有控制点的阵营不产出 delta；两个阵营都有分时，delta 按 `faction` 字典序排列，`TickAt` 等于传入时刻。
6. 丢失控制点立即停止产出：归属切换后，下一次 tick 只按切换后的归属计算。
7. `Multiplier` 按控制点数查 `BonusTable`，索引取该阵营当前控制点数；控制点数超过表的最后一位时取表尾值，不再增长。
8. 对局结束后 `Tick` 返回 `ErrMatchOver`，`Capture` 也不再生效。
9. `Threshold` 返回配置里的 `ScoreThreshold`。
10. `Finish`：任一方分数达到阈值时按分数高低判胜，`Winner` 写 `A` 或 `B`，`Reason` 为 `score_threshold`，`FinishedAt` 为传入时刻；双方都没有达到阈值时返回零值与 false，对局继续。
11. 同分裁决：分数相同时先比控制点数，控制点数也相同时比最后占领控制点的时刻，更晚者获胜；两者都相同才判平局，`Winner` 为空。
12. `Snapshot` 与 `Restore` 必须保留归属、占领时刻、双方分数、最后一次 tick 时刻与结束状态，重建后 `Score`、`Owner`、`Nodes`、`LastTick` 与导出前一致。

硬约束：多个客户端会并发上报 `Capture`，计分循环同时调用 `Tick`，控制点归属写入与分数累加必须在同一临界区完成，同一时刻的 tick 不能重复加分，八次并发上报同一个点只能留下一条归属。倍率表、胜负阈值、控制点总数都是硬性限制，不能靠重复上报堆倍率。重复 `Finish`、结束后重复 `Tick` 必须返回确定结果，不能重复结算或改判。

验收：`go test ./... -count=1` 的 15 条测试必须全部通过；不得修改、跳过测试，不得按固定输入写死；并发与快照恢复自行验证；只做本地实现。模块路径 `gsb/batch54-go-game-a-20`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-20`
- 实现文件：`battleground_score_ticker.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`ScoreTick`
