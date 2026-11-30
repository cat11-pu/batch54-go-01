直播转播的 24 帧片源要插到 48 帧输出，上线后导播发现两类问题：慢动作段落里画面整体后移约半帧，长时间播出后音画逐渐不同步；另外编码器偶发卡顿时，同一时隙既收到合成帧又触发超时，输出里出现重复帧。编排逻辑集中在 gsb/batch54-go-game-c-09 的 interpolation_job_planner.go，类型名为 SynthJob，包为 task。

关键签名如下：

```go
func NewSynthJob(cfg PlannerConfig) *SynthJob
func (p *SynthJob) Configure(src, dst Rational) error
func (p *SynthJob) SubmitSource(f SourceFrame) error
func (p *SynthJob) NextSlot() (Slot, bool)
func (p *SynthJob) Complete(jobID uint64, f SynthFrame) error
func (p *SynthJob) Fail(jobID uint64, reason string) error
func (p *SynthJob) SetInFlight(n int) error
func (p *SynthJob) SetTimeout(d Rational) error
func (p *SynthJob) Tick(now Rational) int
func (p *SynthJob) Snapshot() PlanSnapshot
func (p *SynthJob) Restore(s PlanSnapshot) error
```

时隙与权重都用约分后的有理数表示，分母恒为正，零值一律写成 0/1；Slot 的 PTS 与 Blend 都必须约分到最简，比较时用交叉相乘而不是浮点。逐条行为如下：

① Configure 要求源、目标帧率分子分母均为正且目标严格大于源，否则 ErrInvalidRate；已有源帧后再改帧率返回 ErrConfigLocked。
② SubmitSource 的 PTS 必须严格递增：重复返回 ErrDuplicatePTS，回退返回 ErrOutOfOrder，非法返回 ErrInvalidSource。
③ 时隙时刻由目标时基的整数分子推导并约分，不得用浮点累加；PTS 与源帧相等的时隙直出，Kind 为 SlotDirect，左右帧号相同，权重 0/1；例如源 24、目标 48 时第 1 个时隙为 1/48 秒。
④ 落在两源帧之间的时隙派发合成任务，Kind 为 SlotSynth，权重为左帧到右帧的线性占比，任务号从 1 递增。
⑤ 目标时隙恰好落在两源帧正中时参考帧的选择必须稳定且可复现，不得在两个源帧之间来回抖动。
⑥ 前后源帧未到齐时 NextSlot 返回 false 且不推进时隙号，补帧后从原时隙继续。
⑦ 在飞任务数达到上限时新的合成时隙返回 false 且不占号，被拒绝的时隙在容量释放后必须还能取到，不能跳过；SetInFlight 只接受正整数，否则 ErrInvalidInFlight。
⑧ Complete 校验任务号与时隙号，未知任务返回 ErrUnknownJob，不匹配返回 ErrJobMismatch；同一时隙只能发布一次。
⑨ Fail 不丢时隙：按最近源帧回退为直出并发布，失败任务释放额度，回退帧沿用该时隙的呈现时间，不得改变时间轴。
⑩ 合成完成与超时落在同一 tick 时以一个结果为准，不得既发合成帧又发回退帧，该时隙的超时计数不得增加。
⑪ Tick 使超时任务回退发布并返回过期数，任务超时时刻为时隙呈现时间加超时值，now 达到或超过即过期，过期只发生一次；SetTimeout 只接受正有理数，否则 ErrInvalidTimeout。
⑫ 30/1.001 这类时间基长时间运行不得累积漂移，末时隙与理论值偏差为零；Snapshot 保留时隙游标、在飞任务与已发布结果，Restore 后任务可继续完成，已发布时隙仍可查询，重复发布返回错误。

验收：在包目录执行 go test ./...，15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；时基一律用整数运算，禁止用浮点近似；只做本地实现，不引第三方依赖。

## 运行方式

模块路径 `gsb/batch54-go-game-c-09`，包名 `task`，入口文件 `interpolation_job_planner.go`。

在包含 `go.mod` 的目录下执行：

```bash
go test ./...
```

共 15 条测试，应全部通过；也可先执行 `go build ./...` 与 `go vet ./...` 检查编译与静态问题。
