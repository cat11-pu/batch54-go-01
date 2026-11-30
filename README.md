# 回放倍速与事件合并故障单

## 现象

赛事回放上线后，运营收到两类反馈：把倍速拉到八倍时，同一输出帧里的技能、位移、击杀提示顺序错乱，先出现的位移被排到击杀之后；另一头，连续高倍速播放十几分钟后，画面里的角色位置和进度条对不上，越到后面偏差越大，暂停再继续也修不回来。值班同学定位到 `gsb/batch54-go-game-a-22` 模块的 `replay_fastforward_sync.go`，包名 `task`，核心类型 `PlaybackRate`，要求把倍速档位、游标推进、事件合并与漂移重同步一次补齐。

## 接口

调用方按以下签名使用：

- `NewPlaybackRate(cfg ReplayConfig) *PlaybackRate`
- `Open(replayID string, duration time.Duration, events []FrameEvent) error`
- `Close(replayID string) error`
- `Seek(replayID string, to time.Duration) (SeekResult, error)`
- `SetRate(replayID string, rate float64) error`
- `Rate(replayID string) float64`
- `Step(replayID string, dt time.Duration) ([]FrameEvent, error)`
- `Pause(replayID string) error`
- `Resume(replayID string, at time.Time) error`
- `Drift(replayID string) time.Duration`
- `Cursor(replayID string) time.Duration`
- `Resyncs(replayID string) int`
- `State(replayID string) (PlaybackState, error)`

## 需要落地的行为

① Open 注册回放：ID 为空、总时长非正、事件时间越界或未按时间升序都返回 ErrBadReplay，且不能留下半注册记录；同一 ID 重复 Open 返回 ErrReplayExists。

② 新开回放的游标为 0、倍率为 1、处于播放态；Cursor、Rate 与 State 三者读到的值必须一致。

③ Seek 只接受零到总时长之间的位置，越界返回 ErrSeekRange 且游标不变；合法 Seek 返回结果里的 Cursor 等于目标位置，Keyframe 等于目标位置之前最近一个关键帧的时刻，没有关键帧时取 0。

④ Step 每次推进 dt 乘以当前倍率的虚拟时长，游标不得超过总时长；返回本输出帧内 At 落在旧游标之后、新游标之前并包含新游标边界的事件，按时间升序，同一时刻保持原有先后。

⑤ Step 不得重复投递已经输出过的事件；到达末尾后继续 Step 返回空结果且游标停在总时长，不能报错。

⑥ dt 小于等于 0 返回 ErrBadStep，游标与事件序列都不变。

⑦ Pause 之后 Step 不推进游标也不产生事件，State 的 Playing 为 false；重复 Pause 保持幂等。

⑧ Resume 从当前游标继续，恢复后 Step 只能输出尚未投递的事件，不能从头重播。

⑨ SetRate 只接受配置里 AllowedRates 精确列出的档位，非预设倍率返回 ErrBadRate，当前倍率保持原值，不能四舍五入到邻近档位。

⑩ 切换倍率时以当前游标之前最近的关键帧重算基准，重算不能改变已经投递的事件集合；高倍速下同一输出帧合并多个事件时，输出顺序必须严格按事件时间递增，不能按事件类型分组。

⑪ 倍率换算产生的累计漂移不得超过单个输出帧时长；一旦超出必须插入一次重同步，把漂移归零并让 Resyncs 加一。

⑫ Close 移除回放后所有查询返回 ErrUnknownReplay，再次 Open 同一 ID 可以重新开始；所有返回的事件切片都是副本，外部修改不影响内部状态。

## 硬约束与验收

并发与原子性：Step、Seek、Pause、SetRate 会被播放线程与拖动进度条的连接并发调用，游标推进与事件摘除必须在同一临界区完成，同一事件只能被投递一次，不能出现游标前进了但事件丢失或重复的情况。幂等与顺序：重复 Pause、重复 Resume、重复 Seek 到同一位置都必须幂等，事件输出顺序严格按记录时间。上限：单次输出帧的漂移不得超过 FrameDuration，超出必须重同步，不能靠放大帧长绕开。验收：`go test ./...` 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发与长时间高倍速播放自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-22`
- 实现文件：`replay_fastforward_sync.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`PlaybackRate`
