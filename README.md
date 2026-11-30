# batch54-go-safety-d-03

## 题面

某安全团队的终端防护代理上线后，运维在三个站点收到互相矛盾的告警：同一策略组内两个文件打开请求，先提交的请求后回复，放行结果却套到了后一个文件上，审计记录里的对象和裁决完全错位；一个请求在等待超时后已按默认策略被拒绝，十秒后才到的放行响应仍被接受，并被错误地记到了队列里的下一个请求上；两个策略组同时拦截同一个可执行文件，一组放行一组拒绝，最终访问却被允许，事后无法说清哪一组真正生效；值班同事手工补看日志时，还发现同一个请求被裁决了两次，先放行后拒绝，最终只留下一条记录，无法回溯。团队要求把组内顺序、超时裁决和跨组合并这三条规则钉死，并给出可追溯的计数。

需要交付模块 `gsb/batch54-go-safety-d-03`，实现文件 `fanotify_permission_arbiter.go`，包名 `task`，事件类型 `PermissionEvent`，仲裁器类型 `PermissionArbiter`。公开接口如下，签名必须逐字一致：

```go
func NewPermissionArbiter() *PermissionArbiter
func (a *PermissionArbiter) Register(g GroupID, mask uint64) error
func (a *PermissionArbiter) Submit(g GroupID, ev PermissionEvent) (EventID, error)
func (a *PermissionArbiter) Respond(g GroupID, id EventID, allow bool) error
func (a *PermissionArbiter) Drain(g GroupID, d time.Duration) ([]Verdict, error)
func (a *PermissionArbiter) SetDefault(v Verdict) error
func (a *PermissionArbiter) Pending(g GroupID) int
func (a *PermissionArbiter) Revoke(g GroupID) error
func (a *PermissionArbiter) Aggregate(obj string) Verdict
func (a *PermissionArbiter) Registered(g GroupID) bool
func (a *PermissionArbiter) Groups() []GroupID
```

行为与边界：

① `Register` 只接受非零且仅含 `MaskOpenPerm`、`MaskAccessPerm` 的掩码，否则返回 `ErrBadMask`；同一组重复注册返回 `ErrGroupExists`。

② `Submit` 对未注册组返回 `ErrUnknownGroup`；事件的 Mask 含该组未登记的位返回 `ErrMaskNotPermitted`；Object 为空返回 `ErrBadEvent`；成功入队的事件获得全局递增的 `EventID`。

③ 每组队列容量 256，写满后 `Submit` 返回 `ErrQueueFull`，已有事件不得被丢弃或覆盖。

④ 同一组内响应按事件入队顺序匹配：响应可以乱序到达，`Drain` 必须按最早未裁决事件到最晚的顺序输出裁决，不能按响应到达顺序出队。

⑤ 超时：`Drain(g, d)` 最多等待 d，仍未裁决的事件按默认裁决结束；此后再补发的响应必须返回 `ErrExpired`，且不得把该响应补给队列里的后一个事件。默认裁决初始为 `VerdictDenied`，可用 `SetDefault` 改成 `VerdictAllowed`，其他取值返回 `ErrBadVerdict`。

⑥ `Drain` 在队列为空时返回 `ErrNoPending`，组未注册时返回 `ErrUnknownGroup`；一次 `Drain` 输出并清空该组当前全部事件。

⑦ `Respond` 对未知事件返回 `ErrUnknownEvent`，对同一事件重复裁决返回 `ErrAlreadyDecided`；已裁决但未 `Drain` 的事件仍计入 `Pending`。

⑧ 多组对同一 Object 的裁决合并：任一组拒绝即让 `Aggregate` 返回 `VerdictDenied`，全部放行才返回 `VerdictAllowed`，没有任何裁决返回 `VerdictNone`。

⑨ `Revoke` 清空该组队列与注册信息，之后 `Submit` 返回 `ErrUnknownGroup`，但允许重新注册；`Pending` 对未注册组返回 0。

⑩ 并发：`Register`、`Submit`、`Respond`、`Drain`、`Revoke` 可同时调用，入队、ID 分配与裁决状态更新必须在互斥区内完成；`Pending` 与 `Groups` 返回快照，调用方修改不得影响内部状态。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试、不得按固定输入写死结果；并发与超时处理自行验证；只允许使用标准库完成本地实现。

## 运行方式

在本目录执行：

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-03`，包名 `task`，实现文件 `fanotify_permission_arbiter.go`。
