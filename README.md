# batch54-go-safety-b-05

内容团队给运营同学开了模板自定义能力，安全评审在灰度环境复现出三类越权：模板里写 {{index . "Password"}} 就能绕过字段白名单；{{with .User}}{{.Password}}{{end}} 在子作用域里读到了视图没有声明的字段；{{template "raw" .}} 把根数据整体交给一个未注册模板，运行期直接拿到全量字段。评审要求把这类取值能力在加载期就拦下来，不能等渲染时才报错，同时把模板大小、路径深度与包含层数纳入硬上限。评审还发现模板之间的引用关系没有任何登记，随便起一个名字就能把整份数据带进另一个文件，出问题之后也查不到是哪一层引用放行的。

请修 `gsb/batch54-go-safety-b-05` 下的 `template_capability_verifier.go`，包名 `task`，核心类型为 `CapabilityPath` 与 `Verifier`，并保持下列签名不变：

- `func NewVerifier(schema ViewSchema, funcs FuncSet) *Verifier`
- `func (v *Verifier) Verify(name string, src []byte) (CapabilityPath, Report, error)`
- `func (v *Verifier) Load(name string, src []byte) error`
- `func (v *Verifier) Walk(node parse.Node, scope Scope) error`
- `func (v *Verifier) ResolvePath(scope Scope, path []string) (TypeRef, error)`
- `func (v *Verifier) CheckCall(fn string, args []TypeRef) error`
- `func (v *Verifier) IncludeClosure(root string) ([]string, error)`
- `func Deny(reason string) error`

行为与边界：

1. 先检查长度：模板超过 64KB 直接返回 `ErrTemplateTooLarge`；再看内容：不含任何动作（只有空白、注释或纯文本）返回 `ErrEmptyTemplate`；最后解析，失败返回 `ErrParseFailed`。
2. 根作用域是 `ViewSchema.Root` 指定的视图；字段路径从根视图解析，能力路径用点连接、不含根视图名，例如 Profile.City。同一段文本里的动作按书写顺序检查，遇到第一个违规就停止并返回该条路径。
3. 字段必须在当前视图的 Fields 中声明，否则返回 `ErrFieldNotAllowed`，Report.Path 为字段路径，Report.Reason 为 `field_not_allowed`。
4. 路径段数超过 8 返回 `ErrPathTooDeep`；在标量（string、int、bool）上继续取子字段返回 `ErrNotAView`，Report.Path 仍记录完整路径。
5. 函数调用必须在 FuncSet 里注册，未注册返回 `ErrUnregisteredFunc`，Report.Path 为函数名、Reason 为 `unregistered_func`；参数个数必须等于注册值，否则返回 `ErrBadCallArgs`，Reason 为 `bad_call_args`。
6. `{{if}}` 与 `{{else}}` 不改变当前作用域，分支内仍按根视图解析；每个动作节点计入 Report.Checked，控制类动作本身也计数，成功时 Report.Reason 为空串。
7. CapabilityPath.Fields 与 Calls 去重后按字典序升序，Includes 记录实际引用到的模板名并同样升序，未被引用的模板不出现在结果里。
8. 动态取值一律以 `ErrIndexDynamic` 拒绝：`{{index . "Secret"}}`、`{{.Meta.Get "x"}}` 这类经内置函数或方法间接访问字段的动作，Report.Reason 为 `index_dynamic`。
9. `{{with .Profile}}` 与 `{{range}}` 切换作用域后，点号必须按当前作用域的视图类型重新解析，不能沿用外层视图的字段表。
10. 模板包含在加载期完成校验：`{{template "name" .}}` 的 name 必须已通过 Load 注册，未注册返回 `ErrUnregisteredTemplate`；包含关系成环返回 `ErrIncludeCycle`；包含链深度超过 16 返回 `ErrCapabilityDenied`。
11. 校验器不持有全局可变状态，schema 与函数表是只读快照，Verify、Load、IncludeClosure 可以并发调用；Load 只接受 64KB 以内的模板并做同样的解析与字段校验，失败时不登记该模板；任何拒绝都返回对应错误码与 Report，不得静默放行。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；上限与包含关系自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-b-05`，包名 `task`，实现文件 `template_capability_verifier.go`，测试文件 `tests/test_template_capability_verifier_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
