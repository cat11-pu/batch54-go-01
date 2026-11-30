# batch54-go-safety-d-05

## 题面

某边缘网关在接入一套目录访问限制模块后，三个租户反馈的故障各不相同：第一个租户在同一层里先给 /data 授予读、后又给 /data 授予写，读取正常但写入始终被拒绝，日志显示两条规则互相抵消；第二个租户的进程只被限制过读操作，却仍然可以执行任意程序，因为所有层都没有声明执行位，而实现按默认拒绝处理；第三个租户在 /a 上授权了读写，随后对更具体的 /a/b 只补了读，结果 /a/b/c 的写入也被拦下，业务侧认定这是过度收紧。安全组要求把这套按祖先路径授予、逐层叠加的语义修正，并保证层与层之间只收紧不放松。

需要交付模块 `gsb/batch54-go-safety-d-05`，实现文件 `landlock_rule_layer.go`，包名 `task`，层类型 `PathGrant`。公开接口如下，签名必须逐字一致：

```go
func NewLayer(handled AccessMask) (*PathGrant, error)
func Inherit(parent *PathGrant) (*PathGrant, error)
func Restrict(g *PathGrant) error
func (g *PathGrant) Handled() AccessMask
func (g *PathGrant) AddRule(path string, access AccessMask) error
func (g *PathGrant) Check(path string, access AccessMask) (bool, error)
func (g *PathGrant) Depth() int
func (g *PathGrant) RuleCount() int
func (g *PathGrant) RulesFor(path string) (AccessMask, bool)
func (g *PathGrant) Parent() *PathGrant
func (g *PathGrant) Handles(m AccessMask) bool
```

行为与边界：

① `NewLayer(handled)`：handled 必须非零且只含 `AccessExecute`、`AccessWrite`、`AccessRead`、`AccessRemove`，否则返回 `ErrBadMask`；根层深度为 1。

② `AddRule(path, access)`：path 必须是以 / 开头的绝对路径，空串或相对路径返回 `ErrBadPath`；access 必须非零且是本层 handled 的子集，否则返回 `ErrAccessNotHandled`；单层规则上限 1024 条，超出返回 `ErrRuleLimit`。

③ 层内同一路径的多条规则取并集：先后授予 READ 与 WRITE 后两个位都生效，后一条不得覆盖前一条。

④ 规则对子树是授予语义：某路径上的规则覆盖它自身和全部后代；更具体的规则只能增加权限，不能收窄祖先规则已经给出的权限。

⑤ 层与层之间取交集：`Check` 对每个访问位，要求所有声明了该位的层都授予；任一层未授予则整体拒绝。

⑥ 整栈 handled 都不包含的访问位恒允许；某一层未声明某位时，该层不对这一位施加限制，不得按默认拒绝处理。

⑦ `Check(path, access)` 返回 (bool, error)：path 非绝对返回 `ErrBadPath`，access 含 `AccessAll` 之外的位返回 `ErrBadMask`；access 为零时返回 true。

⑧ `Inherit(parent)`：parent 为空返回 `ErrNilLayer`；子层继承父层 handled 并形成父子链；栈深超过 16 层返回 `ErrTooDeep`。

⑨ `Restrict(g)`：g 为空返回 `ErrNilLayer`；沿链校验每层 handled 不得比父层更宽，违反返回 `ErrRestrictWiden`；成功后整条链上的层都被封存，再调用 `AddRule` 返回 `ErrSealed`。

⑩ `Depth` 返回链深（根为 1）；`RuleCount` 返回本层规则条数；`RulesFor(path)` 返回该精确路径上的并集掩码与是否存在；`Handles(m)` 判断本层是否声明了 m 的每一位；`Parent` 返回父层指针。

⑪ 并发与容量：`AddRule`、`Check`、`RulesFor` 可被多个 goroutine 同时调用，规则表读写在互斥区内完成；任何接口都不得暴露内部可变状态，超限或校验失败不得留下半写规则。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试、不得按固定输入写死结果；并发与继承链自行验证；只允许使用标准库完成本地实现。

## 运行方式

在本目录执行：

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-05`，包名 `task`，实现文件 `landlock_rule_layer.go`。
