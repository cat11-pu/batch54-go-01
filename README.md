# 题面

新赛季开放跨平台匹配后，战斗场景的粒子模拟在部分显卡上直接黑屏：同一份计算任务在高端卡上派发成功，在另一台机器上却报工作组尺寸非法；更麻烦的是一张大规模地形图只渲染出左上角，右下角整块缺失，日志里既没有错误也没有超限提示。驱动团队要求把工作组选型、共享内存校验和超限拆分统一到一处，并且能在多线程加载时保持计数准确。

问题落在 `gsb/batch54-go-game-b-13` 的 `compute_dispatch_planner.go`（包名 `task`，类型 `DispatchJob`）。请补齐并保持以下签名逐字一致：

- `NewDispatchJob(cfg DispatchConfig) *DispatchJob`
- `Plan(job Job) (Dispatch, error)`
- `WorkgroupSize(limits Limits) (x, y, z int)`
- `SharedBytes() int`
- `Split(count int) []Dispatch`
- `WaveAligned(n int) int`
- `Validate(d Dispatch) error`
- `Stats() PlanStats`
- `ResetStats()`

行为与边界要求：
1. `WaveAligned` 把线程数向下取整到 32 的整数倍，输入为 0 时返回 0；`WorkgroupSize` 在设备上限内选出合法的 x，y 与 z 固定为 1。
2. 设备上限小于 32 或未填写时，工作组至少为 32 线程；上限大于 1024 时按 1024 截断。
3. `Plan` 校验线程数、共享内存与元素总数：线程数为 0、经对齐后为 0 或超过 1024 返回 `ErrGroupSize`。
4. 共享内存超过设备上限（上限取 `MaxSharedBytes` 与 `Limits.MaxShared` 的较小值）返回 `ErrSharedLimit`；恰好等于上限属于合法配置，必须允许。
5. 元素总数小于等于 0 返回 `ErrNoElements`。
6. 合法任务按 `ceil(Elements/Threads)` 得到组数，`Dispatch` 的 `Parts` 至少包含一段，段内 `GroupsY` 与 `GroupsZ` 为 1。
7. `Dispatch.TotalGroups` 返回所有段组数之和，`TotalThreads` 返回组数乘以每组的线程总数。
8. `Split(count)` 按每维 65535 组的硬上限切分：未超限时只返回一段，count 小于等于 0 时返回空清单。
9. 单维组数超过 65535 时，`Split` 把总组数拆成多段，每段不超过上限，且所有段覆盖的线程总数正好等于 count 乘以工作组线程数，不得丢弃尾部元素。
10. 请求线程数不是 32 的倍数时，`Plan` 向下对齐并让 `Stats().Adjusted` 加一，`Dispatch` 中记录对齐后的线程数。
11. `Validate` 检查线程数在 1 到 1024 之间、为 32 的倍数、每段组数在 1 到 65535 之间、共享内存不超过上限，分别返回 `ErrGroupSize`、`ErrWaveAlign`、`ErrGroupsExceeded`、`ErrSharedLimit`。
12. `Stats` 累计成功计划数、对齐调整数、拆分次数与拒绝数，`ResetStats` 清零；`Plan`、`Split`、`Validate` 可被多个加载线程并发调用，`Plan` 返回后 `Dispatch` 不再变化，计数用原子量累加。

硬约束：
- 并发与原子性：规划过程不依赖共享可变配置，统计计数必须原子累加，并发调用之间不得互相覆盖。
- 资源上限：线程数、共享内存、单维组数三项上限都是硬边界，超出必须拆分或报错，不能静默钳断。
- 顺序与覆盖：拆分后的每一段按组号连续排列，合计覆盖全部元素。

验收方式：在包根目录执行 `go test ./...`，15 条测试必须全部通过。不得修改或跳过测试，不得按固定输入写死结果；并发场景需自行验证。只做本地实现，仅使用 Go 标准库。

## 运行方式

模块路径 `gsb/batch54-go-game-b-13`，包名 `task`，被测文件 `compute_dispatch_planner.go`。在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
