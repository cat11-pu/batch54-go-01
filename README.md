剧集平台的水印取证小组在处理一批泄露片源时发现两个问题：同一段视频里水印总是落在画面同一块区域，裁剪掉右下角之后水印整块消失，取证样本完全对不上；另一批样本的透明度不受控，有的帧几乎是半透明的白块，观众投诉画面上有鬼影。复核后确认，先前那版直接取全局随机数挑瓦片，同一帧重放两次会得到两个不同的位置，抽取序列和嵌入序列对不上；安全区也没有参与计算，水印经常压到画面中央的字幕带上。这次要把瓦片序列的编排重做：位置完全由查看者种子和帧号推导，同一帧永远得到同一个瓦片，并且只在安全区内的瓦片里挑。

代码在模块 gsb/batch54-go-game-c-14 的 watermark_tile_sequencer.go，包名 task，核心类型 WatermarkTile，用 NewWatermarkTile() 构造，默认网格 8x8；瓦片边长 TilePixels 为 16 像素，透明度区间是 [MinOpacity, MaxOpacity] 即 [0.25, 0.55]，单次可抽取序列最长 MaxSequenceLen 帧。

需要实现的方法：

SetGrid(rows, cols int) error
Grid() (int, int)
SetViewer(id string, seed uint64) error
ViewerSeed(id string) (uint64, bool)
ActiveViewer() string
MarkFor(frameIdx uint64) (MarkSpec, error)
ExtractableSequence(n int) []TileID
Verify(samples []TileID, viewer string) bool
SetSafeArea(r Rect) error
SafeArea() Rect
TileCount() int
MarkedCount() int
Snapshot() WatermarkSnapshot
Restore(s WatermarkSnapshot) error

故障与边界：

1. 行列数小于 1 或超过 MaxGridSide 返回 ErrInvalidGrid；查看者标识为空返回 ErrInvalidViewer；尚未登记任何查看者时调用 MarkFor 返回 ErrNoViewer。
2. MarkFor 的瓦片必须由种子与帧号确定性推导，不得使用全局随机源；同一帧连续查询两次结果完全相同，透明度也一样。
3. 透明度必须落在 0.25 到 0.55 之间；网格内连续 200 帧以上不得只集中在少数几个固定瓦片上。
4. 帧号必须单调不减，出现回退返回 ErrFrameRewind；与上一帧相同的帧号允许重复查询。
5. 安全区超出网格边界返回 ErrSafeAreaOutOfBounds 且保持原安全区不变；安全区小于一个瓦片时拒绝设置。
6. 水印只能落在完整包含在安全区内的瓦片上；网格为 1x1 时所有帧都落在唯一的瓦片 0 上，取模不得除零。
7. 安全区小于单瓦片时，MarkFor 本身也要返回 ErrSafeAreaTooSmall，不得钳制坐标后照常输出。
8. ExtractableSequence 返回从第 0 帧开始连续 n 帧的瓦片，必须与逐帧 MarkFor 得到的瓦片完全一致；n 为 0 或超过 MaxSequenceLen 返回 nil。
9. 帧号接近 uint64 上限时连续查询不得溢出成负索引或越界，仍要由周期取模得到合法瓦片。
10. Verify 只在样本恰好等于该查看者序列前缀时返回 true；空样本、未知查看者、被改动过任一瓦片的样本一律返回 false。
11. 快照保存网格、安全区、查看者种子与累计标记数；恢复后 Grid、ActiveViewer、ViewerSeed、MarkedCount 与快照时一致；行列非正或查看者重复返回 ErrSnapshotCorrupt。

硬约束：同一帧的查询必须幂等，不得因为重复查询改变后续序列；网格与安全区的容量约束在设置阶段就要拒绝，运行期不允许出现越界索引；快照恢复后逐条行为与恢复前一致。验收方式：go test ./... 全部通过，不得修改测试、跳过或按固定输入写死结果，只用标准库，并发与恢复自行验证。

## 运行方式

模块路径 `gsb/batch54-go-game-c-14`，包名 `task`，入口文件 `watermark_tile_sequencer.go`，用例位于 `tests/test_watermark_tile_sequencer_test.go`。在包目录下执行：

```bash
go test ./...
```

单条运行：`go test ./tests -run TestMarkForRespectsSafeArea -v`。
