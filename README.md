# 批量投递退信的 DSN 分类、按域指数退避与永久失败的抑制登记

- 模块路径：`gsb/batch54-go-safety-c-13`
- 包名：`task`
- 文件：`smtp_bounce_ledger.go`
- 核心类型：`BounceRecord`

## 题面

邮件网关上周开始出现两类互相矛盾的告警：某个收件域整体退信率突然翻倍，运维按收件人逐个拉黑之后，同一域里原本还能恢复的地址也被误伤；同时帮助台在退信通道里看到退信又触发退信，形成环状投递，邮件队列被打满。批量投递侧的退信台账原先散在三个脚本里，状态无法对齐，现在要在 gsb/batch54-go-safety-c-13 的 smtp_bounce_ledger.go 里重做，包名 task，核心记录类型 BounceRecord，对外行为以该文件导出的名字为准。

退信来源既有上游异步返回的投递状态通知，也有网关本地生成的超时报告；收件域可能有几千个，退信峰值每秒数百条。运维要求台账能在单进程内顶住这些调用，重启后不能把已经拉黑的地址重新放开，也不能把还在退避中的域恢复成立即可投。

对外接口：

```go
func NewLedger(cfg LedgerConfig) *Ledger
func (l *Ledger) Classify(code string) (Class, error)
func (l *Ledger) Record(dsn DsnReport, now time.Time) (BounceRecord, error)
func (l *Ledger) NextAttempt(rcpt string, now time.Time) (time.Time, bool)
func (l *Ledger) Suppress(rcpt string, reason string) error
func (l *Ledger) IsSuppressed(rcpt string) bool
func (l *Ledger) Unsuppress(rcpt string) bool
func (l *Ledger) RetryCount(rcpt string) int
func (l *Ledger) Pending(now time.Time) []BounceRecord
func (l *Ledger) Sweep(now time.Time) int
func (l *Ledger) Stats() LedgerStats
func (l *Ledger) Snapshot() LedgerSnapshot
func (l *Ledger) Restore(s LedgerSnapshot) error
```

行为与边界如下：

1. Classify 只接受三段式状态码，2 开头为 ClassSuccess，4 开头为 ClassTemporary，5 开头为 ClassPermanent；段数不对、含非数字或首位不是 2、4、5，一律返回 ErrBadDsnCode。
2. Record 收到空收件人返回 ErrInvalidRcpt，且不改变任何计数。
3. 临时失败按收件域记账：第 n 次连续临时失败的恢复时刻为 now 加上 BaseBackoff 的 2 的 n 减 1 次方位，封顶 MaxBackoff；RetryCount 返回该收件人当前连续临时失败次数。
4. 同一收件人的连续临时失败达到 MaxAttempts 后升级为永久失败写入抑制名单，返回记录的 Suppressed 为 true、Class 为 ClassPermanent，IsSuppressed 随之为 true。
5. 永久失败里，5.1.1 与 5.2.2 表示地址不存在，直接抑制该收件人；5.7.1 属于投递策略拒绝，只做域级退避，不给收件人打抑制标记。
6. 退避按收件域共享：同一域内所有收件人拿到同一个恢复时刻，不按收件人各自抖动，也不允许某个收件人把自己的额外等待叠进去。
7. 返回路径为空且原信带自动回复标记的退信，不生成新退信，Record 返回 ErrNoBounceLoop，不计入总数、不写抑制、不推进退避。
8. Suppress 幂等，重复登记同一收件人不报错也不增加计数；抑制名单容量为 SuppressLimit，满员时淘汰最久未被查询或命中的条目，新条目必须写入。
9. IsSuppressed 命中时刷新该条目的最近命中时间；Unsuppress 删除条目并返回删除前是否存在。
10. Sweep 清理超过 SuppressTTL 未被命中的抑制条目并返回条数；Pending 按恢复时刻升序返回到期记录；Stats 汇总总数、临时、永久、当前抑制数、被丢弃的循环退信数和活跃域数。
11. 并发约束：Record、Suppress、IsSuppressed 会被多个协程同时调用，按收件域分片加锁，统计值不得丢失或重复累加。
12. 恢复约束：Snapshot 与 Restore 保存并恢复抑制名单、域退避与尝试计数，重启后 NextAttempt 和 RetryCount 必须与重启前一致。

验收要求：go test ./... 的 15 条用例必须全部通过；不得修改测试、跳过用例或按固定输入写死结果；并发与重启后的状态自行验证；实现只允许使用 Go 标准库，只做本地代码实现。

## 运行方式

在任务包目录执行：

```bash
go test ./...
```

只使用 Go 1.23 标准库，不需要额外依赖。
