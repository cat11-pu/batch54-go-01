# tfo_cookie_bucket

某 CDN 边缘集群启用 TCP Fast Open 后，监控出现两个对不上的现象：密钥轮换的那一刻，大量仍在有效期内的合法客户端被直接回退到常规握手，重连率翻了三倍；同一时间，某栋楼出口所在的 /24 前缀在十秒内把早数据配额打满，前缀里另一台刚上线的干净主机也一并被拒绝，而值班同事按单个 IP 统计时怎么都对不上账。故障单要求重做 cookie 分桶与早数据准入账本，代码放在 gsb/batch54-go-safety-c-04 的 tfo_cookie_bucket.go，类型名 FastOpenCookie，包名 task，只允许使用标准库。

关键公开接口：

NewBucket(cfg BucketConfig) *Bucket

(b *Bucket) IssueCookie(addr netip.Addr, now time.Time) (FastOpenCookie, error)

(b *Bucket) Validate(addr netip.Addr, cookie []byte, now time.Time) (CookieState, error)

(b *Bucket) AdmitData(prefix netip.Prefix, connID uint64, n int, replayable bool) (Verdict, error)

(b *Bucket) RotateKeys(now time.Time) error

(b *Bucket) MarkReplayable(connID uint64, replayable bool) error

(b *Bucket) Budget(prefix netip.Prefix) int

(b *Bucket) Advance(now time.Time) int

(b *Bucket) Stats() BucketStats

(b *Bucket) Snapshot() ([]byte, error) 与 (b *Bucket) Restore(data []byte) error

行为与边界：

① IssueCookie 对零值或非单播地址返回 ErrInvalidInput；合法调用返回长度等于 CookieLen 的值，IssuedAt 等于传入时刻，Generation 等于当前密钥代号，代号从 1 开始。

② Validate 对空值、长度不符或地址不匹配的 cookie 返回 CookieInvalid，且不返回错误；对合法 cookie 返回 CookieValid。

③ cookie 的有效代以签发时刻判定：旧代 cookie 在重叠窗口内继续有效，超过重叠窗口才返回 CookieExpired，不能一换密钥就全量失效。

④ RotateKeys 原子切换密钥并把代号加一，允许连续轮换；切换后新签发的 cookie 使用新代号，轮换前的签发记录不被改写。

⑤ AdmitData 在 n 小于等于零时返回 ErrInvalidInput；前缀预算不足时返回 ErrPrefixBudget 且一个字节都不投递。

⑥ 每连接早数据累计超过 MaxEarlyBytesPerConn 时返回 ErrConnLimit，已经投递的字节不回退。

⑦ 预算按客户端前缀聚合：同一 /24 内所有连接共用一份配额，单个 IP 超限不额外豁免；只有成功准入才扣减，Budget 返回当前窗口剩余字节。

⑧ Advance 跨过 PrefixWindow 时重置相关前缀的已用字节并返回重置的前缀数量，未到期的前缀原样保留。

⑨ 非幂等连接的重复 SYN 携带同一段早数据时不得二次投递，返回 ErrDuplicateEarlyData；标记为可重放的连接允许重复到达，重复投递只计一次成功。

⑩ MarkReplayable 记录连接的可重放属性并计入 Stats，同一连接重复标记以最后一次为准；Snapshot 与 Restore 保留已用预算、窗口起点、密钥代号与连接标记，损坏数据返回 ErrInvalidInput。

硬约束：校验路径必须无锁读取当前密钥，代际切换对外只呈现一次原子变化；每前缀与每连接的字节扣减都必须原子完成，并发准入不能把上限突破一分；已用预算、窗口与代号在快照恢复后必须与恢复前一致；每前缀每窗口字节数与每连接早数据上限都是硬约束。

错误码统一用导出的 Err 变量，调用方通过 errors.Is 判断，不得返回自造字符串错误。

验收：go test ./... 的 15 条测试必须全部通过，不得修改、跳过或按固定输入写死；并发与重启续接自行验证；只做本地实现。

## 运行

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-c-04`，包名 `task`，实现文件 `tfo_cookie_bucket.go`。
