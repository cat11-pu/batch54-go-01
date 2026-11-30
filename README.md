# 票据续期窗口与认证器重放缓存

月末结算日，调度中心的一批 Kerberos 票据在续期时集体失败：票据刚签发几十分钟就被拿去续期，服务端一律拒绝；另一些票据拖到最后半小时才续，续期后的到期时间却没有被截在 renew-till，业务侧误以为还能再用一周，结果第二天凌晨大面积认证失败。排查还发现，同一份认证器在重试链路里被提交了两次，两次都成功，重放缓存形同虚设。值班组希望一次性把票据生命周期、续期窗口和认证器查重收拢到同一个组件里，由组件自己裁决续期是否成立。

改动落在 `gsb/batch54-go-safety-a-07` 的 `kerberos_renewal_guard.go`，包名 `task`，核心类型 `RenewalGuard`，票据结构为 `RenewableTicket`，认证器结构为 `Authenticator`，持久化视图为 `RenewalState`。对外形态如下：

```go
func NewRenewalGuard(clock func() time.Time) *RenewalGuard
func (g *RenewalGuard) Issue(req TicketRequest) (RenewableTicket, error)
func (g *RenewalGuard) Renew(ticketBlob string, auth Authenticator) (RenewableTicket, error)
func (g *RenewalGuard) CheckReplay(principal string, ts time.Time, usec int) error
func (g *RenewalGuard) SetKeyGeneration(gen int) error
func (g *RenewalGuard) Expire(now time.Time) []string
func (g *RenewalGuard) Remaining(ticketID string) time.Duration
func (g *RenewalGuard) Tickets() int
func (g *RenewalGuard) Ticket(ticketID string) (RenewableTicket, bool)
func (g *RenewalGuard) Snapshot() (RenewalState, error)
func (g *RenewalGuard) Restore(state RenewalState) error
```

行为要求：

1. `Issue` 校验 principal 非空、lifetime 大于 0、可续期时 renewTill 必须晚于 lifetime，否则 `ErrInvalidInput`；签出的票据状态为 `issued`，带上 ID、blob、startTime、endTime、renewTill。
2. 续期只允许在票据半衰期之后、endTime 之前发起：早于半衰期返回 `ErrTooEarly`，到达或超过 endTime 返回 `ErrTicketExpired`，恰好落在半衰期的分界上也必须允许续期。
3. 每次续期把 endTime 推到 min(now+原始寿命, renewTill)，startTime 重置为本次续期时刻，状态置为 `renewed`；临近 renewTill 时新 endTime 必须被截断在 renewTill，而不是 now 加原始寿命。
4. 认证器时间戳与当前时钟相差超过 300 秒返回 `ErrClockSkew`，早于或晚于都算。
5. `(principal, ctime, cusec)` 三项在 300 秒窗口内做原子去重，重复提交返回 `ErrAuthenticatorReplay`；并发提交同一认证器只能有一次成功。
6. 续期成功后重放缓存不得清空：同一认证器在续期成功后再次提交，仍然必须命中缓存并返回 `ErrAuthenticatorReplay`。
7. 认证器的 principal 与票据 principal 不一致返回 `ErrPrincipalMismatch`；票据 blob 查不到返回 `ErrTicketNotFound`；不可续期票据返回 `ErrNotRenewable`。
8. `SetKeyGeneration` 只允许严格递增，非法世代返回 `ErrKeyGenerationInvalid`；旧世代签发的票据续期返回 `ErrKeyGenerationStale`。
9. `Expire(now)` 把到期票据置为 `expired` 并返回本次新过期的 ID 列表，重复调用返回空切片；`Remaining` 返回剩余时长，已过期返回 0。
10. `Ticket` 按 ID 查询票据，不存在时返回 false；`Tickets` 返回当前票据总数。
11. `Snapshot` 与 `Restore` 必须完整保留票据、renewTill、密钥世代与重放缓存；恢复后 renewTill 不得回退，已用认证器仍判重。
12. 同一票据的两次并发续期必须串行化：后到的一次按更新后的窗口重新判定，在新的半衰期之前返回 `ErrTooEarly`，不得产生两个不同的 endTime。

硬约束：票据状态机只能沿 `issued→renewal_window→renewed→expired` 单向迁移；认证器去重与票据更新必须在同一把锁内完成，续期与快照恢复都要保证幂等，重复 `Restore` 结果一致。

验收：`go test ./...` 的 15 条用例全过；不要修改或跳过用例、不要按固定输入写死；并发与重启恢复由实现自行保证；只做本地实现，不引入外部依赖。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-07`，包名 `task`，实现文件 `kerberos_renewal_guard.go`。

```
go test ./...
```

单条用例可用 `go test ./tests -run TestName -v` 运行。
