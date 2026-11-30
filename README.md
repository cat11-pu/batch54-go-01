# 流式变声的帧调度：整数跳距推导、重叠拼接与尾帧冲刷（gsb/batch54-go-game-c-01）

## 题面

配音流水线切到实时变声之后，质检在一次直播里发现两条问题：女声升调后句子越说越短，男声降调后尾音被吞掉，同一句话在软解与硬解两条链路上的输出长度还对不上；重新连接以后变声器又回到原始音高，之前设置的半音数直接丢失。研发把缓冲打印出来才看清，分析窗与合成跳距是拿浮点比例直接推的，边界上多补了整窗零，比例切换又立刻作用在当前帧上。这套流式变声的帧调度要重写，落在 gsb/batch54-go-game-c-01 的 pitch_shift_scheduler.go，包名 task，主类型 ShiftFrame，只做本地实现，不引入标准库以外的依赖。

对外签名必须逐字一致：

```go
type ShiftConfig struct {
	WindowSize   int
	SearchRadius int
	MaxPending   int
}

type ShiftSnapshot struct {
	WindowSize   int
	SearchRadius int
	MaxPending   int
	Ratio        float64
	Pending      int
	Frames       uint64
	JoinOffset   int
}

func NewShiftFrame() *ShiftFrame
func (s *ShiftFrame) Configure(cfg ShiftConfig) error
func (s *ShiftFrame) Write(pcm []int16) error
func (s *ShiftFrame) Read(dst []int16) (int, error)
func (s *ShiftFrame) SetRatio(semitones float64) error
func (s *ShiftFrame) Flush() error
func (s *ShiftFrame) PendingSamples() int
func (s *ShiftFrame) Snapshot() ShiftSnapshot
func (s *ShiftFrame) Restore(snap ShiftSnapshot) error
func (s *ShiftFrame) Ratio() float64
func (s *ShiftFrame) WindowSize() int
func PitchFactor(semitones float64) float64
```

行为与边界：

① Configure 校验：窗长必须是 2 的幂且落在 [64,4096]，搜索半径落在 (0, 窗长/4]，MaxPending 必须为正；任一不满足返回 ErrInvalidConfig 且保持原配置不变。
② 未配置时 Write、Read 返回 ErrNotConfigured，配置之前不会产生任何输出。
③ Write 把样本追加到待处理缓冲，PendingSamples 返回尚未消费的样本数，多次写入累加。
④ 待处理样本数加上本次写入超过 MaxPending 时返回 ErrBufferFull，缓冲内容与计数都不改变。
⑤ 累积到一整窗即产生可用输出；Read 在输出未就绪时返回 0 与 nil，绝不阻塞等待。
⑥ Read 写入 dst 的样本数不超过 dst 长度，返回的 n 就是本次实际取走的样本数。
⑦ 分析窗与合成跳距用整数推导，比例为 0 时输出与输入的样本数相等，整条流不改变时长。
⑧ SetRatio 的范围是 [−12,+12] 半音，超出或 NaN 返回 ErrRatioOutOfRange；PitchFactor 按 2^(semitones/12) 换算。
⑨ 比例变更只在下一次分析帧边界生效：已经进入当前分析帧的样本仍按旧比例合成，新比例从下一帧起点开始作用；没有进行中的分析帧时立即生效。
⑩ Flush 处理残留：分析窗只剩不足半窗时按实际长度补零，输出样本数必须与写入的样本数一致，不能多补一整窗。
⑪ 重叠搜索出现多个相同最大相关偏移时取偏移较小者，同样的输入连续两次必须给出相同结果。
⑫ Snapshot 记录残留窗、上一帧基音周期、比例与上一次拼接偏移；Restore 校验字段后整体恢复，非法快照返回 ErrInvalidSnapshot。

硬约束：Write 与 Read 可能在不同协程并发调用，跨调用的残留窗与上一帧基音周期必须一致，计数更新要原子；快照恢复必须回到写入时的残留量与比例；待处理缓冲与搜索半径都有上限。

验收：`go test ./...` 共 15 条必须全过；不得修改测试、跳过测试或按固定输入写死；并发与断线恢复自行验证；只做本地实现。

## 运行方式

```bash
go build ./...
go vet ./...
go test ./... -count=1
```

模块路径：`gsb/batch54-go-game-c-01`；包名：`task`；实现文件：`pitch_shift_scheduler.go`；测试目录：`tests/`。
