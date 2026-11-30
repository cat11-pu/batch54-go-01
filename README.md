# batch54-go-game-a-06

模块路径：`gsb/batch54-go-game-a-06`
包名：`task`
源文件：`aura_stack_registry.go`

## 题面

周四晚间跨服竞技场的战斗结算出现大面积对账差异：同一名目标在连续控制链里被叠加了八层急速，界面只显示五层，服务端却按八层放大技能急速，治疗量虚高；两名施法者先后给同一目标挂上同一持续伤害光环，前一份还剩两秒、后一份十秒，实际结算却按十二秒计；独立计时的灼烧光环来自两个来源，过期扫描时被合并成一条，先到期的那份伤害凭空消失。运维只能手工回滚当晚的战报。

请修复 gsb/batch54-go-game-a-06 中的 aura_stack_registry.go，包名为 task，核心类型是 AuraStack，光环层数、来源、优先级与到期时刻都必须在该类型内维护。关键入口如下：
NewAuraStack(policies map[string]StackPolicy, maxLayers int, clock func() time.Time) *AuraStack
SetPolicy(auraID string, p StackPolicy) error
Apply(targetID, auraID, sourceID string, stacks int, dur time.Duration) (ApplyResult, error)
Refresh(targetID, auraID, sourceID string) error
Expire(targetID string, now time.Time) []Expired
Stacks(targetID, auraID string) int
RemoveBySource(targetID, sourceID string) int
Policy(auraID string) StackPolicy
Layers、Sources、Snapshot、Restore 也要可用。

需要落地的行为：
① 目标、光环、来源为空分别返回 ErrInvalidTarget、ErrInvalidAura、ErrInvalidSource；层数不大于零返回 ErrInvalidStacks；时长不大于零返回 ErrInvalidDuration。
② 未登记策略的光环调用 Apply 返回 ErrUnknownPolicy；Policy 对未登记光环返回零值策略。
③ SetPolicy 只接受 refresh、extend、stack、independent 四种模式，未知模式或负的 MaxStacks 返回 ErrInvalidPolicy。
④ refresh 模式下同来源再次施加只保留一份实例，到期时间从当前时刻重算，层数取新旧较大值，不允许叠加。
⑤ extend 模式在剩余时间上累加本次时长；stack 模式累加层数，单次接受层数不能超过策略与全局上限中较小的那个，返回值里的 Accepted 必须等于真实入账层数，Total 等于入账后的总层数。
⑥ 全局上限为五时，一次申请八层只能接受五层，返回结构与 Stacks 查询必须一致。
⑦ 非独立模式下来源优先级不同时，高优先级实例整体替换低优先级实例，剩余时间只按新实例的时长计算，绝不能把旧实例的剩余时间加进去。
⑧ independent 模式下不同来源必须各自持有实例、各自计时，同一光环的 Stacks 按来源汇总，但过期与移除要逐来源分别结算。
⑨ Expire 只清除 now 已到期的层并返回对应条目，条目包含目标、光环、来源与层数；未到期层保持不动，过期扫描的代价应与当次到期条数相关。
⑩ RemoveBySource 删除目标下该来源的全部光环并返回删除条数，没有可删对象时返回零。
⑪ Refresh 对不存在或已过期的层返回 ErrLayerNotFound。
⑫ Snapshot 与 Restore 往返必须保留层数、来源、优先级和绝对到期时刻，恢复后 Stacks 与剩余时间与快照前一致。

硬约束：同一目标的多来源施加、刷新与过期扫描可能并发发生，层数账目必须原子更新，不能出现丢层、重复过期或读到半更新状态；层数、来源数与单次接受量都受上限约束，超限只能截断不能越界；实例重启后依靠快照恢复，恢复不得重置计时。

验收：go test ./... 的 15 条全部通过；不得修改或跳过用例，不得针对固定输入写死；并发与恢复场景自行验证；只做本地实现，不引入第三方依赖。

## 运行

```bash
go test ./... -count=1
```
