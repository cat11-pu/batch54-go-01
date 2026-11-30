# arp_binding_watch

数据中心接入层上周连续收到告警：一台核心交换机的上联口不断出现 ARP 冲突，值班同学把上联口按普通接入口处理，结果整段上联被隔离，业务中断了七分钟；同一时间，带外管理网段的静态绑定被一条伪造的免费 ARP 覆盖，监控却没报警；冲突记录在进程重启后全部消失，老化回收时墓碑和有效条目被一起清掉。故障单要求重做 ARP 绑定监视，代码放在 gsb/batch54-go-safety-c-06 的 arp_binding_watch.go，类型名 ArpBinding，包名 task，只允许使用标准库。

关键公开接口：

NewWatch(cfg WatchConfig) *Watch

(w *Watch) Learn(ev ArpEvent, now time.Time) (Verdict, error)

(w *Watch) BindStatic(ip netip.Addr, mac net.HardwareAddr, iface string) error

(w *Watch) SetTrustedPort(iface string, trusted bool) error

(w *Watch) Quarantine(ip netip.Addr, until time.Time) error

(w *Watch) Unquarantine(ip netip.Addr) error

(w *Watch) Quarantined(ip netip.Addr) (time.Time, bool)

(w *Watch) Lookup(ip netip.Addr) (ArpBinding, bool)

(w *Watch) Sweep(now time.Time) int

(w *Watch) TrustedPorts() []string

(w *Watch) Stats() WatchStats

(w *Watch) Snapshot() ([]byte, error) 与 (w *Watch) Restore(data []byte) error

行为与边界：

① Learn 对 IP 无效、MAC 为空或接口名为空的探测事件直接拒绝，返回 ErrInvalidInput 与 VerdictIgnore。

② 首次学习的新地址记为动态绑定并返回 VerdictLearned，MAC、接口与更新时间都取事件里的值；同一地址再次以相同 MAC 报到只刷新更新时间，不新增条目。

③ 静态绑定不被动态冲突覆盖：同一 IP 出现不同 MAC 的免费 ARP 时返回 VerdictConflict，绑定仍然指向静态 MAC，冲突计数照常累计。

④ 受信端口只观察不隔离：来自受信端口的事件记为观察条目并返回 VerdictObserved，不进入隔离；受信端口上与静态绑定冲突的事件仍按冲突告警。

⑤ 动态冲突按冲突窗口累计，达到 ConflictThreshold 后把该地址隔离到 now 加 QuarantineDuration，返回 VerdictQuarantined；隔离期内的学习一律返回 VerdictQuarantined 且不改变已有绑定。

⑥ BindStatic 校验 IP、MAC 与接口后写入静态绑定，同一 IP 重复写入以最后一次为准；空接口返回 ErrInvalidInput。

⑦ SetTrustedPort 切换受信端口，TrustedPorts 按接口名升序返回；空接口名返回 ErrInvalidInput。

⑧ Quarantine、Unquarantine 与 Quarantined 维护隔离截止时间，重复隔离取较晚的截止时间，解除后不再返回隔离记录，截止时间早于当前时刻的隔离请求按已解除处理。

⑨ Sweep 回收超过 Aging 的未隔离动态条目并返回条数；曾经冲突的条目留下墓碑，墓碑保留两倍 Aging，容量超过 MaxTombstones 时淘汰最早冲突的一条。

⑩ Learn 走读多写少的快照替换路径，Stats 汇总静态、动态、观察、隔离与墓碑计数；Snapshot 与 Restore 保留静态绑定、隔离状态与动态条目，损坏数据返回 ErrInvalidInput。

硬约束：学习路径必须以整份快照替换的方式对外可见，读方不能看到只更新了一半的绑定表；隔离状态与静态绑定在快照恢复后必须与恢复前一致；Aging、TombstoneTTL、MaxTombstones 与 ConflictThreshold 都是硬约束，冲突窗口之外的旧冲突不参与累计，墓碑不得无限增长。

错误码统一用导出的 Err 变量，调用方通过 errors.Is 判断。

验收：go test ./... 的 15 条测试必须全部通过，不得修改、跳过或按固定输入写死；并发与重启续接自行验证；只做本地实现。

## 运行

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-c-06`，包名 `task`，实现文件 `arp_binding_watch.go`。
