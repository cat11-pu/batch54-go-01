# 连段图衔接与连击结算（gsb/batch54-go-game-a-04）

## 题面

竞技场的连段统计今天被玩家挂上了论坛：两次按键间隔正好八百毫秒时被判超窗断连，录像里同一个技能在一条连段里出现了三次还在继续加深，而客服把同一串输入重放一遍，却得到另一套步骤顺序和奖励数字；连段结束后的记分板最高深度还和录像差了两位数字。战斗策划要求把连段图游标、窗口判定和重放结算重新做稳，保证实时打出来的连击和回放里的连击能对上。

改动落在 `gsb/batch54-go-game-a-04` 的 `combo_chain_resolver.go`，包名 `task`，连段类型 `ChainLink`，构造函数 `NewChainLink(cfg ChainConfig) *ChainLink`。涉及的关键方法：

- `(*ChainLink) RegisterSkill(skillID string) error`
- `(*ChainLink) SetRepeatLimit(skillID string, max int) error`
- `(*ChainLink) RegisterActor(actorID string) error`
- `(*ChainLink) AddEdge(from, to string) error`
- `(*ChainLink) Press(actorID, skillID string, at time.Time) (ChainStep, error)`
- `(*ChainLink) Allowed(actorID, skillID string) bool`
- `(*ChainLink) Depth(actorID string) int`
- `(*ChainLink) PeakDepth(actorID string) int`
- `(*ChainLink) Break(actorID, reason string) BreakResult`
- `(*ChainLink) Settle(actorID string) (ComboReward, error)`
- `(*ChainLink) Replay(actorID string, events []InputEvent) ([]ChainStep, error)`

行为与边界：

① `RegisterSkill` 在技能 ID 为空时返回 `ErrInvalidSkill`，重复登记返回 `ErrSkillExists`；`RegisterActor` 空 ID 返回 `ErrInvalidActor`，重复登记返回 `ErrActorExists`。
② `AddEdge` 任一端未登记返回 `ErrUnknownSkill`，重复边返回 `ErrEdgeExists`；`SetRepeatLimit` 对未登记技能返回 `ErrUnknownSkill`，上限小于 1 返回 `ErrInvalidLimit`。
③ 深度为 0 时任意已登记技能都能起手，第一步深度 1、得分 10；每一步都返回当前深度与累计得分；未登记角色返回 `ErrActorNotFound`，未登记技能返回 `ErrUnknownSkill`。
④ 连段只在图中声明的 from 到 to 边上续接；非法衔接返回 `ErrIllegalChain` 并立即断连，当前深度归零，历史最高深度保留，已累计得分随当前连段清零。
⑤ 续接窗口是左开右闭：两次输入间隔恰好等于窗口仍可续接，超过窗口才断连；超窗返回 `ErrWindowExpired`，当前深度归零，这一次输入不计分，下一次输入重新从深度 1 起算。
⑥ 同一技能在一条连段内的出现次数受 `RepeatLimits` 或 `SetRepeatLimit` 约束，超过上限返回 `ErrIllegalChain` 并断连，不能继续加深；不同技能分别计数。
⑦ 每一步得分按 10 乘以当前深度累加；断连或结算后当前得分清零，历史最高深度不清零。
⑧ `Break` 立即断连并返回断连前的深度、历史最高深度、得分与原因；未知角色返回零值结果。
⑨ `Settle` 结算当前连段，返回步数、历史最高深度与总分并清空当前连段；空连段返回 `ErrEmptyChain`；连续第二次结算同样返回 `ErrEmptyChain`，不得重复发奖。
⑩ `Allowed` 只回答当前游标能否接上目标技能：未登记角色或技能一律 false，深度为 0 时已登记技能均可接，判定本身不改变任何状态。
⑪ `Replay` 必须在独立副本上按输入顺序重放，返回的步骤顺序、深度与奖励要和实时一致，且不得改动当前连段状态；窗口与非法衔接按同一套规则判定。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死返回值；窗口边界与重放一致性自行验证；只用标准库做本地实现。

## 运行方式

```bash
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-a-04`；包名：`task`；实现文件：`combo_chain_resolver.go`；测试目录：`tests/`。
