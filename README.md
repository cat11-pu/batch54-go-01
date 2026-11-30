# 速度缓冲瓦片重建：极值聚合、邻域扩张与深度离群（gsb/batch54-go-game-b-18）

## 题面

联调时美术在高速推进的镜头上看到两层拖影：角色身后的残影方向与身体运动方向不一致，画面边缘还出现成片的黑色拖尾。渲染组把速度缓冲导出来逐瓦片比对，发现瓦片极值在整片速度为零的区域被算成了非数，深度差很大的前景速度也被混进背景的邻域极值里；更麻烦的是速度模长超过半径上限的像素，采样次数直接爆炸，单帧时间从八毫秒涨到九十毫秒。这套按瓦片聚合速度、再沿速度方向重建的过程要重做，落在 gsb/batch54-go-game-b-18 的 velocity_tile_reconstructor.go，包名 task，主类型 VelocityTile，只做本地实现，不引入标准库以外的依赖。

对外签名必须逐字一致：

```go
type TileConfig struct {
	Columns int
	Rows    int
	Width   int
	Height  int
}

type Sample struct {
	UV       Vec2
	Velocity Vec2
	Depth    float64
	Tile     TileID
}

func NewVelocityTile(cfg TileConfig) *VelocityTile
func (vt *VelocityTile) BeginFrame() error
func (vt *VelocityTile) WriteTile(id TileID, v []Vec2) error
func (vt *VelocityTile) TileMax(id TileID) Vec2
func (vt *VelocityTile) NeighborMax(id TileID) Vec2
func (vt *VelocityTile) FrameMax() Vec2
func (vt *VelocityTile) Radius(clampPx float64) float64
func (vt *VelocityTile) Reject(s Sample, centerDepth float64) bool
func (vt *VelocityTile) Reconstruct(uv Vec2, t float64) Vec2
func (vt *VelocityTile) Reset()
func (vt *VelocityTile) FrameIndex() uint64
func (vt *VelocityTile) TileAt(uv Vec2) TileID
func (vt *VelocityTile) TileSize() int
```

行为与边界：

① 瓦片固定 16×16，WriteTile 必须收到恰好 256 个速度样本，否则返回 ErrTileSize；id 必须落在 [0, 列数×行数) 内，否则返回 ErrTileID。
② 同一帧内同一瓦片重复写入以最后一次为准，前一次内容被整体替换，不能两份叠加。
③ TileMax 按向量模长取瓦片内极值，返回该向量的原始方向与大小，不能归一化。
④ NeighborMax 只汇总中心瓦片周围 3×3 范围内的已写瓦片，网格边缘自动裁掉越界邻居，不报错也不越界读。
⑤ FrameMax 汇总本帧全部瓦片的极值，用于整帧的模糊预算统计。
⑥ 瓦片内速度全为 0 时 TileMax 与 NeighborMax 都是零向量，Reconstruct 原样返回传入坐标，不能出现除零。
⑦ 半径上限 32 像素，Radius 把请求值钳到该上限；速度模长超过上限时按上限采样，采样跨度最多 64 像素。
⑧ Reject 在样本深度与中心深度相差超过 2% 时判为离群，前景遮挡产生的邻居速度不得进入背景的重建；中心深度非正、样本速度为 0 或所属瓦片没有写入时同样判为离群。
⑨ Reconstruct 沿速度反方向采样：设 r 为钳制后的半径，t 钳在 [0,1]，返回坐标相对 uv 偏移 -unit(v)·r·t，像素偏移按配置的宽高等比换算回纹理坐标。
⑩ 瓦片极值每帧重算，BeginFrame 清空全部瓦片并把帧号加一，跨帧不保留任何内容。
⑪ 写入与读取在同一帧内串行，读取方不能看到写了一半的瓦片；TileConfig 的列数、行数与宽高必须为正。
⑫ Reset 清空瓦片并把帧号归零，之后可以当作新的一帧重新写入。

硬约束：模糊半径与采样跨度必须有上限，超长速度不能按原始模长逐像素采样；帧内写读顺序必须一致，同一实例可被多个渲染任务并发调用，瓦片映射与帧号更新要原子。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死；并发与帧切换行为自行验证；只做本地实现。

## 运行方式

```bash
go build ./...
go vet ./...
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-b-18`；包名：`task`；实现文件：`velocity_tile_reconstructor.go`；测试目录：`tests/`。
