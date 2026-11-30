# RPKI 源验证的 VRP 覆盖查找与版本化失效

## 题面

周三凌晨，骨干网值班组接到多家区域运营商的同一类报障：去往内容源的部分网段被边界路由器整段丢弃，而同一批前缀在另一台设备上却放行；运营商侧确认这些通告的源 AS 并没有伪造，问题出在本地源验证组件。进一步排查发现，值班同学手动换掉一条过期记录后，另外几个本来正常的前缀也跟着变成不可达，旧版本的结果迟迟不失效；还有一处 AS0 声明在覆盖范围内被当成普通不匹配处理，本该拦下的通告被放了出去。相关逻辑集中在 gsb/batch54-go-safety-c-18 的 rpki_origin_validator.go，VRP 条目类型 VrpEntry 与校验器 Validator 目前都不可用，需要按下面的契约补齐。

调用方按以下签名使用：NewValidator(cfg ValidatorConfig) *Validator、LoadVRPs(anchor string, vrps []VrpEntry, version uint64) error、Validate(prefix netip.Prefix, originAS uint32) (Verdict, error)、LookupCovering(prefix netip.Prefix) []VrpEntry、Refresh(anchor string, version uint64) error、MarkStale(anchor string) error、RemoveAnchor(anchor string) (int, error)、Anchors() []string、Version() uint64、Snapshot() (VrpState, error)、Restore(state VrpState) error、Stats() ValidatorStats。

需要落地的行为：

① 装载时逐条校验：前缀必须是已归一的合法前缀，带主机位或零值一律返回 ErrBadPrefix；maxLength 小于前缀长度或超过地址位宽返回 ErrBadVRP；锚点名为空返回 ErrBadAnchor，版本为 0 返回 ErrBadVersion。

② 单锚条目数超过 MaxPerAnchor 返回 ErrPerAnchorFull，全局条目数超过 MaxPrefixes 返回 ErrPrefixLimit，两种拒绝都不能留下半装载状态，条目数与锚数保持不变。

③ 同一锚重复装载按版本整体覆盖旧集合，版本回退返回 ErrVersionRegressed；不同锚的装载互不影响。

④ 校验先找覆盖该通告的全部条目：没有覆盖返回 notfound 且 Matched 为空；有覆盖但源 AS 与 maxLength 都不满足返回 invalid，Matched 里保留覆盖条目供排查。

⑤ 通告前缀长度不超过覆盖条目的 maxLength 且源 AS 一致时判 valid，正好等于 maxLength 也算覆盖到位。

⑥ 只要存在覆盖条目，即便通告比 maxLength 更细也必须判 invalid，不能回落成 notfound。

⑦ 多个覆盖条目按源 AS 与 maxLength 的并集判定，任一允许的条目匹配即放行；AS0 声明在其覆盖范围内一律判 invalid。

⑧ LookupCovering 只返回真正覆盖查询前缀的条目，按前缀长度从长到短、maxLength 从大到小、源 AS 升序排列；查询前缀不可用时返回空。

⑨ RemoveAnchor 删除该锚全部条目并返回条数，锚不存在返回 ErrUnknownAnchor，删除后相关通告回落 notfound。

⑩ Refresh 只接受已登记的锚且版本必须前进；MarkStale 只打标记，不丢条目、不改判定结果。

⑪ 验证结果缓存按版本失效：版本未变时重复查询命中缓存，Stats 的 Hits 递增而 Misses 不变；版本变化后同一查询重新计算；锚刷新失败进入 stale 后旧集合仍参与判定，结果带 stale 标记。

⑫ Snapshot 按锚名排序导出当前集合，Restore 整体替换并要求版本非零、锚名唯一、条目合法且不超上限，任何不合法返回 ErrBadSnapshot 且原集合保持不变。

硬约束：装载替换与查询必须能并发进行，查询路径不得看到半个新集合，也不得因替换而长期阻塞；同一锚的重复装载与重复 Refresh 必须幂等，版本相同的装载不改变判定结果；全局条目数、单锚条目数都是硬上限，不能靠更换锚名绕开。验收：go test ./... 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发与快照恢复自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-safety-c-18`
- 实现文件：`rpki_origin_validator.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`VrpEntry`
