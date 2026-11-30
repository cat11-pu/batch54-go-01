凌晨的音频直播出现规律性爆音：欠载后播放端先补静音，随后连续几块仍缺数据，补偿却没有继续升级，反而在恢复瞬间又多插了几毫秒空白；值班同事怀疑跨块欠载被拆成了两段统计，导致阶梯判断和区间报表都对不上。补偿逻辑集中在 gsb/batch54-go-game-c-10 的 underrun_compensation_ladder.go，类型名为 UnderrunCompensationLadder，包为 task。

关键签名如下：

```go
func NewUnderrunCompensationLadder(cfg LadderConfig) *UnderrunCompensationLadder
func (l *UnderrunCompensationLadder) BeginBlock(fill, need int) error
func (l *UnderrunCompensationLadder) EndBlock(ok bool) error
func (l *UnderrunCompensationLadder) Plan(shortfall int) (ConcealPlan, error)
func (l *UnderrunCompensationLadder) SetLadder(kinds []ConcealKind) error
func (l *UnderrunCompensationLadder) SetRecoveryBlocks(n int) error
func (l *UnderrunCompensationLadder) ResetStream() error
func (l *UnderrunCompensationLadder) Snapshot() LadderSnapshot
func (l *UnderrunCompensationLadder) Restore(s LadderSnapshot) error
```

LadderConfig 给定阶梯档位、恢复块数与单次补偿上限；块号从 1 开始递增，跨流重置后重新计数。逐条行为如下：

① BeginBlock 要求 need 为正且 fill 非负，否则 ErrInvalidBlock；同一时刻只能有一个打开的块，嵌套返回 ErrBlockOpen。
② 块内缺口为 need 减 fill；缺口大于零的块在 BeginBlock 时立即记一次连续欠载，连续次数用于选择阶梯档位，缺口样本数按 need 减 fill 直接计数，不由调用方另行传入。
③ 补偿阶梯从第 1 档开始，连续欠载每增加一次取下一档；连续欠载数恰好等于升级阈值时必须按该档执行，不得停留在上一档。
④ 单次补偿样本数不得超过 MaxConceal，超出部分截断并把 Clipped 置真，截断只影响本次补偿量，不影响区间里记录的真实缺口；缺口非正返回 ErrInvalidShortfall。
⑤ 恢复需要连续 RecoveryBlocks 个健康块，中途再欠载则重新计数；恢复块数必须为正整数，零与负数都返回 ErrInvalidRecovery。
⑥ SetLadder 拒绝空阶梯与未知档位，返回 ErrInvalidLadder；合法阶梯保留原顺序。
⑦ 每次欠载记成样本区间：同块记录起止块号与缺口样本总数，跨块的连续欠载必须合并为同一区间，中间夹健康块则另起区间；区间样本数为各块缺口之和，起止块号取首块与末块。
⑧ 流重置后区间、连续计数与降级状态全部清零，块号重新从 1 开始。
⑨ EndBlock 未开始块返回 ErrNoBlock；健康块结束后按恢复规则推进，不得提前清除连续欠载数；ok 为假但块内填充充足时，仍按欠载记录一次零样本缺口。
⑩ 补偿期间不得改动播放位置与块号推进；所有计数只与块边界相关，与样本内容无关。
⑪ Snapshot 可在区间中途导出，包含阶梯、阈值、块号、连续计数与未闭合区间；Restore 后区间与计数继续沿用，快照必须深拷贝阶梯与区间切片，恢复后修改原切片不得影响内部状态，非法快照返回 ErrSnapshotInvalid。

验收：在包目录执行 go test ./...，15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死；并发与恢复场景自行验证；只做本地实现，不引第三方依赖。

## 运行方式

模块路径 `gsb/batch54-go-game-c-10`，包名 `task`，入口文件 `underrun_compensation_ladder.go`。

在包含 `go.mod` 的目录下执行：

```bash
go test ./...
```

共 15 条测试，应全部通过；也可先执行 `go build ./...` 与 `go vet ./...` 检查编译与静态问题。
