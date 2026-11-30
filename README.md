# batch54-go-safety-c-11

## 题面

远程接入网关升级后连续收到两类工单：旧会话的迟到数据包被归到刚建立的新会话，审计日志里同一索引对应两条隧道；响应方已经装好下一代密钥，收包却仍只认当前代，切换窗口内持续丢包。进一步排查发现索引释放后立刻被新会话复用，重放包被误认为合法流量，握手请求也在同一秒被重复发起。需要修复 gsb/batch54-go-safety-c-11 模块中的 wg_session_index_table.go，密钥槽类型为 KeypairSlot，索引表为 Table，包名 task，只允许使用标准库。

公开入口与签名如下：

```go
NewTable(cfg TableConfig) *Table
(t *Table) AllocLocalIndex() (uint32, error)
(t *Table) InstallPair(local, remote uint32, epoch uint64, now time.Time) error
(t *Table) Promote(epoch uint64) error
(t *Table) ResolveRecv(index uint32) (*KeypairSlot, bool)
(t *Table) SendSlot() (*KeypairSlot, bool)
(t *Table) NeedsRekey(epoch uint64, now time.Time) bool
(t *Table) RetireBefore(epoch uint64) int
(t *Table) ReleaseLocalIndex(index uint32) error
(t *Table) CurrentEpoch() uint64
(t *Table) Stats() TableStats
(t *Table) Snapshot() (TableState, error)
(t *Table) Restore(state TableState) error
```

行为清单：

① AllocLocalIndex 从 1 开始分配非零且互不重复的本地索引，占用数达到 MaxIndexes 时返回 ErrIndexExhausted，不得回绕覆盖已用索引。

② InstallPair 的本地索引与远端索引都必须非零，否则返回 ErrInvalidIndex；同一本地索引重复安装返回 ErrIndexInUse，同一代重复安装返回 ErrEpochExists。

③ 作为响应方安装下一代槽位时，该槽位处于 next 状态：ResolveRecv 能命中 next 的本地索引，但 SendSlot 仍返回 current，直到显式切换。

④ Promote 把指定代提升为 current，原 current 转为 previous，next 清空；提升比当前更旧的代返回 ErrStaleEpoch，提升不存在的代返回 ErrUnknownEpoch。

⑤ ResolveRecv 覆盖 current 与 previous 两代，未知索引返回 false；SendSlot 只返回 current，current 不存在时返回 false。

⑥ 本地索引释放后必须等待两个 epoch 才能重新分配，等待期内 AllocLocalIndex 不得返回该索引；释放未知索引返回 ErrUnknownIndex。

⑦ NeedsRekey 在消息数达到阈值或安装时间超过 120 秒任一条件成立时返回 true，两个条件都不满足返回 false；已有在途握手时再次询问返回 false，合并请求；查询不存在的代按需要换钥处理。

⑧ RetireBefore 删除代号小于参数的槽位并返回删除数量，current 与 previous 不受影响；被删除的索引不再参与收包解析。

⑨ Snapshot 保留 current、previous、next 三代槽位与已用、空闲索引集合；Restore 恢复后解析与统计必须一致，状态不自洽返回 ErrInvalidState。

⑩ Stats 返回已分配数、空闲数、槽位数与当前代的快照；读取统计不得改变索引状态。

⑪ 所有错误路径不得部分修改索引表；重复安装同一份槽位、重复提升同一代都按幂等处理。

硬约束：

并发方面，收包解析走无锁读路径，安装、提升与退役通过原子替换整份索引快照完成，读侧不得看到半新半旧的三代槽位。容量与恢复方面，索引总数受 MaxIndexes 硬限制，任何情况下不得越界；快照必须完整保留三代槽位和已用索引集合，恢复后重复包仍需按原窗口拒绝，索引释放后的两个 epoch 等待期也不能因恢复而缩短。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发提升、快照恢复与索引退役自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
cd batch54-go-safety-c-11
go test ./... -count=1
```

模块路径为 `gsb/batch54-go-safety-c-11`，包名为 `task`，本文件为 `wg_session_index_table.go`。
