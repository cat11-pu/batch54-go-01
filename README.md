# batch54-go-safety-d-10

## 题面

<!-- PROMPT:BEGIN -->
一次入侵排查里，安全组发现附着到可疑进程的请求没有被正确串行化：两个 tracer 同时通过准入，其中一个在另一个已经附着成功之后仍然拿到了持有者身份，读取到的内存快照来自错误的进程；更隐蔽的是进程退出后等待队列被自动过户，第二个 tracer 在没有重新确认的情况下就被挂上了新对象。值班同学重复投递同一张票据想刷新状态，接口直接返回成功，重复附着的痕迹被掩盖。票据过期后仍然可以投递，过期票据与有效票据混在同一条队列里，审计无法区分。

现在把这块收敛到 gsb/batch54-go-safety-d-10 的 ptrace_attach_gate.go，包名 task，类型 PtraceTicket 表示一张附着票据，PtraceGate 负责签发、准予、投递、拒绝与释放。时间判断必须走构造时注入的时钟，不得直接读系统时钟。需要提供的公开接口如下，签名不得改动：

```go
func NewPtraceGate(now func() time.Time) *PtraceGate
func (g *PtraceGate) Request(tracer, tracee uint32, flags uint64) (PtraceTicket, error)
func (g *PtraceGate) Grant(id TicketID) error
func (g *PtraceGate) Deliver(id TicketID) error
func (g *PtraceGate) Deny(id TicketID, reason string) error
func (g *PtraceGate) Release(tracee uint32) error
func (g *PtraceGate) Holder(tracee uint32) (uint32, bool)
func (g *PtraceGate) Pending(tracee uint32) int
func (g *PtraceGate) Ticket(id TicketID) (PtraceTicket, bool)
func (g *PtraceGate) Waiters(tracee uint32) []uint32
```

PtraceTicket 由 ID、Tracer、Tracee、Flags、State、IssuedAt、Reason 组成，State 区分 issued、granted、delivered、denied、retryable；TicketTTL 固定为 10 秒，自 IssuedAt 起算。

故障与边界共 11 条，逐条落地：

① Request 校验双方身份：tracer 或 tracee 为 0、两者相同都返回 ErrInvalidPeer；票据 ID 从 1 开始单调递增，并发签发不得发出重复 ID。
② Request 只签发，不占用 tracee：同一 tracee 可以被多个 tracer 分别拿到票据，签发阶段谁都还没有持有者身份。
③ Grant 只接受已签发且未过期的票据，Issued 变为 Granted；对已准予的票据重复调用返回 nil，已投递或已拒绝的返回 ErrTicketState。
④ 票据自 IssuedAt 起满 10 秒即过期，Grant 与 Deliver 遇到过期票据都返回 ErrTicketExpired，且不得改变 holder。
⑤ Deliver 要求票据处于 Granted，否则返回 ErrTicketNotGranted；只有投递成功才登记 holder，并把票据置为 Delivered。
⑥ 两个 tracer 的票据都走到 Deliver 时，先到者成为 holder，后到者返回 ErrTraceeBusy，不得抢占已经登记的持有者。
⑦ 同一 tracer 对同一 tracee 重复 Deliver 返回 ErrAlreadyHolder，不得按幂等返回 nil，重复附着的痕迹必须保留在错误里。
⑧ tracee 退出时 Release 清空 holder，并把它等待队列里 ID 最小的票据置为 Retryable，等待者必须重新走一遍准予与投递，不得直接过户。
⑨ Release 在没有 holder 时也返回 nil，重复调用不报错；Deny 把票据置为 Denied 并记录原因，已投递的票据再 Deny 返回 ErrTicketState。
⑩ Holder、Pending、Waiters 只读：Pending 统计该 tracee 处于 Issued、Granted 或 Retryable 的票据数，Waiters 按票据 ID 升序返回等待中的 tracer。
⑪ Grant、Deliver、Deny 遇到未知票据 ID 都返回 ErrUnknownTicket；Ticket 返回副本，修改副本不得影响内部状态。

硬约束有两条：签发的 ID 分配与 holder 登记必须在并发下保持原子，多个 goroutine 同时签发不会出现重复编号，同一 tracee 只有一个持有者；票据状态迁移必须单向且幂等口径固定，Delivered 只能由 Release 清空，重复 Grant 与重复 Release 返回 nil 而重复 Deliver 必须报错。所有失败路径只返回上面列出的导出哨兵错误，调用方用 errors.Is 判定。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；并发与过期判定自行用注入时钟验证，不得靠睡眠凑时序；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-d-10`
- 包名：`task`
- 实现文件：`ptrace_attach_gate.go`
- 测试目录：`tests/test_ptrace_attach_gate_test.go`
