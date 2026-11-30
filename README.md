# batch54-go-safety-d-r3

上周安全运营接到一批账号异常告警：某个普通账号在一个小时内被不同设备反复登录，登录会话数很快顶到上限，真正的用户在自己的手机上却被拒绝登录；客服按惯例踢掉旧会话后，攻击者立刻用同一设备重新抢占，审计里还出现同一设备在短时间内创建出多个会话、占用计数一路翻倍的记录。另一个事故是运维把某账号的并发配额从五个下调到两个后，在线会话被瞬间全部断开，业务侧正在进行的操作直接失败。

改动落在模块 `gsb/batch54-go-safety-d-r3` 的 `session_quota_dos_guard.go`，包名 `task`，核心类型 `SessionQuotaGuard`，策略类型 `SessionQuotaPolicy`（字段 DefaultQuota、IdleTimeout），槽位类型 `SessionSlot`（字段 ID、UserID、DeviceID、IssuedAt、LastSeen），统计类型 `SessionStats`（字段 Acquired、Released、Reclaimed、Heartbeats、Active）。对外签名固定为：

```go
func NewSessionQuotaGuard(cfg SessionQuotaPolicy) *SessionQuotaGuard
func (g *SessionQuotaGuard) Acquire(userID, deviceID string) (SessionSlot, error)
func (g *SessionQuotaGuard) Release(slot SessionSlot) error
func (g *SessionQuotaGuard) Heartbeat(slot SessionSlot, now time.Time) error
func (g *SessionQuotaGuard) Sweep(now time.Time) []string
func (g *SessionQuotaGuard) SetQuota(userID string, limit int) error
func (g *SessionQuotaGuard) Quota(userID string) (int, bool)
func (g *SessionQuotaGuard) Used(userID string) int
func (g *SessionQuotaGuard) List(userID string) []SessionSlot
func (g *SessionQuotaGuard) Snapshot() ([]byte, error)
func (g *SessionQuotaGuard) Restore(data []byte) error
func (g *SessionQuotaGuard) Stats() SessionStats
```

需要落地的行为与边界共十一条：

① Acquire 校验 userID 与 deviceID 非空，否则返回 ErrInvalidSession；新建槽位的 LastSeen 必须等于 IssuedAt，槽位 ID 非空且全局唯一。
② 同一 userID 加 deviceID 的重复登录必须幂等：返回原槽位、原 ID 与原 IssuedAt，占用计数不增加，不能每次新建槽位。
③ 每个用户生效的配额来自策略默认值或 SetQuota 覆盖，两者相互独立；占用达到配额后新设备登录返回 ErrQuotaExceeded，已有会话不受影响，占用计数与成功计数都不增加。
④ 配额在用户之间隔离，一个用户占满不影响另一个用户。
⑤ 配额下调时不得立刻踢掉已有槽位，只能拒绝新的登录，等槽位空闲超时后由 Sweep 统一回收。
⑥ Release 必须匹配在线槽位，ID、UserID 或 DeviceID 不一致以及重复释放都返回 ErrSlotNotFound；成功后占用计数与在线统计同步减少。
⑦ Heartbeat 只更新在线槽位的 LastSeen，未知槽位返回 ErrSlotNotFound；更新后 List 返回的 LastSeen 必须是传入的时刻。
⑧ Sweep 以传入的 now 为准，回收 LastSeen 距今超过 IdleTimeout 的槽位，返回被回收的槽位 ID（按建立顺序），并更新回收计数与在线统计。
⑨ SetQuota 要求 userID 非空且 limit 大于零，否则返回 ErrInvalidQuota；Quota 返回生效配额与是否存在显式覆盖。
⑩ Snapshot 输出的 JSON 必须包含全部在线槽位、每用户配额覆盖与统计；Restore 拒绝非法 JSON 或缺少必需字段的数据并返回 ErrCorruptSnapshot。
⑪ Restore 成功后 Used、List、Quota 与 Stats 必须与快照前一致，槽位 ID 生成序列不能回退，恢复后新登录不能与已有槽位冲突。

硬约束：同一账号的占用计数、槽位登记与释放必须原子完成，并发 Acquire 与 Release 下配额不能被击穿；槽位过期只由 Sweep 统一判定，不能依赖后台定时器；快照恢复后幂等键与计数保持连续。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死返回值；并发与恢复场景自行验证；只允许标准库并只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-d-r3`，包名 `task`，测试目录 `tests/`。在任务包目录执行：

```bash
go test ./...
go test ./... -count=1
```
