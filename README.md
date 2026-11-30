# 景深弥散圆与散景核规划：半分辨率通道与合焦区保持（gsb/batch54-go-game-b-19）

## 题面

后期同学在调景深时反复碰到同一个坏帧：主角走到对焦平面上，整张脸反而发虚，而本应虚化的远处山脊在合焦时仍然锐利；把光圈调小以后近景又突然全黑，导出日志里弥散圆出现了非数。另一个问题是半分辨率通道跑完后景深只有全分辨率的一半，不同画质档位之间的虚化程度对不上。值班的图形程序对比了三个画质档位的中间缓冲，确认同一深度在不同通道里算出的弥散圆不一致。这套由深度计算弥散圆、再规划散景采样核的链路要重写，落在 gsb/batch54-go-game-b-19 的 coc_kernel_planner.go，包名 task，主类型 DofSample，只做本地实现，不引入标准库以外的依赖。

对外签名必须逐字一致：

```go
type DofConfig struct {
	FocusDistance float64
	Aperture      float64
	HalfRes       bool
	Width         int
	Height        int
	Sampler       func(Vec2) Color
}

type Tap struct {
	Offset Vec2
	Weight float64
}

func NewDofSample(cfg DofConfig) *DofSample
func (d *DofSample) CoC(depth float64) float64
func (d *DofSample) Focus(distance, aperture float64) error
func (d *DofSample) Kernel(coc float64, maxTaps int) []Tap
func (d *DofSample) Gather(uv Vec2, coc float64) Color
func (d *DofSample) Composite(sharp, blurred Color, coc float64) Color
func (d *DofSample) HalfResScale() int
func (d *DofSample) ClampCoC(px float64) float64
func (d *DofSample) TapCount(coc float64) int
func (d *DofSample) FocusDistance() float64
func (d *DofSample) Aperture() float64
```

行为与边界：

① CoC 由对焦距离与光圈算出带符号弥散圆：远景为正、近景为负，数值为 aperture×(depth−focus)/depth×24。
② Focus 校验参数：距离必须为正或正无穷，NaN 与非正数返回 ErrInvalidFocus；光圈必须落在 (0,16] 且非 NaN，否则返回 ErrInvalidAperture；校验失败不得改动已生效参数。
③ 对焦距离取正无穷时，所有有限深度都必须给出有限值并落在上限之内，不允许出现 NaN 或零除。
④ 深度恰好等于焦平面距离时 CoC 为 0，Composite 必须原样返回合焦像素，不允许用小于等于的判定给合焦区引入一像素模糊。
⑤ CoC 上限 24 像素，ClampCoC 把正负两个方向都钳在 ±24。
⑥ 深度小于等于 0 或为 NaN 视为无效输入，CoC 返回 0。
⑦ Kernel 的采样数随 |CoC| 的平方根增长：取 ceil(4×sqrt(|CoC|))，最少 1 个、最多 32 个，且不超过调用方给的 maxTaps。
⑧ Kernel 的权重平均分配并归一到 1，采样点在半径 |CoC|/2 的圆盘内铺开，负 CoC 与正 CoC 的核必须镜像对称。
⑨ Gather 以 Kernel 的采样点调用注入的采样函数并加权平均，采样函数的调用次数等于采样数。
⑩ Composite 以 |CoC|/24 作为模糊权重，在合焦像素与模糊像素之间逐通道线性插值；|CoC| 小于 1 像素时整像素保留原值。
⑪ HalfResScale 由构建配置决定且不可中途变更；半分辨率通道里的采样半径减半，换算回全分辨率后等效半径保持不变，全分辨率 12 像素的弥散圆在半分辨率通道里按 6 像素执行。
⑫ Focus 更新参数必须原子，读取方不能看到一半新一半旧的参数；其余计算不共享可变状态，同一个实例可以被多个渲染线程并发调用。

硬约束：单像素采样必须有上限，采样数不超过 32 个、总预算不超过 64；半分辨率换算必须与全分辨率结果一致；参数更新要么整体生效要么不生效。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死；并发与画质档位切换自行验证；只做本地实现。

## 运行方式

```bash
go build ./...
go vet ./...
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-b-19`；包名：`task`；实现文件：`coc_kernel_planner.go`；测试目录：`tests/`。
