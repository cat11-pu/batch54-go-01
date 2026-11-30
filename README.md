# batch54-go-safety-d-29

一次例行密钥轮换在周五晚高峰出了状况：运维把新公钥追加到三台跳板机的 authorized_keys 后，其中一台的登录从 200 多人骤降到 9 人，回滚才发现旧条目被整体删掉，重叠期根本没有生效；另一台机器上两条同源公钥本应各自带着不同的 from 限制与 command 限制，重写后却被合并成一条，限制作业范围的行选项被悄悄丢掉；还有一台机器上三个人共用一个注释“ops@team”，按注释清理时把另外两把无关公钥一起删了。事后核对指纹，值班同事手工算出的值与工具输出对不上，末尾多了一个等号。四处现象都出在 authorized_keys 的解析、指纹计算与重写环节。

需要补全模块 `gsb/batch54-go-safety-d-29` 中 `ssh_authorized_key_rotator.go` 的实现，类型 `KeyRotation`，包名 `task`。对外入口：

- `NewKeyRotation(maxEntries int) *KeyRotation`
- `ParseKeys(raw []byte) ([]AuthorizedKey, error)`
- `Rotate(cur []AuthorizedKey, next AuthorizedKey, overlap time.Duration) (Plan, error)`
- `Commit(p Plan) ([]AuthorizedKey, error)`
- `Retire(keys []AuthorizedKey, fp Fingerprint) ([]AuthorizedKey, error)`
- `Verify(raw []byte, fp Fingerprint) (bool, Fingerprint, error)`
- `Publish(w io.Writer, keys []AuthorizedKey) error`
- `Expire(p Plan, now time.Time) ([]AuthorizedKey, error)`
- `Fingerprint(blob []byte) Fingerprint`

行为要求：

1. 逐行解析文本，空行与 # 开头的注释跳过；每行由可选行选项、算法、base64 编码的 blob 与可选注释组成，字段不足或 blob 无法解码返回 ErrInvalidKey。
2. 行选项（from=、command=、no-pty 以及逗号组合）必须原样保留，不得重排、去引号或丢弃。
3. 同一把公钥配不同行选项时属于两条独立条目，重写后仍须是两条，不能按 blob 去重合并。
4. 指纹格式为 SHA256: 前缀加无填充 base64 的 SHA256(blob)；指纹字符串比较不区分大小写。
5. 条目上限默认 2048，构造时可覆盖；解析或轮换后超过上限返回 ErrTooManyKeys。
6. Rotate 生成重叠期计划：新旧公钥并存，Added 记录新指纹，ApplyAt 记录生成时刻；重叠期小于等于 0 返回 ErrInvalidOverlap。
7. Commit 返回计划中待落盘的条目副本，不修改传入的计划。
8. Retire 只删除指纹完全匹配的条目，共享注释的其他条目必须原样保留。
9. Verify 在原始文本中查找指纹，返回是否命中与命中的指纹；文本无法解析时返回 ErrInvalidKey。
10. Publish 按指纹字典序输出条目，保留注释与行选项；写入失败返回底层错误。
11. Expire 在重叠期结束前保留新旧条目，结束后只保留 Added 指向的新条目。
12. 同一 blob 的指纹必须恒定；Publish、Commit、Retire 不得修改入参切片；解析与校验可被多个进程并发调用而不共享可变状态。

硬约束：

- 幂等与顺序：Publish 对同一组条目重复执行输出完全一致；Retire 对同一指纹重复执行结果稳定；输出顺序只由指纹字典序决定。
- 容量与并发：条目上限在解析与轮换两条路径上都要生效；并发读取同一份文本不得出现数据竞争或结果漂移。

验收：`go test ./...` 的 15 条必须全部通过；不得修改、跳过测试，不得按固定输入写死结果；重叠期与并发场景请自行构造验证；只用标准库，只做本地实现。

## 运行方式

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-29`，包名 `task`，实现文件 `ssh_authorized_key_rotator.go`。
