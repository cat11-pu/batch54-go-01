# 题面

凌晨版本更新后，竞技场的性能面板开始出现异常：同一个渲染通道在连续两帧里显示耗时翻倍，偶尔还会出现负值；把面板拖动到战斗场景时，整帧耗时突然全部变成零，策划无法判断是技能特效还是地形通道拖慢了帧率。抓帧日志显示时间戳查询对在回读完成前就被复用，还有几帧的查询结果被驱动标记为不可比较，团队需要一套稳定的通道计时方案。

问题落在 `gsb/batch54-go-game-b-12` 的 `gpu_timestamp_profiler.go`（包名 `task`，类型 `PassTimer`）。请补齐并保持以下签名逐字一致：

- `NewPassTimer(cfg TimerConfig) *PassTimer`
- `BeginFrame() uint64`
- `Begin(pass PassID) error`
- `End(pass PassID) error`
- `MarkDisjoint(frame uint64) error`
- `Resolve(frame uint64) ([]PassTime, bool)`
- `Reclaim(frame uint64)`
- `PoolSize() int`
- `Calibrate(periodNs float64) error`
- `History(pass PassID, n int) []float64`

行为与边界要求：
1. 初始帧号为 0，每次 `BeginFrame` 关闭当前帧并返回新帧号，帧号从 1 开始单调递增。
2. `Begin` 在当前帧分配一对查询槽并记录起始 tick；`End` 记录结束 tick，耗时按 `(End-Start)*PeriodNs` 换算，`PeriodNs` 由 `Calibrate` 设置，非正数返回 `ErrBadPeriod`。
3. 未 `Begin` 或已经结束的通道调用 `End` 返回 `ErrPassNotActive`；未 `End` 的通道在 `Resolve` 时标记 `Truncated=true`，耗时为 0，且不进入历史。
4. 回读滞后固定 3 帧：当前帧号与目标帧号之差小于 `ReadbackLagFrames` 时，`Resolve` 返回 `ok=false` 和空结果。
5. `Resolve` 返回的样本按起始 tick 升序排列；同一帧未回收前重复调用必须返回相同结果，历史不得重复累加。
6. 单帧最多 64 对查询，超过时 `Begin` 返回 `ErrFrameCapacity`，已分配的通道不受影响。
7. `Reclaim` 释放该帧占用的槽，重复回收不改变计数；`PoolSize` 返回当前已分配槽数。
8. 同一通道连续两次 `Begin` 必须返回 `ErrPassDuplicate`，且不写入新槽；随后 `End` 只按第一次的起始 tick 结算。
9. 查询池共 1024 槽，池满且尚未回收时新的 `Begin` 返回 `ErrPoolExhausted` 并跳过该通道，不得覆盖任何未回读的槽。
10. 通道允许嵌套：外层通道未结束时内层通道可以独立开始和结束，两者的起止时间分别结算。
11. `MarkDisjoint` 标记某帧结果不可比较；`Resolve` 读到该标记时整帧样本作废，`History` 长度不变。
12. `History(pass, n)` 按时间升序返回最近 n 条有效耗时，n 小于等于 0 时返回全部；`Stats` 累计帧数、已解析帧数、截断数与拒绝数，`Reset` 清空全部帧、槽位、历史与计数。

硬约束：
- 并发与原子性：`Begin`、`End`、`Resolve`、`Reclaim` 可在多个渲染线程并发调用，池状态只能由互斥锁保护，`Resolve` 只读取已完成帧的槽。
- 幂等与顺序：同一帧重复 `Resolve` 结果一致，重复 `Reclaim` 不重复释放；历史只追加一次。
- 资源上限：查询池 1024 槽、单帧 64 对、回读滞后 3 帧都是硬边界，超出必须返回对应错误而不是覆盖。

验收方式：在包根目录执行 `go test ./...`，15 条测试必须全部通过。不得修改或跳过测试，不得按固定输入写死结果；并发与帧推进场景需自行验证。只做本地实现，仅使用 Go 标准库。

## 运行方式

模块路径 `gsb/batch54-go-game-b-12`，包名 `task`，被测文件 `gpu_timestamp_profiler.go`。在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
