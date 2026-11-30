# batch54-go-safety-d-11

值班同事在处理一起容器逃逸告警时遇到两处矛盾：同一对 tracer/tracee 进程，把 Yama 级别从 0 调到 3 之后，判定结果仍然是允许附着；宿主机上一对父子进程之间的附着被拒绝，而两个同属一个进程组的兄弟进程反而被放行。现场需要一段可复现的判定逻辑，把进程关系快照与级别裁决彻底分开，禁止实时查询进程表，以免读表抖动把结论带偏。落点是模块路径 `gsb/batch54-go-safety-d-11`，实现文件 `yama_scope_judge.go`，包名 `task`，主类型 `AncestorScope`，进程身份一律用 `(pid, starttime)` 二元组表示。

## 公开接口

- `func NewAncestorScope(level uint8) *AncestorScope`
- `func (a *AncestorScope) SetScope(level uint8) error`
- `func (a *AncestorScope) Scope() uint8`
- `func (a *AncestorScope) Allowed(tracer, tracee uint32, rel Lineage) (bool, string)`
- `func (a *AncestorScope) SetCapable(pid uint32, has bool) error`
- `func (a *AncestorScope) Capable(pid uint32) bool`
- `func (a *AncestorScope) Reload(r Lineage) error`
- `func (a *AncestorScope) Snapshot() Lineage`
- `func (a *AncestorScope) Stats() ScopeStats`
- `func (a *AncestorScope) IsAncestor(tracer, tracee ProcID) bool`
- `func (a *AncestorScope) ResetStats()`

## 行为要求

1. 级别 0 对任意进程对放行，原因短语固定为 `scope 0 allows all`，此时不要求进程出现在关系快照里。
2. 级别 3 对任意进程对拒绝，原因短语固定为 `scope 3 denies all`。
3. 级别 1 只放行 tracer 是 tracee 祖先的组合，原因短语为 `scope 1 ancestor`；其余为 `scope 1 not ancestor`。祖先关系沿父链逐级上溯，不允许按进程组或会话近似。
4. 级别 2 先要求祖先关系，再要求 tracer 在能力表中被置为具备 CAP_SYS_PTRACE；拒绝原因分别是 `scope 2 not ancestor` 与 `scope 2 ancestor without CAP_SYS_PTRACE`，放行原因为 `scope 2 ancestor with CAP_SYS_PTRACE`。
5. `SetCapable` 接受任意非零 pid 并记录布尔值，`Capable` 返回最近一次记录值，从未记录的 pid 视为不具备；`SetCapable(0, …)` 返回 `ErrUnknownPID`。
6. 级别 1、2 下 tracer 或 tracee 的 pid 不在 rel 中时一律拒绝，原因分别为 `unknown tracer` 与 `unknown tracee`；rel 为空时改用最近一次 `Reload` 的快照。
7. 身份是 `(pid, starttime)` 二元组，父子匹配必须两者同时相等；pid 号相同但启动时刻不同视为两个独立进程，不能互相顶替，同一 pid 出现多个实例时以启动时刻最大者为准。
8. 级别 1 下父进程可以附着子进程，仅同组或同会话的兄弟进程不能附着；判定不得退化为按进程组或会话比较。
9. `Reload` 校验快照：Self 重复、父子关系成环、Self 的 pid 为 0 时返回 `ErrInvalidLineage`，失败时原有快照保持不变。
10. `Reload` 成功后整体替换快照；`Snapshot` 返回深拷贝，改动返回值不影响内部状态；条目顺序与载入顺序一致。
11. 级别切换只作用于切换之后的裁决，已经返回的结论不回溯改写，也不得把切换前的结论当作缓存直接复用。
12. `Stats` 分别累计放行数、拒绝数、成功替换次数与级别变更次数，`ResetStats` 清零后继续计数。

## 硬约束

- 并发与原子性：快照读写由读写锁保护，`Allowed`、`Reload`、`Snapshot`、`Stats` 可并发调用；`Reload` 整体替换，读者只能看到旧快照或新快照，不能看到半新半旧的状态。
- 幂等与顺序：重复载入同一份快照不改变裁决结果；被拒绝的 `Reload` 不得留下部分写入；`Snapshot` 的条目顺序稳定。

## 验收

`go test ./...` 全部通过（共十五项）。不得修改或跳过测试，不得针对固定输入写死返回值，并发与快照替换行为自行验证，只做本地实现，不引入第三方依赖。

## 运行方式

本包为 Go 1.23 模块，模块路径 `gsb/batch54-go-safety-d-11`，包名 `task`，实现文件 `yama_scope_judge.go`。在包目录执行：

```bash
go test ./...
```
