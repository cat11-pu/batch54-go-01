# batch54-go-safety-a-12

客服台接到一类工单：财务同事点击一次性登录链接，页面先提示正在校验，再次点击后链接却直接失效，用户只能重新申请；同一时间安全运营发现，账号修改密码使认证代际推进以后，邮箱里尚未使用的旧链接仍然能把人送进系统；营销系统还在十分钟内对同一账号连发十几封登录邮件，把投递通道打满，工单里出现了链接到底有没有送达的状态争议。平台组决定把登录链接的投递回执、账号代际绑定与兑换唯一性收进一个可测试的实现，用故障单里的真实账号重放这些路径。

实现位置是模块 gsb/batch54-go-safety-a-12 下的 login_link_delivery_ledger.go，包名 task，核心类型 LoginLinkLedger。对外接口保持如下形式：

```
func NewLoginLinkLedger(clock func() time.Time) *LoginLinkLedger
func (l *LoginLinkLedger) Issue(accountID string, epoch int, channel string) (LoginLink, error)
func (l *LoginLinkLedger) Queue(linkID string) error
func (l *LoginLinkLedger) Receipt(linkID, status string) error
func (l *LoginLinkLedger) Open(linkID string) (int, error)
func (l *LoginLinkLedger) Consume(linkID string, epoch int) (Session, error)
func (l *LoginLinkLedger) Resend(accountID string) (LoginLink, error)
func (l *LoginLinkLedger) Void(linkID string) error
func (l *LoginLinkLedger) Status(linkID string) (string, error)
func (l *LoginLinkLedger) Outstanding(accountID string) int
func (l *LoginLinkLedger) Snapshot() (LinkState, error)
func (l *LoginLinkLedger) Restore(state LinkState) error
```

需要落地的行为：

① Issue 校验账号非空、epoch 为正、channel 非空，否则返回 ErrInvalidInput；成功后链接处于 created，ID 形如 ll-acme-0001，每个账号的序号各自从 0001 递增，CreatedAt 取当前时钟。

② 链接状态机为 created、queued、delivered、opened、consumed，失败分支直接进入 voided；Queue 只把 created 链接推进到 queued。

③ Receipt 只接受 delivered 与 bounced 两种回执；delivered 把 queued 链接置为 delivered，bounced 立即把链接置为 voided，其余取值返回 ErrInvalidStatus。

④ 只有 delivered 链接可以被 Open 与 Consume，其余状态返回 ErrInvalidState；Open 是只读预取，返回链接绑定的账号代际，不改变状态、不消耗链接。

⑤ Consume 原子且一次性：并发提交同一链接只能有一个成功，其余全部返回 ErrLinkConsumed；成功时返回会话，令牌形如 sess-ll-acme-0001-3，由前缀、链接 ID 与账号代际拼成，IssuedAt 取兑换时的时钟。

⑥ Consume 必须核对调用方传入的 epoch 与链接绑定值，不一致返回 ErrAccountEpochChanged，并把该链接置为 voided，防止认证代际推进后旧链接继续可用。

⑦ 每个账号最多保留 5 条未终结链接，第 6 次 Issue 返回 ErrOutstandingLimit，已有链接与未终结计数都不能变化。

⑧ Resend 只对已有链接的账号可用，否则返回 ErrLinkNotFound；每次重发新建一条链接并继承该账号最近一条链接的 epoch，滑动一小时窗口内最多成功 3 次，超出返回 ErrResendThrottled，窗口过去后恢复。

⑨ Void 把未终结链接置为 voided；对已消费链接返回 ErrLinkConsumed；对未知链接返回 ErrLinkNotFound。

⑩ Snapshot 记录全部链接、各账号序号、重发时间与已发出的会话；Restore 先整体校验再一次性替换，已消费或已作废的链接不得被更早的快照回退，否则返回 ErrStateRollback，且现有账本保持不动。

⑪ Status 按状态机返回当前状态，未知链接返回 ErrLinkNotFound；Outstanding 只统计 created、queued、delivered、opened 四种未终结状态。

硬性约束：兑换必须并发唯一；每账号未终结链接 5 条与每账号每小时重发 3 次的容量限制；快照恢复不得回退终态。不要修改公开签名，不要按固定输入把结果写死，并发与恢复路径自行验证。

验收方式为在任务包根目录执行 go test ./...，全部用例通过；只允许使用标准库的本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-12`，包名 `task`，实现文件 `login_link_delivery_ledger.go`。

在任务包根目录执行：

```
go test ./...
```
