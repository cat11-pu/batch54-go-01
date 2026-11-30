# 战斗指令校验与结算故障单

## 现象

竞技场新赛季开服后，战斗帧内出现三类投诉：玩家在资源只剩五点时连续放出两个耗六十的技能，服务端两个都放行，资源被扣成负数；同一条客户端指令因为重连补发提交了两次，技能进了两次冷却，伤害也结算了两遍；还有玩家对着背后目标释放近战技能，服务端直接通过，战斗录像和目标朝向完全对不上。战斗组把范围定在 `gsb/batch54-go-game-a-24` 模块的 `combat_command_validator.go`，包名 `task`，核心类型 `CommandVerdict`，要求把冷却、资源、射程朝向、目标存活与指令重放一次修好。

## 接口

调用方按以下签名使用：

- `NewCommandVerdict(cfg ValidatorConfig) *CommandVerdict`
- `RegisterActor(id string, hp int, resource int, at Vec2) error`
- `SetAlive(id string, alive bool) error`
- `SetPosition(id string, at Vec2) error`
- `SetFacing(id string, deg float64) error`
- `SyncClock(at time.Time) error`
- `Submit(actorID string, cmd CombatCommand, seq uint64) (Verdict, error)`
- `Check(actorID string, cmd CombatCommand) (Verdict, error)`
- `Apply(verdictID string, at time.Time) error`
- `Reject(verdictID, code string) error`
- `Replay(actorID string, cmds []CombatCommand) ([]Verdict, error)`
- `Stats(actorID string) (ValidatorStats, error)`
- `Resource(actorID string) (int, bool)`
- `CooldownUntil(actorID, skill string) (time.Time, bool)`
- `VerdictOf(verdictID string) (Verdict, bool)`

## 需要落地的行为

① RegisterActor 的空 ID、负数生命或负数资源返回 ErrBadActor，重复注册返回 ErrActorExists；注册成功后 Resource 与位置立即可读。

② SetAlive、SetPosition、SetFacing 对未知角色返回 ErrUnknownActor，合法调用不能顺手改动资源与冷却。

③ Submit 先校验角色与指令：未知角色返回 ErrUnknownActor，技能名为空、耗资或射程或冷却为负返回 ErrBadCommand。

④ 目标不存在返回 ErrUnknownTarget；目标已阵亡返回 ErrTargetDead。

⑤ 目标距离超过指令 Range 返回 ErrOutOfRange；目标方位与角色朝向的夹角超过 FacingArc 的一半返回 ErrOutOfFacing。

⑥ 冷却未结束时提交同一技能返回 ErrOnCooldown，资源不足返回 ErrInsufficientResource；以上拒绝都不得扣资源、不得启动冷却、不得改变目标存活状态。

⑦ 通过校验的 Submit 返回 OK 裁决，ID 唯一、Seq 与调用一致，VerdictOf 能按 ID 读回同一份内容。

⑧ 同一 seq 重复提交必须返回第一次的裁决与原 ID，不能重新计算，也不能再次扣资源或重复入队。

⑨ Apply 只在裁决尚未关闭时生效，扣资源并把该技能的冷却起点设为 at 加 Cooldown；同一裁决重复 Apply 返回 ErrVerdictClosed。

⑩ Apply 时若资源已被同帧其他指令占用到不足，必须拒绝而不是把资源扣成负数；同一角色同帧多条指令合计超限时只能通过一条。

⑪ Reject 关闭裁决且不产生扣费；对已关闭裁决再次 Apply 或 Reject 都返回 ErrVerdictClosed，未知裁决返回 ErrUnknownVerdict。

⑫ Check 只做校验，不发裁决、不计数、不扣资源；Replay 对指令序列返回与逐条 Check 一致的 OK 与 Code 序列并累计 Replayed，不能改动线上资源与冷却。

## 硬约束与验收

并发与原子性：同一角色的 Submit、Apply、Reject 会被战斗线程与重连补发同时调用，seq 去重、资源检查与扣减、冷却写入必须在同一临界区完成，资源不能出现负数，也不能出现两个指令同时通过却只扣一次费。幂等与顺序：同一 seq、同一裁决、同一 Replay 输入都必须幂等，Replay 的输出顺序与输入顺序一致。资源上限：Cost 与 Cooldown 是硬约束，不能靠拆指令或改时钟绕开。验收：`go test ./...` 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发结算与重放一致性自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-24`
- 实现文件：`combat_command_validator.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`CommandVerdict`
