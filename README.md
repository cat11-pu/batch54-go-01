# BGP 路由抖动的连续时间罚分衰减、抑制与重用双阈值及最长抑制封顶

- 模块路径：`gsb/batch54-go-safety-c-17`
- 包名：`task`
- 文件：`bgp_flap_damper.go`
- 核心类型：`RoutePenalty`

## 题面

城域网出口连续两晚出现路由抖动：同一条前缀在上游邻居之间反复撤销与恢复，BGP 进程因为反复计算被压满，业务侧看到的是大面积丢包；手工加静态策略拒绝之后，抖动邻居和正常邻居被一起压制，恢复时又要人工逐条放开。路由抖动抑制逻辑要在 gsb/batch54-go-safety-c-17 的 bgp_flap_damper.go 里重做，包名 task，核心条目类型 RoutePenalty，对外行为以该文件导出的名字为准。

网络侧统计显示，抖动集中在少数前缀上，单个邻居每分钟可撤销数十次；抑制策略由运维按出口分组下发，阈值会在故障期间临时下调。既要避免正常邻居被连坐，也要保证被抑制的邻居在最长抑制期内不会因为罚分自然衰减而提前回流，否则抖动路由会再次注入，形成第二轮风暴。

对外接口：

```go
func NewDamper(cfg DamperConfig) *Damper
func (d *Damper) Penalize(prefix string, neighbor string, now time.Time) (float64, error)
func (d *Damper) Decay(prefix string, neighbor string, now time.Time) float64
func (d *Damper) State(prefix string, neighbor string, now time.Time) (DampState, error)
func (d *Damper) SetThresholds(suppress float64, reuse float64) error
func (d *Damper) Reusable(prefix string, neighbor string, now time.Time) bool
func (d *Damper) MaxSuppressUntil(prefix string, now time.Time) time.Time
func (d *Damper) Reset(prefix string, neighbor string) bool
func (d *Damper) Dashboard() []DampState
func (d *Damper) Stats() DamperStats
func (d *Damper) Snapshot() DamperSnapshot
func (d *Damper) Restore(s DamperSnapshot) error
```

行为与边界如下：

1. Penalize 遇到空前缀或空邻居返回 ErrBadKey，合法调用每次累加 PenaltyPerFlap 并返回累加后的罚分。
2. 罚分按半衰期做连续时间的指数衰减，任意时刻的罚分只取决于上次记账的值与经过时间，既不按事件次数扣减，也不做线性扣减。
3. 衰减在查询时惰性计算，经过时间为负按零处理，罚分只减不增。
4. 罚分达到 SuppressThreshold 进入抑制，同时记录抑制起点与最长抑制截止时刻，分别落在 Since 与 ReuseAt。
5. 抑制期内即使罚分已经衰减到 ReuseThreshold 以下也不恢复，必须等最长抑制期结束后才允许重用。
6. 未抑制条目在罚分低于 ReuseThreshold 时可以重用；Reusable 对从未记账的条目返回 true。
7. SetThresholds 要求 suppress 大于 reuse 且 reuse 为正，否则返回 ErrBadThreshold；调低阈值对已有条目立即生效。
8. MaxSuppressUntil 返回该前缀下所有被抑制邻居中最晚的截止时刻，没有则返回零值。
9. 同一前缀的不同邻居分别记账，Dashboard 聚合按最严处理：任一邻居被抑制则聚合为抑制，罚分取最大值，不得合并成一个计数器。
10. Reset 删除单条记录并返回删除前是否存在；每个邻居的条目上限为 MaxEntries，超限时淘汰已经重用且罚分最低的条目。
11. 并发约束：按前缀与邻居分片，读取使用快照，多个协程同时记账不得丢失罚分，也不得重复计数。
12. 恢复约束：Snapshot 与 Restore 保存罚分、抑制起点与截止时刻，重启后按经过时间续算衰减，结果与不重启一致。

验收要求：go test ./... 的 15 条用例必须全部通过；不得修改测试、跳过用例或按固定输入写死结果；并发与重启后的状态自行验证；实现只允许使用 Go 标准库，只做本地代码实现。

## 运行方式

在任务包目录执行：

```bash
go test ./...
```

只使用 Go 1.23 标准库，不需要额外依赖。
