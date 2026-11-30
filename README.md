# 会话设备指纹的信号分级与版本迁移

风控侧在灰度新的指纹采集方案时连出三起误判：一批会话把旧版 canvas 哈希原样搬进新 schema，系统直接把它们判成已绑定，撞库流量顺着老画像混了进来；另有一批请求只缺了时区、屏幕、字体三项弱信号，强信号完全一致，却因为总分仍然过线被判为通过；还有单个测试账号在一天内堆出了几十份画像，占满了画像表。安全组要求把信号分级、观测裁决与 schema 迁移统一到一个组件里，先判强信号，再谈分数。

改动落在 `gsb/batch54-go-safety-a-10` 的 `fingerprint_signal_migrator.go`，包名 `task`，核心类型 `SignalMigrator`，画像结构为 `SignalProfile`，裁决结构为 `MatchResult`，持久化视图为 `ProfileState`。对外形态如下：

```go
func NewSignalMigrator(clock func() time.Time) *SignalMigrator
func (m *SignalMigrator) Bind(sessionID, userID string, signals map[string]string) (SignalProfile, error)
func (m *SignalMigrator) Observe(sessionID string, signals map[string]string) (MatchResult, error)
func (m *SignalMigrator) Migrate(userID string, toVersion int) (int, error)
func (m *SignalMigrator) Challenge(sessionID string) error
func (m *SignalMigrator) Reset(userID, profileID string) error
func (m *SignalMigrator) Profiles(userID string) int
func (m *SignalMigrator) Profile(profileID string) (SignalProfile, bool)
func (m *SignalMigrator) Snapshot() (ProfileState, error)
func (m *SignalMigrator) Restore(state ProfileState) error
```

行为要求：

1. `Bind` 校验会话号与用户号非空，否则 `ErrInvalidInput`；同一会话重复绑定返回 `ErrSessionExists`；每用户最多 10 份画像，第 11 份返回 `ErrProfileCapacity`，Reset 腾出位置后可以再次绑定。
2. 新建画像为 `provisional` 状态、schema 版本 v1，保存全部信号，并记录创建时刻。
3. 信号分三级：强信号为 ua 与 canvas（权重 3），中信号为 webgl 与 timezone（权重 2），弱信号为 screen 与 fonts（权重 1）；分数为命中权重之和除以画像信号总权重。
4. `Observe` 对未绑定会话返回 `Decision` 为 `new`；全部信号命中时分数为 1.0，第一次一致观测保持 `provisional`，连续两次一致观测才升为 `bound` 并更新画像信号。
5. 任一强信号缺失或取值不同，直接判 `challenge` 并把画像置为 `challenged`，不以剩余信号的总分兜底。
6. 缺失信号超过 2 个时，即使强信号全部命中，也必须转 `challenged` 重新认证。
7. 分数低于 0.8 判 `challenge`；分数达到 0.8 且强信号齐全时按连续观测规则处理。
8. `Challenge` 把指定会话的画像置为 `challenged`，此后观测一律返回 `challenge`，直到 Reset 或重新绑定；未知会话返回 `ErrSessionNotFound`。
9. `Migrate(user, 2)` 把 v1 画像拆成 canvas 与 webgl 两个字段，旧 canvas 值记为 unknown、webgl 记为 unknown，画像强制回到 `provisional`；迁移后用相同原始 canvas 值首次观测必须判 `challenge` 而不是 `bound`。只接受目标版本 2，其它返回 `ErrInvalidMigration`，返回值是迁移的画像数量。
10. `Reset` 删除用户指定画像及其会话绑定并释放容量；画像不属于该用户或不存在返回 `ErrProfileNotFound`，重复 Reset 同样返回该错误。
11. `Snapshot` 与 `Restore` 必须保留画像版本、状态、连续一致次数与会话绑定；恢复后继续观测按原有计数推进，第二次一致观测仍应升为 `bound`。

硬约束：观测计分、连续计数与状态迁移必须在同一把锁内完成，同一会话的并发观测不得读到中间状态；每用户 10 份画像是硬上限，Reset 与重建必须幂等；迁移操作要可重复执行且不重复累计迁移数量。

验收：`go test ./...` 的 15 条用例全过；不要修改或跳过用例、不要按固定输入写死；并发与重启恢复由实现自行保证；只做本地实现，不引入外部依赖。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-10`，包名 `task`，实现文件 `fingerprint_signal_migrator.go`。

```
go test ./...
```

单条用例可用 `go test ./tests -run TestName -v` 运行。
