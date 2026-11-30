# batch54-go-safety-d-r1

上周四凌晨，一组内存敏感的在线服务在没有业务量上涨的情况下反复触发内存回收，监控上却看不到对应的真实压力上升。事后排查发现，容器内一个被攻破的进程持续向压力观测通道写入伪造的 some/full 读数，并混用未登记的来源标识，企图让回收器长期停留在动作状态，制造持续的 CPU 与 IO 抖动；节点配置重载后，阈值与冷却状态又会整体丢失，残留的越线信号立刻再次触发回收，形成第二轮回收风暴。安全团队要求把这条通道改造成可校验、可审计、可恢复的组件。

改动落在模块 `gsb/batch54-go-safety-d-r1` 的 `psi_signal_spoof_guard.go`，包名 `task`，核心类型 `PressureGuard`，策略类型 `PressurePolicy`（字段 SomeHigh、SomeLow、FullHigh、FullLow、Cooldown、Sources），样本类型 `PressureSample`（字段 Some、Full，取值为 0 到 100 的百分比），统计类型 `PressureStats`（字段 Accepted、Rejected、Transitions、Actions、Active）。对外签名固定为：

```go
func NewPressureGuard(cfg PressurePolicy) *PressureGuard
func (g *PressureGuard) Observe(source string, sample PressureSample) error
func (g *PressureGuard) Decide(now time.Time) ReclaimAction
func (g *PressureGuard) Enter(now time.Time) error
func (g *PressureGuard) Exit(now time.Time) error
func (g *PressureGuard) SetThreshold(level string, value float64) error
func (g *PressureGuard) Threshold(level string) (float64, bool)
func (g *PressureGuard) Active() bool
func (g *PressureGuard) CooldownRemaining(now time.Time) time.Duration
func (g *PressureGuard) Snapshot() ([]byte, error)
func (g *PressureGuard) Restore(data []byte) error
func (g *PressureGuard) Stats() PressureStats
```

动作建议只有三种常量：ActionNone、ActionSoft（仅 some 线越线）、ActionHard（full 线越线，优先级更高）。需要落地的行为与边界共十一条：

① Observe 只接受策略白名单 Sources 中的来源，其余来源返回 ErrSourceRejected；被拒绝的样本必须整条丢弃，不得推进任何一条压力线的滞回状态，统计上只允许增加拒绝数。
② some 线按 SomeHigh 与 SomeLow 做滞回：读数大于等于 SomeHigh 进入越线态，小于等于 SomeLow 才回到正常态，落在两值之间保持原状态。
③ full 线按 FullHigh 与 FullLow 独立做同样的滞回，两条线互不影响；一条样本同时携带两个读数，必须分别判定。
④ Decide 在未被冷却拦截且 full 线越线时返回 ActionHard，只在 some 线越线时返回 ActionSoft，两线都正常或正处于回收动作中返回 ActionNone。
⑤ Enter 仅在 Decide(now) 返回非 ActionNone 时成功，否则返回 ErrNotEligible；成功后 Active 为 true，动作计数加一。
⑥ Exit 仅在回收动作进行中调用合法，否则返回 ErrNotActive；退出时刻是冷却窗口的起算点。
⑦ 冷却窗口内即使压力线再次越线，也不得重复触发回收动作，冷却结束后才允许下一次；CooldownRemaining 返回剩余冷却，回收动作进行中该值为零。
⑧ SetThreshold 接受的 level 只有 some、some_low、full、full_low 四种，取值必须大于 0 且不超过 100，修改后必须保持 low 严格小于 high，否则返回 ErrInvalidThreshold；Threshold 对未知 level 返回 false。
⑨ 阈值、状态迁移与冷却起算必须原子生效：并发调用 Observe、Decide、Enter、Exit 时不得出现半更新状态或数据竞争。
⑩ Snapshot 输出的 JSON 必须包含两条压力线的状态、最近一次进入与退出时刻、动作计数与全部统计；Restore 拒绝非法 JSON 或缺少必需字段的数据并返回 ErrCorruptSnapshot。
⑪ Restore 成功后，统计与 CooldownRemaining 的结果必须与快照前在同一时刻的结果一致，冷却剩余不能被清零或重置。

硬约束：样本接纳、状态迁移、进入退出与计数更新必须共享同一把锁，不允许采集线程看到半更新状态；快照恢复后滞回状态与冷却必须连续；白名单之外的样本不得影响任何判定路径。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死返回值；并发与恢复场景自行验证；只允许标准库并只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-d-r1`，包名 `task`，测试目录 `tests/`。在任务包目录执行：

```bash
go test ./...
go test ./... -count=1
```
