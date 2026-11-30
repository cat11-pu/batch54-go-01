# 语音通道噪声抑制增益控制层

## 题面

深夜直播混音台切到语音通道后，现场同事听到背景噪声在每个词尾突然弹回，像有节奏的呼吸；同一段素材换一台机器导出却又正常。回听记录显示，抑制增益控制层对外部语音概率的判定过宽，相邻两块之间的增益跳变没有任何限速，档位调整和瞬态能量同时到达时也看不出谁先谁后。现场只能临时把抑制关掉，客户要求当天给出可复现的修复。

控制层在 gsb/batch54-go-game-c-02 的 suppression_gain_governor.go 里，类型是 SuppressionBand，包名 task，导出面已经定好，内部行为需要补齐：

```go
func NewSuppressionBand(cfg GovernorConfig) *SuppressionBand
func (b *SuppressionBand) BandCount() int
func (b *SuppressionBand) FrameCount() uint64
func (b *SuppressionBand) CurrentGains() []float32
func (b *SuppressionBand) SetPreset(p Preset) error
func (b *SuppressionBand) SetBandCount(n int) error
func (b *SuppressionBand) SetGainFloor(db float64) error
func (b *SuppressionBand) SetMaxStep(db float64) error
func (b *SuppressionBand) SetHysteresis(low, high float64) error
func (b *SuppressionBand) PushGains(noiseDB, speechProb []float32) ([]float32, error)
func (b *SuppressionBand) OnTransient(energyDB float64) error
func (b *SuppressionBand) Bypass(on bool) error
func (b *SuppressionBand) Snapshot() GovernorSnapshot
func (b *SuppressionBand) Restore(s GovernorSnapshot) error
func (b *SuppressionBand) Reset() error
```

现场确认的行为清单：

一、频带数合法区间是 8 到 64，配置里给 0 时按 16 处理，越界返回 ErrBandCount；切换成功后 BandCount 立刻反映新值，增益包络按新带数重建并回到下限。

二、档位 Low、Mid、High 的默认下限分别是 -6、-12、-18 dB，未知档位返回 ErrInvalidPreset；SetGainFloor 允许 -60 到 0 dB，越界返回 ErrInvalidFloor，设置后覆盖当前档位下限。

三、PushGains 要求噪声估计与语音概率两段切片的长度都等于当前带数，否则返回 ErrLengthMismatch。

四、语音概率必须落在 0 到 1 之间且不能是 NaN，否则返回 ErrInvalidProb；校验失败时既不能推进块号，也不能改动包络。

五、每调用一次 PushGains 恰好推进一块，返回的切片与带数等长，取值落在当前下限与 0 dB 之间，顺序与带序一致。

六、语音存在判定带滞回：概率升过上限进入语音态，降到下限以下退出语音态，概率正好等于上限或下限时保持上一块的状态，不允许在阈值上抖动。

七、每块每带的增益变化不超过 SetMaxStep 给定的分贝数，合法区间 0.1 到 24，越界返回 ErrInvalidStep；步长限制对上升和下降两个方向都生效。

八、语音态的目标增益是 0 dB，非语音态的目标是当前下限；包络初始值等于下限，任何一块都不会超过 0 dB，也不会低于下限。

九、OnTransient 收到外部瞬态能量，NaN 或无穷返回 ErrInvalidEnergy；命中的那一块整带直通，同一块内既收到瞬态又收到档位变更时，瞬态直通优先，新档位从下一块开始生效。

十、Bypass(true) 期间无论概率与噪声如何，每带输出都是 1.0 线性增益；旁路期间包络冻结，Bypass(false) 之后从冻结值继续按步长推进。

十一、快照带版本号，恢复时版本不符返回 ErrSnapshotVersion，恢复要还原当前增益、帧计数与待处理的瞬态标记；Reset 清空帧计数并把包络重置到下限。

硬约束：PushGains 与 Snapshot 可能被不同协程交替调用，同一块内读到的状态必须一致，不能出现只更新了一半的增益切片；恢复必须精确到块，恢复之后下一块的输出要和快照时刻的下一块逐带相同。单块处理只允许按带数线性扫描，带数上限 64，禁止在块内排序或分配与带数无关的大对象。

验收：go test ./... 的 15 条用例必须全部通过，不许改测试、不许跳过、不许按固定输入写死；并发与恢复场景自行验证，只做本地实现，不引入任何外部依赖。

## 模块与运行方式

- 模块路径：`gsb/batch54-go-game-c-02`
- 包名：`task`
- 源码文件：`suppression_gain_governor.go`
- 测试目录：`tests/`

在包根目录（本 README 所在目录）执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
