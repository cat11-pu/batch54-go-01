# batch54-go-safety-c-08

## 题面

运维值班在边界路由器上抓到一类反复出现的怪现象：某台主机短时间内收到成百上千条“目标不可达”，而发往同一目的地的正常差错报文却几乎全被压住；随后链路 MTU 被临时调低，缓存里的旧值迟迟不更新，导致大包持续被丢弃。现场排除了硬件故障，问题集中在 ICMP 差错的生成门禁、差错拦截与路径 MTU 缓存上。需要修复 gsb/batch54-go-safety-c-08 模块中的 icmp_error_suppressor.go，核心类型为 IcmpErrorBudget，包名 task，只允许使用标准库。

公开入口与签名如下：

```go
NewSuppressor(cfg SuppressorConfig) *IcmpErrorBudget
(b *IcmpErrorBudget) ShouldSend(trigger Trigger, now time.Time) (Verdict, error)
(b *IcmpErrorBudget) RecordSent(dst netip.Addr, typ uint8, now time.Time) error
(b *IcmpErrorBudget) SetPmtu(path PathKey, mtu int, now time.Time) error
(b *IcmpErrorBudget) LookupPmtu(path PathKey, now time.Time) (int, bool)
(b *IcmpErrorBudget) SetInterfaceCap(iface string, perSec int) error
(b *IcmpErrorBudget) SetPerDestRate(dst netip.Addr, perSec int) error
(b *IcmpErrorBudget) Sweep(now time.Time) int
(b *IcmpErrorBudget) Reset(dst netip.Addr) error
(b *IcmpErrorBudget) ExportPmtu() map[PathKey]int
(b *IcmpErrorBudget) PmtuCount() int
(b *IcmpErrorBudget) Stats() SuppressorStats
```

故障清单与边界：

① 非 ICMP 的单播触发、且目的地与拟回送差错类型的预算充足时，ShouldSend 返回 Allow 且 Reason 为空；接口没有设置上限时，不因接口计数拒绝。

② 触发报文目的地址为组播时一律拒绝，Reason 为 multicast_destination，且不占用目的地预算。

③ 触发报文自身属于 ICMP 差错时不得再回送差错，返回 Reason 为 icmp_error_response，防止差错风暴。

④ 目的地预算按“目的地址加拟回送差错类型”分别计数，窗口按秒对齐；同一秒内超过阈值返回 Reason 为 destination_rate，进入下一秒自动恢复。

⑤ ShouldSend 判定允许时立即占用一个目的地名额和一个接口名额；RecordSent 用于补记已经发出的差错，占用同一份预算，重复补记不得产生负数或越界。

⑥ SetInterfaceCap 只接受正数；接口聚合名额耗尽时返回 Reason 为 interface_cap，该上限只约束本接口，其他接口继续按各自额度放行。

⑦ SetInterfaceCap 传入零或负数返回 ErrInvalidCap，SetPerDestRate 传入非正数返回 ErrInvalidRate，SetPmtu 低于 576 返回 ErrPmtuTooSmall，任何参数错误都不得留下半更新的缓存或计数状态。

⑧ PMTU 首次写入立即生效；同一路径 MTU 变小时立即覆盖，变大时必须等到上次更新时间加两倍老化时间之后才接受，否则保持旧值。

⑨ PMTU 条目数超过配置上限时淘汰最久未使用的路径；LookupPmtu 对不存在的路径返回 false 与零值；ExportPmtu 返回独立副本，外部修改不影响缓存。

⑩ 计数条目数超过上限时淘汰最久未使用的项；Sweep 删除已经过期的计数项并返回删除数量，调用后 Stats 的 CounterEntries 必须同步下降。

⑪ Stats 返回允许数、拒绝数、PMTU 条目数与计数条目数的当前快照；读取快照不得阻塞判定路径，也不得出现半更新计数。

硬约束：

并发方面，ShouldSend 与 RecordSent 会被多个协程同时调用，同一目的地和同一接口的计数必须原子扣减，不能先查后扣；PMTU 缓存更新采用写时复制替换，读路径不得持有全局互斥锁。容量方面，PMTU 条目与计数条目都有硬上限，任何流量形态下都不得突破；Sweep 与 Stats 必须可重复调用，连续调用结果一致。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发扣减、缓存淘汰与重复调用自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
cd batch54-go-safety-c-08
go test ./... -count=1
```

模块路径为 `gsb/batch54-go-safety-c-08`，包名为 `task`，本文件为 `icmp_error_suppressor.go`。
