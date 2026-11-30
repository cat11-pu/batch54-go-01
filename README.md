# 多声道下混矩阵路由与逐块矩阵乘

## 题面

节目送审时，5.1 素材转成立体声后的电平比原始工程高了将近 4 dB，人声台词的 LFE 低频还整段消失；同一份素材换到另一台机器上，输出又变成了整体发闷、动态被压扁。回放记录显示，下混矩阵在行增益超过上限时没有归一，dialnorm 被套上了默认值，输出软限在刚好等于满刻度时也误触发。工程在 gsb/batch54-go-game-c-04 的 downmix_matrix_router.go 里，类型是 DownmixMatrix，包名 task，导出面已经定好，需要把行为补齐。

关键导出面如下：

```go
func NewDownmixMatrix() *DownmixMatrix
func (m *DownmixMatrix) ConfigureLayout(in, out Layout) error
func (m *DownmixMatrix) SetCoefficient(inCh, outCh string, v float64) error
func (m *DownmixMatrix) SetLfeGain(db float64) error
func (m *DownmixMatrix) SetDialnorm(lkfs int) error
func (m *DownmixMatrix) ProcessBlock(in, out [][]float32) error
func (m *DownmixMatrix) LatencySamples() int
func (m *DownmixMatrix) RowGains() []float64
func (m *DownmixMatrix) InputChannels() []string
func (m *DownmixMatrix) OutputChannels() []string
func (m *DownmixMatrix) Snapshot() DownmixSnapshot
func (m *DownmixMatrix) Restore(s DownmixSnapshot) error
```

现场确认的行为清单：

一、配置布局时输入声道数允许 1 到 8、输出允许 1 到 6，声道名只认 L、R、C、LFE、Ls、Rs、Lb、Rb；未知名字返回 ErrUnknownChannel，重复名字返回 ErrDuplicateChannel，数量越界返回 ErrChannelCount。

二、默认路由矩阵：输出布局里有同名声道时直达系数为 1.0；C 按 0.7071 平分到 L 和 R；Ls 只进 L、Rs 只进 R，系数同为 0.7071；Lb 与 Rb 各按 0.5 同时进 L 和 R；LFE 默认静音。

三、SetCoefficient 的两个声道名必须已经在当前布局里，否则返回 ErrUnknownChannel；系数取值范围是 -4 到 4，越界返回 ErrCoefficientRange，同一对声道重复设置以后一次为准。

四、SetLfeGain 允许 -60 到 0 dB，越界返回 ErrLfeGainRange，线性值取十的负六十分之一次方；输入布局里不含 LFE 声道时，LFE 增益不得影响任何输出行的求和与缩放结果。

五、每输出行的系数绝对值和上限是 3.0，超过时整行按比例缩放到 3.0；RowGains 返回缩放之后每行的实际系数和。

六、环绕声道 Ls、Rs、Lb、Rb 的贡献要经过 24 个样本的相移延迟；输入布局含环绕声道且输出含 L 或 R 时 LatencySamples 返回 24，否则返回 0。

七、SetDialnorm 接受 -40 到 -10 的 LKFS，越界返回 ErrDialnormRange；换算出的增益是 lkfs 加 31 后截断到 -12 到 0 dB；没有调用过 SetDialnorm 时增益保持 0 dB，不允许套用任何默认响度。

八、ProcessBlock 要求输入行数等于输入声道数、输出行数等于输出声道数、所有行等长且非空，否则返回 ErrBlockShape；未配置布局时返回 ErrNotConfigured。

九、输出先按行做矩阵乘求和，再乘 dialnorm 增益，最后过软限：绝对值不超过 1 的样本原样输出，绝对值超过 1 时按符号保留 2 减去绝对值倒数，正好等于 1 的样本不得被压。

十、布局与系数的变更只在块边界原子生效，ProcessBlock 不可重入；块中途到达的变更只能影响下一块，当前块的输出必须完整使用旧系数。

十一、快照要保留尚未生效的系数变更与 dialnorm 状态，恢复时版本不符返回 ErrSnapshotVersion；恢复后继续处理的结果必须和快照时刻一致。

十二、同一块里各行样本数必须一致，浮点累加顺序固定为输入声道顺序，不允许因为遍历 map 打乱顺序而出现逐块漂移。

硬约束：ProcessBlock 与配置变更可能由不同协程发起，块内看到的布局与系数必须是同一代快照，不能出现半更新的行；行归一、LFE 增益、dialnorm 与软限的顺序固定为：求和、归一、LFE 与 dialnorm 增益、软限。单块处理只允许按行按样本做一次线性扫描，声道总数上限 8 进 6 出。

验收：go test ./... 的 15 条用例必须全部通过，不许改测试、不许跳过、不许按固定输入写死；块边界切换与恢复场景自行验证，只做本地实现，不引入任何外部依赖。

## 模块与运行方式

- 模块路径：`gsb/batch54-go-game-c-04`
- 包名：`task`
- 源码文件：`downmix_matrix_router.go`
- 测试目录：`tests/`

在包根目录（本 README 所在目录）执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
