# batch54-go-safety-a-02

某企业门户上线设备授权登录后，值班同事连续报了三个问题：同一台电视连续点了三次“重新获取授权码”，后台却生成了三份可用授权；用户在手机上输入验证码时大小写和横线写法不一致，一半请求被判无效；还有人发现用同一个设备码并发兑换，居然拿到两份访问令牌。更让人担心的是，被拒绝的授权在轮询里仍显示待处理，设备端只能一直转圈重试。现在要在 `gsb/batch54-go-safety-a-02` 的 `device_code_poll_guard.go`（包名 `task`）里补齐 `DeviceCodePollGuard`，把设备授权的登记、批准、轮询节奏与一次性兑换收紧。

关键签名必须逐字一致：

```go
func NewDeviceCodePollGuard(store Store, clock func() time.Time) *DeviceCodePollGuard
func (g *DeviceCodePollGuard) Begin(deviceID string, scopes []string) (DeviceGrant, error)
func (g *DeviceCodePollGuard) Approve(userCode, subject string) error
func (g *DeviceCodePollGuard) Poll(deviceCode string) (PollResult, error)
func (g *DeviceCodePollGuard) Redeem(deviceCode string) (AccessToken, error)
func (g *DeviceCodePollGuard) Cancel(userCode string) error
func (g *DeviceCodePollGuard) State(deviceCode string) (string, error)
func (g *DeviceCodePollGuard) ActiveCount(deviceID string) int
func (g *DeviceCodePollGuard) Snapshot() (PollState, error)
func (g *DeviceCodePollGuard) Restore(s PollState) error
func NormalizeUserCode(raw string) string
func HashDeviceCode(raw string) string
func NewMemoryGrantStore() *MemoryGrantStore
```

行为与边界共十二条：

① `Begin` 要求设备标识非空、scopes 至少一项且去空白后非空，否则分别返回 `ErrInvalidDevice`、`ErrInvalidScope`；scope 去重后升序保存，单项首尾空白要裁掉。
② `Begin` 返回的 DeviceGrant 中 device_code 与用户码均非空，状态为 pending，Interval 为 5 秒，ExpiresAt 为签发时刻加 600 秒，IssuedAt 同样取注入时钟。
③ 设备码明文不落内部状态，快照的 Grants 只以 `HashDeviceCode` 的小写十六进制 SHA-256（64 字符）为键，任何键都不等于明文。
④ 用户码归一先去横线与空白、转大写，再把 O 映射为 0、I 与 L 映射为 1；`Approve` 与 `Cancel` 都先用归一结果查找。
⑤ `Approve` 对未知用户码返回 `ErrUnknownUserCode`；仅 pending 可批准，重复批准返回 `ErrGrantState`；批准后状态为 approved，并记录 subject。
⑥ `Poll` 对未知设备码返回 `ErrUnknownDeviceCode`；pending 且距上次轮询（首次为签发时刻）不足当前间隔时返回 slow_down，并把该 grant 的间隔加 5 秒，上限 60 秒，NextInterval 随结果返回，slow_down 属于正常轮询结果，不返回错误。
⑦ 连续早到轮询时 slow_down 的间隔按 5 秒阶梯持续累加，而不是每次都回到同一个固定值。
⑧ 间隔满足后 `Poll` 返回 authorization_pending，NextInterval 为当前间隔；approved 返回 approved 且 NextInterval 为 0，之后 `Poll` 只回报状态，不重新计算间隔。
⑨ pending 超过 600 秒、approved 超过 300 秒一律返回 `ErrExpiredToken`；pending 直接兑换返回 `ErrAuthorizationPending`，denied 返回 `ErrAccessDenied`；`Cancel` 把 pending 或 approved 置 denied，随后 `Poll` 返回 `ErrAccessDenied`，且该 grant 不再占用设备容量。
⑩ `Redeem` 只对 approved 生效，成功后签发非空令牌并记录 subject 与 scopes，状态转 redeemed，令牌的 Value、Subject、Scopes、IssuedAt 都要填齐；再次兑换返回 `ErrAlreadyRedeemed`。
⑪ 同一 approved 状态被两个并发 `Redeem` 兑换时，恰好一个拿到令牌，另一个返回 `ErrAlreadyRedeemed`，快照中该 grant 只记一次兑换。
⑫ 同一设备同时存在的未终结 grant 最多 3 个，第 4 个 `Begin` 返回 `ErrDeviceGrantLimit`；快照恢复后 pending、approved、已兑换与轮询间隔都必须保留，快照中的键仍是设备码哈希，恢复后用户码归一结果与新轮询间隔继续生效。

硬约束：grant 状态迁移与兑换必须原子，快照与恢复要走同一份账本；轮询节奏的阶梯累加、用户码归一的幂等、设备级 3 个上限三者互相独立；所有时间只取注入时钟。

验收：`go test ./...` 的 15 条必须全部通过；不得改测试、跳过或写死；并发与恢复自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-02`，包名 `task`，源文件 `device_code_poll_guard.go`，测试位于 `tests/` 目录。

```bash
go test ./...
```
