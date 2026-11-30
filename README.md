# batch54-go-game-b-05

- 模块路径：`gsb/batch54-go-game-b-05`
- 包名：`task`
- 源文件：`ssao_kernel_sampler.go`

## 故障单

角色贴近墙面时屏幕四角出现一圈假暗角，运动镜头里暗部还会闪烁；美术把同一张贴图放到不同远平面的场景里对比，发现遮蔽范围整体缩水；复核同事还发现核每次重建都不同，前后两帧暗部形状对不上，半径调大之后屏幕边缘的遮蔽反而更少。定位到 gsb/batch54-go-game-b-05 的 ssao_kernel_sampler.go，对外类型 AoKernel，包名 task，需要补齐半球核生成、逐像素采样、半径缩放与保边模糊。

对外签名必须与下列写法逐字一致：

func NewAoKernel(cfg AoConfig) *AoKernel
func (k *AoKernel) BuildKernel(n int, seed uint64) error
func (k *AoKernel) KernelSize() int
func (k *AoKernel) KernelAt(i int) Vec3
func (k *AoKernel) Sample(depth []float32, normal []Vec3, uv Vec2) float64
func (k *AoKernel) Occlusion(radius float64) float64
func (k *AoKernel) RadiusScale() float64
func (k *AoKernel) Blur(kernel int, sigma, depthSigma float64)
func (k *AoKernel) BlurRadius() int
func (k *AoKernel) SetProjection(near, far float64)
func (k *AoKernel) SetSize(w, h int) error
func (k *AoKernel) Dims() (int, int)
func (k *AoKernel) Reset()
func (k *AoKernel) Stats() KernelStats

故障单列出的行为与边界：

1. 构造缺省分辨率 1 乘 1、视角 60 度、近远平面 0.1 与 100、半径 0.5；SetSize 要求宽高为正且像素总数不超过 4194304，否则返回 ErrSize，成功返回新的分辨率；视角只参与投影换算，不参与核生成。
2. BuildKernel 接受 1 到 64，超出返回 ErrKernelSize；第 i 个核向量为（cos 角度 乘 0.5，sin 角度 乘 0.5，0.8660254）再乘 i 加一除以 n，角度等于种子对 628 取余除以 100 再加 i 乘 2.399963，长度严格等于 i 加一再除以 n。
3. 相同种子重复构建得到逐分量相同的核，不同种子必须产生不同的核。
4. Sample 以 uv 定位像素，采样偏移按核向量 xy 分量乘 rpx 四舍五入取整，rpx 等于半径乘 RadiusScale 再乘短边的一半；邻域深度小于中心深度减 1e-4 且差值不超过两倍半径记为被遮蔽，返回一减被遮蔽比例，Stats.Samples 记录样本数。
5. Occlusion 返回当前遮蔽率乘半径再乘 RadiusScale 后钳制到 0 到 1；RadiusScale 等于远平面减近平面再除以远平面。
6. Blur 把核半径钳制为 1 到 9 的奇数，偶数向上取奇，越界取端点；sigma 非正取 1，depthSigma 非正取 0.02；BlurRadius 与 Stats 反映钳制后的结果。
7. 模糊按深度差拒绝跨边采样，邻域深度差超过 depthSigma 的像素不参与加权，避免前后景渗色。
8. SetProjection 仅在近平面大于零、远平面大于近平面且两者有限时生效并清空遮蔽图，非法输入被忽略并保留原值。
9. 像素深度达到或超过 0.9999 时视为远平面，直接返回 1.0 并跳过核采样，不得把天空当成可遮蔽的几何。
10. 法线长度为 0 时该像素返回 1.0 且不参与模糊累积，不能让无效数值扩散到整张遮蔽图。
11. 同一屏幕半径在不同远平面下换算出的世界采样半径必须按深度成比例，取样遮蔽率差异控制在百分之五以内。

并发与容量约束：采样阶段只读，核与遮蔽图由读写锁保护，每帧只重建一次核；单像素采样上限 64，表面像素总数上限 4194304。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过用例，不得按固定输入写死结果；并发与投影切换场景自行验证；实现只使用标准库并全部放在本模块内。

## 运行方式

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./...
```

测试文件位于 `tests/test_ssao_kernel_sampler_test.go`，包名同样为 `task`，通过 `impl "gsb/batch54-go-game-b-05"` 引用被测代码；只依赖标准库。
