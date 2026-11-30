# batch54-go-safety-b-r1

支付清结算组在周四凌晨收到资损告警：同一商户号在十几分钟内连续提交金额为负的退款，部分单据被下游当成冲正入账，账户可用额度不降反升；同一时段还有两笔接近 int64 上限的大额预占前后脚到达，账本可用额度回绕成负数，随后的小额扣款全部被放行。复盘发现金额符号只在预占入口检查过一次，提交与退款两条路径没有做同样的校验，额度相加也没有任何溢出判断。更麻烦的是，重复退款拦截只在单实例内生效，多个清结算实例同时处理同一笔单据时，同一笔退款被重复放行了好几次。

请修 `gsb/batch54-go-safety-b-r1` 下的 `signed_amount_abuse_guard.go`，包名 `task`，核心类型为 `AmountGuard`，额度策略见 `AmountPolicy`，预占凭据见 `AmountHold`，并保持下列签名不变：

- `func NewAmountGuard(cfg AmountPolicy) *AmountGuard`
- `func (g *AmountGuard) Reserve(account string, amount int64, quota int64) (AmountHold, error)`
- `func (g *AmountGuard) Commit(hold AmountHold, actual int64) error`
- `func (g *AmountGuard) Refund(hold AmountHold, amount int64) error`
- `func (g *AmountGuard) Cancel(hold AmountHold) error`
- `func (g *AmountGuard) Available(account string) int64`
- `func (g *AmountGuard) Inspect(holdID string) (AmountHold, bool)`
- `func (g *AmountGuard) Snapshot() ([]byte, error)`
- `func (g *AmountGuard) Restore(data []byte) error`
- `func (g *AmountGuard) Stats() AmountStats`

行为与边界：

1. 金额只接受正数或零：`Reserve`、`Commit`、`Refund` 三个入口都必须独立校验，任何负数一律返回 `ErrBadAmount`，且不得改动任何账户额度、持仓状态与统计计数。
2. 账户首次预占时以传入的 `quota` 建立总额度上限，`quota` 小于等于零时退回 `AmountPolicy.DefaultQuota`；上限建立后不再随请求参数变化。
3. `Reserve` 的金额超过账户剩余额度时返回 `ErrQuotaExceeded`，可用额度、持仓数量与已占用额度全部保持原值，`AmountStats.Rejected` 加一。
4. 成功的预占返回 `HoldOpen` 状态的 `AmountHold`，`ID` 非空、`Account` 与 `Amount` 与入参一致，可用额度立即扣减；`Inspect` 按 `ID` 返回当前快照与是否存在。
5. `Commit` 只接受正数或零且不超过该持仓金额的 `actual`，越界返回 `ErrBadAmount`；成功后持仓转为 `HoldCommitted`，`Committed` 记实际金额并计入 `AmountStats.Committed`，未用的部分立刻退回账户额度，`AmountStats.OpenHolds` 相应减少。
6. 持仓 ID 不存在时 `Commit`、`Refund`、`Cancel` 返回 `ErrUnknownHold`；对已提交、已退款、已取消的持仓重复提交或取消返回 `ErrHoldState`，不得重复扣减或重复退回。
7. `Refund` 只能在 `HoldCommitted` 状态下调用，且累计退款额不得超过 `Committed`，超出返回 `ErrRefundExceeded` 并保持额度不变；退满后状态转为 `HoldRefunded`，再退返回 `ErrDuplicateRefund`。
8. 额度与预占金额的相加必须做 int64 溢出判断：两笔大额预占叠加超过 int64 上限时整笔返回 `ErrAmountOverflow`，账户可用额度保持原值，不能回绕成负数。
9. 同一账户未结清的持仓数受 `AmountPolicy.MaxOpenHolds` 限制（为零表示不限制），超出返回 `ErrTooManyHolds`，此时不得占用额度。
10. `Cancel` 只能作用于 `HoldOpen` 持仓并整笔归还额度；`Snapshot` 输出必须能被 `Restore` 完整还原，已提交、已退款、已取消的持仓与统计计数都要一致；`Restore` 遇到空数据或损坏数据返回 `ErrCorruptSnapshot`，原有状态不得被部分覆盖。
11. `Reserve`、`Commit`、`Refund`、`Cancel` 会被并发调用，额度扣减、持仓状态迁移与统计累加必须原子完成；同一持仓并发退款只能成功一次，并发预占的总额不得超过账户上限，`Available` 不得出现负值。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；并发与快照恢复自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-b-r1`，包名 `task`，实现文件 `signed_amount_abuse_guard.go`，测试文件 `tests/test_signed_amount_abuse_guard_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
