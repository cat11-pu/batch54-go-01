# DNS 否定缓存的作用域与 SOA 有效期

## 题面

周一上午，权威解析侧的告警突然密集起来：某 CDN 域名被上游返回 NXDOMAIN 之后，A 记录查询确实快速失败了，但同一名字的 AAAA 查询仍然每次打到上游，解析时延在高峰期翻了三倍；更糟的是一个只缺失 AAAA 的名字被按整体否定缓存，几分钟内该名字下本来正常的 A 记录全部解析失败，用户侧表现为整站不可达。运维临时清空缓存后现象缓解，根因是本地否定缓存的作用域与有效期都算错了。同事还发现被否定的名字重新出现时，正记录与否定条目互相覆盖，谁后写入谁生效，缓存投毒检测形同虚设。相关逻辑在 gsb/batch54-go-safety-c-19 的 dns_negative_cache.go，否定条目类型 NegativeEntry 与缓存 Cache 目前不可用，请按下面的契约补齐。

调用方按以下签名使用：NewCache(cfg CacheConfig) *Cache、PutNxdomain(name string, soa SoaTtl, now time.Time) error、PutNodata(name string, qtype uint16, soa SoaTtl, now time.Time) error、PutPositive(name string, qtype uint16, now time.Time) error、Lookup(name string, qtype uint16, now time.Time) (NegativeEntry, bool)、Remaining(e NegativeEntry, now time.Time) time.Duration、Invalidate(name string) int、SetMaxTtl(d time.Duration) error、HasPositive(name string, qtype uint16) bool、Names() []string、Snapshot() (CacheState, error)、Restore(state CacheState) error、Stats() CacheStats。

需要落地的行为：

① 名字统一小写并去掉末尾点再存储，空名字返回 ErrBadName；查询类型为 0 返回 ErrBadQtype；被拒绝的写入不得改变任何计数。

② SOA 的 TTL 或 MINIMUM 非正时返回 ErrBadSoa，同样不得写入半条记录。

③ PutNxdomain 写入名字级否定条目，记录名字、Kind 为 nxdomain 与到期时刻；同一名字重复写入时按最新一次覆盖，不叠加。

④ PutNodata 写入类型级否定条目，记录查询类型与到期时刻；同名不同查询类型的条目各存一份，互不覆盖。

⑤ Lookup 命中未过期条目时返回该条目与 true；名字不匹配或条目已过期时返回零值与 false，到达到期时刻即视为过期，过期条目不得被当作命中。

⑥ Remaining 返回条目相对当前时刻的剩余有效期，已过期时返回 0，不得出现负值。

⑦ 有效期取 SOA 的 TTL 与 MINIMUM 中的较小值，再受 SetMaxTtl 设置的全局上限封顶；EDNS OPT 记录上的 TTL 字段不参与计算。SetMaxTtl 只接受正值，非正返回 ErrBadMaxTtl。

⑧ NXDOMAIN 条目对该名字下的所有查询类型都命中，不只是写入时恰好被问到的那一个类型。

⑨ NODATA 条目只否定写入时记录的那一个查询类型，同名其它类型的查询应当继续放过。

⑩ 正记录与否定条目同名并存、互不覆盖：PutPositive 登记正记录，HasPositive 判断其是否存在，否定写入不清除正记录，正记录写入也不清除否定条目。

⑪ 容量按名字节点计数，达到 MaxNames 后再写入新名字时淘汰最久未被命中或写入的名字节点并使 Evictions 递增；已有名字的更新不触发淘汰。Invalidate 删除该名字下全部否定条目并返回删除条数，未知名字返回 0；Purge 删除所有已过期条目并返回条数。

⑫ Snapshot 导出否定条目与正记录，Restore 整体替换并要求条目合法、名字非空、有效期为正且不超容量，任何不合法返回 ErrBadState 且原缓存保持不变。

硬约束：条目集合按名字树整体替换，读路径不持锁也不得看到写了一半的名字节点，写入与淘汰在同一临界区内完成；重复写入、重复 Invalidate、重复 Restore 必须幂等；名字节点数与全局有效期上限都是硬约束。验收：go test ./... 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发与快照恢复自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-safety-c-19`
- 实现文件：`dns_negative_cache.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`NegativeEntry`
