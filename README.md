# batch54-go-game-a-13

- 模块路径：`gsb/batch54-go-game-a-13`
- 包名：`task`
- 实现文件：`mail_claim_batch_runner.go`
- 入口类型：`ClaimBatch`

## 题面

邮件批量领取上周出了事故：运营一次勾了四十几封活动邮件，第 17 封的附件被交易行锁着，结果整批一起失败，前面 16 封已经点开的邮件全部回滚，玩家背包里的补给品也跟着消失；第二次重试时，同一封邮件又被领了一遍，同一份补给进了两次背包；还有玩家的格子被塞爆，剩余格数算成了负数。这批补给邮件是每场对局结束后批量发放的，运营每天要跑两三轮。代码在 gsb/batch54-go-game-a-13 下的 mail_claim_batch_runner.go，包名 task，入口类型 ClaimBatch，现在要把批量领取、失败隔离和续跑补齐。

需要保留的公开接口如下，签名必须与调用方一致：

NewClaimBatch(cfg BatchConfig) *ClaimBatch
AddMail(m Mail) error
Select(playerID string, filter Filter) ([]string, error)
Run(batchID string, mailIDs []string) (RunReport, error)
Resume(batchID string) (RunReport, error)
Cancel(batchID string) error
Report(batchID string) (RunReport, error)
Capacity(playerID string) (CapacityInfo, error)
Mailbox(playerID string) ([]ItemRef, error)
Pending(batchID string) ([]string, error)

Mail 保留 MailID、PlayerID、Category、Attachments、Locked 五个字段；Filter 保留 Category 与 MinItems；RunReport 保留 BatchID、PlayerID、Selected、Claimed、Skipped、Cursor、Complete、Failures；CapacityInfo 保留 Used、Total、Remaining；BatchConfig 保留 TotalSlots。

领取行为需要满足下面这些点：

一、AddMail 遇到 MailID 或 PlayerID 为空、附件为空的邮件返回 ErrInvalidMail；同一 MailID 重复登记返回 ErrDuplicateMail。
二、Select 返回该玩家符合 Filter 的邮件编号，Category 为空表示不限分类，MinItems 表示附件件数下限，结果按邮件编号升序；没有出现过的玩家返回 ErrUnknownPlayer。
三、Run 以批次里第一封邮件的玩家建立批次，批次编号已存在返回 ErrBatchExists；mailIDs 为空返回 ErrEmptySelection；邮件编号不存在返回 ErrUnknownMail；混入两个玩家的邮件返回 ErrMixedPlayers。
四、每封邮件是独立的原子单位：附件全部入包才算成功，单封失败只记录失败原因并跳过，不能阻塞后续邮件，也不能因为一封失败把整批回滚。
五、同一批次里重复出现的 mailID 只处理一次，按首次出现的顺序处理，背包里不能出现两份同样的附件。
六、背包容量按物品件数计算；批量领取之后占用不得超过容量，剩余格数不能为负，容量放不下的邮件整封保留。
七、批次报告记录 Selected、Claimed、Skipped、Cursor、Complete 与失败清单，失败清单按处理顺序排列，Cursor 指向第一封没成功的邮件。
八、Resume 从失败游标继续领取，已经成功入包的邮件不会重复入包，失败邮件可以再次尝试。
九、Cancel 之后批次作废，再调用 Resume 返回 ErrBatchCancelled。
十、Report 返回批次当前报告，批次编号不存在返回 ErrUnknownBatch。
十一、Capacity 返回 Used、Total、Remaining 三个值，没有出现过的玩家返回 ErrUnknownPlayer。
十二、Mailbox 按入包顺序返回玩家背包内容副本；Pending 返回批次里尚未成功领取的邮件编号。

硬约束有两类：同一个批次编号会被多个请求同时触发，只能有一个请求建立并持有批次，其余必须返回 ErrBatchExists；续跑与取消必须幂等，已领取的附件在任意次 Resume 之后都不能增加。

客服还要求：失败清单里同一封邮件只保留一条记录，重复处理仍然失败时用最新的原因覆盖；Mailbox 返回的是背包副本，调用方改动不会影响真实背包。

验收方式：在仓库根目录执行 go test ./...，15 条测试必须全部通过；不得修改或跳过测试，也不得针对固定输入写死返回值；并发与续跑行为请自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
go test ./... -count=1
```

测试文件位于 `tests/test_mail_claim_batch_runner_test.go`，通过 `impl "gsb/batch54-go-game-a-13"` 导入被测包。
