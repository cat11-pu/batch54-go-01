# batch54-go-safety-c-12

## 题面

分支机构的两台 IPsec 网关在同一条安全联盟上反复重建：重放窗口跨过 32 位序号边界后，低序号被当成全新报文放行，审计里出现明显重复的加密包；硬生存期到点后设备继续接受报文，快照里的最后窗口却被清空，事后无法追溯；软生存期到达时又直接丢包，换联盟前业务中断。需要修复 gsb/batch54-go-safety-c-12 模块中的 ipsec_esn_replay_window.go，核心类型为 EsnWindow，包名 task，只允许使用标准库。

公开入口与签名如下：

```go
NewWindow(cfg WindowConfig) *EsnWindow
(w *EsnWindow) Check(seq uint32, now time.Time) (uint64, error)
(w *EsnWindow) Advance(seq64 uint64) error
(w *EsnWindow) Snapshot() (WindowState, error)
(w *EsnWindow) Restore(state WindowState) error
(w *EsnWindow) Lifetime() (LifetimeState, error)
(w *EsnWindow) AddBytes(n int) error
(w *EsnWindow) Reset(saID string) error
(w *EsnWindow) SetWindowSize(size int) error
(w *EsnWindow) Highest() uint64
(w *EsnWindow) ReplayCount() uint64
```

行为清单：

① Check 接收 32 位线上序号，按当前窗口上沿重建为 64 位；首个报文接受并更新 Highest，返回重建后的序号。

② 窗口内已经出现过的序号返回 ErrReplay 并累加重放计数；低于窗口下沿的旧序号同样返回 ErrReplay，不得误判为未来报文。

③ 大于窗口上沿的序号推进 Highest 并滑动位图，窗口内尚未见过的序号接受，返回重建值。

④ 上沿回绕时，低序号按加 2 的 32 次方重建为下一纪元；重建后仍落后窗口下沿的序号判为重放。

⑤ Advance 直接推进 64 位序号；不大于 Highest 的序号返回 ErrStaleSequence，传入零返回 ErrInvalidSeq。

⑥ 窗口尺寸小于 4 返回 ErrInvalidWindowSize；SetWindowSize 成功后按新尺寸维护位图。

⑦ AddBytes 累加已处理字节数，负数返回 ErrInvalidBytes；累计值参与软硬生存期判定。

⑧ 软生存期或软字节阈值到达时只把 NeedRekey 置为 true，Check 仍然接受报文，不得提前拒绝。

⑨ 硬生存期或硬字节阈值耗尽后 Check 返回 ErrSaLifetimeExpired，但 Snapshot 必须保留最后窗口、最高序号与字节数供审计。

⑩ Snapshot 返回 SAID、窗口尺寸、最高序号、位图与字节数；Restore 恢复后重复包仍被拒绝，最高序号大于零但位图为空视为不自洽并返回 ErrInvalidState。

⑪ Reset 以新的 SAID 重建空窗口，Check 从 1 重新接受，Highest 归零后重新计数；NewWindow 的初始 SAID 为 default。

⑫ 检查与推进在同一临界区内完成，不得出现先查后用的竞态；重放计数在拒绝时原子递增，快照读取不得看到半更新位图。

硬约束：

并发方面，Check 与 Advance 必须串行化同一窗口的状态变更，多个协程同时提交相同序号时只能有一个成功；位图与最高序号要么一起旧、要么一起新。恢复方面，进程重启后通过 Restore 继续按原窗口拒绝重复包，硬期限耗尽后的审计窗口不能被清空；软期限只标记换钥需求，换钥完成前仍按原策略放行。容量方面，窗口尺寸变更不得丢失已确认序号，位图长度必须与尺寸一致。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发检查、快照恢复与两档生存期自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
cd batch54-go-safety-c-12
go test ./... -count=1
```

模块路径为 `gsb/batch54-go-safety-c-12`，包名为 `task`，本文件为 `ipsec_esn_replay_window.go`。
