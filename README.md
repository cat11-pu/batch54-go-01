# NTP 时钟驯服的 panic 阈值边界、step 与 slew 分流及 holdover 外推

- 模块路径：`gsb/batch54-go-safety-c-16`
- 包名：`task`
- 文件：`ntp_clock_discipline.go`
- 核心类型：`ClockStep`

## 题面

交易撮合集群在上周的一次参考源切换后出现了时间事故：本地时钟先是被一个异常的偏移样本直接拨快了两秒，随后又在保持状态里缓慢倒退，成交顺序校验因此失败，风控把整批订单拦了下来。NTP 时钟驯服逻辑要在 gsb/batch54-go-safety-c-16 的 ntp_clock_discipline.go 里重做，包名 task，核心时钟类型 ClockStep，对外行为以该文件导出的名字为准。

根因初步定位在三处：panic 阈值被写成大于等于，边界样本被误拒；缓慢修正过程中收到新样本时把起算时刻重置，同一段偏移被修正两次；失去参考源后外推方向没有约束，时钟出现回退。机房侧要求任何一次判定都不能打乱已经对外发布的时间戳顺序，切换参考源期间也必须保持单调，驯服逻辑与上层时间戳生成器共用同一个读路径，不允许读到半更新的基准与偏移组合。

对外接口：

```go
func NewDiscipline(cfg DisciplineConfig) *ClockStep
func (c *ClockStep) Validate() error
func (c *ClockStep) Sample(offset, delay time.Duration, now time.Time) (Action, error)
func (c *ClockStep) Step(target time.Time) error
func (c *ClockStep) Slew(rate float64, until time.Time) error
func (c *ClockStep) SlewRate() float64
func (c *ClockStep) Now() time.Time
func (c *ClockStep) Drift() float64
func (c *ClockStep) InHoldover() bool
func (c *ClockStep) EnterHoldover(now time.Time) error
func (c *ClockStep) ExitHoldover(offset time.Duration) error
func (c *ClockStep) Snapshot() ClockSnapshot
func (c *ClockStep) Restore(s ClockSnapshot) error
```

行为与边界如下：

1. Validate 要求 PanicThreshold 大于零、StepThreshold 不小于零且不大于 PanicThreshold、MaxSlewPPM 在零到五百之间、SlewWindow 大于零，否则返回 ErrBadConfig。
2. Sample 的 delay 为负返回 ErrBadSample，时钟保持不变。
3. 偏移绝对值等于 PanicThreshold 时仍可驯服，超过阈值哪怕一纳秒就返回 ErrPanic，时钟保持不变。
4. 偏移绝对值不超过 StepThreshold 时执行 Step，返回 ActionStep，Now 立即跳到修正后的时刻。
5. 偏移超过 StepThreshold 但未到 panic 阈值时改走 Slew，速率等于偏移量除以 SlewWindow 折算的百万分率，方向取偏移符号，返回 ActionSlew。
6. 速率统一钳制在正负 MaxSlewPPM 之内，由样本推导的速率与手动 Slew 传入的速率共用同一钳制。
7. 缓慢修正进行中收到新样本时，在既有进度上叠加修正，保留已经修正的量，不重置起算时刻，也不能把新旧速率相加。
8. Now 的读路径不加锁，用原子基准时刻加累计修正，并发读到的值必须一致。
9. EnterHoldover 让时钟进入保持状态，Drift 返回 HoldoverDriftPPM；重复进入返回 ErrHoldover，且不得改写已经记录的漂移率与进入时刻。
10. 保持状态下 Sample 返回 ErrHoldover；ExitHoldover 传入的偏移要按 panic 阈值重新判定，超限则拒绝并继续留在保持状态；保持期间的外推时间不得回退。
11. ExitHoldover 的小偏移直接应用；Snapshot 与 Restore 保存配置、基准时刻与保持状态，重启后 Now 与 Drift 与重启前一致，重启前后的单调性不能断档。

验收要求：go test ./... 的 15 条用例必须全部通过；不得修改测试、跳过用例或按固定输入写死结果；并发与重启后的状态自行验证；实现只允许使用 Go 标准库，只做本地代码实现。

## 运行方式

在任务包目录执行：

```bash
go test ./...
```

只使用 Go 1.23 标准库，不需要额外依赖。
