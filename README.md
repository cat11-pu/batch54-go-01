# 农田轮作的肥力消耗、作物相容与产量折算

## 题面

农场玩法在游戏里上线后，种植场景接连报障：有玩家在同一块地连种三季小麦，每季收成都按满额结算，谷仓直接爆仓；有玩家在肥力只剩 95 时连喂两袋堆肥，肥力冲到 105，界面进度条溢出画面；还有玩家刚收完一茬，立刻播下下一季的种子居然成功了，休耕提示根本没有出现。另外一名玩家把小麦换成豆类之后，肥力没有任何回升，轮作面板的最近三季记录也永远是空的。

这些行为都落在 `gsb/batch54-go-game-a-17` 的 `farmland_rotation_cycle.go`，包名 `task`，核心类型 `RotationPlot`。目前 `Plant`、`Harvest`、`Fertilize`、`Rotation`、`Fertility`、`Reset` 返回的都是零值，农场面板读不到任何季节数据，需要把轮作周期补齐。调用方按以下签名使用：`NewRotationPlot(cfg FieldConfig) *RotationPlot`、`RegisterCrop(def CropDef) error`、`AddSeeds(cropID string, n int) error`、`Seeds(cropID string) int`、`Plant(plotID, cropID string, at time.Time) (PlantResult, error)`、`Harvest(plotID string, at time.Time) (Yield, error)`、`Fertilize(plotID string, kind string) error`、`Rotation(plotID string, window int) ([]string, error)`、`Fertility(plotID string) int`、`Crop(plotID string) (string, bool)`、`State(plotID string) (PlotState, error)`、`Reset(plotID string) error`、`Snapshot() (map[string]PlotState, error)`、`Restore(s map[string]PlotState) error`。

需要落地的行为：

1. `RegisterCrop`：`ID` 为空、`Family` 为空、`BaseYield` 不大于零都返回 `ErrInvalidCrop`；同一 `ID` 重复注册返回 `ErrCropExists`，先前注册的定义保持不变。
2. `AddSeeds`：未注册的作物返回 `ErrUnknownCrop`；`n` 不大于零返回 `ErrInvalidCrop`，库存保持不变。
3. `Plant`：作物未注册返回 `ErrUnknownCrop`；库存为 0 返回 `ErrNoSeeds`；地块已有作物返回 `ErrPlotOccupied`；这三种拒绝都不能扣种子。
4. `Plant` 成功时库存减一，返回的 `Seeds` 是剩余库存，地块进入 `growing`，`PlantedAt` 等于传入时刻。
5. 休耕冷却：收获后地块进入 `fallow`，冷却截止等于收获时刻加 `FallowPeriod`；冷却未过时 `Plant` 返回 `ErrFallow`，且不扣种子。
6. `Harvest`：空地块返回 `ErrNoCrop`；距 `PlantedAt` 不足 `GrowPeriod` 返回 `ErrNotMature`，作物继续留在地里。
7. 产量按 `BaseYield` 乘当前肥力再除以 100 向下取整，返回的 `Yield` 要带上结算后的肥力。
8. 连作惩罚：与上一季同科时，本次收获把肥力下调 10，但不低于 `MinFertility`；换到不同科时按 `RotationRecover` 回升，回升后不超过 `MaxFertility`。
9. `Fertilize`：`kind` 只接受 `compost` 与 `ash`，其余值返回 `ErrInvalidFertilizer`；每次使用肥力加 `FertilizeGain`；同一地块施肥达到 `MaxFertilize` 次后再施肥返回 `ErrFertilizeLimit`。
10. 肥力上限：施肥后肥力不得超过 `MaxFertility`，会使肥力越界的施肥必须返回错误，且这次操作不消耗施肥次数。
11. `Rotation(plotID, window)`：`window` 不大于零返回 `ErrInvalidWindow`；返回最近 `window` 季的作物 ID，最新的排在最前，季数不足时返回实际条数。
12. `Reset` 把地块恢复成空闲、肥力回到 `InitialFertility`、历史清空；`Snapshot` 与 `Restore` 必须保留肥力、连作计数、休耕截止与历史，重建后 `Fertility` 与 `Rotation` 与导出前一致。

硬约束：同一地块的 `Plant`、`Harvest`、`Fertilize` 会被种植界面并发调用，种子扣减与地块状态迁移必须在同一临界区完成，八个请求同时播种同一地块只能有一个成功。肥力有上下限、施肥次数有上限、种子库存不能为负，这些都不能靠拆单绕过。对同一地块重复收获、重复施肥必须返回确定错误码，不能重复结算。

验收：`go test ./... -count=1` 的 15 条测试必须全部通过；不得修改、跳过测试，不得按固定输入写死；并发与快照恢复自行验证；只做本地实现。模块路径 `gsb/batch54-go-game-a-17`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-17`
- 实现文件：`farmland_rotation_cycle.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`RotationPlot`
