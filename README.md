# 目录绑定重试与连接复用台账

身份服务值班组凌晨收到告警：目录服务器主备切换的十几分钟里，一批机器账号的绑定请求连续失败，重试逻辑不区分结果码，把密码错误的账号也反复重试了四轮，最终触发目录侧的锁定策略，三个服务账号被锁到早上；切换完成后，还有两条池化连接沿用着切换前的绑定身份，后续所有目录查询都落在错误的主体上，审计里查不到真正的操作者。值班组希望把绑定重试与连接复用收拢到一处台账，由台账统一裁决什么时候该重试、什么时候该放弃。

改动落在 `gsb/batch54-go-safety-a-06` 的 `ldap_bind_retry_ledger.go`，包名 `task`，核心类型 `BindRetryLedger`，台账记录结构为 `BindAttempt`、`ConnBinding`、`RetryState`。对外形态如下：

```go
func NewBindRetryLedger(clock func() time.Time) *BindRetryLedger
func (l *BindRetryLedger) Begin(connID, dn string, password []byte) (BindAttempt, error)
func (l *BindRetryLedger) Classify(code int) RetryClass
func (l *BindRetryLedger) Record(attemptID string, code int) (BindAttempt, error)
func (l *BindRetryLedger) Next(attemptID string) (BindAttempt, error)
func (l *BindRetryLedger) FollowReferral(attemptID, url string) (BindAttempt, error)
func (l *BindRetryLedger) MarkBound(attemptID string, connID string) error
func (l *BindRetryLedger) Reuse(connID string, dn string) error
func (l *BindRetryLedger) RetryRemaining(attemptID string) (int, error)
func (l *BindRetryLedger) State(attemptID string) (BindState, error)
func (l *BindRetryLedger) Snapshot() (RetryState, error)
func (l *BindRetryLedger) Restore(state RetryState) error
```

行为要求：

1. `Classify` 把 3、51、52 归为 `RetryClassRetryable`，10 归为 `RetryClassReferral`，其余失败码（含 80）归为 `RetryClassTerminal`；0 走成功路径，归为 `RetryClassSuccess`。
2. `Begin` 建立 `new` 状态台账，初始重试预算 4 次，返回的 `BindAttempt` 要带上 ID、连接号、DN；`connID` 或 `dn` 为空返回 `ErrInvalidInput`，查询不存在的台账返回 `ErrAttemptNotFound`。
3. `Record` 收到可重试码时把状态推进到 `retry_scheduled`、预算减一，并按 100ms×2^n 安排下一次可重试时间，单次退避不超过 2 秒；退避时间要写进 `NextRetryAt`。
4. `Next` 只接受 `retry_scheduled` 且必须已到达 `NextRetryAt`，否则分别返回 `ErrNotScheduled`、`ErrBackoffPending`；到期后状态回到 `new`，可以再次登记结果。
5. 预算耗尽后再收到可重试码返回 `ErrBudgetExhausted`，状态落为 `failed_terminal`，剩余预算保持 0，调用方不得再拿到新的退避时间。
6. 收到 49（invalidCredentials）必须直接终态并返回 `ErrTerminal`，不安排退避、不消耗重试预算——现在它被错误地当成了可重试项，是本次锁号事故的直接原因。
7. referral 最多追 3 跳，超出返回 `ErrReferralBudgetExceeded`；已访问地址再次出现返回 `ErrReferralLoop`，当前跳数与已访问集合都要记在台账里，跳转不得改写重试预算。
8. `MarkBound` 把台账置为 `bound` 并登记该连接当前持有的 DN 与登记时刻；`connID` 与台账不一致返回 `ErrConnMismatch`，状态不允许时返回 `ErrInvalidState`，成功结果码 0 走同一条登记路径。
9. `Reuse` 在 DN 不符、或空闲时间超过 300 秒（即使 DN 相同）时返回 `ErrRebindRequired`，未登记的连接返回 `ErrConnNotFound`；空闲时长按登记时刻与当前时钟计算。
10. `Snapshot` 与 `Restore` 必须完整保留剩余预算、已访问 referral 集合、连接绑定与退避截止时间；恢复后预算和集合不得重置，`Restore` 遇到空 ID 等非法内容返回 `ErrInvalidInput`。

硬约束：台账所有读写必须在同一把锁内完成，同一 `attemptID` 的预算扣减不能重复计入；状态机只能沿 `new→retry_scheduled→bound|failed_terminal` 单向迁移，逆序或越级一律 `ErrInvalidState`，`Restore` 可以重复执行且结果一致。

验收：`go test ./...` 的 15 条用例全过；不要修改或跳过用例、不要按固定输入写死；并发与重启恢复由实现自行保证；只做本地实现，不引入外部依赖。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-06`，包名 `task`，实现文件 `ldap_bind_retry_ledger.go`。

```
go test ./...
```

单条用例可用 `go test ./tests -run TestName -v` 运行。
