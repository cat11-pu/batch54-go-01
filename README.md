# 跨租户委派的作用域交集与激活码一次性

集团完成一次业务并购后，把两个租户的管理委派打通了，第二天就出了三起权限事故：申请里明明写了只读加写入两条作用域，目标侧只开放只读，系统却把写入静默裁掉后照常发了票据，调用方以为拿到了写权限；一个激活码因为客户端重试被并发提交了两次，生成了两张授权，审计里对不上；伙伴关系解除之后，之前激活的授权还挂在目标租户上继续生效，直到周末巡检才发现。安全组要求把委派请求、审批、激活与失效收拢到一个组件里，任何一步都不能再靠调用方自觉。

改动落在 `gsb/batch54-go-safety-a-09` 的 `cross_tenant_delegation_broker.go`，包名 `task`，核心类型 `DelegationBroker`，票据结构为 `DelegationTicket`，授权结构为 `Grant`，持久化视图为 `DelegationState`。对外形态如下：

```go
func NewDelegationBroker(clock func() time.Time) *DelegationBroker
func (b *DelegationBroker) SetDelegableScope(source string, scopes []string) error
func (b *DelegationBroker) SetAllowedScope(target string, scopes []string) error
func (b *DelegationBroker) SetPartner(source, target string, active bool) error
func (b *DelegationBroker) Request(req DelegationRequest) (DelegationTicket, error)
func (b *DelegationBroker) Approve(ticketID, approver string) error
func (b *DelegationBroker) ActivationCode(ticketID string) (string, bool)
func (b *DelegationBroker) Activate(ticketID, code string) (Grant, error)
func (b *DelegationBroker) Revoke(ticketID, reason string) []string
func (b *DelegationBroker) Grant(ticketID string) (Grant, bool)
func (b *DelegationBroker) Get(ticketID string) (DelegationTicket, bool)
func (b *DelegationBroker) Tickets() int
func (b *DelegationBroker) SealTenant(tenantID string) error
func (b *DelegationBroker) Snapshot() (DelegationState, error)
func (b *DelegationBroker) Restore(state DelegationState) error
```

行为要求：

1. `Request` 校验源租户与目标租户非空且互不相同、principal 非空、作用域至少一条、TTL 大于 0 且不超过 24 小时，超限返回 `ErrLifetimeExceeded`；委派深度只允许 0 到 2，超出返回 `ErrDepthExceeded`；其余非法输入返回 `ErrInvalidInput`。
2. 源到目标、目标到源两条伙伴关系都必须处于生效状态，缺任意一边 `Request` 返回 `ErrPartnerMissing`，回调后才可以申请。
3. 票据作用域取源租户可授予集合与目标租户允许集合的交集；请求里只要有一条作用域超出交集，就整单拒绝并返回 `ErrScopeNotDelegable`，且不得落任何票据。
4. 任一租户被封存、或伙伴关系被停用时，涉及该租户的全部未终结票据与已激活授权都要级联失效。
5. `Request` 成功返回 `requested` 状态票据，ExpiresAt 为当前时刻加 TTL，Scopes 按请求顺序保存，深度原样记入票据。
6. `Approve` 只接受 `requested` 状态，置为 `approved` 并记录 approver；重复审批返回 `ErrInvalidState`，approver 为空返回 `ErrInvalidInput`，票据不存在返回 `ErrTicketNotFound`。
7. 激活码在审批通过时生成、一次性使用；激活码错误返回 `ErrInvalidCode` 且不消耗票据，票据仍停在 `approved`。
8. `Activate` 在 `approved` 且未过期时生成 `active` 授权；同一激活码并发或重复提交只能有一次成功，其余返回 `ErrTicketConsumed`，授权总数保持 1。
9. 票据超过 ExpiresAt 后再激活返回 `ErrTicketExpired`；尚未审批就激活返回 `ErrInvalidState`。
10. `Revoke` 撤销票据及其授权并返回被级联撤销的授权 ID 列表，重复 `Revoke` 返回空切片，不得重复计数。
11. `Snapshot` 与 `Restore` 必须保留票据、授权、伙伴关系、封存名单与激活码使用状态；恢复后已批准票据仍能用原激活码成功激活一次。
12. 票据状态机只能沿 `requested→approved→activated→revoked|expired` 单向迁移，越级或逆序一律 `ErrInvalidState`。

硬约束：激活码的校验与消费、票据状态迁移必须在同一把锁内完成，并发激活不得产生两张授权；`Revoke`、`SealTenant` 级联必须幂等，`Restore` 可以重复执行；单票据寿命上限 24 小时与委派深度上限 2 是硬边界，不得放宽。

验收：`go test ./...` 的 15 条用例全过；不要修改或跳过用例、不要按固定输入写死；并发与重启恢复由实现自行保证；只做本地实现，不引入外部依赖。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-09`，包名 `task`，实现文件 `cross_tenant_delegation_broker.go`。

```
go test ./...
```

单条用例可用 `go test ./tests -run TestName -v` 运行。
