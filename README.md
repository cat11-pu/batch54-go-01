# batch54-go-safety-d-r2

周一上午文件系统运维接到工单：备份任务在冻结某个挂载点时被反复卡住，写者进程排队等待的时间越来越长，最后发现是一个已经下线的服务账号仍持有冻结租约，并且每隔十几秒续租一次，把挂载点长期锁死。安全团队判断是旧凭据泄露后被自动化脚本利用，属于针对冻结服务的资源占用攻击；同时队列里后到的写者偶尔先于排在前面的写者拿到放行，导致备份顺序错乱、部分增量快照缺失。审计记录只留下零散的租约编号，无法说明谁在恶意占用、谁被饿死。

改动落在模块 `gsb/batch54-go-safety-d-r2` 的 `freeze_lease_abuse_guard.go`，包名 `task`，核心类型 `FreezeLeaseGuard`，策略类型 `FreezePolicy`（字段 MaxRenewals、MaxHold），租约类型 `FreezeLease`（字段 ID、Owner、TTL、IssuedAt、ExpiresAt、Renewals），票据类型 `Ticket`（字段 ID、Owner），统计类型 `FreezeStats`（字段 Acquired、Released、Renewed、Reclaimed、Queued）。对外签名固定为：

```go
func NewFreezeLeaseGuard(cfg FreezePolicy) *FreezeLeaseGuard
func (g *FreezeLeaseGuard) Acquire(owner string, ttl time.Duration) (FreezeLease, error)
func (g *FreezeLeaseGuard) Renew(lease FreezeLease) (FreezeLease, error)
func (g *FreezeLeaseGuard) Release(lease FreezeLease) error
func (g *FreezeLeaseGuard) WriterTicket(owner string) (Ticket, error)
func (g *FreezeLeaseGuard) Granted(t Ticket) bool
func (g *FreezeLeaseGuard) Pending() int
func (g *FreezeLeaseGuard) Holder() (string, bool)
func (g *FreezeLeaseGuard) Sweep(now time.Time) []string
func (g *FreezeLeaseGuard) Snapshot() ([]byte, error)
func (g *FreezeLeaseGuard) Restore(data []byte) error
func (g *FreezeLeaseGuard) Stats() FreezeStats
```

需要落地的行为与边界共十一条：

① Acquire 校验 owner 非空且 ttl 大于零，否则返回 ErrInvalidLease；冻结租约同一时刻只允许一个持有者，已有持有者时返回 ErrFrozen，不得影响现有租约。
② Acquire 成功返回的租约必须带非空 ID、正确的 Owner 与 TTL，ExpiresAt 等于 IssuedAt 加 ttl，Renewals 从零开始。
③ Renew 只接受与当前持有租约 ID 和 Owner 都匹配的请求，否则返回 ErrLeaseNotFound；成功后续期到新的到期时刻，Renewals 加一，统计数据同步更新。
④ 续租次数与总持有时间存在双上限：续租次数达到 MaxRenewals 后必须拒绝继续续租并把它标记为待回收，不能无限续命；单次持有从 IssuedAt 起超过 MaxHold 后，即使尚未到期也必须可被回收。
⑤ Release 只接受当前持有中的租约，ID 或 Owner 不匹配一律返回 ErrLeaseNotFound；成功后持有者清空，等待队列按先来后到处理。
⑥ WriterTicket 校验 owner 非空，同一 owner 重复调用返回同一张票据且不重复排队；当前存在冻结时进入等待队列，Granted 为 false、Pending 增加；当前没有冻结时票据直接处于放行状态，不计入等待数。
⑦ 写者严格按入队顺序获准：前一个冻结释放后只放行队首写者，不得跳过队首去放行后到的写者，被跳过的写者会一直饿死。
⑧ Sweep 以传入的 now 为准，回收已过期或超过 MaxHold 的租约，返回被回收的持有者列表，并让队列按顺序继续放行。
⑨ Snapshot 输出的 JSON 必须包含当前租约、等待队列顺序、票据编号与全部统计；Restore 拒绝非法 JSON 或缺少必需字段的数据并返回 ErrCorruptSnapshot。
⑩ Restore 成功后 Holder、Pending、Granted 与 Stats 必须与快照前一致，票据编号不能回退或重复发放，已放行的票据保持放行。
⑪ 所有状态变更必须原子完成：并发 Acquire、Renew、Release、WriterTicket 与 Sweep 下，互斥状态、队列顺序与计数不得出现半更新或数据竞争。

硬约束：互斥判定、续租计数与队列顺序必须在同一临界区内完成；队列只允许从队首放行；快照恢复后互斥与队列语义保持连续。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死返回值；并发与恢复场景自行验证；只允许标准库并只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-d-r2`，包名 `task`，测试目录 `tests/`。在任务包目录执行：

```bash
go test ./...
go test ./... -count=1
```
