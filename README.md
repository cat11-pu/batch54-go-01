# batch54-go-safety-a-15

支持中心转来一单：员工申请重新生成恢复码后，旧纸上没用的码仍然能兑换；同一枚码在浏览器和手机端同时提交，后台剩余次数一次掉了两格，客服无法判断哪一次算成功；还有员工连续输错五次后，再输正确码依然被拒，而另一位只输错两次的同事却能正常通过，运维说不清锁定到底是按账号算还是按单枚码算。身份组要求把恢复码的批量签发、逐码一次性消费、失败锁定与整批重生成后的代际作废收进一个可测试的实现，用故障单里的账号重放这些路径。

实现位置是模块 gsb/batch54-go-safety-a-15 下的 recovery_code_vault.go，包名 task，核心类型 RecoveryCode，保险库为 RecoveryVault。对外接口保持如下形式：

```
func NewRecoveryVault(clock func() time.Time) *RecoveryVault
func (v *RecoveryVault) Generate(userID string, count int) ([]RecoveryCode, error)
func (v *RecoveryVault) Consume(userID, code string) (Remaining, error)
func (v *RecoveryVault) Remaining(userID string) int
func (v *RecoveryVault) Regenerate(userID string) ([]RecoveryCode, error)
func (v *RecoveryVault) Disable(userID, code string) error
func (v *RecoveryVault) Snapshot() (VaultState, error)
func (v *RecoveryVault) Restore(state VaultState) error
func (v *RecoveryVault) Batch(userID string) int
func (v *RecoveryVault) Status(userID, code string) (string, error)
```

需要落地的行为：

① Generate 的 count 只允许 1 到 10，否则返回 ErrBatchSize；该用户已有活跃批次时再签发返回 ErrBatchExists。

② 每批按 count 生成恢复码，格式为五个字符、短横线、五个字符，字符表是大写字母 A 到 Z 与数字 2 到 7，批内不得重复，返回记录带上用户、批次号与 active 状态。

③ 兑换与查询前先归一化输入：去掉所有横线与空白、统一转大写；归一后不是十位合法字符时返回 ErrInvalidCode。

④ 落库只保存归一码的 SHA-256 十六进制哈希，快照里不得出现任何明文恢复码。

⑤ Consume 原子且一次性：并发提交同一枚码只能有一个成功，其余返回 ErrCodeConsumed，剩余数只减一。

⑥ 兑换成功返回 Remaining，其中 Count 是当前批次未消费码数，Batch 是批次号；同一账号其他批次的码不计入。

⑦ Regenerate 生成十个新码并把批次号加一，旧批所有未用码立即置为 superseded，之后拿旧码兑换返回 ErrCodeSuperseded。

⑧ 每次兑换失败都会让当前批次每一枚未用码的连续失败计数加一；某一枚码的计数达到 5 就置为 locked，此后提交该码的正确值也返回 ErrCodeLocked，锁定码仍计入剩余数；一次成功兑换把所有未用码的计数清零。

⑨ Disable 把未终结的码直接置为 consumed 而不兑换；未知码返回 ErrInvalidCode，已消费码返回 ErrCodeConsumed。

⑩ Status 返回 active、consumed、locked、superseded 之一，未知码返回 ErrInvalidCode；Batch 返回当前批次号，没有批次时返回 0。

⑪ Snapshot 保存只含哈希的账本、批次号与各码失败计数；Restore 先整体校验再一次性替换，已消费的码不得被更早的快照复活，否则返回 ErrVaultRollback，且现有账本保持不动。

硬性约束：兑换必须并发唯一；批次大小上限十个；重生成必须整批作废旧代际；快照恢复不得回退已消费状态。不要修改公开签名，不要按固定输入把结果写死，并发与恢复路径自行验证。

验收方式为在任务包根目录执行 go test ./...，全部用例通过；只允许使用标准库的本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-15`，包名 `task`，实现文件 `recovery_code_vault.go`。

在任务包根目录执行：

```
go test ./...
```
