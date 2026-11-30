# batch54-go-safety-d-30

一台巡检机在批量拨测内网主机时收到大量主机密钥告警：同一台机器用 example.com 能连上，用 [example.com]:22 就被判为未知主机；换到 2222 端口又直接连上了 22 端口的密钥，而按策略它应当被单独校验。更危险的一次是某台主机的密钥已被安全组撤销并写进撤销行，校验服务却因为先命中前面的普通条目而照常放行；还有一台机器启用了算法白名单，管理员只允许 ssh-ed25519，可审计发现 ssh-rsa 的旧密钥仍然通过了校验。三件事都发生在 known_hosts 的解析、主机归一与放行判定上。

需要补全模块 `gsb/batch54-go-safety-d-30` 中 `hostkey_pin_verifier.go` 的实现，类型 `HostKeyPin`，包名 `task`。对外入口：

- `NewHostKeyPin() *HostKeyPin`
- `ParseKnownHosts(raw []byte) (*KnownHosts, error)`
- `Verify(host string, port uint16, alg string, blob []byte) (PinVerdict, error)`
- `NormalizeHost(host string, port uint16) (string, error)`
- `HashHost(host string) (string, error)`
- `Pin(host string, fp Fingerprint) error`
- `Revoked(fp Fingerprint) bool`
- `AllowAlgorithms(algs []string) error`
- `Entries(host string) []KnownEntry`

行为要求：

1. 逐行解析 known_hosts，空行与 # 开头的注释跳过；每行由可选标记、逗号分隔的主机列表、算法与 base64 blob 组成，字段不足或 blob 无法解码返回 ErrInvalidLine。
2. 行标记只认 @revoked 与 @cert-authority，其余 @ 开头的标记返回 ErrUnknownMarker。
3. 主机归一规则：example.com 与 [example.com]:22 是同一主机；[example.com]:2222 解析为 2222 端口，与两者都不同；IPv6 字面量保留方括号。
4. |1|salt|hash 形式的哈希主机名用 HMAC-SHA1(salt, 归一后的主机) 比较，不还原明文。
5. HashHost 生成带随机 salt 的哈希形式，返回 |1|salt|hash 三段结构。
6. Verify 在归一后的主机上匹配算法与 blob，返回结论与指纹；主机既无条目也无钉扎记录时返回 ErrUnknownHost。
7. @revoked 命中的指纹优先于一切放行：同一指纹既出现在普通行又出现在撤销行时返回 ErrRevokedHostKey。
8. @cert-authority 条目只用于建立 CA 信任，不参与普通主机密钥的指纹比对，也不作为放行依据。
9. Pin 为指定主机登记钉扎指纹，登记后该主机的校验以钉扎集合为准；指纹缺少 SHA256: 前缀或内容为空返回 ErrInvalidFingerprint。
10. AllowAlgorithms 设定算法白名单，空列表或空名字返回 ErrInvalidAlgorithm；白名单检查先于指纹比对，算法不在白名单时即使指纹匹配也返回 ErrAlgorithmNotPinned。
11. Entries 返回归一后该主机的全部条目，包含不同算法与不同标记，顺序与文件一致。
12. 重复解析以最新一次结果替换旧条目；钉扎、撤销与白名单状态在进程生命周期内保持不变，并发校验不得出现结论漂移。

硬约束：

- 并发与原子性：Verify、Entries、Revoked 会被多个拨测协程并发调用，读到的条目与钉扎集合必须是某一完整版本，不得出现半更新状态。
- 幂等与顺序：同一份文本重复解析得到相同条目；放行判定只由归一后的主机、算法、指纹与状态决定，与查询顺序无关。

验收：`go test ./...` 的 15 条必须全部通过；不得修改、跳过测试，不得按固定输入写死结果；端口归一与撤销优先级请自行构造场景验证；只用标准库，只做本地实现。

## 运行方式

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-30`，包名 `task`，实现文件 `hostkey_pin_verifier.go`。
