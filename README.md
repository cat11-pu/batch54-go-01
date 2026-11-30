# batch54-go-safety-c-01

模块路径：`gsb/batch54-go-safety-c-01`
包名：`task`
源文件：`early_data_replay_gate.go`

## 题面

<!-- PROMPT:BEGIN -->
周三凌晨的 TLS 1.3 恢复握手演练中，同一张 0-RTT 票据在两条连接上各被接受了一次，早期数据里的下单请求被重复执行；回滚流程又把已经缓冲的请求留在内存里没有清理。现在要把早期数据的准入判定做成一个有序的闸门：票据与客户端地址绑定，同一票据的并发准入只能有一个赢家，拒绝时整批缓冲作废，准入成功立即写入可恢复的标记，重启以后仍然拒绝重放。实现放在 gsb/batch54-go-safety-c-01 的 early_data_replay_gate.go，包名 task，核心类型为 EarlyDataTicket；墓碑、配额与待决票据都按硬上限管理。

公开接口如下，签名必须逐字保持：

```
func NewGate(cfg GateConfig) *Gate
func (g *Gate) IssueTicket(clientAddr string, now time.Time) (EarlyDataTicket, error)
func (g *Gate) AdmitEarlyData(t EarlyDataTicket, clientAddr string, n int, now time.Time) (Decision, error)
func (g *Gate) Commit(t EarlyDataTicket) error
func (g *Gate) Rollback(t EarlyDataTicket) error
func (g *Gate) DrainRejected(id string) []BufferedRequest
func (g *Gate) Sweep(now time.Time) int
func (g *Gate) Stats() GateStats
func (g *Gate) Snapshot() (GateSnapshot, error)
func (g *Gate) Restore(s GateSnapshot) error
```

需要落实的行为与边界：

1. IssueTicket 拒绝空白客户端地址并返回 ErrInvalidAddr；票号非空且互不相同，Quota 取自配置的 QuotaBytes，IssuedAt 回填传入的时刻；IsZero 只对零值票返回真。
2. 同一客户端地址的待决票据数超过 MaxPendingPerAddr（零值按 8 处理）时返回 ErrTooManyPending；已经准入或已经结束的票据不再计入待决数。
3. AdmitEarlyData 只接受本闸门签发的票号，未知票返回 ErrUnknownTicket；n 为负数返回 ErrInvalidSize，且不消耗票据、不产生缓冲。
4. 准入成功返回 Decision，其中 TicketID 回填票号，Remaining 是扣除本批之后的剩余字节，Buffered 是该票累计接受的批次数。
5. 同一票据的第二次准入返回 ErrReplayed；Commit 成功之后再准入同样返回 ErrReplayed，并写入一条墓碑。
6. 票据与客户端地址强绑定：地址不匹配的准入返回 ErrAddrMismatch，且不得消耗票据、不得扣减配额、不得写墓碑，合法客户端随后仍可正常准入。
7. 本批早期数据字节超过票据剩余配额时返回 ErrQuotaExceeded，被拒批次不进入缓冲、不扣配额，票据保持可继续使用的状态。
8. Commit 只对已准入的票据生效，成功后状态立即进入可恢复的持久视图；Rollback 把票据作废并保留已接受批次，供 DrainRejected 取走，之后再次准入返回 ErrReplayed。
9. DrainRejected 按批次顺序返回并清空该票的缓冲，重复调用返回空切片；批次序号从 0 开始连续递增。
10. Snapshot 产出可恢复快照，Restore 在新建的闸门上恢复后，已提交票据的再次准入必须返回 ErrReplayed；仅准入但未提交的票据在恢复后同样按重放处理；空快照或字段不完整时 Restore 返回 ErrInvalidSnapshot。
11. Sweep 清理超过 TombstoneTTL 的墓碑并返回清理数量，重复调用返回 0；墓碑总量超过 MaxTombstones 时按最旧的一条驱逐。
12. Stats 返回 Active、Tombstones、Buffered、Rejected 的快照，Total 为这四项之和；任何被拒绝的准入都要计入 Rejected。

硬约束：同一票据的并发准入只能有一个成功，失败方返回 ErrTicketInFlight 或 ErrReplayed，计数与墓碑写入必须在锁保护下原子完成；待决票据数、墓碑总量与缓冲批次都不得超过配置上限；恢复后的闸门必须与重启前的判定一致，不能因为内存状态重建而放行已经消费的票据。

验收：go test ./... 必须 15 条全部通过；不得修改或跳过测试、不得按固定输入写死；并发准入与快照恢复自行验证；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```

在包根目录执行，Go 1.23，无第三方依赖；测试位于 `tests/test_early_data_replay_gate_test.go`。
