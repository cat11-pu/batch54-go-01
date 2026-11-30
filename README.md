# batch54-go-game-b-07

## 题面

夜间关卡验收时美术反馈：从山洞走进雪地，画面先白成一片，两三秒后才慢慢压回正常；返回洞里则相反，暗部要黑上一阵才恢复。日志里曝光值偶尔打印出 -Inf，逐帧亮度直方图也在乱跳。渲染组把问题归到自动曝光测光上，取点位置与明暗适应速度都不对。监控面板显示，进入雪地后的前一百二十帧里，目标曝光在 +2 与 +8 之间来回跳，当前曝光每帧只挪动固定的一小步，直到画面稳定；山洞里切换火把时，暗部适应又明显比亮部慢半拍。相关代码位于模块路径 gsb/batch54-go-game-b-07 的 auto_exposure_meter.go，类型名为 LuminanceHistogram，包名 task，需要在不改签名的情况下重做测光与曝光适应。

关键签名如下：
func NewLuminanceHistogram(cfg ExposureConfig) *LuminanceHistogram
func (h *LuminanceHistogram) Meter(lum []float32) error
func (h *LuminanceHistogram) Histogram() []uint32
func (h *LuminanceHistogram) BinOf(lum float32) int
func (h *LuminanceHistogram) BinValue(bin int) float64
func (h *LuminanceHistogram) Percentile(p float64) float64
func (h *LuminanceHistogram) TargetExposure() float64
func (h *LuminanceHistogram) CurrentExposure() float64
func (h *LuminanceHistogram) Adapt(dt float64) float64
func (h *LuminanceHistogram) SetSpeed(up, down float64) error
func (h *LuminanceHistogram) SetKey(k float64)
func (h *LuminanceHistogram) SetClamp(minEV, maxEV float64) error
func (h *LuminanceHistogram) Reset()

行为与边界：
① 直方图固定 64 桶，桶号等于 floor(log2(亮度))+32 后夹在 0..63；亮度 1.0 落第 32 桶，0.25 落第 30 桶，1e12 落第 63 桶。
② 亮度为 0、负数或 NaN 的样本一律计入第 0 桶；Meter 每帧先清空旧计数再累计，空切片返回 ErrEmptyFrame 且保留上一帧统计。
③ BinValue 返回该桶代表亮度 2^(桶号-32)，Percentile 按累积计数找到目标样本所在桶并返回其代表亮度，p=0 取首个非空桶。
④ 请求百分位正好落在空桶时，取上方最近非空桶的代表亮度，不得返回 0 或向下回退。
⑤ 目标曝光为 clamp(log2(key/取点亮度), MinEV, MaxEV)，默认键值 0.18，默认上下速度均为 1.0 EV/s，默认钳制范围 -8 到 +8 EV。
⑥ 整帧亮度全为 0 或全为饱和时，目标曝光必须是有限值并贴到钳制边界，不得出现 -Inf 或 NaN。
⑦ Adapt 按 up/down 两个速度向目标推进，单帧变化量不超过速度乘 dt，接近目标时直接落到目标，不得越过。
⑧ dt 跨越多个适应时间常数时仍按同一速率推进，不允许先冲过头再回拉。
⑨ SetSpeed 只接受 (0,4.0] 内的值，越界返回 ErrInvalidSpeed 且保持原速度。
⑩ SetKey 只接受 (0,1] 内的值，越界忽略；SetClamp 要求 MinEV 不大于 MaxEV 且都落在 -8 到 +8，否则返回 ErrInvalidClamp。
⑪ Meter 与 Adapt 由同一把互斥锁串行化，Percentile 只读取当帧快照，不得看到半更新的直方图。
⑫ Reset 清空直方图、目标与当前曝光，但保留速度、键值与钳制范围，连续调用两次结果必须一致。

硬约束：测光与适应存在跨帧状态，必须保证并发调用下计数完整、曝光值向目标收敛且不振荡；每帧统计必须整体替换，不能把两帧样本混在同一个直方图里。曝光输出、适应速度与钳制范围都有明确上限。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发与跨帧行为自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-game-b-07`，实现文件为 `auto_exposure_meter.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
