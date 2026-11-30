# batch54-go-safety-b-21

模块路径：`gsb/batch54-go-safety-b-21`
包名：`task`
源文件：`container_escape_auditor.go`

## 题面

<!-- PROMPT:BEGIN -->
周五晚间的容器逃逸面复核里，两个已经拿到宿主控制权的实例在报表上只被标成“中等风险”，安全组坚持认为审计把多项中危信号做了平均。现在需要把这项静态审计固化下来：单个危险开关该有多严重就标多严重，多个中危信号叠加时必须升级，不能靠求和或平均把结论稀释。评审口径必须可复核、可回归，不能因为字段组合不同就给出互相矛盾的等级。实现放在 gsb/batch54-go-safety-b-21 的 container_escape_auditor.go，包名 task，核心类型为 EscapeFinding，规则表按 ID 升序且不可变。

对外接口如下，签名必须逐字保持：

```
func NewAuditor(cfg AuditorConfig) *Auditor
func (a *Auditor) Audit(spec ContainerSpec) (Report, error)
func (a *Auditor) Rules() []Rule
func (a *Auditor) Score(findings []EscapeFinding) Level
func (a *Auditor) Remediate(f EscapeFinding) Suggestion
func (a *Auditor) Diff(prev, next Report) (added, fixed []EscapeFinding)
func (a *Auditor) Allow(f EscapeFinding) bool
func NormalizeSpec(spec ContainerSpec) (ContainerSpec, error)
```

需要落实的行为与边界：

1. 名称去掉首尾空白后为空返回 ErrInvalidSpec；挂载 Kind 只接受 hostPath、emptyDir、configMap，其它值返回 ErrInvalidSpec；hostPath 的 Source 必须是绝对路径，否则同样返回 ErrInvalidSpec，并通过 path.Clean 归一；emptyDir 与 configMap 的 Source 允许为空；NormalizeSpec 负责 capability 去空白、转大写、去重排序以及挂载 Source 归一，非法输入返回上面的错误。
2. 挂载数超过 MaxMounts（零值按 256 处理）返回 ErrTooManyMounts；去重后的 capability 条数超过 MaxCapabilities（零值按 64 处理）返回 ErrTooManyCapabilities。两者都在产生任何命中之前判定，且先校验名称。
3. privileged=true 单独就报 PRIV_CONTAINER，等级 critical，不因其它字段齐全而降低。
4. hostPID 单独报 HOST_NAMESPACE、等级 medium；hostPID 与 CAP_SYS_PTRACE 同时存在时必须额外产生 COMBO_HOSTPID_PTRACE，等级 critical。
5. hostPath 指向 /、/proc、/sys、/var/run/docker.sock 或 /run/containerd/containerd.sock 时报 HOSTPATH_SENSITIVE、等级 critical，与 ReadOnly 取值无关；emptyDir 与 configMap 不参与这项判定，其余 hostPath 可写报 HOSTPATH_WRITABLE、high，只读报 HOSTPATH_READONLY、low。
6. seccomp 为 unconfined、allowPrivilegeEscalation=true 且 capDrop 没有覆盖全部降权项时，仍要报出高级别的 SECCOMP_MISSING 与 PRIVESC_ALLOWED，不能因为 capDrop 非空就整体降级。
7. seccomp 为空或 unconfined 报 SECCOMP_MISSING、等级 high；AppArmor 为空报 APPARMOR_MISSING、等级 medium；allowPrivilegeEscalation=true 单独报 PRIVESC_ALLOWED、等级 high。三者按规则标识独立计。
8. 危险 capability：SYS_ADMIN 与 SYS_MODULE 报 CAP_DANGEROUS、等级 high；SYS_PTRACE 与 NET_ADMIN 报 CAP_DANGEROUS、等级 medium，Path 填 capability 名。同时出现在 capDrop 里的 capability 视为已丢弃，不产生命中。
9. hostNetwork 或 hostIPC 为真报 HOST_NAMESPACE、等级 medium；两者同时为真仍然只算一条。
10. 命中按（RuleID，Path）去重，同一组合只保留一条；排序按等级降序、RuleID 升序、Path 升序，Report.Level 必须等于 Score 的结果。
11. Score 取集合中最高的等级，空集合返回 LevelNone，绝不累加；Rules 返回按 ID 升序的只读副本，调用方改动返回的切片不得影响下一次查询。规则表恰好包含十个标识：APPARMOR_MISSING、CAP_DANGEROUS、COMBO_HOSTPID_PTRACE、HOSTPATH_READONLY、HOSTPATH_SENSITIVE、HOSTPATH_WRITABLE、HOST_NAMESPACE、PRIVESC_ALLOWED、PRIV_CONTAINER、SECCOMP_MISSING。
12. Remediate 对已知规则返回至少两条非空整改步骤并回显规则标识与等级，未知规则返回零值；Allow 按配置里的 AllowedRules 判定；Diff 按（RuleID，Path）求 added 与 fixed，两边均按上面的排序输出。

硬约束：Audit 必须能被多个 goroutine 同时调用，不得有跨调用的可变共享状态；同一份 spec 连续审计多次，Findings 的内容与顺序必须完全一致，重复调用不得累积计数。规则表作为快照在构造后固定，容量上限 256 与 64 也必须对每次调用一致生效。

验收：go test ./... 必须 15 条全部通过；不得修改或跳过测试、不得按固定输入写死；并发调用与重复审计自行验证；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```

在包根目录执行，Go 1.23，无第三方依赖；测试位于 `tests/test_container_escape_auditor_test.go`。
