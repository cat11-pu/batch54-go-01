# batch54-go-game-a-09

模块路径：`gsb/batch54-go-game-a-09`
包名：`task`
源文件：`realm_transfer_guard.go`

## 题面

周五凌晨跨服迁移批次出了事故：一名角色的十件资产在第 7 件落地时目标服报错，结果目标服留下半个角色和六件资产，源服角色还停留在只读状态；同一张目标服票据被重放，目标服凭空多出第二个角色；被冻结的源服角色在迁移期间仍能完成交易和邮件，交易记录还混进了迁移包。运维还发现迁移期间的角色数据存在两份互相矛盾的快照，谁也判断不了哪一份才是最终状态。客服收到大量回档请求，要求先从服务端把资格校验与落地流程彻底修好。

请修复 gsb/batch54-go-game-a-09 中的 realm_transfer_guard.go，包名 task，迁移作业记录类型为 TransferJob，由 TransferGuard 负责编排与状态流转。关键入口：
NewTransferGuard(cfg TransferConfig, clock func() time.Time) *TransferGuard
Apply(playerID, fromRealm, toRealm string) (TransferJob, error)
Freeze(jobID string) error
Carry(jobID string, assets []AssetRef) (CarryResult, error)
Commit(jobID, targetTicket string) error
Abort(jobID, reason string) error
Status(jobID string) (JobState, error)
SourceWritable(playerID string) bool
Assets(jobID string) ([]AssetRef, error)
Transfer(jobID string) (TransferJob, error)

行为要求：
① Apply 校验玩家与服务器编号：空玩家返回 ErrInvalidPlayer，空服务器返回 ErrInvalidRealm，源服与目标服相同返回 ErrSameRealm。
② 迁移冷却未结束时再次申请返回 ErrCooldown；目标服已有居民与在途作业合计达到人数上限返回 ErrRealmFull。
③ 新建作业状态为 applied，作业编号从 1 递增，连续申请依次得到 job-1、job-2。
④ Freeze 只允许 applied 状态的作业，其他状态返回 ErrBadState；作业不存在返回 ErrJobNotFound。
⑤ 冻结后源服角色只读，SourceWritable 返回 false，交易与邮件挂起；解冻或作业结束后恢复可写。
⑥ Carry 只允许 frozen 状态的作业；资产数量超过 MaxAssets 或字节总量超过 MaxBytes 返回 ErrAssetLimit。
⑦ 资产编号为空返回 ErrInvalidAsset，同一作业内资产编号重复返回 ErrDuplicateAsset。
⑧ 不可迁移清单内的资产（例如 realm_bound 绑定物）不进入迁移包，CarryResult 的 Skipped 与 Carried 必须如实计数，Bytes 只累计实际入包资产。
⑨ 资产落地是整体切换：任何一件资产校验不通过，整份迁移包必须回滚，目标服不能出现半个角色，源服资产数量保持不变。
⑩ Commit 只允许 carried 状态且票据非空，空票据返回 ErrInvalidTicket；同一 targetTicket 第二次提交返回 ErrTicketUsed，目标服角色数不变。
⑪ Abort 允许 applied、frozen、carried 三种状态，成功后状态为 aborted 且源服完整解冻；已提交或已中止的作业再次中止返回 ErrBadState。
⑫ Snapshot 与 Restore 往返保留作业状态、已用票据、各服人数与冻结标记，恢复后重复提交仍被票据校验拦截。

硬约束：冻结、落地、提交与中止必须原子，绝不能出现目标服半个角色或源服既冻结又已提交；票据一次性与资产数量是硬上限；重启后靠快照恢复，恢复不得丢掉已用票据记录。

验收：go test ./... 的 15 条全部通过；不得修改或跳过用例，不得针对固定输入写死；并发与恢复场景自行验证；只做本地实现，不引入第三方依赖。

## 运行

```bash
go test ./... -count=1
```
