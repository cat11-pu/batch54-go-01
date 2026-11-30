转封装服务上线 HDR 片源后连续收到下游反馈：同一部影片在部分播放器上画面发灰，在另一些播放器上又突然闪白；抓包显示动态元数据出现在了 GOP 中间的普通帧上，个别关键帧被丢弃后旧元数据仍被套用到后续帧。承载逻辑集中在 gsb/batch54-go-game-c-07 的 hdr_metadata_carrier.go，类型名为 HdrMetadata，包为 task，需要把解析、挂起、绑定、校验与降级收敛成一套可快照恢复的状态机。

关键签名如下：

```go
func NewHdrMetadata(cfg CarrierConfig) *HdrMetadata
func (h *HdrMetadata) ParseStatic(b []byte) (StaticInfo, error)
func (h *HdrMetadata) ParseDynamic(b []byte) (DynamicInfo, error)
func (h *HdrMetadata) SetStatic(info StaticInfo) error
func (h *HdrMetadata) Attach(frameID uint32, info DynamicInfo) error
func (h *HdrMetadata) BindKeyframe(kf KeyframeRef) error
func (h *HdrMetadata) DropFrames(ids []uint32) int
func (h *HdrMetadata) Validate(codec CodecInfo) []Issue
func (h *HdrMetadata) SetFallback(f FallbackPolicy) error
func (h *HdrMetadata) Snapshot() CarrierSnapshot
func (h *HdrMetadata) Restore(s CarrierSnapshot) error
```

ParseStatic 只接受 8 字节负载，依次为大端 MaxCLL、MaxFALL、MinLum、MaxLum；ParseDynamic 只接受 4 字节负载，依次为大端 MaxSCL、AvgRGB。长度不符返回 ErrBadPayload，静态值 MaxCLL 非零且 MaxFALL 大于它返回 ErrStaticInconsistent，动态值 AvgRGB 大于 MaxSCL 返回 ErrDynamicInconsistent。SetStatic 落状态时复用同一套一致性判断，未知静态同样允许写入，避免没有静态元数据的片源整条链路被拒。逐条行为如下：

① 静态值 MaxCLL 与 MaxFALL 同时为 0 视为未知，不得判非法，也不得抬高到任何默认值，后续校验不得因此报错。
② Attach 挂载到帧号；同一帧号重复挂载返回 ErrDuplicateAttach；待挂载达到 MaxPending 返回 ErrPendingFull。
③ 单条动态元数据 SEI 载荷固定 6 字节（2 字节头加 4 字节负载），MaxSEIBytes 小于 6 时 Attach 返回 ErrSEIOverflow。
④ 动态元数据随普通帧到达时只能挂起，不得当帧发出；后续关键帧调用 BindKeyframe 才转为已绑定并计入 BoundCount。
⑤ BindKeyframe 收到非 IDR 返回 ErrNotKeyframe；该帧没有待挂载数据时按无操作返回 nil，不得凭空生成绑定。
⑥ 关键帧被丢弃后其绑定必须清理并计入孤儿数，DropFrames 返回本次清理的绑定条数；仅有挂起未绑定的帧被丢弃不计孤儿。
⑦ Validate 按固定顺序返回问题：先 static-missing（未设静态值），再 depth-degraded（BitDepth 小于 10 必须标记降级），最后 dynamic-above-cll（已绑定动态 MaxSCL 超过静态 MaxCLL）。
⑧ SetFallback 只接受 strip 与 pass 两种模式且 MaxFrames 至少为 1，否则返回 ErrInvalidFallback。
⑨ EmitKeyframeSEI 只对已绑定帧返回 6 字节负载，首字节 0x06、次字节 0x02，其余为大端 MaxSCL 与 AvgRGB；未绑定帧返回 false。
⑩ Snapshot 必须带静态信息、挂起表、绑定表、降级策略与孤儿计数；Restore 之后挂起与绑定关系原样可用，继续绑定不得丢状态；快照导出的两张表必须是深拷贝，恢复后再改原对象不得影响已恢复状态。
⑪ 导出方法需并发安全，同一帧号并发 Attach 只有一个成功；待挂载条数与单条 SEI 字节数是硬上限，快照与恢复必须原子，恢复失败返回 ErrSnapshotInvalid 且不改动当前状态；Pending、BoundCount、Orphans 的返回值必须与内部两张表实时一致。

验收：在包目录执行 go test ./...，15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；只做本地实现，不引第三方依赖。

## 运行方式

模块路径 `gsb/batch54-go-game-c-07`，包名 `task`，入口文件 `hdr_metadata_carrier.go`。

在包含 `go.mod` 的目录下执行：

```bash
go test ./...
```

共 15 条测试，应全部通过；也可先执行 `go build ./...` 与 `go vet ./...` 检查编译与静态问题。
