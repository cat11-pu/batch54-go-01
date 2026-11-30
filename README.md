# batch54-go-game-a-10

模块路径：`gsb/batch54-go-game-a-10`
包名：`task`
源文件：`season_honor_converter.go`

## 题面

赛季结算日凌晨，运营发现荣誉榜折算异常：一名玩家本赛季荣誉一万五，超出封顶线后仍按全额线性折算，奖励比公告多出一档；已经关闭的赛季在一小时后收到迟到的对局结果，奖励被改写；同一张奖励凭证在补偿与手动发放中各领了一次，背包里出现两份同名奖励。运营希望折算曲线、档位划分与补发窗口都能被逐条复算。上一赛季的补偿邮件还发错了人，奖励凭证与玩家编号的对应关系也查不清。客服已经把最近三个赛季的工单全部翻了出来，要求一次性给出结论。

请修复 gsb/batch54-go-game-a-10 中的 season_honor_converter.go，包名 task，奖励记录类型为 HonorAward，由 HonorConverter 负责赛季关闭、折算与发放。关键入口：
NewHonorConverter(cfg HonorConfig, clock func() time.Time) *HonorConverter
Close(seasonID string, at time.Time) error
Convert(seasonID, playerID string, rating int, honor int64) (HonorAward, error)
TierOf(points int64) int
Issue(awardID string) (IssueResult, error)
Reissue(seasonID string, limit int) ([]string, error)
Sealed(seasonID string) bool
Award(awardID string) (HonorAward, error)
AwardOf(seasonID, playerID string) (HonorAward, error)

行为要求：
① Convert 校验入参：空赛季或空玩家分别返回 ErrInvalidSeason、ErrInvalidPlayer；rating 超出 0 到 5000 返回 ErrInvalidRating；honor 为负返回 ErrInvalidHonor。
② 折算公式为 points 等于 rating 乘 2 加上 honor 除 10 的整数部分，honor 先按封顶值截断再参与计算。
③ 封顶值为一万：honor 超过一万的部分折算系数为零，不得继续线性放大奖励。
④ 同一玩家同一赛季重复 Convert 时保留历史最高 points 与 rating，档位只升不降，奖励编号保持不变。
⑤ TierOf 以一千点为一档，从一档起算，最高五档；points 为负按一档处理。
⑥ Close 关闭赛季并记录关闭时刻；重复关闭返回 ErrSeasonClosed；关闭后迟到的 Convert 返回 ErrSeasonClosed，已发奖励与已算积分不得改变。
⑦ Issue 要求赛季已关闭，否则返回 ErrSeasonNotClosed；奖励不存在返回 ErrUnknownAward。
⑧ 同一 awardID 重复 Issue 返回 Duplicate 为真的结果，背包只保留一份；补发 Reissue 也不能把已发放的奖励再发一次。
⑨ Reissue 只在关闭满配置窗口后可用，提前调用返回 ErrReissueTooEarly；limit 不大于零返回 ErrReissueLimit。
⑩ Reissue 按奖励编号升序挑选该赛季未发放的奖励，最多返回 limit 条，并把这些奖励标记为已发放；窗口未到或赛季未关闭时不得改动任何状态。
⑪ Sealed 只对已关闭赛季返回真，重复查询结果稳定。
⑫ Snapshot 与 Restore 往返保留关闭时刻、奖励积分、档位与发放标记，恢复后重复发放仍被拦截。

硬约束：关闭、折算与发放必须原子，关闭瞬间到达的对局结果不能改写已发奖励；荣誉封顶、档位上限与补发批量都是硬上限；重启后靠快照恢复，恢复不得让已发奖励变成可再次领取。

验收：go test ./... 的 15 条全部通过；不得修改或跳过用例，不得针对固定输入写死；并发与恢复场景自行验证；只做本地实现，不引入第三方依赖。

## 运行

```bash
go test ./... -count=1
```
