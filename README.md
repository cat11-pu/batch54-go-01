# batch54-go-safety-a-03

某开放 API 网关在接入持有证明后出现两类告警：调用方把请求地址写成带 443 端口并附查询串的形式，网关却按不匹配拒绝，正常流量被拦；值班同学先按地址全等临时放开，结果又放过了真正换了路径的伪造请求；另一边，同一条持有证明被脚本在几秒内重复提交多次，网关全部放行，等于没有防重放。安全评审还指出，网关重启后重放记录整批消失。现在要在 `gsb/batch54-go-safety-a-03` 的 `dpop_proof_replay_guard.go`（包名 `task`）里完成 `Proof` 解析与 `DPoPGuard` 校验。

关键签名必须逐字一致：

```go
func NewDPoPGuard(clock func() time.Time) *DPoPGuard
func ParseProof(raw string) (Proof, error)
func CanonicalHTU(raw string) (string, error)
func JKTFromJWK(jwk string) (string, error)
func (g *DPoPGuard) Verify(proof string, req HTTPRequest, token AccessToken) (ProofClaims, error)
func (g *DPoPGuard) Consume(jkt, jti string) error
func (g *DPoPGuard) IssueNonce(jkt string) (string, error)
func (g *DPoPGuard) CheckNonce(jkt, nonce string) error
func (g *DPoPGuard) Sweep(now time.Time) int
func (g *DPoPGuard) RecordCount(jkt string) int
func (g *DPoPGuard) Snapshot() (ReplayState, error)
func (g *DPoPGuard) Restore(s ReplayState) error
```

行为与边界共十二条：

① 持有证明是 header.payload.signature 三段紧凑序列化，段数不对、空段、base64url 解码失败或 JSON 不合法一律返回 `ErrMalformedProof`。
② header 的 alg 只接受 ES256 与 RS256，其余返回 `ErrUnsupportedAlg`；typ 必须为 dpop+jwt，否则返回 `ErrInvalidTyp`；两者都只从 header 读取。
③ header 的 jwk 原始 JSON 文本取 SHA-256 小写十六进制得到指纹，payload 的 jti、htm、htu、iat、nonce 解析到 ProofClaims，iat 按 Unix 秒解析，缺失的必填声明一律视为格式错误。
④ 指纹必须等于访问令牌的 cnf.jkt，否则返回 `ErrFingerprintMismatch`；访问令牌为空或指纹为空同样拒绝，不做后续比对。
⑤ htm 与请求方法按不区分大小写比较，两端都做去空白与大写归一，不一致返回 `ErrMethodMismatch`。
⑥ htu 先做归一：scheme 与 host 转小写、去掉默认端口（http 的 80 与 https 的 443）、丢弃 query 与 fragment，再与请求 URL 的归一结果比较，不一致返回 `ErrTargetMismatch`；路径保持原样，只处理这四类成分。
⑦ 请求 URL 写成默认端口并带查询串、而 proof 中省略端口与查询串时，两者应判为同一目标并放行。
⑧ iat 早于当前时刻 300 秒以上或晚于当前时刻 60 秒以上返回 `ErrProofExpired`；校验顺序为解析、算法、类型、新鲜度、指纹、方法、目标、jti 去重。
⑨ jti 以 (jkt, jti) 为键在 300 秒窗口内原子去重，重复提交返回 `ErrProofReplay`；同一 jti 换一个 jkt 视为不同记录，窗口以第一次记录的时刻为起点，过期后同一对可以再次使用。
⑩ 单个 jkt 在窗口内最多保留 1024 条记录，第 1025 条返回 `ErrReplayCapacity`；只有超过 300 秒的记录才能被 `Sweep` 回收，回收数作为返回值；容量按 jkt 独立计算，`RecordCount` 返回某个 jkt 当前窗口内的记录数。
⑪ 重放记录必须随快照持久化，恢复后旧 (jkt, jti) 仍判重；恢复完成后新提交的新 jti 正常放行。
⑫ `IssueNonce` 为某 jkt 生成非空挑战串并记住最近一次，`CheckNonce` 命中返回 nil、未命中返回 `ErrNonceInvalid`；挑战串只保留最近一次，重新签发会覆盖旧的。

硬约束：jti 去重与快照恢复必须一致，并发提交同一条证明只能有一次成功；单 jkt 1024 条是硬上限；所有时间只取注入时钟，不读墙钟。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-03`，包名 `task`，源文件 `dpop_proof_replay_guard.go`，测试位于 `tests/` 目录。

```bash
go test ./...
```
