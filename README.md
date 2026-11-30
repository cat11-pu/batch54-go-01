# batch54-go-game-b-11

## 题面

开放世界场景里，级联阴影在镜头平移时边缘出现一像素宽的抖动，停下来后近处却仍然每帧重绘，远景的第三级反而长期不更新，树影边缘发糊。把平行光旋转十五度后，四级阴影贴图全部保留了旧方向，直到玩家走出加载区才恢复。性能采样显示，相机原地转身时阴影重绘次数没有下降，而真正需要刷新时又排不上。相关代码在模块路径 gsb/batch54-go-game-b-11 的 cascade_refresh_planner.go，类型名 CascadeTick，包名 task，需要重做跨帧刷新调度。

关键签名如下：
func NewCascadeTick(cfg CascadeConfig) *CascadeTick
func MakeTranslation(x, y, z float64) Matrix
func (c *CascadeTick) Split(ratios []float64) []Cascade
func (c *CascadeTick) Levels() int
func (c *CascadeTick) TexelSize(level int) float64
func (c *CascadeTick) SnapShift(level int, view Matrix) Vec2
func (c *CascadeTick) NeedsRedraw(level int, shift Vec2) bool
func (c *CascadeTick) MarkDirty(level int, reason Reason)
func (c *CascadeTick) Schedule(frame uint64) []int
func (c *CascadeTick) Interval(level int) uint64
func (c *CascadeTick) Stats() CascadeStats
func (c *CascadeTick) Reset()

行为与边界：
① Split 按严格递增的比例切分视锥，最后一项必须为 1，级数限制在 1 到 4，非法输入返回 nil 且保持原级数不变。
② Levels 返回当前级数；TexelSize 对第 0 到 3 级分别返回 1、2、4、8，非法级返回 0。
③ SnapShift 取视图矩阵的平移分量除以该级纹素尺寸，再取小数部分落到 [0,1)，整数格点位移必须归零。
④ 相机只旋转、不平移时，各级位移都是 (0,0)，调度不得因此触发任何重绘。
⑤ NeedsRedraw 累积位移，模长不足半个纹素时不重绘；跨过半个纹素才把该级置为待重绘并清空累计值。
⑥ 亚纹素位移需要跨帧累计，单帧只有 0.3 个格点时不能立刻重绘，连续累计越过阈值后才允许。
⑦ 默认刷新间隔按级为 1、2、3、4 帧，第 3 级最多等 4 帧；待重绘的级没到间隔不得提前调度，到了上限必须调度。
⑧ MarkDirty 显式置脏的级在下一帧立即进入调度，调度后清除脏标记并累加该级的重绘计数。
⑨ 平行光方向变化时必须让全部级联置脏，并在本帧全部进入调度，不能只依据相机位移判定。
⑩ Schedule 对同一帧只计算一次，重复调用返回同一结果；返回的级号按升序排列，便于逐级提交。
⑪ 累计位移、脏标记、上次重绘帧与统计跨帧保留；Reset 只清这些运行状态，不改变级数与刷新间隔。
⑫ 全部入口由同一把互斥锁串行化，Schedule 读到的累计位移与脏标记必须自洽，不能看到只更新了一半的级。

硬约束：级数最多 4 级，第 3 级的刷新间隔上限为 4 帧且不得晚于第 0 级；同一帧的调度结果只能计算一次并被复用；累计位移与脏标记跨帧保留，而每帧的调度结果必须整体替换，不能叠加两帧的调度。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发调度与跨帧累计自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-game-b-11`，实现文件为 `cascade_refresh_planner.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
