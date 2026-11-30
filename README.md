# batch54-go-game-b-03

- 模块路径：`gsb/batch54-go-game-b-03`
- 包名：`task`
- 源文件：`ssr_water_tracer.go`

## 故障单

水面关卡在黄昏场景里出现明显错位：角色脚下的倒影整块偏黑，靠近岸边的像素还把天空深度当成实体命中，反射贴图与水面完全对不上；相机切换远近平面之后旧反射又整整残留一帧，观感像拖影。定位到 gsb/batch54-go-game-b-03 的 ssr_water_tracer.go，对外类型 ReflectionRay，包名 task，需要补齐屏幕空间步进、厚度校验、立方体回退与代际失效。

对外签名必须与下列写法逐字一致：

func NewReflectionRay(cfg TracerConfig) *ReflectionRay
func (r *ReflectionRay) Trace(origin, dir Vec3, maxDist float64) Hit
func (r *ReflectionRay) SetDepthPyramid(levels []PyramidLevel)
func (r *ReflectionRay) SetThickness(t float64)
func (r *ReflectionRay) Thickness() float64
func (r *ReflectionRay) Validate(h Hit) bool
func (r *ReflectionRay) Fallback(h Hit, cube CubemapSample) Color
func (r *ReflectionRay) Budget(taps int) error
func (r *ReflectionRay) Generation() uint64
func (r *ReflectionRay) SetProjection(near, far float64) error
func (r *ReflectionRay) CacheSize() int
func (r *ReflectionRay) Taps() int
func (r *ReflectionRay) Invalidate()

故障单列出的行为与边界：

1. 构造之后代际为零、像素缓存为空、采样计数为零；配置里的厚度非正时取 0.5，采样上限缺省为 48，近远平面缺省为 0.1 与 100。
2. Budget 接受 1 到 48，超出返回 ErrTapBudget，小于 1 返回 ErrInvalidBudget，成功后立即作用于后续步进。
3. SetDepthPyramid 要求每一级的最小与最大深度长度都等于该级宽高各自加一除二后相乘，且后一级宽高为前一级的一半向上取整；合法时整表替换、代际加一并清空像素缓存，不合法时整次调用被忽略、代际保持不变。
4. Trace 把起点当作屏幕空间点，起点 xy 为归一化屏幕坐标、z 为归一化深度；采样次数取当前预算与 48 的较小值，步长为最大距离除以采样次数并等距前进；采样点任一分量越出 0 到 1 立即停止并判为未命中；采样块下标按纵坐标除二乘每行块数再加横坐标除二取得。
5. 命中条件是采样深度不小于该保守块的最小深度且不大于最大深度加厚度；命中时 Hit 为真，UV 与 Depth 为命中采样点，BackDepth 为该块最大深度。
6. 未命中时 Hit 为假、UV 为零值；Taps 记录本次实际执行的采样次数，命中提前结束时只计已经执行的次数；命中结果写入以命中像素为键的像素缓存，CacheSize 返回当前帧的条目数，Invalidate 或投影变化时清空。
7. Validate 是纯函数：Hit 为假返回假，命中且前后深度差不超过厚度返回真，深度为非有限值返回假；Fallback 在未命中且立方体样本有效时返回样本颜色，样本无效时返回不透明黑，命中有效时返回零值颜色表示无需回退。
8. SetProjection 要求近平面大于零、远平面大于近平面且两者有限，否则返回 ErrInvalidProjection；成功时代际加一并清空像素缓存。
9. 起点深度已经等于远平面且方向与视平面平行时直接判为未命中并走立方体回退，不得把天空深度当作实体命中。
10. 步进采样落在物体背面、采样深度与该处最大深度之差超过厚度阈值时判为穿透，必须继续步进直到预算耗尽或命中，不得把背面当作反射来源。
11. 步进期间代际被外部更新时本次结果作废，按未命中返回并走立方体回退，避免把错位采样写进水面。

并发与容量约束：读写锁保护金字塔、代际与像素缓存，多个查询共享只读的金字塔快照，写路径只在帧边界独占；像素缓存条目数不得超过表面像素总数，单次步进采样不超过 48。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过用例，不得按固定输入写死结果；并发与相机切换场景自行验证；实现只使用标准库并全部放在本模块内。

## 运行方式

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./...
```

测试文件位于 `tests/test_ssr_water_tracer_test.go`，包名同样为 `task`，通过 `impl "gsb/batch54-go-game-b-03"` 引用被测代码；只依赖标准库。
