# batch54-go-game-a-08

模块路径：`gsb/batch54-go-game-a-08`
包名：`task`
源文件：`party_split_ledger.go`

## 题面

周六晚公会战结束后，队伍金币分配被连续投诉：三个人权重相同、战利品一百金币，发完只入账九十九，剩下一枚凭空消失；离线队员的份额被直接丢弃，重新上线后既没有补发记录也查不到托管；同一场战斗的结算被重复触发两次，成员余额被加了两次。更糟的是托管队列的容量一直没人说得清，满了以后份额到底去哪了也没有记录。财务要求把分配、托管与审计全部对平，并给出可复算的账目。

请修复 gsb/batch54-go-game-a-08 中的 party_split_ledger.go，包名 task，核心类型 PartyShare，队伍资金池、权重、成员余额与离线托管队列都归它管理。关键入口：
NewPartyShare(queueCap int, clock func() time.Time) *PartyShare
Join(partyID, memberID string) error
SetWeight(partyID, memberID string, weight int) error
AddPot(partyID, kind string, amount int64) error
Distribute(partyID, roundID string) ([]ShareLine, error)
Pending(partyID string) ([]ShareLine, error)
Deliver(memberID string, line ShareLine) error
Audit(roundID string) ([]ShareLine, error)
Balance(memberID string) int64
SetOffline(memberID string, offline bool) error

行为要求：
① Join 拒绝空队伍编号和空成员编号；同一队伍内重复加入返回 ErrMemberExists。
② SetWeight 权重必须为非负整数，负数返回 ErrInvalidWeight；成员未加入该队伍返回 ErrUnknownMember；权重为零的成员不参与本轮分配。
③ AddPot 只接受 gold 与 exp 两种资金，其他种类返回 ErrInvalidKind；金额必须为正，否则返回 ErrInvalidAmount。
④ Distribute 要求非空轮次编号，空值返回 ErrInvalidRound；队伍内没有任何正权重成员时返回 ErrNoRecipients，且不改变任何余额。
⑤ 分配按权重比例计算，取整遵循最大余数法，余数按小数部分从大到小依次补一，份额之和必须等于原始金额，不允许丢币或多发。
⑥ 份额顺序按成员加入队伍的先后排列，ShareLine 携带轮次、队伍、成员、种类与金额。
⑦ 在线成员份额立即入账；离线成员份额进入有容量上限的托管队列，Pending 按入队顺序返回，未投递前不计入余额。
⑧ 同一轮次编号重复结算必须返回与第一次完全相同的份额，且成员余额只增加一次。
⑨ 托管队列达到容量上限时，整轮分配回滚并返回 ErrQueueFull，已生成份额不入账、不残留，不得静默丢弃离线份额。
⑩ Deliver 只接受托管队列中的份额：找不到对应记录返回 ErrUnknownLine；重复投递返回 ErrAlreadyDelivered 且余额不变；成功后余额增加一次并从队列移除。
⑪ Audit 按轮次编号返回该轮全部份额，未记录轮次返回 ErrUnknownRound。
⑫ Snapshot 与 Restore 往返保留余额、权重、加入顺序、托管队列与已结算轮次，恢复后不得重复入账。

硬约束：并发结算与投递必须原子，同一成员余额不能被覆盖写丢失；金额守恒与托管容量是硬上限；重启后靠快照恢复，恢复不得清空待投递记录。

验收：go test ./... 的 15 条全部通过；不得修改或跳过用例，不得针对固定输入写死；并发与恢复场景自行验证；只做本地实现，不引入第三方依赖。

## 运行

```bash
go test ./... -count=1
```
