# batch54-go-game-b-02

- 模块路径：`gsb/batch54-go-game-b-02`
- 包名：`task`
- 源文件：`cloth_constraint_solver.go`

## 故障单

美术在披风验收时连续两天报同一个现象：角色跑动四十帧之后整块布料被拉成一条竖线，钉在肩部的顶点也跟着整体下滑；另一块一列多行的飘带在第一步就出现整片无效数值，随后同一张网格里所有顶点都被污染，画面直接黑屏。定位结论指向 gsb/batch54-go-game-b-02 的 cloth_constraint_solver.go，对外类型 ClothMesh，包名 task，需要补齐网格初始化、定点子步、三类距离约束与球面碰撞。

对外签名必须与下列写法逐字一致：

func NewCloth(w, h int, spacing float64) *ClothMesh
func (c *ClothMesh) Step(dt float64) Stats
func (c *ClothMesh) AddPin(idx int) error
func (c *ClothMesh) SetCollider(s Sphere)
func (c *ClothMesh) Constrain(iters int)
func (c *ClothMesh) Positions() []Vec3
func (c *ClothMesh) Velocities() []Vec3
func (c *ClothMesh) ApplyImpulse(idx int, v Vec3) error
func (c *ClothMesh) Reset()
func (c *ClothMesh) IsPinned(idx int) bool
func (c *ClothMesh) PinCount() int
func (c *ClothMesh) VertexCount() int
func (c *ClothMesh) ConstraintCount() int
func (c *ClothMesh) ConstraintIDs() []int
func (c *ClothMesh) Iterations() int

故障单列出的行为与边界：

1. 构造按行优先生成 w 乘 h 个顶点，第 r 行第 c 列顶点的初始位置为 (c 乘 spacing, r 乘 spacing, 0)；宽、高或 spacing 非正时返回 nil，顶点总数超过 4096 返回 nil，恰好 4096 个仍然有效。
2. AddPin 对合法索引返回 nil 并记录钉扎位置；重复钉扎同一顶点返回 ErrPinDuplicate；负数与越界返回 ErrIndexOutOfRange，且不改变已钉扎集合与计数。
3. 钉扎顶点在每一次 Step 之后必须逐坐标保持钉扎时的取值，不允许被距离约束投影带走。
4. Step 内置沿 z 轴负方向、加速度 9.8 的重力，并使用 1/120 秒定点子步，每帧先用 dt 乘 120 四舍五入取整再截断到 4；Stats.Substeps 返回实际执行的子步数，没有丢弃时 Stats.Dropped 为零。
5. 单帧 dt 超出四个子步的预算时只积分四个子步，剩余时间累加进 Stats.Dropped，顶点位移保持有界。
6. 约束按结构、剪切、弯曲三类生成：结构取水平与垂直相邻，剪切取每格两条对角线，弯曲取隔一个顶点的水平与垂直对；三乘三网格共 26 条，ConstraintIDs 从 0 连续升序，求解顺序也按该顺序固定。
7. 弯曲约束依赖三角形法线，三个顶点共线导致面积为零时必须跳过该三角形并沿用上一有效法线，且不得向任何顶点写入无穷大或无效数值。
8. Constrain 把迭代次数钳制在 1 到 8，Iterations 返回本次实际迭代次数。
9. ApplyImpulse 把速度增量叠加到指定顶点，越界返回 ErrIndexOutOfRange；Reset 把位置恢复为初始网格、速度清零并保留现有钉扎。
10. SetCollider 设置球面碰撞体，Step 之后所有顶点到球心的距离不得小于半径，容差 1e-6；半径非正时视为清除碰撞体。
11. 所有对外坐标与速度必须是有限值，钉扎、碰撞与约束三者同时生效时也不得出现无效数值。

并发与容量约束：网格状态由读写锁保护，Positions 与 Velocities 在读锁内取快照并返回副本，外部改写返回值不得影响内部数据；Step、AddPin、Reset、ApplyImpulse 之间互斥，多个读取者可以并发。单网格顶点上限 4096，单帧子步上限 4，两者都不可绕过。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过用例，不得按固定输入写死结果；并发与恢复场景自行验证；实现只使用标准库并全部放在本模块内。

## 运行方式

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./...
```

测试文件位于 `tests/test_cloth_constraint_solver_test.go`，包名同样为 `task`，通过 `impl "gsb/batch54-go-game-b-02"` 引用被测代码；只依赖标准库。
