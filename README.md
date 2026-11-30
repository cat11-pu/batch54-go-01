# batch54-go-safety-d-04

## 题面

某主机安全团队在灰度一套内核钩子策略模块时，收到三份互相对不上的故障单：一台机器上 file_open 钩子同时挂了允许和拒绝两条策略，最终却按允许执行，审计说拒绝策略明明排在前面；另一台机器在热替换策略代际的瞬间，正在执行的打开操作读到了新旧混在一起的绑定集合，同一个文件先被拒绝又被允许；还有同事把进程分配钩子误挂到了套接字对象上，接口没有报错，绑定表里却多出一条永远不会命中的条目，后续统计全部偏移。团队要求把优先级求值、代际切换与挂载校验这三件事按同一套语义收敛，并给出可复核的绑定清单。

需要交付模块 `gsb/batch54-go-safety-d-04`，实现文件 `lsm_hook_policy_resolver.go`，包名 `task`，绑定类型 `HookBinding`（对外以 `BindID` 标识），解析器类型 `PolicyResolver`。公开接口如下，签名必须逐字一致：

```go
func NewPolicyResolver() *PolicyResolver
func (r *PolicyResolver) Load(name string, prio int, ret Decision) (*Program, error)
func (r *PolicyResolver) Attach(h Hook, k ObjKind, p *Program) (BindID, error)
func (r *PolicyResolver) Detach(id BindID) error
func (r *PolicyResolver) Evaluate(h Hook, k ObjKind, ctx Args) (Decision, error)
func (r *PolicyResolver) Swap(gen Generation) error
func (r *PolicyResolver) Bindings(h Hook) []BindID
func (r *PolicyResolver) Binding(id BindID) (HookBinding, bool)
func (r *PolicyResolver) Generation() Generation
func (r *PolicyResolver) Staged() int
func (r *PolicyResolver) Published() int
func (r *PolicyResolver) Abort() error
```

行为与边界：

① `Load(name, prio, ret)`：name 为空、ret 不是 `DecisionAllow` 或 `DecisionDeny` 返回 `ErrInvalidProgram`；同名程序重复加载返回 `ErrDuplicateName`。

② `Attach(h, k, p)`：hook 不在 file_open、task_alloc、socket_connect 之内返回 `ErrInvalidHook`；对象类型不在 file、socket、task 之内返回 `ErrInvalidObj`；p 为空、未通过 `Load` 登记或返回值非法返回 `ErrInvalidProgram`。

③ hook 与对象类型必须匹配：file_open 只接受 file，task_alloc 只接受 task，socket_connect 只接受 socket，不匹配返回 `ErrObjMismatch`，且绑定表长度不得变化。

④ 暂存与发布分离：`Attach`、`Detach` 只改暂存表，`Evaluate` 只读已发布表；`Swap(gen)` 把暂存表整体发布为新代，gen 必须严格大于当前代，否则返回 `ErrBadGeneration`。

⑤ 每代绑定上限 64 条，超限返回 `ErrTableFull`；同一 (hook, 对象类型, 程序名) 重复挂载返回 `ErrDuplicateBinding`。

⑥ `Evaluate` 按优先级升序（数值小的先）依次求值，一旦出现 `DecisionDeny` 立即短路，后续程序不得再覆盖；全部允许才返回 `DecisionAllow`；没有匹配绑定返回 `ErrNoBinding`。

⑦ 优先级相同的绑定按挂载先后稳定排序，`Evaluate` 的取值结果与 `Bindings` 的列表顺序都必须稳定。

⑧ 代际一致性：`Swap` 用原子替换发布新快照，已经开始但尚未结束的 `Evaluate` 必须继续使用旧代绑定集合，不得读到新旧混合的表。

⑨ `Bindings(h)` 返回已发布表中该 hook 的绑定 id，按优先级升序、再按挂载顺序排列；`Binding(id)` 返回 `HookBinding` 描述，未找到时第二个返回值为 false。

⑩ `Detach(id)` 只移除暂存表里的绑定，未知 id 返回 `ErrUnknownBinding`；`Abort` 丢弃全部暂存改动，已发布代保持不变。

⑪ `Staged`、`Published`、`Generation` 返回当前计数；`Bindings` 与 `Binding` 的返回值为快照，不允许调用方通过修改返回值影响内部状态。

⑫ 并发：`Load`、`Attach`、`Detach`、`Evaluate`、`Swap` 可同时调用，求值与发布之间不得出现数据竞争或撕裂读；`Attach` 失败时不得留下半写绑定。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试、不得按固定输入写死结果；并发与代际切换自行验证；只允许使用标准库完成本地实现。

## 运行方式

在本目录执行：

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-04`，包名 `task`，实现文件 `lsm_hook_policy_resolver.go`。
