# 网关故障后的会话接管故障单

## 现象

跨区对局的网关凌晨发生主备切换，玩家在客户端看到三类异常：一类玩家的战斗输入在新网关上被判为过期，整局操作全部丢失；一类玩家重连后收到重复的技能确认，同一段补发消息播放了两遍；还有一类玩家拿着旧的重连令牌反复请求，结果会话被不断新建，段位与背包数据对不上。运维把范围收口到 `gsb/batch54-go-game-a-23` 模块的 `session_takeover_router.go`，包名 `task`，核心类型 `EpochClaim`，要求把会话接管、纪元栅栏、消息补发去重与接管记录持久化一次修好。

## 接口

调用方按以下签名使用：

- `NewEpochClaim(cfg RouterConfig) *EpochClaim`
- `Claim(sessionID, gatewayID, token string) (ClaimResult, error)`
- `Fence(sessionID string, epoch uint64) error`
- `Push(sessionID string, payload string) (uint64, error)`
- `Ack(sessionID string, seq uint64) error`
- `Pending(sessionID string, limit int) ([]Envelope, error)`
- `Release(sessionID string) error`
- `State(sessionID string) (SessionState, error)`
- `Epoch(sessionID string) (uint64, bool)`
- `Sessions() []SessionID`
- `Snapshot() []SessionRecord`
- `Restore(records []SessionRecord) error`

## 需要落地的行为

① Claim 首次为会话建立 epoch 1 并记录网关，Created 为 true；session、gateway、token 任一为空返回 ErrBadClaim，不能建立半条接管记录。

② 新令牌接管同一会话时 epoch 递增一，网关改为新网关，Created 为 false，会话总数保持不变。

③ 同一令牌再次 Claim 返回既有 epoch 与网关，不新建会话也不递增 epoch，令牌只能真正使用一次。

④ Fence 只接受当前 epoch；滞后于当前的写入返回 ErrStaleEpoch，超前返回 ErrFutureEpoch，两者都不能改变会话状态，原网关恢复后也不能反向夺回。

⑤ Push 按会话内自增序号入队，序号从 1 开始且不因确认而回退；空 payload 返回 ErrBadEnvelope，待补发条数达到 MaxPending 时返回 ErrPendingFull。

⑥ Pending 按 seq 升序返回未确认消息，limit 小于等于 0 时返回空，limit 大于待补发条数时返回全部；返回的都是副本。

⑦ Ack 只移除指定 seq，重复 Ack 保持幂等且不能让同一消息再次进入补发列表；已确认的最高连续 seq 写入 Acked。

⑧ Release 标记会话结束并清空待补发窗口，重复 Release 幂等；未知会话一律返回 ErrUnknownSession。

⑨ State 返回 Epoch、Gateway、Acked、Pending 条数与 Released 标志，读到的值必须与 Pending、Epoch、Sessions 的结果一致。

⑩ Sessions 按 sessionID 升序返回；Epoch 对未知会话返回 false。

⑪ Snapshot 按 sessionID 升序导出每条会话的 epoch、网关、连续确认位点、释放标志与待补发消息；Restore 用记录整体重建，记录里 epoch 为 0、session 为空或 seq 重复时返回 ErrBadRecord 且现有状态保持不变。

⑫ Snapshot 与 Pending 返回的都是深拷贝，外部修改字段或消息内容不能影响路由内部状态。

## 硬约束与验收

并发与原子性：Claim、Fence、Push、Ack、Release 会被多个网关连接并发调用，epoch 校验、序号分配与入队必须在同一临界区完成，同一会话不能出现重号，也不能出现旧 epoch 的写入夹在新 epoch 接管之间落库。快照与重启：Snapshot 与 Restore 必须能跨进程重建会话，恢复后的待补发窗口、连续确认位点与 epoch 必须逐项一致。幂等与顺序：同一令牌重复 Claim、重复 Ack、重复 Release 都必须幂等，补发严格按 seq 升序。验收：`go test ./...` 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发接管与重启恢复自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-game-a-23`
- 实现文件：`session_takeover_router.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`EpochClaim`
