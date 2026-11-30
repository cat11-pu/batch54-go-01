# 时间抗锯齿历史解析：重投影、方差裁剪与抖动周期（gsb/batch54-go-game-b-20）

## 题面

清晨的画面评审上，同一段快速横移的镜头被截了三帧：角色边缘每帧都换颜色，远景在相机切换之后出现一圈迟迟不散的残影，首帧还会从全黑慢慢亮起。渲染组把历史缓冲和当前帧导出来对照，发现重投影只按速度位移，深度发生断裂的像素仍然沿用旧历史；抖动序列又在换档时从头计数，抗锯齿的图案周期对不上。值班同学还注意到，同一个像素在相机切换后的两三帧里颜色一直在爬升，说明历史权重没有及时归零。这套时间抗锯齿的历史解析要重写，落在 gsb/batch54-go-game-b-20 的 taa_history_resolver.go，包名 task，主类型 HistorySample，只做本地实现，不引入标准库以外的依赖。

对外签名必须逐字一致：

```go
type TaaConfig struct {
	BaseWeight float64
}

func NewHistorySample(cfg TaaConfig) *HistorySample
func (h *HistorySample) Jitter(frame uint64) Vec2
func (h *HistorySample) Reproject(uv, velocity Vec2) Vec2
func (h *HistorySample) Clip(history Color, neighborhood [9]Color, sigma float64) Color
func (h *HistorySample) Blend(current, history Color, alpha float64) Color
func (h *HistorySample) Validate(histDepth, curDepth float64) bool
func (h *HistorySample) Reset()
func (h *HistorySample) FrameIndex() uint64
func (h *HistorySample) Advance() uint64
func (h *HistorySample) CameraCut()
func (h *HistorySample) Alpha(histDepth, curDepth float64) float64
func (h *HistorySample) JitterPeriod() uint64
```

行为与边界：

① Jitter 用两条不同的低差异序列（二进制与三进制）生成亚像素偏移，两个轴都落在 [−0.5,0.5] 像素内，周期 16 帧，用完第 16 帧后第 17 帧回到第 0 帧的偏移。
② Reproject 把当前坐标按速度反推：返回 uv−velocity，两个分量都要逐位精确。
③ Validate 在历史深度与当前深度的相对差超过 10% 时返回 false，该历史像素按被遮挡处理。
④ 历史深度或当前深度小于等于 0、或为 NaN 时 Validate 返回 false；无效深度不能进入邻域统计，也不能污染 Clip 的均值。
⑤ Clip 用 3×3 邻域的逐通道均值与标准差构造裁剪盒 [mean−sigma·std, mean+sigma·std]，历史颜色被钳进盒内，盒内的值原样返回。
⑥ Blend 以当前帧权重 alpha 混合：result = alpha·current + (1−alpha)·history，alpha 先钳到 [0.05,1]，历史权重最高 0.95。
⑦ 首帧或相机切换之后 Alpha 返回 1，直接采用当前帧颜色，不能让零初始化的历史参与混合。
⑧ 其余情况下 Alpha 返回 1−min(BaseWeight,0.95)，BaseWeight 来自配置。
⑨ Advance 单调推进帧号并返回新帧号，Advance 之后 FrameIndex 必须返回新值，Reset 回到第 0 帧，历史缓冲从首帧重新开始。
⑩ 深度断裂、相机切换、首帧三种情况下该像素的历史权重归零；判定只依据当前帧与历史帧的深度，不依据颜色差异。
⑪ 同一帧内的解析必须串行，帧号更新与历史写入必须原子，多个渲染任务并发推进时每个帧号只能出现一次。
⑫ Jitter 的相位只由帧号决定，与调用次数和实例状态无关；历史缓冲双缓冲乒乓，复位后不能残留旧内容。

硬约束：帧号推进与历史写入必须原子，帧号不得重复或回退；抖动序列必须严格按周期回绕，不能无界累积漂移；历史无效时的权重切换必须一步到位，不能出现半新半旧的混合。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死；并发与相机切换自行验证；只做本地实现。

## 运行方式

```bash
go build ./...
go vet ./...
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-b-20`；包名：`task`；实现文件：`taa_history_resolver.go`；测试目录：`tests/`。
