直播转码流水线在晚高峰出现了音画错位：画面已经播到第三秒，声音还停在一秒前后。把复用后的码流按轨道拆开检查，每条轨道内部的时间戳都是单调的，问题出在写出顺序上——旧代码直接拿各轨原始 DTS 数值比大小，而视频轨时间基是 90000、音频轨是 48000，两套数值天然不在一个量级，音频块被长期压在队列里，最后只能整段补发。同期还出过另一种事故：一条轨道的缓冲被打满之后，写入方仍然把新块塞进去，总缓冲涨到配额的三倍，进程被系统直接杀掉。现在要把这块交织调度重做，所有轨道统一换算到毫秒级参考时间基之后再决定写出顺序，同时把单轨积压、总积压和轨道数量都卡死。

实现落在模块 gsb/batch54-go-game-c-12 的 interleave_write_planner.go，包名 task，核心类型 InterleaveChunk，通过 NewInterleaveWriter(cfg InterleaveConfig) *InterleaveChunk 创建。InterleaveConfig 的零值字段取默认值：MaxTracks 为 8，PerTrackBytes 为 4MiB，TotalBytes 为 16MiB，InterleaveDepthMS 为 500，MaxGapMS 为 2000。需要提供的方法：

AddTrack(id string, timescale uint32) error
PushChunk(track string, c Chunk) error
NextWrite() (Chunk, bool)
Peek() (Chunk, bool)
HeadDTS(track string) (uint64, bool)
SetInterleaveDepth(ms int) error
SetMaxGap(ms int) error
Flush() []Chunk
Snapshot() InterleaveSnapshot
Restore(s InterleaveSnapshot) error
TrackQueued(id string) (int, bool)
TrackIDs() []string
TrackCount() int
BytesBuffered() int
WrittenCount() int

故障与边界：

1. 轨道标识为空返回 ErrInvalidTrack；时间基为 0 或超过 1000000 返回 ErrInvalidTimescale；重复注册返回 ErrTrackExists；轨道数超过 MaxTracks 返回 ErrTrackLimit。
2. 向未注册轨道推送返回 ErrUnknownTrack；Size 小于等于 0 返回 ErrInvalidChunk。
3. 单轨累计字节超过 PerTrackBytes 返回 ErrTrackBacklog，该块整块拒收，已排队块不受影响，之后仍按全局顺序写出。
4. 全部轨道累计字节超过 TotalBytes 返回 ErrQueueFull，BytesBuffered 保持不变。
5. 新块 DTS 小于该轨队尾 DTS 返回 ErrDTSSkew，相等允许。
6. 新块换算值与该轨队首换算值之差超过交织深度返回 ErrInterleaveDepth；深度设为负数返回 ErrInvalidLimit。
7. 新块换算值与该轨上次写出块的换算值之差超过最大间隔返回 ErrGapExceeded，该轨尚未写出过时以队尾块为基准。
8. NextWrite 在全部非空轨道中取换算值最小的队首块；两轨队首换算值相同时取先注册的一条，结果不随遍历顺序变化。
9. 换算一律整数向下取整，不做四舍五入，同一 DTS 反复换算结果必须一致。
10. 所有轨道为空时 NextWrite 返回零值和 false；Peek 不改变队列与任何计数。
11. Flush 按全局顺序吐出全部排队块并清空队列，之后 BytesBuffered 归零。
12. Snapshot 保存每轨队列、字节数、注册顺序、写出水位与两个调参值；Restore 后写出顺序与快照时一致；快照内出现重复轨道、时间基为 0 或 Size 小于等于 0 的块返回 ErrSnapshotCorrupt。

硬约束有三类：多 goroutine 同时调用 PushChunk 与 NextWrite 时不得丢块、不得重复写出，所有计数必须原子；单轨与总量上限在任何时刻都不能被突破；恢复之后计数、顺序与水位要和快照完全一致。验收方式：go test ./... 全部通过，不得修改测试、跳过或用固定输入写死结果，只用标准库，并发与恢复自行验证。

## 运行方式

模块路径 `gsb/batch54-go-game-c-12`，包名 `task`，入口文件 `interleave_write_planner.go`，用例位于 `tests/test_interleave_write_planner_test.go`。在包目录下执行：

```bash
go test ./...
```

单条运行：`go test ./tests -run TestNextWriteOrdersByConvertedDTS -v`。
