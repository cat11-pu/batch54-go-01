# 代理链逐跳断言的连续验签与时钟裁剪

## 题面

周五下午，边缘代理集群的访问审计出了两处对不上的记录：同一笔请求，边缘节点记下的客户端地址是 203.0.113.7，链路末端的入口网关却记成另一台内网地址，两边都声称自己拿到了完整的三跳转发声明；另一笔只有两跳的请求，第三跳签名被临时替换过，审计侧仍然采信了伪造的那一跳，把上游客户端的真实地址盖掉。值班同学还发现，长连接被反复追加声明后链长无限增长，内存吃满；时钟偏差较大的老跳也被当成有效声明参与判定。相关逻辑集中在 gsb/batch54-go-safety-c-21 的 proxy_hop_assertion_chain.go，单跳声明类型 HopAssertion 与链 Chain 目前不可用，请按下面的契约补齐。

调用方按以下签名使用：NewChain(cfg ChainConfig) *Chain、SetClientAddr(addr netip.Addr) error、Append(a HopAssertion) error、Seal(hopID string, signer Signer) (HopAssertion, error)、Verify(lookup func(kid string) ([]byte, error), now time.Time) (TrustedChain, error)、ClientAddr() (netip.Addr, error)、TrustDepth() int、Reset() error、Hops() []HopAssertion、Snapshot() (ChainState, error)、Restore(state ChainState) error、Stats() ChainStats。

需要落地的行为：

① 签名字节串固定为跳标识、客户端地址文本、时间戳的 Unix 秒、前序摘要的小写十六进制，四段以换行连接；前一跳的摘要等于该跳签名字节串的 SHA256，首跳的前序摘要为空。

② Append 先校验跳标识非空、客户端地址合法，再做重复跳标识、单跳字节预算、前序摘要与链长检查，任一项不通过都返回对应错误且不改动已有链。

③ 单跳字节数按跳标识、签名与前序摘要三者长度之和计算，超过 MaxHopBytes 返回 ErrAssertionTooLarge；跳标识重复返回 ErrDuplicateHop；前序摘要与当前链头摘要不一致返回 ErrPrevMismatch。

④ 链长达到 MaxHops 后再追加必须返回 ErrChainTooLong，原有各跳与信任深度保持不变。
⑤ Seal 用 SetClientAddr 记录的地址、当前时刻与链头摘要生成并签名新跳；跳标识已存在返回 ErrDuplicateHop，未设置客户端地址返回 ErrBadAssertion。

⑥ Verify 从末跳向前逐跳验签，只有从末跳开始连续通过验签的片段才可信，遇到第一个断点后更早的跳全部丢弃。
⑦ 每跳时间戳与传入时刻的偏差超过 SkewWindow 视为该跳不可信，它及其更早的跳一起被裁掉，已经验签的更近跳仍然可信。
⑧ 末跳的密钥标识查不到时返回 ErrUnknownKey；整条链没有任何可信跳时返回 ErrNoTrustedHop，空链返回 ErrEmptyChain。

⑨ 可信片段里客户端地址取最早那一跳声明的地址，Hops 按从早到晚排列，Depth 等于片段长度；ClientAddr 与 TrustDepth 反映最近一次 Verify 的结果，尚未验证时分别返回 ErrNoTrustedHop 与 0。

⑩ Reset 清空链与最近一次结果；Snapshot 导出全部跳，Restore 校验每跳字段与前序摘要链接后整体替换，不合法返回 ErrBadState 且原链不变。

⑪ Stats 返回链长、累计追加、累计拒绝与最近可信深度；Hops 返回副本，外部改动不影响链内状态。

硬约束：链的构建按连接独占，Append 与 Seal 的检查与写入必须在同一临界区内完成，不能出现链头摘要与跳列表不一致；重复 Append、重复 Reset、重复 Restore 必须幂等；链长、单跳字节数都是硬上限。验收：go test ./... 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发与快照恢复自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-safety-c-21`
- 实现文件：`proxy_hop_assertion_chain.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`HopAssertion`
