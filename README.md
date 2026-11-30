# batch54-go-safety-a-13

订单中台做令牌降级交换时出了一次越权：下游服务只需要读订单，交换请求里却带回写作用域，签发出来的子令牌能直接改价；同一批导出任务无视父令牌的剩余寿命，签出的子令牌比父令牌多活十几分钟；更麻烦的是一次根令牌撤销只让直接子令牌失效，孙令牌仍在定时任务里继续调用，审计也拼不出完整的交换链。安全组要求把交换链的父子关系、作用域子集、寿命截断与撤销级联固定进一个可测试的实现，用故障单里保存的令牌串重放这些路径。

实现位置是模块 gsb/batch54-go-safety-a-13 下的 token_exchange_downscoper.go，包名 task，核心类型 Downscoper，交换请求用 ExchangeRequest，交换结果用 ExchangedToken。对外接口保持如下形式：

```
func NewDownscoper(clock func() time.Time) *Downscoper
func (d *Downscoper) Issue(subject string, scopes []string, ttl time.Duration) (ExchangedToken, error)
func (d *Downscoper) Exchange(parent string, req ExchangeRequest) (ExchangedToken, error)
func (d *Downscoper) Verify(child string) (Claims, error)
func (d *Downscoper) Revoke(parentJTI string) int
func (d *Downscoper) Descendants(jti string) []string
func (d *Downscoper) Depth(jti string) int
func (d *Downscoper) Scopes(jti string) ([]string, error)
func (d *Downscoper) Status(jti string) (string, error)
func (d *Downscoper) Snapshot() (ExchangeState, error)
func (d *Downscoper) Restore(state ExchangeState) error
```

需要落地的行为：

① Issue 校验 subject 非空、scopes 非空、ttl 为正，否则返回 ErrInvalidRequest；根令牌深度为 0、状态为 active，JTI 形如 xt-r-0001，作用域保持传入顺序，IssuedAt 取当前时钟，ExpiresAt 为签发时间加 ttl。

② Exchange 要求 RequestKey 非空、请求作用域非空、TTL 为正，否则返回 ErrInvalidRequest；父令牌未知返回 ErrUnknownToken，已撤销返回 ErrRevoked，已过期返回 ErrTokenExpired。

③ 子令牌作用域必须是父令牌作用域的子集，请求里出现父令牌没有的作用域时返回 ErrScopeEscalation，并且不产生任何子令牌。

④ 合法子集按父令牌中的作用域顺序过滤输出并去重，不按请求顺序重排。

⑤ 子令牌寿命取请求值、父令牌剩余寿命、MaxChildTTL 即九百秒三者中的最小值；父令牌只剩一百秒而请求九百秒时必须截到一百秒，剩余寿命归零则返回 ErrTokenExpired。

⑥ 交换深度最多三层，根令牌为 0；深度为 3 的令牌再次发起交换返回 ErrExchangeDepth。

⑦ 同一父 JTI 与 RequestKey 在 IdempotencyWindow 即十分钟内幂等返回同一子令牌，JTI 相同且不新增记录；超过窗口才生成新的子令牌。

⑧ 子令牌 JTI 形如 xt-c-0001，状态为 active，ParentJTI 指向父令牌，Subject 继承父令牌，IssuedAt 取当前时钟。

⑨ Verify 按未知、已撤销、已过期的顺序分别返回 ErrUnknownToken、ErrRevoked、ErrTokenExpired，成功时返回 Claims，含 Subject、JTI、Scopes、ExpiresAt 与 Depth。

⑩ Revoke 沿父子链级联撤销令牌本身与全部后代，返回本次新撤销的后代数量，不含令牌本身；已撤销令牌再次撤销返回 0，并发撤销同一令牌合计只生效一次；Descendants 按层序返回全部后代并包含已撤销项，同层按创建先后排列，未知令牌返回空；Depth 对未知令牌返回 -1。

⑪ Snapshot 保存令牌链、撤销位与幂等记录；Restore 先整体校验再一次性替换，已撤销的令牌不得被更早的快照复活，否则返回 ErrStateRollback，且现有账本不得被改动。

硬性约束：交换深度三层上限；十分钟幂等窗口；撤销在并发下只生效一次；快照恢复必须原子。不要修改公开签名，不要按固定输入把结果写死，并发与恢复路径自行验证。

验收方式为在任务包根目录执行 go test ./...，全部用例通过；只允许使用标准库的本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-13`，包名 `task`，实现文件 `token_exchange_downscoper.go`。

在任务包根目录执行：

```
go test ./...
```
