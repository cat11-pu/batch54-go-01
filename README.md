# batch54-go-game-b-08

## 题面

延迟着色管线在 4K 夜间场景上线后出现两类问题：部分材质的法线在背面完全反向，墙面高光跑到了背光面；另一些材质把自发光塞进同一个渲染目标后，总位宽悄悄越过预算，显存占用比预估高了三分之一。更麻烦的是，热更新布局时读取方偶尔看到半新半旧的通道表，颜色空间标记也会丢失。问题集中在模块路径 gsb/batch54-go-game-b-08 的 gbuffer_layout_planner.go，类型名 GBufferTarget，包名 task，需要按下面的口径重做布局规划与法线、颜色打包。

关键签名如下：
func NewGBufferTarget(cfg GBufferConfig) *GBufferTarget
func (g *GBufferTarget) Plan(mats []Material) (Layout, error)
func (g *GBufferTarget) Publish(layout Layout) error
func (g *GBufferTarget) Current() Layout
func (g *GBufferTarget) Version() uint64
func (g *GBufferTarget) PackNormal(n Vec3) uint32
func (g *GBufferTarget) UnpackNormal(v uint32) Vec3
func (g *GBufferTarget) EncodeAlbedo(c Color, srgb bool) uint32
func (g *GBufferTarget) DecodeAlbedo(v uint32, srgb bool) Color
func (g *GBufferTarget) WriteMask(target int) uint8
func (g *GBufferTarget) BytesPerPixel() int
func (g *GBufferTarget) Validate(layout Layout) []string
func (g *GBufferTarget) BitsUsed(layout Layout) int

行为与边界：
① Plan 合并材质声明的通道，每个通道取所有材质中的最大位宽，按 albedo、normal、roughness、metallic、emissive、flags 的固定顺序装入 64 位目标，通道不得跨目标拆分。
② 某个通道在所有材质里都为 0 时不生成该通道；flags 通道恒为 16 位，始终参与打包。
③ 空材质列表返回 ErrNoMaterials，同名材质返回 ErrDuplicateMaterial，两种失败都返回空布局而不是部分结果。
④ albedo 与 normal 只接受 32 位，roughness 与 metallic 只接受 8 位，emissive 必须是 8 的倍数且不超过 64，否则返回 ErrInvalidChannelBits。
⑤ 所有通道位宽之和超过 128 位时返回 ErrBudgetExceeded 与空布局，不得静默截断或挤进额外目标。
⑥ PackNormal 把单位法线编码成两个 16 位八面体分量，输入先归一化，零向量按正 Z 处理；UnpackNormal 还原单位向量，往返夹角不超过 0.5 度。
⑦ 法线 (0,0,-1) 这类落在背面的输入，往返后仍指向原方向，不能解成 (0,0,1)；退化点附近也要保持稳定。
⑧ EncodeAlbedo 按 8:8:8:8 量化，alpha 固定为 255；srgb 为真时先做 sRGB 传递再量化，DecodeAlbedo 必须与之互逆，误差不超过一个量化步长。
⑨ Publish 先调用 Validate，问题列表非空时返回 ErrLayoutInvalid 且版本不变；成功后版本号加一，并以深拷贝方式保存布局。
⑩ 布局一旦发布不可原地修改：Current 返回深拷贝，调用方改动传入结构或返回值都不得影响已发布布局与写掩码。
⑪ 材质声明 sRGB 而布局声明线性时，Validate 必须报出色彩空间不匹配，并且该通道不得出现在已发布布局的写掩码里。
⑫ WriteMask 按通道语义位返回目标的写掩码，albedo 为 1、normal 为 2、roughness 为 4、metallic 为 8、emissive 为 16、flags 为 32，目标越界返回 0；BytesPerPixel 用已发布布局的总位宽向上取整到字节。

硬约束：总位宽与单目标 64 位是硬上限，任何规划都不许越界；发布路径必须整体替换并递增版本，读取方用原子指针拿到的布局必须自洽，不能看到部分更新的通道表。校验或规划失败时不得部分生效。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发发布与读取自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-game-b-08`，实现文件为 `gbuffer_layout_planner.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
