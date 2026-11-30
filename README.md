# batch54-go-safety-d-18

## 题面

一台批处理节点的冻结运维连续三次失败：脚本先写根节点的 cgroup.freeze，再逐个写子节点，但回收侧看到根节点的 events 已是 frozen=1 就宣布整棵树停稳，实际子组里的进程仍在跑；超时中止之后又有子组保持冻结，业务恢复后卡住；解冻脚本把 0 写进所有节点后直接返回成功，可有些节点的事件迟迟没有回到 0。现场落在 gsb/batch54-go-safety-d-18 的 cgroup_freezer_orchestrator.go：包名 task，核心类型 FreezeCycle，要求把逐节点收敛、部分冻结超时与中止回滚重新做对。

对外签名保持如下，不得改名：

- func NewFreezeCycle(c Controller) *FreezeCycle
- func (c *FreezeCycle) Enumerate(root string) ([]Node, error)
- func (c *FreezeCycle) Freeze(path string) (CycleID, error)
- func (c *FreezeCycle) Status(path string) (FreezeStatus, error)
- func (c *FreezeCycle) AwaitConverged(id CycleID, d time.Duration) error
- func (c *FreezeCycle) Thaw(path string) error
- func (c *FreezeCycle) Abort(id CycleID) error
- func (c *FreezeCycle) Cycles() []CycleID
- func (c *FreezeCycle) Nodes(id CycleID) []string

Controller 接口由外部注入，用于列出子节点、写入冻结标记与读取事件文件。

具体故障与边界如下：

① Enumerate 按父先子后的顺序遍历整棵子树，并为每个节点填充 Parent 与 Level；根节点不存在返回 ErrNoSuchNode。
② Freeze 收到空路径返回 ErrInvalidPath；每次成功调用分配从 1 开始单调递增的新周期编号，重复冻结同一路径也分配新编号。
③ Freeze 先枚举整棵子树，再按父先子后的顺序逐个节点写入冻结标记，不得只写根节点就返回成功。
④ Status 每次调用都重新读取各节点的 events 文件，禁止使用缓存；全部 frozen=1 为 frozen，部分为 partial，全为 0 为 thawed。
⑤ 只要还有一个子节点没有写成功，就不得报告整棵树收敛；根节点冻结成功不代表整棵子树收敛，必须逐个读取子节点事件。
⑥ AwaitConverged 在给定时限内轮询全部节点，全部 frozen=1 返回 nil；未知周期返回 ErrUnknownCycle。
⑦ 时限耗尽仍有节点未收敛时返回 ErrPartialFreeze，并在状态里保留已经收敛的节点子集，便于回收侧定位卡住的子组。
⑧ Abort 必须把本周期写过的全部节点连同根节点一起解冻，不得留下半冻结子树；未知周期返回 ErrUnknownCycle。
⑨ Thaw 按子先父后的顺序写解冻标记，写完后回读每个节点的 events 确认 frozen 回到 0，仍为 1 时返回 ErrStillFrozen，写入调用返回成功不能作为解冻完成的依据。
⑩ Nodes 返回本周期写过的节点路径并按升序排列；Cycles 只返回仍可继续操作的周期编号。
⑪ 并发与原子性：同一路径同时只允许一个进行中的周期；Freeze 中途写失败必须回滚已经写过的节点并返回错误；Status 与 Thaw 不得用上一次的读取结果互相覆盖。

硬约束：顺序语义方面，冻结严格父先子后、解冻严格子先父后，任何顺序颠倒都会被回收侧观测到；快照恢复方面，编排器重启后 Cycles 为空，未完成的周期不得被当成已收敛，状态只能来自当次重新读取的 events。验收要求：go test ./... 的 15 条用例全部通过，不得修改或跳过用例、不得按固定输入写死；超时、回滚与并发路径需要自行验证；只允许使用标准库并在本地完成。

## 运行方式

模块路径 `gsb/batch54-go-safety-d-18`，源文件 `cgroup_freezer_orchestrator.go`，包名 `task`。

在包目录执行：

```bash
go test ./...
```
