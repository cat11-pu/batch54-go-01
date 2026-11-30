# batch54-go-safety-b-07

## 题面

<!-- PROMPT:BEGIN -->
权限中台的提权流程最近连着出了两起事故：运营同学的重置口令权限本应双人复核，结果一个人连点两次同意按钮，两笔写入都落库，审批记录变成三条；另一单里，审批通过后角色版本刚被安全组撤销，提交动作却按检查时的旧版本直接覆盖，撤销被静默吞掉。事后复盘还发现，失败重试把同一张票据提交了两次，第二次又写了一条授权和一条审计，账目对不上。

现在把检查与执行合并到 gsb/batch54-go-safety-b-07 的 privilege_change_serializer.go：包名 task，类型 PrivilegeTicket 表示带版本号的提权票据，Serializer 负责票据生命周期与角色版本。需要提供的公开接口如下，签名不得改动：

```go
func NewSerializer(cfg Config) *Serializer
func (s *Serializer) Begin(subject Subject, change Change) (PrivilegeTicket, error)
func (s *Serializer) Approve(ticketID string, approver Subject) (PrivilegeTicket, error)
func (s *Serializer) Commit(ticketID string, expectedVersion uint64) (Result, error)
func (s *Serializer) Cancel(ticketID, reason string) error
func (s *Serializer) Recheck(ticketID string) error
func (s *Serializer) Pending(subject Subject) []PrivilegeTicket
func (s *Serializer) Ticket(ticketID string) (PrivilegeTicket, bool)
func (s *Serializer) RoleVersion(subjectID string) uint64
func (s *Serializer) BumpVersion(subjectID string) uint64
func (s *Serializer) Journal() []JournalRecord
func (s *Serializer) Replay(records []JournalRecord) error
```

故障与边界共 11 条，逐条落地：

① Begin 为 subject 开一张 pending 票据，记录 Change、当前角色版本与到期时间（默认 5 分钟，可在 Config 里覆盖），每个主体最多一张在途票据，重复 Begin 返回 ErrPendingExists。
② Subject.ID 为空、Change.Role 为空或 Action 不是 grant/revoke 时返回 ErrInvalidChange，不产生票据。
③ 审批者与申请人同一人返回 ErrSelfApproval；同一审批者重复审批、以及审批数已满两名后的再次审批都返回 ErrAlreadyApproved，审批列表不得增长。
④ 不足两名不同审批者时 Commit 返回 ErrNotApproved，角色版本保持不变。
⑤ Commit 在提交路径重新读取角色版本，只有与 expectedVersion 相等才写入；不等时返回 ErrVersionConflict 并保持角色不变；写入成功后角色版本加一，Result.Version 为新版本、Approvals 为审批人数。
⑥ 未知票据的 Commit 返回 ErrTicketNotFound；已撤销票据返回 ErrTicketCancelled；已提交票据的重复提交按幂等返回首次结果，不得再写授权或审计。
⑦ Cancel 把在途票据转为撤销，重复 Cancel 幂等返回 nil，未知票据返回 ErrTicketNotFound，已提交票据返回 ErrAlreadyCommitted。
⑧ 票据到期后审批与提交都返回 ErrTicketExpired，到期只按 Config 提供的逻辑时钟判定。
⑨ Recheck 对未到期且版本未变的票据返回 nil，供提交前复核。
⑩ Pending 按 Begin 顺序返回主体名下的 pending 票据，不含已提交与已撤销。
⑪ Journal 按只追加顺序返回记录，Seq 从 1 起严格递增；Replay 用日志重建未决票据、审批与角色版本，重放后的提交结果与重启前一致。

硬约束有三条：同一票据的并发 Approve 只能有一个成功，另一个必须拿到 ErrAlreadyApproved 且审批数不得超过 2，实现不得用读-改-写的裸序列；提交路径要持分段锁并重读版本，撤销与提交不得交叉放行；日志只追加且可重放，重放结果必须与进程内的状态一致。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；并发与重放自行验证，只能做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-b-07`
- 包名：`task`
- 实现文件：`privilege_change_serializer.go`
- 测试目录：`tests/test_privilege_change_serializer_test.go`
