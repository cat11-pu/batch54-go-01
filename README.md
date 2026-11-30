# 多来源打断裁决与法术系封锁（gsb/batch54-go-game-a-05）

## 题面

团队副本的打断统计今天乱套了：同一帧里两个打断同时落到同一发火球上，战斗记录两个都显示成功，法术系封锁被写了两遍；施法者明明处在免疫窗口里，被硬打断后仍吃到四秒封锁；带抗打断标记的施法被软打断后，整条施法条直接消失。更离谱的是，同一发火球在记录里被算成了两次成功打断，封锁也被刷新了两次。指挥要求重做打断裁决、封锁计时与免疫窗口，保证同一次施法只有一个结果，到期时间也经得起复盘。

改动落在 `gsb/batch54-go-game-a-05` 的 `interrupt_lockout_arbiter.go`，包名 `task`，裁决类型 `CastLockout`，构造函数 `NewCastLockout(cfg LockoutConfig) *CastLockout`。涉及的关键方法：

- `(*CastLockout) Begin(castID, casterID, school string, endsAt time.Time) error`
- `(*CastLockout) SetResilient(castID string) error`
- `(*CastLockout) Interrupt(castID, sourceID string, kind InterruptKind) (InterruptResult, error)`
- `(*CastLockout) Immune(casterID, school string, until time.Time) error`
- `(*CastLockout) IsImmune(casterID, school string, at time.Time) (bool, error)`
- `(*CastLockout) Locked(casterID, school string) (bool, time.Time)`
- `(*CastLockout) Tick(now time.Time) []Expiry`
- `(*CastLockout) Record(castID string) (CastRecord, bool)`
- `(*CastLockout) Remaining(castID string, now time.Time) (time.Duration, error)`
- `(*CastLockout) Cancel(castID string) error`
- `(*CastLockout) Active(now time.Time) []string`

行为与边界：

① `Begin` 遇到重复 castID 返回 `ErrCastExists`；casterID 或 school 为空、endsAt 不晚于当前时间返回 `ErrInvalidCast`。
② `SetResilient` 给施法加抗打断标记，未知 cast 返回 `ErrCastNotFound`；标记只影响软打断的结算方式，未标记的施法按普通施法处理。
③ `Interrupt` 的 kind 不是 hard 或 soft 返回 `ErrInvalidKind`；未知 cast 返回 `ErrCastNotFound`；已结束返回 `ErrCastEnded`；已成功打断过返回 `ErrAlreadyInterrupted`。
④ hard 打断普通施法时 Applied 为 true，剩余施法时间归零，`Record` 记下来源与类型，并按 `HardLockout` 写入该施法者该法术系的封锁。
⑤ `Immune` 登记免疫窗口，until 不晚于当前时间返回 `ErrInvalidWindow`；窗口右开，判断时间等于 until 起不再免疫；免疫登记不覆盖已有封锁，两者各记各的到期时间。
⑥ 免疫窗口内到达的 hard 打断返回 Immune 为 true、Applied 为 false，只消耗次数，不写入任何封锁；窗口结束后封锁时长按规则独立计算。
⑦ 同一 cast 只允许一个打断成功：同帧多个来源并发时只能一个 Applied，其余返回 `ErrAlreadyInterrupted`，封锁只写一次且归属唯一。
⑧ soft 打断普通施法时立即中断但不写封锁；带抗打断标记的施法被 soft 打断只按 `SoftShorten` 缩短剩余施法条，不归零、不打断、不封锁。
⑨ `Locked` 返回该施法者该法术系当前是否封锁与到期时间；到期后返回 false 与零值时间，不留下残留；封锁按施法者与法术系分别记录，互不影响。
⑩ `Tick` 返回并移除所有到期项，封锁项 Kind 为 lockout、免疫项为 immune，带目标与法术系；同一到期项只返回一次，未到期项不受影响。
⑪ `Remaining` 返回剩余施法时间，已结束或已打断为 0，未知 cast 返回 `ErrCastNotFound`。
⑫ `Cancel` 结束施法，重复取消或未知 cast 返回 `ErrCastNotFound`；`Active` 按 castID 升序返回未结束且仍在施放中的施法，不包含已到期但尚未取消的施法。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死返回值；同帧打断与免疫叠加自行验证；只用标准库做本地实现。

## 运行方式

```bash
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-a-05`；包名：`task`；实现文件：`interrupt_lockout_arbiter.go`；测试目录：`tests/`。
