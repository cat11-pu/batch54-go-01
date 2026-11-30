# 副本换坦仇恨重定向账本（gsb/batch54-go-game-a-01）

## 题面

今晚八点二十六分，永恒王座副本的跨服记录里出现了一次对不上的仇恨快照：副坦在换坦喊话之后接手了石像鬼，但首领的目标仍在主坦身上来回抖动，战斗日志里同一只怪物的仇恨总和一会儿多三点、一会儿少两点，换坦后的仇恨归属与队伍面板显示的百分比不一致。值班的坦克组连着复现了三次，换坦前后总量始终对不上，重启副本后转移额度还会莫名回满。团长要求把这套换坦仇恨的重定向账本重新做稳，尤其是转移量、额度和归属三件事必须能在服务器重启后对上。

改动落在 `gsb/batch54-go-game-a-01` 的 `dungeon_threat_redirect.go`，包名 `task`，账本类型 `ThreatBook`，构造函数 `NewThreatBook(cfg ThreatConfig) *ThreatBook`。涉及的关键方法：

- `(*ThreatBook) Register(encounterID string, members []string) error`
- `(*ThreatBook) AddThreat(encounterID, mobID, memberID string, amount int64) error`
- `(*ThreatBook) Transfer(encounterID, mobID, from, to string, ratio float64) (TransferResult, error)`
- `(*ThreatBook) Cap(encounterID, mobID string, limit int64) error`
- `(*ThreatBook) QuotaLeft(encounterID, mobID string) (int64, error)`
- `(*ThreatBook) Owner(encounterID, mobID string) (string, bool)`
- `(*ThreatBook) ThreatOf(encounterID, mobID, memberID string) (int64, bool)`
- `(*ThreatBook) Snapshot(encounterID string) ([]ThreatEntry, error)`
- `(*ThreatBook) Restore(encounterID string, entries []ThreatEntry) error`
- `(*ThreatBook) AdvanceWindow(encounterID, mobID string) error`

行为与边界：

① 登记同一场战斗时成员重复（如两个 tank）返回 `ErrDuplicateMember`，且不建立半场战斗。
② `AddThreat` 的 amount 必须为正，0 或负数返回 `ErrInvalidAmount`；未登记成员返回 `ErrUnknownMember`。
③ 每次 `AddThreat` 累加到该成员在该怪物上的仇恨，重复累加不覆盖。
④ `Transfer` 的 ratio 必须落在 (0,1) 开区间，否则返回 `ErrInvalidRatio`；from 未登记返回 `ErrUnknownMember`。
⑤ 转移量按源仇恨乘以比例后向下取整，源成员扣减转移量、目标成员增加同一数值，二者合计与转移前完全相等，结果里的 `Moved`/`FromLeft`/`ToLeft`/`Owner` 要与账本一致。
⑥ 每次成功转移占用该怪物的转移额度，额度不足返回 `ErrQuotaExceeded` 且账本与额度都不变化；`Cap` 设定额度上限并重置本窗口余量，负数返回 `ErrInvalidCap`。
⑦ 同一怪物每分钟的成功转移次数有上限，超过返回 `ErrRateLimited` 且不消耗额度；`AdvanceWindow` 把该怪物的窗口计数清零，之后可以继续转移。
⑧ `Owner` 返回当前仇恨最高的成员；并列最高时取成员 ID 字典序最小者，怪物不存在时返回 `("", false)`。
⑨ 同一怪物上的 `Transfer` 必须串行结算：两个换坦并发提交时额度不能被双花，最终 `Owner` 只能有一个，不能出现两边都拿到额度或归属各写一半。
⑩ 转移额度与每分钟窗口计数属于怪物级状态，必须和仇恨数值一起持久化；从快照恢复后，额度余量与窗口计数要回到快照时的值，不能一律重置为满额。
⑪ `Snapshot` 按怪物 ID、成员 ID 升序返回该场战斗的全部仇恨行，EncounterID 缺失或未登记返回 `ErrUnknownEncounter`；`Restore` 传入不属于该场战斗的行返回 `ErrSnapshotInvalid`，且不留下部分写入。
⑫ 快照与恢复要么整体生效要么整体不生效，恢复过程中任何一行校验失败都不能改动已有账本。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死返回值；并发换坦与重启恢复自行验证；只用标准库做本地实现。

## 运行方式

```bash
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-a-01`；包名：`task`；实现文件：`dungeon_threat_redirect.go`；测试目录：`tests/`。
