# batch54-go-game-a-12

- 模块路径：`gsb/batch54-go-game-a-12`
- 包名：`task`
- 实现文件：`achievement_snapshot_store.go`
- 入口类型：`ProgressSnapshot`

## 题面

成就系统停服回档之后接连被投诉：同一个击杀计数在回档后涨了两次，早就领过的首通奖励又变成可领状态，客服只能一个个手改数据；更糟的是清理旧快照的定时任务删掉了一份还挂在回档链上的快照，三个玩家的进度再也对不上。这批进度还会被关卡结算和排行系统直接读取，回档之后两边数字对不上，运营已经不敢再放新活动。代码在 gsb/batch54-go-game-a-12 下的 achievement_snapshot_store.go，包名 task，入口类型 ProgressSnapshot，现在要把快照、差量与回档这条链路补完。

需要保留的公开接口如下，签名必须与调用方一致：

NewProgressSnapshot(storeID string) *ProgressSnapshot
Ensure(playerID string) error
Increment(playerID, key string, delta int) (int, error)
Take(playerID string, at time.Time) (SnapshotView, error)
Diff(baseID, nextID string) (SnapshotDiff, error)
Merge(playerID string, delta SnapshotDiff) error
Restore(playerID, snapshotID string) error
Prune(keep int) (int, error)
Verify(snapshotID string) error
Claim(playerID, key string) error
Counters(playerID string) (map[string]int, error)
Version(playerID string) uint64
SnapshotIDs(playerID string) []string
Link(parentID, childID string) error

SnapshotView 保留 SnapshotID、PlayerID、At、Version、Counters、Claimed 六个字段；SnapshotDiff 保留 BaseID、NextID、Version、Changes 四个字段；CounterChange 保留 Key、From、To 三个字段。

进度行为需要满足下面这些点：

一、Ensure 建立玩家档案且重复调用保持幂等；没有档案的玩家在 Take、Increment、Merge、Restore、Claim 上返回 ErrUnknownPlayer。
二、Increment 累加计数器并返回新值；差值为零或会把计数压成负数时返回 ErrInvalidDelta，计数保持原样。
三、Take 生成快照，版本号从 1 开始每次加 1，快照里的计数器与奖励标记都是副本，调用方改动返回值不影响库内状态。
四、Diff 只输出 From 与 To 不同的键，按字典序排列，版本取较新快照的版本；任一份快照不存在返回 ErrUnknownSnapshot，两份快照不属于同一玩家返回 ErrInvalidDelta。
五、Merge 把 Changes 里的增减量叠加到目标玩家当前计数上，整批校验通过才落盘，中途失败不能留下半份数据；合并成功后玩家版本变成差量版本。
六、Merge 必须拒绝版本回退，差量版本低于玩家当前版本时返回 ErrVersionConflict，所有计数保持原样。
七、Claim 记录奖励已领取，重复领取返回 ErrAlreadyClaimed。
八、Restore 把计数器回退到快照时刻的取值，但不得把已经领取的奖励标记改回未领取。
九、Prune 对每个玩家只保留最新 keep 份快照，keep 小于 1 返回 ErrInvalidKeep，并返回实际删除份数；仍被回档链引用的快照不能删。
十、Verify 校验快照存在且内容完整，编号不存在返回 ErrUnknownSnapshot。
十一、SnapshotIDs 按版本升序返回玩家快照编号；Version 返回玩家当前版本。
十二、Link 登记回档链上的父子引用，子快照版本必须大于父快照，否则返回 ErrInvalidDelta。

硬约束有两类：同一玩家会被多个 goroutine 同时 Take，版本号与快照编号必须唯一且单调，不能出现两份同版本快照；回档与差量合并必须原子提交，失败时计数器、奖励标记、版本三者都不能出现一半新一半旧的状态。

对账同事还补了两条口径：快照编号在同一个存储实例里全局唯一，跨玩家也不能撞号；Counters 返回的是计数器副本，调用方改完再读不能看到自己刚才的改动。

验收方式：在仓库根目录执行 go test ./...，15 条测试必须全部通过；不得修改或跳过测试，也不得针对固定输入写死返回值；并发与回档行为请自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
go test ./... -count=1
```

测试文件位于 `tests/test_achievement_snapshot_store_test.go`，通过 `impl "gsb/batch54-go-game-a-12"` 导入被测包。
