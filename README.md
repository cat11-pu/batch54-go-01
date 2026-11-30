# batch54-go-safety-d-28

一台堡垒机的登录在凌晨集中出现异常：LDAP 模块返回拒绝后，日志里只剩一条失败记录，后面的多因素与审计模块完全没有执行痕迹，值班长因此怀疑有人在配置里把 required 写成了 requisite；同一份配置换到另一台机器上又反过来，第二个模块免密通过后整条链路直接放行，而它前面明明已经有一个 required 模块失败。更麻烦的是子栈配置：子栈里的跳转语句被解析成全局段名，跳回了父栈的 auth 段，认证流程绕了一圈又从头开始，会话被重复计入审计。运维回滚过三次配置都无法稳定复现，最终确认是认证栈的聚合语义与段作用域没有实现正确。

需要补全模块 `gsb/batch54-go-safety-d-28` 中 `pam_stack_evaluator.go` 的实现，类型 `PamRule`，包名 `task`。对外入口：

- `ParseStack(text string) (*Stack, error)`
- `(*Stack).Run(ctx AuthCtx, mods ModuleSet) (Result, error)`
- `(*Stack).Control(kind ControlKind) (Control, error)`
- `(*Stack).Jump(section string) error`
- `(*Stack).Reset() error`
- `(*Stack).Trace() []Step`
- `(*Stack).Depth() int`
- `(*Stack).Rules() []PamRule`

行为要求：

1. 文本按行解析，空行与 # 开头的注释忽略；[name] 是段头，未写段头时规则归入 auth 段；整份配置没有任何规则返回 ErrEmptyStack。
2. 规则行格式为“控制标志 模块名 [参数...]”；控制标志只认 required、requisite、sufficient、optional、substack、include，其余返回 ErrUnknownControl。
3. Rules 按声明顺序返回规则副本；Sections 按段名首次出现的顺序返回。
4. required 模块失败时必须记下失败模块并继续执行后续模块，执行记录完整保留，最终结果为 fail。
5. requisite 模块失败立即短路，其后的模块不再执行。
6. sufficient 模块成功且此前没有任何 required 失败时才短路成功；若此前已出现 required 失败，则不得短路成功，必须继续执行后续模块。
7. optional 模块失败直接忽略，不改变最终结果。
8. substack 与 include 按段名递归执行；递归深度上限为 8 层，超过返回 ErrIncludeTooDeep。
9. 执行时缺少对应模块实现返回 ErrUnknownModule，且不得把该次执行记为成功。
10. Trace 按调用顺序记录段名、模块名、控制标志与 ok 或 fail；Reset 清空执行记录、深度与待执行的跳转。
11. Jump 只允许跳到当前作用域内的段：顶层可跳到任意顶层段，子栈内只能跳到该子栈自身的段，越界返回 ErrJumpOutOfScope；未知段返回 ErrUnknownSection。
12. Control 对六种控制标志返回规范描述，未知标志返回 ErrUnknownControl；Depth 返回当前或最近一次执行的递归深度。

硬约束：

- 顺序与短路：执行严格按配置顺序进行，短路只允许发生在 requisite 失败、以及此前无 required 失败的 sufficient 成功这两种情形；同一份配置重复执行必须得到完全一致的结果与执行记录。
- 并发与状态隔离：Trace 返回的是副本，调用方修改不影响内部记录；Reset 之后栈可以安全复用，运行期状态不得跨请求泄漏。

验收：`go test ./...` 的 15 条必须全部通过；不得修改、跳过测试，不得按固定输入写死结果；递归深度与跳转作用域请自行构造场景验证；只用标准库，只做本地实现。

## 运行方式

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-28`，包名 `task`，实现文件 `pam_stack_evaluator.go`。
