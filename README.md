# batch54-go-safety-c-r1

某视频会议服务的 QUIC 接入层在晚高峰被打瘫：攻击者批量建立连接后只发数据不回执，接收侧把每一个 BLOCKED 帧都当成新事件入队，待发送通知在几分钟内涨到几十万条；另有客户端在已经消费十个字节后谎报释放二十个字节，流控额度被抬到上限之上，连接级窗口随之失真。运维只能整体重启，重启后流量重新放开，攻击者立刻复用同样的手法，连接级与流级额度再次被单方向抽干；进程重启后流控状态也没能从快照恢复，待发送标记与未归还额度全部丢失。

请修 `gsb/batch54-go-safety-c-r1` 下的 `quic_credit_dos_guard.go`，包名 `task`，核心类型为 `CreditGuard`，额度策略见 `CreditPolicy`，额度视角见 `StreamCredit`，并保持下列签名不变：

- `func NewCreditGuard(cfg CreditPolicy) *CreditGuard`
- `func (g *CreditGuard) OpenStream(connID, streamID string) (StreamCredit, error)`
- `func (g *CreditGuard) Credit(connID, streamID string) (StreamCredit, error)`
- `func (g *CreditGuard) Available(connID, streamID string) (uint64, error)`
- `func (g *CreditGuard) ConnAvailable(connID string) (uint64, error)`
- `func (g *CreditGuard) Consume(credit StreamCredit, n uint64) error`
- `func (g *CreditGuard) Release(credit StreamCredit, n uint64) error`
- `func (g *CreditGuard) Blocked(connID, streamID string) error`
- `func (g *CreditGuard) PendingBlocked(connID string) int`
- `func (g *CreditGuard) SetWindow(connID string, limit uint64) error`
- `func (g *CreditGuard) CloseStream(credit StreamCredit) error`
- `func (g *CreditGuard) Snapshot() ([]byte, error)`
- `func (g *CreditGuard) Restore(data []byte) error`
- `func (g *CreditGuard) Stats() CreditStats`

行为与边界：

1. `OpenStream` 在连接首次出现时按 `CreditPolicy.ConnWindow` 建窗，流上限取 `CreditPolicy.StreamWindow`，返回 `Used`、`Released` 均为零的额度视角；连接号或流号为空返回 `ErrBadCredit`，同一条流重复打开返回 `ErrDuplicateStream`。
2. 单连接并发流数超过 `CreditPolicy.MaxStreamsPerConn`（为零表示不限制）时返回 `ErrStreamQuota`，已建立的流不受影响。
3. `Consume` 的 `n` 为零返回 `ErrBadCredit`；流不存在返回 `ErrUnknownStream`；超过流剩余额度返回 `ErrStreamExhausted`；超过连接剩余额度返回 `ErrConnExhausted`。任何拒绝都不得改动额度，`CreditStats.Rejected` 加一。
4. `Release` 只能归还已经消费的字节：`n` 为零返回 `ErrBadCredit`，流不存在返回 `ErrUnknownStream`；释放量超过未归还的已消费字节时必须截断到该数量，流可用额度与连接可用额度都不得被抬到上限以上。
5. `Blocked` 对不存在的流返回 `ErrUnknownStream`；同一条流连续发送 BLOCKED 只保留一个待发送标记，不能每次入队，但 `CreditStats.BlockedCount` 每调用一次都要累加。
6. `SetWindow` 对不存在的连接返回 `ErrUnknownConn`；新上限低于该连接当前未归还的已消费总量时返回 `ErrBadWindow` 并保持原窗口，否则立即生效。
7. `CloseStream` 对不存在的流返回 `ErrUnknownStream`；关闭时该流未归还的已消费字节退回连接窗口，待发送标记一并清除；连接下最后一条流关闭后连接本身删除。
8. `Available` 返回流上限减去未归还的已消费字节，`ConnAvailable` 返回连接窗口减去所有流未归还的已消费字节之和；同一连接下多条流共享连接窗口，聚合占用不得超过 `ConnWindow`。
9. `Snapshot` 输出必须能被 `Restore` 完整还原，包括各连接窗口、流计数、待发送标记与全部累计计数；`Restore` 遇到空数据或损坏数据返回 `ErrCorruptSnapshot`，原有状态不得被部分覆盖。
10. `CreditStats` 中 `Connections`、`Streams`、`Consumed`、`Released`、`Rejected`、`BlockedCount`、`PendingBlocked` 必须与操作序列一致，关闭的流不再计入 `Streams`。
11. `Consume`、`Release`、`Blocked`、`CloseStream` 会被并发调用，额度检查与扣减、标记合并、计数累加必须原子完成；并发消费的总量不得超过窗口，同一流的待发送标记最多一个。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；并发与快照恢复自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-c-r1`，包名 `task`，实现文件 `quic_credit_dos_guard.go`，测试文件 `tests/test_quic_credit_dos_guard_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
