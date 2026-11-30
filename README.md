# 刷怪波次的编成、精英保底与波次重叠排队

## 题面

副本区域上线后，刷怪编排连出事故：一支队伍清完第 4 波再进第 5 波，精英怪物连着出了两波，掉率统计直接翻倍；另一处区域已经有两波怪没打完，编排侧又生成了一整波，场上怪物数量瞬间翻倍，帧率掉到个位数；还有区域按编成配了 8 只怪，可区域密度上限只剩 5 个名额，结果场上总数冲到 23 只，客户端直接卡死。

相关逻辑都在 `gsb/batch54-go-game-a-18` 的 `spawn_wave_director.go`，包名 `task`，主类型 `WavePlan`，波次编排由 `WaveDirector` 承担。现在 `Register`、`Next`、`Commit`、`Elite`、`Despawn`、`Status` 返回的都是零值，区域一波怪都刷不出来，需要把编成、保底与排队逻辑补齐。调用方按以下签名使用：`NewWaveDirector(cfg DirectorConfig) *WaveDirector`、`RegisterRegion(regionID string, cfg RegionConfig) error`、`Register(regionID string, plan WavePlan) error`、`Next(regionID string, pressure int) (WavePlan, error)`、`Commit(regionID, waveID string) error`、`Despawn(regionID, waveID string) error`、`Elite(regionID string, pity int) (bool, error)`、`Status(regionID string) (WaveStatus, error)`、`Alive(regionID string) int`、`Pending(regionID string) []string`、`Snapshot() (DirectorState, error)`、`Restore(s DirectorState) error`。

需要落地的行为：

1. `RegisterRegion`：`regionID` 为空返回 `ErrInvalidRegion`；同一区域重复注册返回 `ErrRegionExists`，旧配置保持不变。
2. `Register` 用 `WavePlan.Monsters` 给出单档编成：列表为空、任一 `Count` 不大于零、`Kind` 为空都返回 `ErrInvalidWave`；区域不存在返回 `ErrRegionUnknown`；同一区域重复设置编成返回 `ErrPlanExists`。
3. `Next`：区域不存在返回 `ErrRegionUnknown`，没有编成返回 `ErrNoPlan`，`pressure` 不大于零返回 `ErrInvalidPressure`，这三种拒绝都不生成波次、不改变任何计数。
4. 编成按 `pressure` 放大：每种怪的数量等于 `Count` 乘 `pressure`；输出的 `Monsters` 按 `Kind` 字典序排列，`WaveID` 非空，`Sequence` 从 1 开始逐波递增，`State` 为 `active`。
5. `Commit` 把波次标为 `cleared` 并释放怪物，重复 `Commit` 幂等返回空错误，`Cleared` 计数只加一次；未知 `waveID` 返回 `ErrWaveUnknown`。
6. `Despawn` 把波次直接移除，重复 `Despawn` 同样幂等；未知 `waveID` 返回 `ErrWaveUnknown`，不能让 `Alive` 变成负数。
7. 精英保底：`Elite(regionID, pity)` 在 `pity` 不大于零时返回 `ErrInvalidPity`；未出精英的波次计入 `PityCount`，`PityCount` 达到 `pity` 时返回 true 并清零。
8. 保底触发后的下一波如果没有重新攒够 `pity` 个波次，`Elite` 必须返回 false，不能连续两波都判为出精英。
9. 重叠上限：未清波次数达到 `OverlapCap` 时，`Next` 只能把新波次放进排队区，`Alive` 不得增加，`Status` 的 `Queued` 加一；空出位置后排队波次按生成顺序补位。
10. 密度上限：编成后的总怪数不得超过 `DensityCap`，剩余名额不足时按剩余名额截断怪物数量，不能整波拒绝，也不能突破上限。
11. `Status` 返回区域 ID、`Alive`、`Active`、`Queued`、`Cleared`、`Total` 与 `PityCount`，`Total` 是累计生成的波次数；`Pending` 按生成顺序返回未清波次的 `waveID`。
12. `Reset` 清空该区域全部波次并把保底计数归零；`Snapshot` 与 `Restore` 必须保留编成、波次状态、排队区与保底计数，重建后 `Status` 与导出前一致。

硬约束：多个区域的刷怪循环会并发调用 `Next`、`Commit`、`Despawn`，波次生成、排队与 `Alive` 汇总必须在同一临界区完成，不能出现同一 `waveID` 被生成两次，也不能让场上的怪物计数出现负值。波次重叠上限、区域密度上限、保底阈值都是硬性限制，不能靠把一波拆成几波绕过。对同一 `waveID` 重复 `Commit`、重复 `Despawn` 必须幂等，不能重复增减计数。

验收：`go test ./... -count=1` 的 15 条测试必须全部通过；不得修改、跳过测试，不得按固定输入写死；并发与快照恢复自行验证；只做本地实现。模块路径 `gsb/batch54-go-game-a-18`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-18`
- 实现文件：`spawn_wave_director.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`WavePlan`
