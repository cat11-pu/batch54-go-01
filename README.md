# 题面

竞速关卡的路面在镜头拉远时出现整片闪烁，护栏纹理在斜视角下变成一条糊带；性能面板显示某些像素的采样次数从 2 次直接跳到 48 次，而另一些本应各向同性的表面却只采样一次、结果全黑。还有玩家反馈天空盒在接缝处有一道细线，换到镜像寻址后细线位置又变了。渲染组怀疑足迹长短轴的判断、tap 数量上限和寻址收边没有统一规则，需要一套可预测的采样方案。

问题落在 `gsb/batch54-go-game-b-16` 的 `aniso_footprint_planner.go`（包名 `task`，类型 `SampleFootprint`）。请补齐并保持以下签名逐字一致：

- `NewSampleFootprint(maxAniso int) *SampleFootprint`
- `Footprint(dudx, dudy, dvdx, dvdy float64) Ellipse`
- `Lod(e Ellipse) float64`
- `AnisoRatio(e Ellipse) float64`
- `Taps(e Ellipse, maxAniso int) []Tap`
- `ClampRatio(r float64, max float64) float64`
- `WrapUV(uv Vec2, mode WrapMode) Vec2`
- `TapBudget(ratio float64) int`
- `Cost() int`
- `Stats() FootprintStats`
- `Reset()`

行为与边界要求：
1. `Footprint` 由 2×2 UV 导数矩阵构造采样椭圆，长轴与短轴分别为矩阵奇异值的较大者与较小者。
2. 短轴不低于 0.5 纹素；长轴与短轴都按纹素为单位记录，长轴不因短轴下限被压缩，`Degenerate` 仅在四个导数全为 0 时为真。
3. 四个导数全为 0 时返回退化标记，各向异性比为 1，并且只安排一次各向同性采样。
4. `Lod` 取长轴以 2 为底的对数，结果不小于 0；`AnisoRatio` 返回长轴除以短轴（短轴先按 0.5 下限处理）。
5. 长短轴相等时 `AnisoRatio` 返回 1，`Taps` 只产生 2 个采样点，权重各为 0.5。
6. `ClampRatio` 把比值夹到 1 到 max 之间，max 小于 1 时按 1 处理，max 超过 16 时按 16 处理。
7. `TapBudget` 返回 `2*ceil(ratio)`，最少 2 个、最多 32 个；`Taps` 的实际数量必须与之一致。
8. 各向异性比超过 `maxAniso` 时按上限截断，采样数仍不超过 32 次；LOD 取短轴对应的级别。
9. `Taps` 的采样点沿长轴均匀分布，相邻 tap 间距相等并覆盖整个椭圆长轴，按位置升序返回，权重之和为 1，单次调用最多 32 个 tap，超过时收敛到上限而不是拒绝。
10. `WrapUV` 在 `WrapRepeat` 下取小数部分到 [0,1)，负坐标也要落回单位方形；`WrapClamp` 夹到 [0,1]，`WrapMirror` 按周期 2 做三角反射，接缝两侧保持连续。
11. `Cost` 返回累计采样数，`Stats` 累计 `Footprint` 调用次数与 `Taps` 产生的采样数，`Reset` 清零。
12. 计算过程为纯函数、不共享可变状态，可被多个渲染线程并发调用；仅有计数按原子量累加。

硬约束：
- 并发与原子性：`Footprint`、`Lod`、`Taps` 对同一输入必须返回相同结果，计数累加不得丢失。
- 资源上限：每次采样不超过 32 个 tap，各向异性比不超过 16，超出时截断而非拒绝。
- 寻址连续性：三种寻址模式在整数边界与接缝处必须连续，不能产生突跳。

验收方式：在包根目录执行 `go test ./...`，15 条测试必须全部通过。不得修改或跳过测试，不得按固定输入写死结果；并发场景需自行验证。只做本地实现，仅使用 Go 标准库。

## 运行方式

模块路径 `gsb/batch54-go-game-b-16`，包名 `task`，被测文件 `aniso_footprint_planner.go`。在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
