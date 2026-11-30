# batch54-go-safety-a-04

某云平台的服务账号密钥轮换在季度审计中被点名：运维提交了三次轮换申请，控制台生成了三代密钥，旧密钥还没到期就出现三把并行可用的凭据；另一处更严重，申请人跳过握手验证直接把待用密钥切成启用，审计里看不到任何验证记录，吊销过的密钥在控制台重启后又出现在列表里，还有账号在吊销当前代之后仍然从缓存里取到旧指纹。现在要在 `gsb/batch54-go-safety-a-04` 的 `service_account_key_rotator.go`（包名 `task`）里完成 `KeyRotator`，把两代重叠轮换、验证后启用、硬到期停用与吊销不可复活串成一条链。

关键签名必须逐字一致：

```go
func NewKeyRotator(store Store, clock func() time.Time) *KeyRotator
func (r *KeyRotator) Rotate(accountID, requestKey string) (KeyGeneration, error)
func (r *KeyRotator) Verify(accountID string, gen int, proof []byte) error
func (r *KeyRotator) Activate(accountID string, gen int) error
func (r *KeyRotator) Revoke(accountID string, gen int) error
func (r *KeyRotator) ActiveKey(accountID string) (KeyGeneration, error)
func (r *KeyRotator) Generation(accountID string, gen int) (KeyGeneration, error)
func (r *KeyRotator) Generations(accountID string) []KeyGeneration
func (r *KeyRotator) Expire(now time.Time) []KeyGeneration
func (r *KeyRotator) Snapshot() (RotationState, error)
func (r *KeyRotator) Restore(s RotationState) error
func NewMemoryKeyStore() *MemoryKeyStore
```

行为与边界共十二条：

① `Rotate` 的 accountID 与 requestKey 都不能为空，分别返回 `ErrInvalidAccount`、`ErrInvalidRequestKey`，空值必须在落账前拒绝。
② 未知账号第一次 `Rotate` 引导出 gen=1 的 current_active 代，指纹为 64 位小写十六进制，CreatedAt 取注入时钟；`Generations` 按代号升序返回，`Generation` 对未知账号返回 `ErrAccountNotFound`。
③ 再次 `Rotate` 生成 gen=2 的 pending_verification 代，ExpiresAt 为 CreatedAt 加 90 天，Verified 为 false，原 gen=1 保持 current_active，pending 代在启用前不得出现在 `ActiveKey` 的结果里。
④ 同一 requestKey 在 24 小时内重复 `Rotate` 必须返回同一代，且不新增密钥、不改动任何代的 CreatedAt，幂等窗口从该 requestKey 第一次生效时开始计算。
⑤ 同一账号未吊销的代最多 2 个（current 与 pending，或 current 与 draining）；旧代未到期前第三次 `Rotate` 返回 `ErrGenerationLimit`，上限只数未吊销的代。
⑥ `Verify` 只接受 pending_verification 代：未知代返回 `ErrGenerationNotFound`，已启用或已吊销代返回 `ErrGenerationState`，proof 与该代指纹逐字节不等或 proof 为空返回 `ErrProofMismatch`。
⑦ `Verify` 成功后该代进入 next_active 且 Verified 置 true；未 `Verify` 的 pending 代调用 `Activate` 一律返回 `ErrUnverifiedGeneration`，ActiveKey 保持不变；验证成功本身不改变当前启用代。
⑧ `Activate` 成功的同一时刻，原 current_active 转 draining，目标代转 current_active；同一账号任意时刻只有一个 current_active，旧代仍可验证签名直到到期或被吊销。
⑨ 两个并发 `Activate` 针对同一目标代时只有一个成功，另一个返回 `ErrGenerationState`，draining 不能出现两份，也不能出现两个 current_active。
⑩ `Revoke` 对未知代返回 `ErrGenerationNotFound`，对已吊销代返回 `ErrGenerationRevoked`；吊销 current_active 后 `ActiveKey` 返回 `ErrNoActiveGeneration`；吊销是终态，不能被 `Verify` 或 `Activate` 重新打开。
⑪ `Expire` 把 CreatedAt 加 90 天已到期的 draining 代置 revoked 并返回，current_active 与 pending_verification 不受影响，重复调用不重复返回同一代，扫描只处理 draining。
⑫ `Snapshot` 返回深拷贝并写入 store，`Restore` 整体替换内存态；恢复后被吊销的代不能复活，幂等请求账本、代的验证与状态原样保留，store 与内存账本使用同一份结构。

硬约束：启用切换、到期扫描与吊销必须原子；requestKey 幂等与两代上限互相独立；快照恢复后状态与恢复前一致；所有时间只取注入时钟。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-04`，包名 `task`，源文件 `service_account_key_rotator.go`，测试位于 `tests/` 目录。

```bash
go test ./...
```
