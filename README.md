# batch54-go-safety-a-05

某协作套件开放 Passkey 登录后，客服收到一串投诉：同一个人在两台设备上注册，第二台永远提示凭据已存在；有人用同一个注册挑战连点两次提交，后台落了两条记录；还有用户把不支持备份的设备标成“已备份”，登录态在换机后诡异漂移。更麻烦的是，吊销一台设备后，同组的其他设备也跟着不可用。售后排查时还发现，注册成功后的计数器从不前进，回退的签名请求也能通过。现在要在 `gsb/batch54-go-safety-a-05` 的 `passkey_device_registry.go`（包名 `task`）里完成 `PasskeyRegistry`，把槽位、挑战、备份标志与凭据组收敛到一份账本。

关键签名必须逐字一致：

```go
func NewPasskeyRegistry(clock func() time.Time) *PasskeyRegistry
func (r *PasskeyRegistry) BeginRegister(userID, deviceID string, opts RegisterOptions) (Challenge, error)
func (r *PasskeyRegistry) FinishRegister(challengeID string, att Attestation) (CredentialSlot, error)
func (r *PasskeyRegistry) List(userID string) []CredentialSlot
func (r *PasskeyRegistry) Get(userID, credentialID string) (CredentialSlot, error)
func (r *PasskeyRegistry) Revoke(userID, credentialID string) (GroupDelta, error)
func (r *PasskeyRegistry) Touch(userID, credentialID string, signCount uint32) error
func (r *PasskeyRegistry) Count(userID string) int
func (r *PasskeyRegistry) Snapshot() (RegistryState, error)
func (r *PasskeyRegistry) Restore(s RegistryState) error
```

行为与边界共十二条：

① `BeginRegister` 要求 userID 与 deviceID 非空，分别返回 `ErrInvalidUser`、`ErrInvalidDevice`；挑战 ID 与挑战值非空，ExpiresAt 为注入时刻加 120 秒，状态 challenge_issued，同一用户同一设备连续申请应得到不同挑战。
② `FinishRegister` 对未知挑战返回 `ErrUnknownChallenge`，对超过 120 秒的挑战返回 `ErrChallengeExpired`，对已消费挑战返回 `ErrChallengeUsed`，credentialID 为空返回 `ErrInvalidCredential`，过期与已消费的挑战都不能再落槽位。
③ 凭据标识全局唯一：同一 credentialID 被任意用户注册过之后再提交，返回 `ErrCredentialReused`，且不写入任何槽位，也不改动已有槽位。
④ attestation 的备份标志必须自洽：BackupEligible 为 false 而 BackupState 为 true 时返回 `ErrBackupFlagMismatch`，槽位不落库；两个标志都为 true 或都为 false 的组合合法。
⑤ 注册成功后挑战由 attested 转 active，槽位记录用户、设备、凭据、同步组与计数器，CreatedAt 取注入时刻，`List` 只返回 active 槽位，备份标志原样记录以便审计。
⑥ 每用户非吊销槽位最多 8 个，第 9 个 `FinishRegister` 返回 `ErrSlotCapacity`；吊销一个后可以补注册到 8 个，容量只数非吊销槽位。
⑦ 同一挑战被两个并发 `FinishRegister` 使用时只能成功一次，另一个返回 `ErrChallengeUsed`。
⑧ `List` 按注册时刻升序返回该用户自己的 active 槽位，同一时刻按凭据标识升序，不同用户的槽位互不可见；`Count` 返回同一口径的数量。
⑨ `Revoke` 对未知凭据返回 `ErrUnknownCredential`，对已吊销凭据返回 `ErrCredentialRevoked`；成功后槽位置 revoked，GroupDelta 给出同步组、仍可用的凭据标识升序列表与吊销后 active 总数，ActiveCount 与 `Count` 口径一致。
⑩ 同一同步组内吊销一台设备只影响该槽位，其余设备保持可用，GroupDelta.Remaining 必须包含它们。
⑪ `Touch` 只接受严格递增的 signCount，回退或相等返回 `ErrSignCountRegression`；成功时更新计数器与 LastUsedAt，未知凭据返回 `ErrUnknownCredential`，只有严格变大才更新。
⑫ `Snapshot` 返回深拷贝，`Restore` 整体替换内存态；恢复后已吊销槽位仍为 revoked、已消费挑战仍不可复用、注册时刻与计数器不变，`Count` 与 `List` 口径保持一致。

硬约束：挑战消费与槽位写入必须在同一临界区完成，容量计数与吊销并发时不能超卖；credentialID 全局唯一、备份标志自洽、8 个槽位上限互相独立；所有时间只取注入时钟。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-05`，包名 `task`，源文件 `passkey_device_registry.go`，测试位于 `tests/` 目录。

```bash
go test ./...
```
