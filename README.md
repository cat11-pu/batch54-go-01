# batch54-go-safety-a-11

线上鉴权网关更换 JWT 签名密钥时出了一次事故：运维把第二代密钥发布上线后，第三代又在同一分钟内被推上去，网关偶尔拿第二代私钥去验第一代签出的令牌，大量请求被判定签名不符；更糟的是一次回滚把已经下线的第一代密钥重新写回配置，旧令牌重新可用，审计里查不到任何记录。安全组要求把密钥环的代际发布、验证窗口和退役水位收拢到一个可测试的实现里，先在有故障单编号的演练环境里跑通，再谈灰度。

实现位置是模块 gsb/batch54-go-safety-a-11 下的 jwt_keyring_rollout.go，包名 task，核心类型 KeyRingRollout，另有一个描述单代密钥的 KeyRingEpoch。对外接口保持如下形式：

```
func NewKeyRingRollout(clock func() time.Time) *KeyRingRollout
func (r *KeyRingRollout) Stage(gen int, pub []byte) (KeyRingEpoch, error)
func (r *KeyRingRollout) Publish(gen int) error
func (r *KeyRingRollout) Sign(claims []byte) (string, string, error)
func (r *KeyRingRollout) Verify(token string) (Claims, error)
func (r *KeyRingRollout) Retire(gen int, watermark time.Time) error
func (r *KeyRingRollout) JWKS() []JWK
func (r *KeyRingRollout) Snapshot() (RingState, error)
func (r *KeyRingRollout) Restore(state RingState) error
func (r *KeyRingRollout) CurrentGeneration() int
func (r *KeyRingRollout) Status(gen int) (string, error)
```

需要落地的行为：

① Stage 只接受正整数代际号，成功后该代际处于 staged 状态，返回记录里的 Generation 与 Kid 必须已经填好，Kid 形如 k1-1a2b3c4d，即字母 k、代际号、短横线、公钥 SHA-256 前四字节的十六进制。

② Publish 只推进已经登记的 staged 代际，未登记的代际返回 ErrEpochNotFound；代际号必须严格单调，重复发布同一代或发布更小的代际号一律拒绝，返回 ErrGenerationRollback，且现有发布状态不受影响。

③ 通过发布检查的代际进入 JWKS，条目包含 Kty、Use、Kid、Alg、N 五个字段，Use 固定为 sig，Kty 固定为 OKP，Alg 固定为 Ed25519，N 填公钥的 base64url 编码。

④ 同一时刻仍能验证令牌的已发布代际最多三代；第四代发布会返回 ErrKeyRingCapacity，JWKS 的长度停留在三。

⑤ Sign 选取代际号最高的可签密钥，首次签名把该代从 published 推进到 signing，返回三段式令牌与 Kid；同一代连续签名必须返回同一个 Kid，没有可签密钥时返回 ErrNoSigningKey。

⑥ 新一代发布后，旧代的 signing 自动落到 verifying_only，只验不签；Status 按 staged、published、signing、verifying_only、retired 返回当前状态，未知代际返回 ErrEpochNotFound。

⑦ 令牌形如 Kid.载荷.签名，载荷是调用方传入的声明字节；签名覆盖 Kid 与载荷，令牌寿命固定为 TokenTTL，即三百秒，IssuedAt 取签名时的时钟。

⑧ Verify 先解析 Kid 并查表，再做签名校验：分段或 Kid 形状不合法返回 ErrInvalidToken；Kid 未登记或所属代际已退役返回 ErrUnknownKey；签名对不上返回 ErrInvalidSignature；时钟到达或越过过期时间返回 ErrTokenExpired。

⑨ Retire 要求同时满足两个条件：调用方给出的 watermark 不早于该代最后一次签发时间，并且当前时钟已越过最后签发时间加 TokenTTL 再加 RetireGracePeriod；任一条件不满足返回 ErrRetireTooEarly。

⑩ 退役后该代从 JWKS 消失，Verify 它签过的旧令牌返回 ErrUnknownKey，JWKS 只保留仍在有效期窗口内的代际。

⑪ Snapshot 需完整带上代际列表、各代状态、公钥、最后签发时间与当前代际号；Restore 先整体校验再一次性替换，校验失败时现有密钥环不得被改动。

⑫ 已 retired 的代际不得被更早的快照复活，尝试这样恢复必须返回 ErrRetiredEpochRevive，而恢复一份状态一致或更晚的快照应当成功。

硬性约束：代际发布必须严格单调且并发发布同一代只能生效一次；JWKS 容量上限三代；快照恢复要原子，失败不改现状。不要修改公开签名，不要按固定输入把结果写死，并发与恢复路径自行验证。

验收方式为在任务包根目录执行 go test ./...，全部用例通过；只允许使用标准库的本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-11`，包名 `task`，实现文件 `jwt_keyring_rollout.go`。

在任务包根目录执行：

```
go test ./...
```
