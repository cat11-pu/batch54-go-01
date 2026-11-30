# 相机受击抖动：创伤累积、确定性噪声与快照回放（gsb/batch54-go-game-b-17）

## 题面

版本发布前的验收里，玩家在连续吃到两次爆炸伤害后反馈画面抖动突然放大到失控，摄像机像被甩出场景；另一名玩家用 60 帧与 30 帧两档画质回放同一段录像，抖动节奏却对不上，录制组拿到的复现视频连帧都对不齐。值班程序在真机上又抓到两条线索：抖动幅度与受击次数直接相关，而录像里的抖动相位随帧率变化，说明取值链路没有统一的时间基准。追到 gsb/batch54-go-game-b-17 的 shake_trauma_accumulator.go 后确认：伤害量只加不封顶，噪声按帧序号取样，一旦时间缩放整体就漂移。这套相机受击抖动要重做成可复现、可回放、可快照的实现，包名 task，主类型 CameraTrauma，只做本地实现，不引入标准库以外的依赖。

对外签名必须逐字一致：

```go
type ShakeConfig struct {
	DecayPerSecond float64
	NoiseFrequency float64
	Seed           uint64
}

type ShakeOffset struct {
	Translation Vec2
	Rotation    float64
}

type TraumaState struct {
	Trauma           float64
	Elapsed          float64
	Seed             uint64
	TranslationScale float64
	RotationScale    float64
}

func NewCameraTrauma(cfg ShakeConfig) *CameraTrauma
func (c *CameraTrauma) Add(amount float64)
func (c *CameraTrauma) Decay(dt float64) float64
func (c *CameraTrauma) Advance(dt, timeScale float64) error
func (c *CameraTrauma) Offset(t float64) ShakeOffset
func (c *CameraTrauma) SetSeed(seed uint64)
func (c *CameraTrauma) Scale(translation, rotation float64) error
func (c *CameraTrauma) ApplyTo(view Matrix) Matrix
func (c *CameraTrauma) Snapshot() TraumaState
func (c *CameraTrauma) Restore(s TraumaState) error
func (c *CameraTrauma) Trauma() float64
func (c *CameraTrauma) Elapsed() float64
func (c *CameraTrauma) Reset()
```

行为与边界：

① Add 把伤害量累加到创伤值，创伤值任何时候都落在 [0,1]，两次 0.8 的伤害叠加后仍停在 1.0，连续受击不能让振幅翻倍；0、负数与 NaN 视为无效输入，不改变创伤值。
② 创伤值为 0 时 Offset 返回零偏移，平移与旋转都不带残留。
③ 衰减按指数速率进行：Decay(dt) 把创伤值乘以 exp(-DecayPerSecond*dt)，返回值与 Trauma() 一致。
④ 衰减结果低于 1e-4 时直接归零，之后可以继续用 Add 累积；Decay 的 dt 小于等于 0 时返回当前值且不改变状态。
⑤ Offset 的平移模长不超过 MaxShakeTranslation（0.25 世界单位），旋转绝对值不超过 MaxShakeRotationDeg（3 度），两者都随创伤值线性缩放。
⑥ Scale 把两个方向的振幅系数分别乘进上限，系数必须落在 [0,1] 且不能是 NaN，非法时返回 ErrInvalidScale 且不改变已有系数。
⑦ 噪声由种子与累计游戏时间 t 共同决定：同一个累计时间无论用 16ms 还是 33ms 的步长推进，Offset 的三轴输出逐位相同；每个轴使用独立的哈希通道，在时间格点上取值后做平滑插值，不能简单取整。
⑧ SetSeed 之后同一 t 的噪声序列整体改变，快照记录当前种子；同种子回放要求逐位一致。
⑨ Advance(dt, timeScale) 只按 dt*timeScale 推进累计时间，时间缩放不改变单位时间内的振幅；dt 或 timeScale 非正返回 ErrInvalidAdvance。
⑩ ApplyTo 返回 T(Translation)·R(Rotation)·view，旋转块为 [cosθ, sinθ, -sinθ, cosθ]，θ 由偏移角度换算；创伤为 0 时原样返回视图。
⑪ Snapshot 返回创伤值、累计时间、种子与两个缩放系数；Restore 校验创伤值在 [0,1]、时间非负、系数在 [0,1]，非法返回 ErrInvalidState 且不留下部分写入；恢复后继续推进时间的行为要与未中断时一致。
⑫ 状态由互斥锁保护：并发 Add 的累加结果必须等于总量，Reset 清零创伤与累计时间。

硬约束：累加与衰减必须原子，任何读接口都不能看到半更新的状态，渲染线程读取时也不能阻塞伤害的累积；快照与恢复要逐位一致，恢复失败不得改动现场；偏移振幅同时受上限与缩放系数约束。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死；并发与恢复行为自行验证；只做本地实现。

## 运行方式

```bash
go build ./...
go vet ./...
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-b-17`；包名：`task`；实现文件：`shake_trauma_accumulator.go`；测试目录：`tests/`。
