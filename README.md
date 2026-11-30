视频云客户反馈码率告警失真：某路 1080p 输出实际只有 900kbps，面板却显示瞬时码率归零；另有两条轨道在同一毫秒写入样本时，聚合值随写入顺序变化；没有配置目标码率的测试轨也弹出了偏差告警。统计逻辑集中在 gsb/batch54-go-game-c-11 的 bitrate_window_meter.go，类型名为 RateWindow，包为 task。

关键签名如下：

```go
func NewRateWindow(cfg MeterConfig) *RateWindow
func (m *RateWindow) AddSample(s Sample) error
func (m *RateWindow) Window(track string, span time.Duration) (Rate, bool)
func (m *RateWindow) Check(track string, span time.Duration) (Alarm, bool)
func (m *RateWindow) SetTarget(track string, bps int64) error
func (m *RateWindow) SetAlarmBand(low, high float64) error
func (m *RateWindow) Reset(track string) error
func (m *RateWindow) Aggregate() Rate
func (m *RateWindow) Snapshot() MeterSnapshot
func (m *RateWindow) Restore(s MeterSnapshot) error
```

Sample 带轨道名、时间戳、字节数与时长；轨道名为空或字节数为负返回 ErrInvalidSample，时长非正返回 ErrZeroDuration。统计只支持 1s、10s、60s 三个窗口，其余跨度直接返回 false；样本时长只用于合法性校验，不参与码率分母，窗口码率一律按窗口秒数计算。逐条行为如下：

① 窗口以全局最新样本时间为 now，区间左开右闭；落在 now 减 span 时刻的样本属于窗外，更旧的样本不计入；now 取所有轨道样本时间的最大值，而不是墙钟时间。
② 码率为窗口内字节数乘 8 除以窗口秒数；窗口内无样本但轨道存在时仍返回 true 与零字节；Rate 的 Samples 为窗口内样本条数，Bytes 为字节合计。
③ 每轨样本环有容量上限，超出淘汰最旧样本；早于 60s 的样本直接丢弃并计入 Dropped；容量按轨道独立计算，淘汰只影响本轨。
④ 乱序样本只在保留范围内有序重排，不得改变同刻样本的相对先后语义。
⑤ 同一时间戳多轨样本参与聚合时结果必须与加入顺序无关，不得后写覆盖先写；聚合按轨道求和后再计算码率。
⑥ Aggregate 返回最近一秒全部轨道合计的字节、样本数与码率，无样本时返回零值，不产生除零。
⑦ 未设目标码率的轨道只报码率不参与偏差计算，不得除零或产生告警。
⑧ SetTarget 的 bps 为负返回 ErrInvalidTarget，0 表示撤销目标。
⑨ SetAlarmBand 要求 0 小于等于 low 且 low 小于 high，high 必须为正，否则 ErrInvalidBand；滞回带以比率为单位，不是绝对码率。
⑩ 偏差比率为当前码率减目标再除以目标；上穿 high 触发告警，回落到 low 以内才解除，中间区间保持原状态；告警状态按轨道独立保存。
⑪ Reset 清空该轨样本、目标与告警状态，不影响其他轨道，重置后全局丢弃计数不回溯。
⑫ Snapshot 保留全部样本环、目标、告警状态、滞回带与丢弃计数；Restore 后窗口与告警状态一致，快照必须深拷贝样本切片，恢复后追加样本不得污染快照来源，非法快照返回 ErrSnapshotInvalid。

验收：在包目录执行 go test ./...，15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；只做本地实现，不引第三方依赖。

## 运行方式

模块路径 `gsb/batch54-go-game-c-11`，包名 `task`，入口文件 `bitrate_window_meter.go`。

在包含 `go.mod` 的目录下执行：

```bash
go test ./...
```

共 15 条测试，应全部通过；也可先执行 `go build ./...` 与 `go vet ./...` 检查编译与静态问题。
