# 家园网格建造的占格、相邻加成与拆除返还

## 题面

值班今天收到三张家园建造工单：一名玩家把同一栋谷仓依次放在两块地格上，建筑只画出了半截，可两块格子都显示被占；另一名玩家把仓库升到二级后马上拆掉，返还的建材竟然比当初投入的还多；还有玩家把长条工坊转向 90 度塞进墙角，墙角明显放不下，系统仍然让它落位，随后整块地块的占用格数就和场景里的建筑数量对不上了。

问题都收口在 `gsb/batch54-go-game-a-16` 的 `homestead_plot_planner.go`，包名 `task`，核心类型 `PlotPlan`。现在 `Place`、`Remove`、`Upgrade`、`Adjacency`、`Capacity`、`Export` 这些入口返回的都是零值，家园界面拿到的地块数据全空，需要把整套占格排布补齐。调用方按以下签名使用：`NewPlotPlan(cfg PlanConfig) *PlotPlan`、`RegisterKind(def BuildingDef) error`、`Place(plotID, buildingID string, at Coord, rot int) (PlaceResult, error)`、`Remove(plotID, buildingID string) (Refund, error)`、`Upgrade(buildingID string, toLevel int) error`、`Adjacency(plotID string) ([]Bonus, error)`、`Capacity(plotID string) (Used, Max int)`、`Export(plotID string) (PlotLayout, error)`、`At(plotID string, c Coord) (string, bool)`、`Invested(buildingID string) int`、`Level(buildingID string) int`、`Kinds() []string`、`Snapshot() (PlanState, error)`、`Restore(s PlanState) error`。

需要落地的行为：

1. `RegisterKind`：`Kind` 为空、`Size` 任一维不大于零、`BaseCost` 为负都返回 `ErrInvalidBuilding`；同一 `Kind` 重复注册返回 `ErrBuildingExists`，先前注册的定义保持不变。
2. `Place` 先查注册表：`Kind` 未注册返回 `ErrUnknownBuilding`；`plotID` 为空返回 `ErrInvalidPlot`；`buildingID` 为空返回 `ErrInvalidBuilding`，与已有建筑重名返回 `ErrBuildingExists`。
3. `rot` 只接受 0、90、180、270，其余值返回 `ErrInvalidRotation`，且不写入任何占位记录。
4. 旋转后的包围盒必须按旋转角重算：90 度与 270 度交换宽高，180 度保持宽高，原点仍取落点。
5. 原点为负、`X` 或 `Y` 方向超出地块宽高返回 `ErrOutOfBounds`；与已有建筑部分重叠或完全重叠返回 `ErrOverlap`。
6. 只有真正落位的建筑才计入 `Capacity` 的 `Used`，一个 2x2 建筑计 4 格而不是 1 栋；任何一次失败放置都不能改变 `Used`。
7. `Used` 加上新建筑占格数超过 `MaxCells` 返回 `ErrCapacityExceeded`，整次放置不生效。
8. `Upgrade`：建筑不存在返回 `ErrUnknownBuilding`；`toLevel` 必须恰好等于当前等级加一，否则返回 `ErrInvalidLevel`；超过定义里的 `MaxLevel` 返回 `ErrLevelCap`；每次升级把 `UpgradeCost` 乘以目标等级累加进 `Invested`。
9. 同一建筑两次升级之间必须间隔 `PlanConfig` 里的 `UpgradeCooldown`，冷却未过返回 `ErrCooldown`，等级与投入都保持不变。
10. `Adjacency` 只统计四邻共边且 `Kind` 不同的建筑对，同一对建筑只计一条 `Bonus`；`From` 取字典序较小的 `buildingID`，`To` 取较大的，`Kind` 由两个 `Kind` 按字典序用 `&` 连接，`Amount` 等于共边数；结果按 `From`、`To` 字典序排序。
11. `Remove` 的 `Refund.Amount` 等于 `Invested` 减去按等级计算的折旧，`Depreciation` 给出被扣掉的数额，折旧比例取 `DepreciationPct`，返还后该建筑从占格索引里移除，`Export` 不再包含它。
12. `Export` 返回的建筑按 `buildingID` 字典序排序，`Footprint` 是复制出来的切片，调用方改动返回值不得影响内部数据；`Snapshot` 与 `Restore` 必须完整保留占格、等级、投入与冷却，重建后 `Capacity` 与 `Export` 与导出前一致。

硬约束：`Place`、`Remove`、`Upgrade` 会和同一地块的批量放置并发调用，占格登记与 `Used` 计数必须在同一临界区完成，不能出现两栋建筑抢到同一格却都返回成功。容量上限是硬的：`MaxCells`、单栋占格数、等级上限都不能靠拆分绕过。重复删除同一建筑、重复升级到同一等级必须返回确定错误码，不能重复扣费或重复返还。

验收：`go test ./... -count=1` 的 15 条测试必须全部通过；不得修改、跳过测试，不得按固定输入写死；并发与快照恢复自行验证；只做本地实现。模块路径 `gsb/batch54-go-game-a-16`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-16`
- 实现文件：`homestead_plot_planner.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`PlotPlan`
