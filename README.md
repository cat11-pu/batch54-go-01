# batch54-go-safety-c-r2

客服工单系统接入的 MQTT 集群在一次断网重连风暴里出现消息串台：同一个 clientID 从两个机房先后恢复会话，后一个连接拿着别的 sessionID 接管了前一个连接尚未投递的离线消息，把旧会话的告警队列整段带走；压测客户端在 cleanStart 之后仍能看到上一轮的旧队列，同一 packetID 的报文被重复排进 inflight，inflight 记录随重发次数线性增长，值班手机上收到两份重复告警。与此同时，broker 侧离线队列没有上限，单个客户端很快把内存顶满，进程重启后队列顺序与 inflight 记录也全部丢失。

请修 `gsb/batch54-go-safety-c-r2` 下的 `mqtt_session_hijack_guard.go`，包名 `task`，核心类型为 `SessionGuard`，会话策略见 `SessionPolicy`，离线消息见 `QueuedMessage`，并保持下列签名不变：

- `func NewSessionGuard(cfg SessionPolicy) *SessionGuard`
- `func (g *SessionGuard) Resume(clientID, sessionID string, cleanStart bool) (SessionState, error)`
- `func (g *SessionGuard) Enqueue(clientID string, msg QueuedMessage) error`
- `func (g *SessionGuard) Drain(clientID string) ([]QueuedMessage, error)`
- `func (g *SessionGuard) Ack(clientID string, packetID uint16) error`
- `func (g *SessionGuard) Pending(clientID string) (queued int, inflight int, err error)`
- `func (g *SessionGuard) Inflight(clientID string) ([]uint16, error)`
- `func (g *SessionGuard) Sweep(now time.Time) []string`
- `func (g *SessionGuard) Close(clientID string) error`
- `func (g *SessionGuard) Snapshot() ([]byte, error)`
- `func (g *SessionGuard) Restore(data []byte) error`
- `func (g *SessionGuard) Stats() SessionStats`

行为与边界：

1. `Resume` 对尚未登记的 clientID 建立会话，返回 `SessionState` 中的 `ClientID`、`SessionID`、`CleanStart` 与入参一致，`Queued`、`Inflight` 为零；clientID 或 sessionID 为空返回 `ErrInvalidSession`。
2. 已存在的会话用同一 sessionID 且 `cleanStart` 为 false 恢复时，待发队列与 inflight 原样保留，`SessionState` 如实给出两条队列的长度。
3. 已存在的会话用不同 sessionID 且 `cleanStart` 为 false 恢复，视为会话归属不符，返回 `ErrSessionOwnership`，`SessionStats.HijackRejected` 加一，旧会话与两条队列都不得被改动。
4. `cleanStart` 为 true 时必须丢弃该 clientID 旧会话的离线队列与 inflight，再按新 sessionID 建立会话，不能只替换 sessionID 而保留旧消息。
5. `Enqueue` 要求会话存在，从未恢复或已被 `Close` 的 clientID 返回 `ErrNoSession`；`packetID` 为零返回 `ErrBadPacket` 且不占用队列；`Close` 对不存在的会话返回 `ErrNoSession`。
6. 同一 packetID 在同一客户端的待发队列或 inflight 中只能存在一份，重复入队只保留最早的一条，`SessionStats.Duplicates` 加一并返回成功，不能出现两份 inflight。
7. 待发队列长度达到 `SessionPolicy.MaxQueuedPerClient`（为零表示不限制）时返回 `ErrQueueFull`，队列不增长也不得挤掉已排队的旧消息，`SessionStats.Dropped` 加一。
8. `QueuedMessage.EnqueuedAt` 非零时按该时间记录，为零时取当前时间；待发队列严格先进先出。
9. `Drain` 把待发队列整体转入 inflight 并按原顺序返回消息副本，调用后待发队列为空；队列本来就空时返回空结果且不报错。
10. `Ack` 按 packetID 从 inflight 删除对应消息，其余消息相对顺序不变；packetID 不在 inflight 中返回 `ErrUnknownPacket`，重复确认不得影响计数。
11. `Sweep` 删除 `EnqueuedAt` 早于 `now - SessionPolicy.TTL` 的待发消息并累加 `SessionStats.Expired`；待发队列与 inflight 都为空、且最后活跃时间早于 `now - TTL` 的会话整体删除，`Sweep` 按字典序升序返回被删除的 clientID。
12. `Snapshot` 输出必须能被 `Restore` 完整还原，待发队列顺序、inflight 顺序与全部累计计数都要一致；`Restore` 遇到空数据或损坏数据返回 `ErrCorruptSnapshot`，原有状态不得被部分覆盖；`Resume`、`Enqueue`、`Drain`、`Ack` 会被并发调用，队列上限判断、去重、状态切换与计数累加必须原子完成，`cleanStart` 切换期间并发入队不得把旧队列带回来。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；并发与快照恢复自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-c-r2`，包名 `task`，实现文件 `mqtt_session_hijack_guard.go`，测试文件 `tests/test_mqtt_session_hijack_guard_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
