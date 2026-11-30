# 角色骨骼链解算故障单

## 现象

新角色上线后，动画组在验收时发现三类问题：手臂伸向身体侧后方时整条手臂被拉长，关节位置出现明显断层；肩部限位设为跨越正负一百八十度的环绕区间后，正常抬手被判成越界，手臂直接夹到反方向；还有一个袖口骨节长度配成零，解算结果里出现一堆无法显示的坐标，角色整帧消失。渲染组把范围定在 `gsb/batch54-go-game-b-01` 模块的 `ik_chain_solver.go`，包名 `task`，核心类型 `IkChain`，要求把双骨解析解、链式迭代回退、关节限位与姿态快照一次修好。

## 接口

调用方按以下签名使用：

- `NewChain(joints []Joint) *IkChain`
- `JointCount() int`
- `ChainLength() float64`
- `SetTarget(t Vec3)`
- `Target() Vec3`
- `Solve(iters int, weight float64) (Pose, bool)`
- `SetLimit(i int, lo, hi Radian) error`
- `Limit(i int) (lo, hi Radian, ok bool)`
- `JointAngle(i int) (Radian, bool)`
- `Snapshot() ChainSnapshot`
- `Restore(s ChainSnapshot)`
- `Reset()`
- `End() Vec3`

## 需要落地的行为

① NewChain 复制传入的关节，最多保留 MaxJoints 个；JointCount 返回关节数量，ChainLength 返回除末端关节外各骨节长度之和。

② 根关节 0 锁定不可旋转，SetLimit(0,...) 返回 ErrRootLocked，JointAngle(0) 恒为 0；索引为负或超过关节数返回 ErrBadIndex。

③ SetLimit 的限位必须落在正负一百八十度以内，否则返回 ErrBadLimit；lo 不大于 hi 时为普通区间，lo 大于 hi 时只有跨正负一百八十度的环绕跨度不超过一百八十度才合法，否则返回 ErrBadLimit。

④ Limit(i) 返回已配置区间；未配置或索引越界返回 ok 为 false；配置成功后求解出的该关节角度不能越出区间。

⑤ SetTarget 与 Target 往返一致，设置目标只影响后续 Solve，不改变当前姿态、快照内容与已保存的目标副本。

⑥ 三关节两骨链走解析解：目标在可达范围内时 End 与目标误差不超过 1e-6，Reachable 为 true，全部角度都是有限值。

⑦ 四关节及以上走迭代回退：iters 为正时按迭代次数收敛，End 与目标误差不超过 0.01；相同输入两次求解（中间 Reset）得到的角度逐值相等。

⑧ 目标超出链长可达范围时不得拉伸骨节、不得输出 NaN，End 停在链能到达的最远点并返回 false；weight 为 0 时保持原姿态并返回 false。

⑨ 零长度骨节必须短路：链中存在 Length 为 0 的骨节时不得除零，输出角度保持有限，姿态按未解算处理。

⑩ Reset 把全部角度清零，End 回到沿正 X 轴的直链末端，其模长等于 ChainLength。

⑪ Snapshot 导出 JointCount、Angles 与 Target 的独立副本；Restore 用快照逐位恢复角度、目标与 End，同一快照可以重复复现完全相同的姿态。

⑫ Restore 收到 JointCount 与当前链不一致或 Angles 长度不符的快照时必须整体忽略，不能部分写入把姿态弄坏。

## 硬约束与验收

并发与原子性：同一角色的姿态会被渲染线程与动画线程同时读取，Solve 写入角度时必须与 JointAngle、End、Snapshot 的读取互斥，读到的角度、末端与快照必须来自同一帧，不能拼出半新半旧的姿态。快照与重启：Snapshot 与 Restore 必须逐位可复现，恢复后再次求解要与恢复前完全一致。上限与性能：单条链最多 64 个关节，解算复用预分配草稿缓冲，单次 Solve 的分配量不能随迭代次数线性增长。验收：`go test ./...` 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发读取与快照恢复自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-b-01`
- 实现文件：`ik_chain_solver.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`IkChain`
