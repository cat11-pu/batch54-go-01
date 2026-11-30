# batch54-go-safety-d-r5

## 题面

崩溃收集服务在灰度环境里出了一次事故：同一台机器上的同一个进程连续崩溃两次，收集器却写出了两份内容相同的核心转储，把数据盘撑到只剩几百兆；运维翻日志才发现两次提交几乎同时到达，落盘前的去重完全没生效。另一条审计线更严重，一份转储样本里出现了明文私钥，页表显示那句话正好落在 ELF 头页所在的范围，过滤规则以强制包含为由把整页原样带了出去。团队决定重做按页选入、敏感页脱敏和写盘提交这三段逻辑，代码位于模块路径 gsb/batch54-go-safety-d-r5 的 coredump_redaction_guard.go，类型名 CoreDumpPlan，包名 task，对外签名固定如下：

```go
func NewCoreDumpPlan(cfg DumpPolicy) *CoreDumpPlan
func (g *CoreDumpPlan) PageSize() int64
func (g *CoreDumpPlan) Plan(pid int, regions []VmaRegion) (DumpPlan, error)
func (g *CoreDumpPlan) Redact(plan DumpPlan, sensitive []Range) error
func (g *CoreDumpPlan) Commit(plan DumpPlan) (DumpResult, error)
func (g *CoreDumpPlan) Abort(plan DumpPlan) error
func (g *CoreDumpPlan) SetBudget(pid int, bytes int64) error
func (g *CoreDumpPlan) GetPlan(pid int) (DumpPlan, error)
func (g *CoreDumpPlan) Snapshot() ([]byte, error)
func (g *CoreDumpPlan) Restore(data []byte) error
func (g *CoreDumpPlan) Stats() DumpStats
```

行为与边界：

① PageSize 只接受 4096、8192、16384、65536，其余值一律按 4096 处理；Filter 为 0 时默认选入 anon、stack、heap、file 四类区域；DefaultBudget 为 0 时取 1 MiB；MaxPlans 为 0 时取 64。

② 区域必须页对齐且 End 大于 Start，否则返回 ErrInvalidRegion 且不建立任何计划；单次 Plan 最多接受 4096 个区域，超限同样按 ErrInvalidRegion 拒绝。

③ 选页按 filter 位进行：VmaAnon、VmaStack、VmaHeap、VmaFile 分别对应 FilterAnon、FilterStack、FilterHeap、FilterFile；Shared 为真的区域还必须额外置位 FilterShared 才选入。

④ 标记 ELF 的区域，其起始页无条件进入计划并记为 Forced，不受 filter 与预算限制；计划按页地址升序输出，重叠区域里的同一页只记一次。

⑤ 预算优先取 SetBudget 的覆盖值，没有覆盖时取 DefaultBudget；非强制页按地址升序装入，装不下就停止装入并置 Truncated，强制页允许让计划总量超过预算。

⑥ 同一 pid 同时只允许一份未提交的计划，重复 Plan 返回 ErrDumpPending；待提交计划数量达到上限时返回 ErrPlanTableFull。

⑦ Redact 以页为粒度：敏感区间与页有任何重叠就把整页标为已脱敏，RedactedBytes 按页大小累计，重复提交同一个区间结果不变。

⑧ Commit 只在计划仍处于待提交状态时成功，成功返回 DumpResult，其中 Zeroed 按升序列出被清零的页地址、Digest 为 16 位十六进制摘要；已提交或已中止的计划再次提交返回 ErrStalePlan。

⑨ 同一 pid 并发提交同一份计划时只能有一份落盘，另一份必须返回 ErrDumpInProgress，不得写出两份文件。

⑩ 敏感区间覆盖强制包含的 ELF 头页时同样必须清零并计入 Redacted，不能以强制包含为由跳过脱敏。

⑪ Snapshot 输出可读的 JSON，待提交计划与预算覆盖值都按 pid 升序；Restore 校验版本、页对齐与预算自洽，损坏输入返回 ErrBadSnapshot 并保留原状态；恢复后待提交计划可以继续提交，计数与序号在快照基础上继续累加，恢复后的下一次变更序号严格大于快照序号。

硬约束：同一 pid 的待提交计划是独占状态，提交与中止必须整体切换，失败不得留下半份计划或半份计数；单个进程的落盘体积受预算约束，强制页之外的页一律不得越过上限；快照必须覆盖预算覆盖值、待提交计划与脱敏标记，重启后仍能继续提交同一份计划；并发的 Plan、Redact、Commit、Stats 不得互相看到中间状态。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发与重启恢复自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-safety-d-r5`，实现文件为 `coredump_redaction_guard.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
