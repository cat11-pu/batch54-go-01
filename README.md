# batch54-go-safety-d-r4

## 题面

安全组在季度容器基线复核时攒下一份疑点清单：同一个以非 root 身份启动的镜像，执行一次带文件 capability 的 suid 程序后，进程同时拿到了网络管理与系统管理两项权限；另一台机器上 no_new_privs 早已置位，可进程的 permitted 集合在执行文件后仍被抬高，审计流水里也查不到任何拒绝记录。运维怀疑运行时在计算 capability 提升链时把 bounding 与 ambient 的关系算错了，前两次修复都只调了日志阈值，真正的集合计算没有被动过。相关代码位于模块路径 gsb/batch54-go-safety-d-r4 的 capability_escalation_auditor.go，类型名 CapabilityChain，包名 task，对外签名固定如下：

```go
func NewCapabilityChain(cfg CapPolicy) *CapabilityChain
func (c *CapabilityChain) Load(pid int, sets CapSets) (CapabilityChain, error)
func (c *CapabilityChain) Get(pid int) (CapabilityChain, error)
func (c *CapabilityChain) SetBounding(pid int, mask uint64) error
func (c *CapabilityChain) SetAmbient(pid int, mask uint64) error
func (c *CapabilityChain) ComputeExec(chain CapabilityChain, fileCaps FileCaps) (CapSets, error)
func (c *CapabilityChain) CheckExec(chain CapabilityChain, fileCaps FileCaps) error
func (c *CapabilityChain) Snapshot() ([]byte, error)
func (c *CapabilityChain) Restore(data []byte) error
func (c *CapabilityChain) Stats() CapStats
func (c *CapabilityChain) Capacity() int
func (ch CapabilityChain) PID() int
func (ch CapabilityChain) Sets() CapSets
func (ch CapabilityChain) Sequence() uint64
```

行为与边界：

① CapPolicy.MaxProcs 为 0 时容量取 64；把表填满后再 Load 新 pid 返回 ErrTableFull，已存在的 pid 重复 Load 只做更新且不占新容量。

② pid 小于等于 0 返回 ErrInvalidPID；Get 与 SetBounding 遇到未登记的 pid 返回 ErrUnknownPID。

③ Load 要求 Effective 是 Permitted 的子集、Ambient 同时是 Permitted 与 Inheritable 的子集，否则返回 ErrBadSets 且不落任何状态；任何超出 40 号位的位同样按 ErrBadSets 拒绝。

④ Ambient 的每一位都必须落在该进程当前的 Bounding 内，越界必须报 ErrAmbientOutsideBounding 拒绝整次设置，不得静默裁剪后继续。

⑤ SetBounding 只允许收缩：mask 出现原 Bounding 之外的位返回 ErrBoundingRaise；收缩成功后 Permitted、Effective、Ambient 同时与 mask 求交，Bounding 计数加一。

⑥ SetAmbient 的 mask 必须同时满足 Permitted 与 Inheritable 的约束，否则返回 ErrBadSets，失败时 Ambient 保持原值。

⑦ 未启用 no_new_privs 时执行 exec：Bounding 不变；Permitted 变为 (Permitted ∩ Bounding) ∪ (FileCaps.Permitted ∩ Bounding)；Effective 先与 Bounding 求交，FileCaps.Effective 为真时再并上 FileCaps.Permitted ∩ Bounding；Ambient 与 Bounding、Permitted 三者求交。

⑧ no_new_privs 为真时文件 capability 一律不生效，Permitted、Effective、Ambient 只做 Bounding 裁剪，结果不得高于执行前的集合。

⑨ 文件 capability 落在 Bounding 之外的位直接丢弃，不报错；CheckExec 只在本次 exec 会新增被 CapPolicy.DenyMask 命中的位时返回 ErrEscalation，命中后 Blocked 计数加一，每次检查都让 Execs 加一。

⑩ Snapshot 输出可读的 JSON，进程按 pid 升序排列，连续两次快照字节一致；Restore 校验版本与集合自洽，损坏输入返回 ErrBadSnapshot 并保留原状态，恢复成功后 Loads、Execs、Blocked、Bounding 计数与序号继续累加，后续变更的序号在快照序号上递增，快照里的每个进程都要能继续参与 exec 计算。

⑪ Load、Get、SetBounding、SetAmbient、Snapshot、Restore、Stats 在同一把互斥锁下串行；并发 Load 不同 pid 时成功的数量恰好等于容量，其余全部返回 ErrTableFull，计数不丢不重。

硬约束：进程表是容量受限的共享状态，任何一次成功登记都必须整体可见，失败时不得留下半个 pid 或半份集合；快照必须足以在重启后恢复同样的集合、序号与计数，恢复后第一次变更的序号严格大于快照序号；并发登记与并发快照不得产生数据竞争或计数丢失。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发与重启恢复自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-safety-d-r4`，实现文件为 `capability_escalation_auditor.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
