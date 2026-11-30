# batch54-go-safety-d-13

一台加固主机在卸载第三方内核模块后，运维已经把签发者证书加入撤销名单，加载工具却仍然提示签名可信；另一次，未签名模块在强制模式下报的却是证书链没有锚点，把排查方向完全带偏。这台主机最近还做过一次证书轮换，旧证书仍留在受信集合里。现场需要一段完整的签名裁决逻辑：证书链回溯、纪元失效与强制模式下的首错定位都要可复现。落点是模块路径 `gsb/batch54-go-safety-d-13`，实现文件 `module_signature_chain.go`，包名 `task`，主类型 `SignedModule`。

## 公开接口

- `func NewSignedModule() *SignedModule`
- `func (m *SignedModule) SetEnforce(on bool) error`
- `func (m *SignedModule) Enforce() bool`
- `func (m *SignedModule) TrustEpoch() uint64`
- `func (m *SignedModule) AddTrusted(cert []byte) error`
- `func (m *SignedModule) Revoke(fp Fingerprint) error`
- `func (m *SignedModule) Verify(img ModuleImage, kr Keyring) (SigVerdict, error)`
- `func (m *SignedModule) Explain(v SigVerdict) string`
- `func (m *SignedModule) Fingerprint(img ModuleImage) (Fingerprint, error)`
- `func (f Fingerprint) String() string`

## 行为要求

1. 证书编码固定 64 字节：前 32 字节是主体指纹，后 32 字节是签发者指纹；长度不符返回 `ErrInvalidCert`。
2. `AddTrusted` 把证书指纹加入受信集合；首次加入让纪元加一，重复加入同一证书返回 nil 但不改变纪元。
3. `Keyring` 的证书与 `AddTrusted` 加入的证书取并集参与判定，两者互不覆盖。
4. 签名值必须等于 `sha256(Payload)`，不等时无论强制与否一律拒绝并返回 `ErrBadSignature`。
5. 签名者为空视为未签名：非强制模式返回 `VerdictWarning` 且不报错；强制模式返回 `VerdictReject` 与 `ErrUnsigned`，并且未签名判定先于任何链检查，首错必须落在未签名这一点上。
6. 证书链从签名者开始回溯：当前证书指纹在受信集合中即锚定；否则用签发者指纹在 Chain 中找主体相同的证书继续；Chain 耗尽时若受信集合存在主体相同的证书也视为锚定；回溯次数超过链长度即判未锚定。
7. 未锚定在强制模式下返回 `VerdictReject` 与 `ErrChainUnanchored`；非强制模式只返回 `VerdictWarning`，不得给出 Allow。
8. 签名者指纹在撤销名单中时，无论强制与否一律拒绝并返回 `ErrRevoked`；撤销判定先于链判定。
9. `Revoke` 记录任意指纹并返回 nil；首次撤销让纪元加一，重复撤销同一指纹不再增加。
10. 裁决缓存必须与纪元绑定：纪元变化后之前的 Allow 结论立即失效并重新判定，不能复用缓存键里没有纪元的旧结果。
11. `Explain` 对 Allow 返回 `signature trusted`，对 Warning 返回 `signature accepted with warning`，对 Reject 返回 `signature rejected`，其他返回 `unknown verdict`。
12. `Fingerprint` 返回签名者证书的 sha256；未签名返回 `ErrUnsigned`。

## 硬约束

- 幂等与顺序：重复加入同一受信证书、重复撤销同一指纹都不改变纪元；未签名判定必须先于链回溯。
- 并发与原子性：`Verify`、`AddTrusted`、`Revoke`、`TrustEpoch` 可并发调用，受信集合与撤销名单的更新要么整体可见要么不可见，不能出现半更新。
- 快照恢复：纪元是唯一的失效标记，任何裁决缓存都要带上纪元，替换受信集合后旧结论全部作废。

## 验收

`go test ./...` 全部通过（共十五项）。不得修改或跳过测试，不得针对固定输入写死返回值，并发与纪元切换行为自行验证，只做本地实现，不引入第三方依赖。

## 运行方式

本包为 Go 1.23 模块，模块路径 `gsb/batch54-go-safety-d-13`，包名 `task`，实现文件 `module_signature_chain.go`。在包目录执行：

```bash
go test ./...
```
