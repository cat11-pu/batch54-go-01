# batch54-go-safety-a-01

某统一身份平台在一次灰度发布后收到多条工单：运营在管理台点了“退出全部应用”，一部分依赖方仍停在已登录状态；重试登出时，同一用户又被反复下发新的登出凭证，审计记录与依赖方确认状态完全对不上，值班同学在日志里只看到一串相同时间戳的登出请求，无法判断哪一次才是有效签发。根因是登出流程没有统一的会话登记与投递账本，签发、扇出、确认三段各写各的。请在该平台 `gsb/batch54-go-safety-a-01` 的 `frontchannel_logout_fanout.go`（包名 `task`）中完成 `LogoutFanout`，把前端通道登出的签发、逐依赖方投递、确认与超时收尾做成可复核的单一入口。

关键签名必须逐字一致：

```go
func NewLogoutFanout(store Store, clock func() time.Time) *LogoutFanout
func (f *LogoutFanout) RegisterSession(sid string, rps []string) error
func (f *LogoutFanout) Issue(sid string) (LogoutToken, error)
func (f *LogoutFanout) Fanout(sid string) (DeliveryReport, error)
func (f *LogoutFanout) Ack(rpID, jti string) error
func (f *LogoutFanout) Pending(sid string) []Delivery
func (f *LogoutFanout) State(sid string) (string, error)
func (f *LogoutFanout) RPs(sid string) []string
func (f *LogoutFanout) Expire(now time.Time) []string
func (f *LogoutFanout) Snapshot() (LogoutState, error)
func (f *LogoutFanout) Restore(s LogoutState) error
func NewMemoryStore() *MemoryStore
```

现场确认的行为与边界共十二条：

① 注册会话时 sid 不能为空，rps 至少一个且每项非空；空 sid 返回 `ErrInvalidSession`，空依赖方返回 `ErrInvalidRP`，重复 sid 返回 `ErrSessionExists`。
② 重复依赖方去重，保存与返回的列表都按字典升序；`RPs` 返回副本，未知会话返回 nil。
③ 单个会话最多登记 32 个依赖方，超限返回 `ErrSessionCapacity`，快照中的依赖方数量保持不变。
④ `Issue` 对未注册会话返回 `ErrSessionNotFound`；首次签发生成非空 jti，iat 取注入时钟，iss 固定为 `LogoutIssuer`，sub 与 sid 都取会话标识，aud 为排序后的依赖方集合。
⑤ 会话存续期内重复 `Issue` 必须返回同一个 jti 与同一组 aud，即使两次调用之间时钟前进了若干秒，也不能换发新凭证。
⑥ `Fanout` 前必须先 `Issue`，否则返回 `ErrTokenNotIssued`；成功时状态由 active 进入 fanout_pending，报告里的 Delivered 是本次投递数，Pending 是仍未确认数。
⑦ 重复 `Fanout` 只向未确认的依赖方投递，这些投递的 Attempts 逐次加一，已确认项不再出现；两个并发 `Fanout` 合计只投递一轮，不能把同一依赖方算两次。
⑧ `Ack` 校验 jti，不匹配返回 `ErrTokenMismatch`；对同一依赖方重复确认按幂等返回 nil，pending 计数不变。
⑨ 会话 pending 中收到不属于该会话的依赖方确认时，返回 `ErrUnknownRP`，且该会话的 pending 计数保持不变。
⑩ 全部依赖方确认后状态置 completed，报告 Completed 为 true；已完成的会话再调用 `Issue`、`Fanout` 或 `Ack` 返回 `ErrSessionClosed`。
⑪ `Expire` 以签发时刻加 300 秒为投递窗口，到点仍未完成的会话置 completed 并返回其 sid，已完成的会话不再重复返回，窗口不随重复 `Issue` 顺延。
⑫ `Snapshot` 返回深拷贝并写入 store，`Restore` 用传入状态整体替换内存态；恢复后未确认投递仍为 pending、已确认仍为 acked、jti 不变，已完成的会话不会回退，store 由 `NewMemoryStore` 提供内存实现。

硬约束：会话登记、投递账本与确认计数必须用同一把锁保护，并发 `Fanout` 与 `Ack` 下计数不能重复；`Issue` 的幂等、重复 `Fanout` 的增量投递、`Ack` 的幂等三者顺序无关；单会话 32 个依赖方是硬上限；快照恢复后状态必须与恢复前完全一致。所有时间只取注入的 clock，不读系统墙钟。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死返回值；并发与恢复场景自行验证；只做本仓库内的本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-01`，包名 `task`，源文件 `frontchannel_logout_fanout.go`，测试位于 `tests/` 目录。

```bash
go test ./...
```
