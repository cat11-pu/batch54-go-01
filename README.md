# batch54-go-game-b-09

## 题面

前向加渲染路径在雨夜街区关卡出现明显漏光：镜头贴近墙面时，近处补光只亮半块瓦片，接缝处出现一条竖直暗带；镜头快速后退，某些瓦片又整块变黑一帧。性能面板里，单帧光源剔除耗时随灯数线性上涨，偶尔还看到列表长度超过 64。追查发现瓦片与深度切片的归属、两遍遍历的顺序都不一致。相关代码在模块路径 gsb/batch54-go-game-b-09 的 tile_light_culler.go，类型名 TileLightList，包名 task，需要重做瓦片切分、切片归属与光源列表收集。

关键签名如下：
func NewTileLightList(cfg CullerConfig) *TileLightList
func (c *TileLightList) TileOf(x, y int) TileID
func (c *TileLightList) SliceOf(z float64) int
func (c *TileLightList) Cull(lights []Light) Stats
func (c *TileLightList) LightIndices(t TileID) []uint16
func (c *TileLightList) SliceLightIndices(t TileID, slice int) []uint16
func (c *TileLightList) OverflowMask() []uint64
func (c *TileLightList) GlobalFallback(t TileID) bool
func (c *TileLightList) SetCapacity(n int) error
func (c *TileLightList) Capacity() int
func (c *TileLightList) Reset(bounds Rect)
func (c *TileLightList) TileCount() int
func (c *TileLightList) Stats() Stats

行为与边界：
① 屏幕按 16×16 像素切成瓦片，网格由配置矩形的宽高向上取整得到；TileOf 把像素坐标映射到瓦片，越界坐标钳到最近一列或一行。
② 深度按近平面到远平面均分 24 个切片，SliceOf 对小于近平面的深度返回 0，对大于等于远平面的深度返回 23，其余按比例取整。
③ 光源按屏幕 XY 半径覆盖的瓦片、按 Z 半径覆盖的切片写入；跨多个瓦片-切片槽时每个槽各登记一次，同一槽内保持输入顺序。
④ 光源球体恰好压在切片边界时，边界两侧的切片都要收录同一盏灯，索引顺序保持一致，不能只按灯心所在切片归属。
⑤ 每个瓦片-切片槽最多 64 盏灯；超过时只保留前 64 盏，置溢出位并把该瓦片标记为需要全光源遍历，不得静默截断。
⑥ 灯心已经位于相机后方、但球体前探并与近平面相交的光源，仍必须被至少一个瓦片-切片收录，不能只按灯心深度提前剔除。
⑦ Cull 每帧重建全部列表，上一帧的光源不得残留；每帧的统计也从零开始累计，不跨帧复用任何槽内容。
⑧ Cull 返回统计：Considered 为本帧输入数，Accepted 为至少覆盖一个槽的光源数，Rejected 为完全落在边界或深度范围外的光源数，负半径计入 Rejected，零半径光源只覆盖其所在的一个瓦片与一个切片，Dropped 为超出单帧容量的数量，Overflowed 为发生溢出的槽数。
⑨ SetCapacity 只接受 1 到 1024，越界返回 ErrInvalidCapacity 并保持原值；Cull 超过容量时只处理前 n 盏，其余全部计入 Dropped。
⑩ LightIndices 返回该瓦片所有切片收录光源的去重并集，按切片升序、切片内登记顺序排列；SliceLightIndices 返回单个槽的副本；非法瓦片或切片返回 nil，修改返回切片不得污染内部状态。
⑪ Reset 用新矩形重建网格并清空所有列表，保留容量与近远平面；非法矩形直接忽略，继续沿用旧网格。
⑫ 并发调用 Cull 与各类读取必须由同一把锁串行化，读取方不能看到只重建了一半的列表；溢出掩码长度按瓦片数乘 24 位向上取整，内容与最后一次 Cull 一致。

硬约束：每瓦片-切片槽上限固定为 64，单帧光源数另有可配置上限，两者都不许突破；剔除结果每帧整体替换，槽存储一次性预分配，Cull 内部不得临时扩容；调度按输入顺序进行，重复读取同一瓦片必须得到相同顺序。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发剔除与读取自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-game-b-09`，实现文件为 `tile_light_culler.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
