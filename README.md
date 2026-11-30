# batch54-go-game-b-04

- 模块路径：`gsb/batch54-go-game-b-04`
- 包名：`task`
- 源文件：`froxel_fog_integrator.go`

## 故障单

夜间关卡上线之后雾气在镜头前分层跳动：角色走近光源时整片雾突然变黑，转场切换相机之后画面还拖着一层旧雾；同一个世界点沿深度方向缓慢移动时，雾量又在切片边界来回抖动；白天场景的远景雾又完全不显色，值班同学怀疑上限校验被绕过。定位到 gsb/batch54-go-game-b-04 的 froxel_fog_integrator.go，对外类型 FroxelVolume，包名 task，需要补齐体积尺寸、指数切片、光源注入、前向积分与历史重投影。

对外签名必须与下列写法逐字一致：

func NewFroxelVolume(cfg FroxelConfig) *FroxelVolume
func (v *FroxelVolume) Resize(w, h, d int) error
func (v *FroxelVolume) Dims() (int, int, int)
func (v *FroxelVolume) SliceOf(z float64) int
func (v *FroxelVolume) SliceBoundary(i int) float64
func (v *FroxelVolume) Inject(l Light, froxel int) error
func (v *FroxelVolume) Scatter(froxel int) Color
func (v *FroxelVolume) Density(froxel int) float64
func (v *FroxelVolume) InjectCount() int
func (v *FroxelVolume) Integrate(step float64) Stats
func (v *FroxelVolume) Sample(world Vec3) Color
func (v *FroxelVolume) Commit(frame uint64)
func (v *FroxelVolume) Frame() uint64
func (v *FroxelVolume) Reproject(prevView, view Matrix) bool
func (v *FroxelVolume) HistoryWeight() float64

故障单列出的行为与边界：

1. 构造缺省体积 160 乘 90 乘 64、近平面 1、远平面 256；Resize 要求三轴都为正且分别不超过 160、90、64，否则返回 ErrVolumeSize，成功则按新尺寸重建全零数据。
2. 深度按指数分布：第 i 条边界等于近平面乘远平面与近平面之比的 i 比 d 次方，SliceOf 返回该深度所在的切片，低于近平面归零，达到或超过远平面归最高切片。
3. SliceBoundary 的首条边界等于近平面，最后一条等于远平面，中间严格递增。
4. froxel 下标按切片乘高加纵坐标再乘宽加横坐标排列；Inject 把光源颜色乘强度累加到该 froxel 的散射，把光源密度累加到消光，越界返回 ErrFroxelRange。
5. 单帧注入上限为 256，第 257 次返回 ErrLightBudget，被拒绝的次数计入 Stats.Clipped。
6. Integrate 沿切片前向积分：每个切片的散射与消光取该切片内全部 froxel 之和，单片贡献为散射乘一减 exp 负消光乘步长再除以消光，消光为零时取散射乘步长；透射率逐片累乘，颜色按透射率加权累加，Alpha 为一减透射率；Stats 返回 froxel 总数、注入数与切片数；步长非正时返回零值状态且不改动已有积分结果。
7. Sample 用世界点的深度定位切片，返回该切片的积分颜色与 Alpha。
8. 某个 froxel 的散射与消光同时为零时必须返回全零颜色，不允许除零产生无效数值。
9. Commit 推进帧号；提交之后的积分结果仍然可以被读取，直到下一次积分覆盖为止。
10. Reproject 在两帧视图矩阵逐元素差不超过 1e-6 时返回真并把历史权重置为 0.9；相机切换导致视锥没有交叠时返回假、历史权重归零并按当前帧全量积分。
11. 世界点恰好落在两条切片的边界上时固定归属低索引一侧，跨边界连续移动时相邻采样的雾量差不超过一个切片。

并发与容量约束：体积数据双缓冲，读写锁保证读路径共享、写路径独占，Commit 之后旧缓冲只接收读取；单帧注入上限 256，三轴上限 160、90、64 不可绕过。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过用例，不得按固定输入写死结果；并发与相机切换场景自行验证；实现只使用标准库并全部放在本模块内。

## 运行方式

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./...
```

测试文件位于 `tests/test_froxel_fog_integrator_test.go`，包名同样为 `task`，通过 `impl "gsb/batch54-go-game-b-04"` 引用被测代码；只依赖标准库。
