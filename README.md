# 隔行场流到逐行帧的场对装配

## 题面

转播车把隔行信号切成逐行时，导播发现慢动作里每一帧都比声音早出半个场，奇偶场的上下关系还偶尔被装反；收尾按停止键时，残留的单场既没有出现在输出里，也没有计入任何丢弃统计，值班同事只能手工翻日志对账。装配器在 gsb/batch54-go-game-c-05 的 field_pair_assembler.go 里，类型是 FieldPair，包名 task，导出面已经定好，需要把行为补齐。

关键导出面如下：

```go
func NewFieldPair(cfg AssemblerConfig) *FieldPair
func (a *FieldPair) PushField(f Field) error
func (a *FieldPair) NextFrame() (Frame, bool)
func (a *FieldPair) SetPairTolerance(d time.Duration) error
func (a *FieldPair) SetOrphanPolicy(p OrphanPolicy) error
func (a *FieldPair) Flush() int
func (a *FieldPair) PendingFields() int
func (a *FieldPair) LastFramePTS() int64
func (a *FieldPair) FrameCount() int64
func (a *FieldPair) Reset() error
func (a *FieldPair) Snapshot() AssemblerSnapshot
func (a *FieldPair) Restore(s AssemblerSnapshot) error
```

现场确认的行为清单：

一、场时间戳以 90kHz 为单位，必须大于等于 0，否则返回 ErrInvalidPTS；输入场的 PTS 必须非递减，允许相等，出现回退返回 ErrPTSOrder。

二、SetPairTolerance 允许 1 到 100 毫秒，越界返回 ErrToleranceRange，内部按四舍五入换算成 90kHz 的 tick 数。

三、SetOrphanPolicy 只接受 OrphanRepeat 与 OrphanDrop，未知取值返回 ErrOrphanPolicy。

四、上场与下场只有在时间戳差的绝对值不超过容差时才能配对，差值恰好等于容差也算配对成功；配对成功后帧 PTS 取两场 PTS 之和除以 2 并向下取整。

五、待配对场按奇偶最多各留一个，PendingFields 永远不大于 2；同奇偶的场不能互相配对，同奇偶新场到达时，旧场立即按孤立策略结算，新场继续等待。

六、另一种孤立情形是奇偶相反但时间戳差超过容差：旧场按孤立策略结算，新场留下等待下一位配对者。

七、OrphanRepeat 会用残留场复制出一场凑成合成帧，合成帧的 PTS 直接取残留场的 PTS，Synthesized 置真；OrphanDrop 直接丢弃残留场并把它计入丢弃数。

八、NextFrame 按帧生成的先后顺序取走最早的一帧，没有帧时返回 false；FrameCount 统计已经生成的帧，包含合成帧；LastFramePTS 报告最近一次被取走的帧的 PTS，还没取走过时是 0。

九、Flush 结算全部残留场并返回丢弃数，调用之后 PendingFields 必须为 0；OrphanDrop 下残留的单场每一个都计入这次返回的丢弃数。

十、输出帧 PTS 必须单调不减；若算出的中点小于上一帧的 PTS，就把它抬到上一帧的 PTS，不允许倒序输出。

十一、快照包含待配对场、尚未取走的帧队列、上一帧 PTS 与各类计数，恢复时版本不符返回 ErrSnapshotVersion；恢复后继续推进的结果必须和快照时刻完全一致。

硬约束：PushField 与 NextFrame 可能由取流和出帧两条协程交替调用，同一次 PushField 内部看到的待配对场与队列必须是同一份状态，不能出现半配对；Flush 与 PushField 并发时必须靠同一条互斥边界串行化，Flush 返回之后不允许再有残留场冒出。容量上限是每个奇偶各一个待配对场，超出时必须先结算旧场再接收新场；单次 PushField 只允许常数次比较，不允许遍历整个队列。

验收：go test ./... 的 15 条用例必须全部通过，不许改测试、不许跳过、不许按固定输入写死；并发与快照恢复场景自行验证，只做本地实现，不引入任何外部依赖。

## 模块与运行方式

- 模块路径：`gsb/batch54-go-game-c-05`
- 包名：`task`
- 源码文件：`field_pair_assembler.go`
- 测试目录：`tests/`

在包根目录（本 README 所在目录）执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
