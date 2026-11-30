# 观战跟随目标切换故障单

## 现象

决赛日第三局开始后，观战端连续报障：有的观战者点了一个选手卡片，画面却停在上一名选手身上；有的点成功后立刻再点另一个，界面提示成功但实际没有切换；还有观战者跟随的主播退出对局，画面依旧锁在已经离场的角色上，只能整场重开客户端。运营把问题归到 `gsb/batch54-go-game-a-21` 模块的 `spectate_target_switcher.go`，包名 `task`，核心类型 `FollowTarget`，要求把观战目标的挂载、切换、跟随链与离场回退一次修好。

## 接口

调用方按以下签名使用：

- `NewFollowTarget(cfg SwitcherConfig) *FollowTarget`
- `RegisterTarget(t Target) error`
- `Targets(matchID string) []TargetID`
- `TargetCount() int`
- `Attach(spectatorID, matchID, targetID string) error`
- `Switch(spectatorID, targetID string, at time.Time) (SwitchResult, error)`
- `Follow(spectatorID, targetID string) error`
- `Detach(spectatorID string) error`
- `Cooldown(spectatorID string) (time.Time, bool)`
- `Visible(spectatorID, targetID string) bool`
- `Depart(targetID string) int`
- `Current(spectatorID string) (TargetID, bool)`
- `Remaining(spectatorID string) int`
- `State(spectatorID string) (FollowState, bool)`
- `Followers(targetID string) []SpectatorID`

## 需要落地的行为

① 空目标 ID 注册返回 ErrInvalidTarget；同一 ID 重复注册返回 ErrTargetExists；两种拒绝都不能增加注册数量。

② Attach 只允许把观战者挂到同场已注册且可观看的目标：跨场返回 ErrCrossMatch，目标隐藏返回 ErrTargetHidden，自己观自己返回 ErrSelfFollow，重复挂载返回 ErrAlreadyAttached；拒绝后不得留下观战关系。

③ Attach 成功后 Current 返回当前目标，State 的 Match、Current 与历史首项一致，Switches 为 0，Remaining 等于 MaxSwitches。

④ Switch 成功时结果里的 From、To 与 At 必须对应，Remaining 递减一，Cooldown 返回 at 加冷却时长且第二个返回值为 true，State 历史按接受顺序追加新目标。

⑤ 切到当前目标按幂等处理：返回成功结果、Remaining 不变、不启动冷却、不追加历史，也不能消耗每场次数。

⑥ 未知观战者返回 ErrUnknownSpectator，未知目标返回 ErrUnknownTarget；两种情况下当前目标、历史与冷却状态都必须保持原样。

⑦ 隐藏目标返回 ErrTargetHidden，已经离场的目标返回 ErrTargetOffline；都不能把当前目标改成失效目标，也不能写历史。

⑧ Follow 在参与者之间建立跟随链，要求双方同场、目标可见且不是自身；重复建立同一条边按幂等成功处理，不重复追加历史。

⑨ 跟随链禁止成环：如果目标沿现有边已经能回到发起者，Follow 返回 ErrFollowCycle，双方当前目标、历史与边关系都不改变。

⑩ 冷却未结束时 Switch 返回 ErrCooldown，每场次数用尽时返回 ErrSwitchLimit；两种拒绝都不能改变当前目标、历史、剩余次数与冷却起点。

⑪ Depart 把目标标记为离场并让所有直接指向它的观战者回退到历史上最近一个仍然有效且同场的目标；没有有效历史时当前目标置空，不能继续指向失效目标。

⑫ Targets 按场次返回目标并升序排列，Followers 返回直接跟随某目标的参与者并升序排列，Visible 沿跟随链判断可达性；三者返回的都是副本，外部修改不影响内部状态。

## 硬约束与验收

并发与原子性：Attach、Switch、Follow、Detach 与 Depart 会被同一进程的多个连接并发调用，切换的校验、次数扣减与当前目标写入必须在同一临界区完成，同一观战者并发切换只能有一个成功，不能出现当前目标与历史不一致。幂等与顺序：重复 Attach、重复 Follow、切到当前目标都必须幂等，历史严格按接受顺序排列。上限：MaxSwitches 与冷却都是硬上限，不能靠拆成多次调用绕开。验收：`go test ./...` 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发与离场回退自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-21`
- 实现文件：`spectate_target_switcher.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`FollowTarget`
