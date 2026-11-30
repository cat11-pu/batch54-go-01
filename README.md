# batch54-go-game-a-11

- 模块路径：`gsb/batch54-go-game-a-11`
- 包名：`task`
- 实现文件：`leaderboard_decay_scheduler.go`
- 入口类型：`DecayClock`

## 题面

排行榜的周期衰减结算上线两晚连出事故：值班同学把同一时段的结算重跑了一遍，第二天整批玩家的分数比预期低了将近一倍，冲榜的玩家集体来投诉；另外几个已经掉到分数下限的老号，分数还在继续往下走，账上甚至出现了负分。原先负责这块的同学已经离职，仓库里只剩 gsb/batch54-go-game-a-11 下的 leaderboard_decay_scheduler.go，包名 task，入口类型 DecayClock，现在要把这套按周期扣分的榜单结算补齐。

需要保留的公开接口如下，签名必须与调用方一致：

NewDecayClock(cfg DecayConfig) *DecayClock
Schedule(boardID string, period time.Duration, rate int) error
Track(boardID, playerID string, activeAt time.Time) error
SetScore(boardID, playerID string, score int) error
Score(boardID, playerID string) (int, error)
SetFloor(boardID string, floor int) error
Floor(boardID string) int
Sweep(boardID string, now time.Time) ([]DecayEvent, error)
Resume(boardID, playerID string, at time.Time) (int, error)
History(boardID, playerID string, limit int) ([]DecayEvent, error)
Boards() []string
EventsSince(boardID string, since time.Time) []DecayEvent

DecayConfig 保留 DefaultPeriod 与 DefaultRate 两个字段；DecayEvent 保留 BoardID、PlayerID、Periods、Delta、ScoreAfter、At 六个字段，Delta 记为正数表示扣掉的分值。

结算行为需要满足下面这些点：

一、未登记的榜单上调用 Track、SetScore、Score、SetFloor、Sweep、Resume、History 一律返回 ErrNotScheduled；同一榜单重复 Schedule 返回 ErrBoardExists。
二、period 必须大于零，rate 必须大于零，否则分别返回 ErrInvalidPeriod 与 ErrInvalidRate。
三、Track 为玩家建立档案，初始分数为零，并记录活跃时间；同一玩家重复 Track 视为刷新活跃时间，不重置分数。
四、SetScore 只接受非负分数，负数返回 ErrInvalidScore；对没有建立档案的玩家返回 ErrUnknownPlayer，Score 同样返回 ErrUnknownPlayer。
五、SetFloor 设置的下限必须非负，否则返回 ErrInvalidFloor；没有设置下限时 Floor 返回零。
六、Sweep 按每个玩家最近活跃时间到 now 之间的完整周期数扣分，每个周期扣 rate 分，一次 Sweep 可以叠加多个周期，事件里带上周期数、扣减量、结算后分数与结算时刻。
七、不活跃时长恰好等于一个周期时必须扣减一次，不足一个周期不扣；这条要和第六条的叠加规则同时成立。
八、一次 Sweep 产生的多条事件按玩家编号升序排列；分数已经扣到榜底时不再继续扣，也不再产生新的衰减事件。
九、同一个 now 重复调用 Sweep 必须幂等，第二次返回空事件且分数不再变化，事件账本也不能出现重复记录。
十、History 按时间从新到旧返回该玩家的衰减事件，limit 大于零时最多返回 limit 条。
十一、Resume 表示玩家重新活跃，返回当前分数并刷新活跃时间，不补回历史扣分。
十二、EventsSince 返回结算时刻不早于 since 的全部事件，供对账程序使用。

对账同事还提了两条口径：Resume 与 History 对没有建立档案的玩家同样返回 ErrUnknownPlayer；Boards 返回的榜单编号按字典序排列，方便和报表逐行比对。

硬约束有两条：同一榜单上的 Track、SetScore、Sweep 会被多个 goroutine 并发调用，分数与事件账本不能出现重复扣减或错乱；结算的幂等性与事件顺序必须稳定，不允许依赖调用先后。

验收方式：在仓库根目录执行 go test ./...，15 条测试必须全部通过；不得修改或跳过测试，也不得针对固定输入写死返回值；并发与重复结算的行为请自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
go test ./... -count=1
```

测试文件位于 `tests/test_leaderboard_decay_scheduler_test.go`，通过 `impl "gsb/batch54-go-game-a-11"` 导入被测包。
