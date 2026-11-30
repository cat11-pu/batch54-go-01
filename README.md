# h3_migration_ledger

边缘接入节点上周把 QUIC 版本打开后，一条到上海的连接在客户端从 Wi-Fi 切到蜂窝网络时被入口设备判定为路径攻击：迁移前的在途请求被重新执行，上游计费出现重复扣款，而新路径尚未完成校验就一次性写出了超过对端接收量三倍的响应，整段流量被丢弃。故障持续了四十分钟，重试窗口内的三次迁移全部命中，值班同学只能临时关闭迁移功能止血。故障单要求重做迁移期的在途请求账本，代码落在 gsb/batch54-go-safety-c-03 的 h3_migration_ledger.go，类型名 MigrationLedger，包名 task，只允许使用标准库。

关键公开接口：

NewLedger(cfg LedgerConfig) *Ledger

(l *Ledger) BeginRequest(path PathID, streamID uint64, reqID string) (Handle, error)

(l *Ledger) BindPath(h Handle, newPath PathID, validated bool, now time.Time) error

(l *Ledger) NoteResponse(h Handle, n int) error

(l *Ledger) Complete(h Handle) error

(l *Ledger) Resume(streamID uint64, reqID string) (Handle, ResumeState, error)

(l *Ledger) AmplificationAllowance(path PathID) int

(l *Ledger) NotePathReceived(path PathID, n int) error

(l *Ledger) Sweep(now time.Time) int

(l *Ledger) PathOf(h Handle) (PathID, bool)

(l *Ledger) CachedPrefix(h Handle) []byte

(l *Ledger) InFlight() int

(l *Ledger) Stats() LedgerStats

(l *Ledger) Snapshot() ([]byte, error) 与 (l *Ledger) Restore(data []byte) error

行为与边界：

① BeginRequest 的路径为空、reqID 为空或 streamID 为零时返回 ErrInvalidInput；合法调用生成句柄并绑定到给定路径，状态为 ResumePending。

② 同一 reqID 的重复或并发进入只允许留下一个句柄，其余调用返回 ErrDuplicate，并且不得改动既有句柄的路径绑定。

③ 在途请求数超过 MaxInFlight 或在途句柄超过 MaxHandles 时返回 ErrLimitExceeded，已经建立的句柄保持可用，不因这次超限被回收。

④ NoteResponse 把已写出字节累加进缓存前缀，累计超过 MaxCachedPrefix 时只保留最前面的 MaxCachedPrefix 字节；n 小于等于零返回 ErrInvalidInput，未知句柄返回 ErrUnknownHandle。

⑤ Complete 把句柄置为 ResumeCompleted；对已完成句柄再次 NoteResponse 返回 ErrCompleted，重复 Complete 幂等返回 nil。

⑥ 迁移到未校验路径（validated 为 false）时，该路径可发送量等于自身已接收字节的 3 倍减去自身已发字节，超出返回 ErrWouldBlock 且整段拒绝；迁移到已校验路径时不设该上限，但绑定必须更新为 newPath。

⑦ 反放大额度按路径分别记账，新路径只认自己的接收字节，旧路径已经发出去的字节不抵扣新路径额度。

⑧ NotePathReceived 拒绝非正数并返回 ErrInvalidInput；单路径未校验字节超过 MaxPathPending 时返回 ErrLimitExceeded。

⑨ Resume 按 streamID 与 reqID 找回句柄和状态；已写出响应前缀的请求迁移后续接为 ResumeCompleted，只回放缓存前缀，不再执行原始请求；未知组合返回 ErrNotFound。

⑩ Sweep 回收最后活动超过 HandleTTL 的未完成句柄并返回条数，未超时的句柄一条都不回收并返回零，已完成句柄不计入回收。

⑪ Snapshot 与 Restore 必须保留句柄、路径绑定、缓存前缀以及各路径收发计数，损坏数据返回 ErrInvalidInput。

硬约束：同一 reqID 的并发进入必须原子去重，不能出现两个句柄；快照恢复后迁移中断的执行结果必须与中断前一致；MaxInFlight、MaxHandles、MaxPathPending、MaxCachedPrefix 都是硬上限，超出必须报错，不得静默丢弃或无限增长。

错误码统一用导出的 Err 变量，调用方通过 errors.Is 判断，不得返回自造字符串错误。

验收：go test ./... 的 15 条测试必须全部通过，不得修改、跳过或按固定输入写死；并发与重启续接自行验证；只做本地实现。

## 运行

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-c-03`，包名 `task`，实现文件 `h3_migration_ledger.go`。
