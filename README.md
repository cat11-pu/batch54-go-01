# dhcp_lease_pool

办公园区更换 DHCP 服务后，接入交换机日志里出现三类工单：会议室网段租约到期后新终端拿不到地址，值班同学手动把预留地址发给终端，第二天监控告警说固定打印机地址冲突；同一台笔记本反复刷新地址，池子的已用计数一路翻倍，最后整池报耗尽；还有一台终端自己发 DECLINE 后，地址很快又被分给了别人，导致同网段 IP 冲突。故障单要求重做 DHCPv4 地址池的分配状态机，代码放在 gsb/batch54-go-safety-c-07 的 dhcp_lease_pool.go，类型名 LeaseOffer，包名 task，只允许使用标准库。

关键公开接口：

NewPool(cfg PoolConfig) *Pool

(p *Pool) Discover(mac string, opts RequestOptions, now time.Time) (LeaseOffer, error)

(p *Pool) Request(mac string, offered netip.Addr, now time.Time) (Lease, error)

(p *Pool) Renew(ip netip.Addr, mac string, now time.Time) (Lease, error)

(p *Pool) Release(ip netip.Addr) error

(p *Pool) Decline(ip netip.Addr, until time.Time) error

(p *Pool) Sweep(now time.Time) int

(p *Pool) Available() int

(p *Pool) OfferOf(mac string) (netip.Addr, bool)

(p *Pool) DeclineUntil(ip netip.Addr) (time.Time, bool)

(p *Pool) Stats() PoolStats

(p *Pool) Snapshot() ([]byte, error) 与 (p *Pool) Restore(data []byte) error

行为与边界：

① Discover 对空 MAC 或无效子网返回 ErrInvalidInput；成功返回子网内的可用地址，网络地址与广播地址永不分配，ExpiresAt 等于 now 加 OfferTTL。

② RequestOptions.Requested 指向空闲且未被预留或排除的地址时优先满足，该地址已被占用或被隔离时退回池内顺序分配。

③ Request 只接受本 MAC 仍在有效期内的 offer：地址不是本 MAC 的 offer 返回 ErrOfferMismatch，offer 过期返回 ErrOfferExpired。

④ Request 成功返回状态为 LeaseBound 的租约，ExpiresAt 等于请求时刻加 LeaseTTL，同一地址的发现与确认必须串行化。

⑤ Renew 只允许原 MAC 续租，续租把到期时间推到续租时刻加 LeaseTTL，MAC 不符或租约不存在返回 ErrUnknownLease，失败时不得改动原到期时间。

⑥ Release 释放已绑定地址让名额重新可用，释放后该地址的 offer 记录一并清除，对未绑定或未知地址返回 ErrUnknownLease。

⑦ Decline 把地址记入隔离集合并记录截止时间，隔离期内对同一地址的 Request 返回 ErrDeclined，DeclineUntil 返回该截止时间。

⑧ 预留地址与排除地址永远不可分配；池子耗尽时返回 ErrPoolExhausted，不得回退发放预留地址，隔离条目数超过 MaxDeclined 时拒绝新的隔离。

⑨ 同一 MAC 在 offer 有效期内重复 Discover 复用同一个地址，只刷新 offer 时间，已用计数不增加。

⑩ Sweep 回收过期 offer 与到期租约并返回条数；DECLINE 隔离期内的地址不参与回收，只有隔离到期后才重新进入可分配集合。

⑪ 同一地址的并发 Discover 与 Request 按地址分片串行，未完成 offer 有 TTL 且可快照恢复；Snapshot 与 Restore 保留绑定、offer 与隔离集合，损坏数据返回 ErrInvalidInput。

硬约束：同一地址的发现、确认与续租必须串行，不能出现两台终端拿到同一地址；快照恢复后的绑定、offer 与隔离截止时间必须与恢复前一致；池容量、MaxDeclined 与各 TTL 都是硬约束，隔离集合不得无限增长。

错误码统一用导出的 Err 变量，调用方通过 errors.Is 判断。

验收：go test ./... 的 15 条测试必须全部通过，不得修改、跳过或按固定输入写死；并发与重启续接自行验证；只做本地实现。

## 运行

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-c-07`，包名 `task`，实现文件 `dhcp_lease_pool.go`。
