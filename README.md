# batch54-go-safety-b-04

报表服务把前端提交的过滤条件原样交给存储层，安全评审在预发环境复现出三条：文档任意位置写 $where、$expr 就能把表达式塞进查询；role 字段本来是字符串，传成 {"role":{"$ne":null}} 之后过滤条件被绕过，管理员查到了全部数据；user.name 这种带点号的键既没有展开也没有拒绝，$regex 还能收下一个对象形式的正则。修完这三处之后，评审又要求把节点数与嵌套深度纳入预算，避免一条超大文档把服务拖死；值班同学试着把过滤条件换回普通的 $eq 组合，查询又能正常返回，说明白名单和类型校验必须一起收紧。

请修 `gsb/batch54-go-safety-b-04` 下的 `operator_key_screen.go`，包名 `task`，核心类型为 `QueryField` 与 `Screener`，并保持下列签名不变：

- `func NewScreener(schema Schema, opts ...Option) *Screener`
- `func (s *Screener) Screen(doc map[string]any) (QueryField, error)`
- `func (s *Screener) AllowedOp(field, op string) bool`
- `func (s *Screener) CheckType(field string, v any) error`
- `func (s *Screener) ExpandDotted(doc map[string]any) (map[string]any, error)`
- `func (s *Screener) Explain() []string`
- `func (s *Screener) Reset()`
- `func Budget(n int) Option`
- `func MaxDepth(n int) Option`

行为与边界：

1. doc 为 nil 或空 map 返回 `ErrInvalidDocument`；字段名不在 schema 中返回 `ErrUnknownField`，路径即字段名；字段值既不是标量也不是运算符对象时返回 `ErrInvalidDocument`。
2. 标量等值条件记成 `Clause{Op: "$eq", Value: ...}`，Value 用 fmt.Sprint 形式：字符串原样、整数写成 42、布尔写成 true；输出按 Path 升序、同一 Path 按 Op 升序。
3. 字段的运算符对象只允许 schema 为该字段声明的运算符；未声明返回 `ErrOperatorNotAllowed`，路径写成「字段.运算符」；运算符对象是空 map 返回 `ErrInvalidDocument`。
4. 类型校验按 schema 的 Kind：string 只接受 string，int 接受 int、int64 与 float64（整数值），bool 只接受 bool，object 只接受 map[string]any；不符返回 `ErrTypeConfusion`，路径为字段名，带小数的浮点数不算整数。
5. 逻辑运算符只有 `$and` 与 `$or`，可以出现在任意层级；参数必须是非空 []any 且每个元素是 map[string]any；空列表、非 map 元素、其他逻辑键都返回 `ErrInvalidDocument`。
6. 逻辑分支里的叶子条件路径带位置前缀，例如 $or[0].status、$and[1].age；结果整体仍按 Path 升序。
7. 任意层级的 $ 键都只按 schema 声明放行：$where、$expr、$function、$ne 等出现在任何位置都要 `ErrOperatorNotAllowed`，不能只在顶层做字符串黑名单。
8. 标量字段收到对象或数组（例如 role 收到 {"$ne":null} 或 []any{"admin"}）必须 `ErrTypeConfusion`，不能把原样交给存储层做宽松比较。
9. 含点号的键必须先按 schema 展开成嵌套条件再校验，无法展开或与已有值冲突则拒绝；$regex 只接受 string，对象形式（如 $regularExpression）以 `ErrInvalidDocument` 拒绝。
10. 节点预算：文档里每个键（字段名、运算符名、逻辑键）计 1 个节点，默认 256，超过 `Budget(n)` 指定值返回 `ErrNodeBudget`；深度上根文档算 1，字段的运算符对象算 2，逻辑分支里的子文档再加 1，默认 8，超过返回 `ErrDepthExceeded`；预算与深度都在交给存储层之前判定，超限时不得返回部分结果。
11. Explain 返回最近一次 Screen 按处理顺序检查过的路径（含被拒绝的路径），处理顺序与键的字典序一致；Reset 清空该记录；AllowedOp 与 CheckType 只读 schema 快照，可以并发调用。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；预算与深度行为自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-b-04`，包名 `task`，实现文件 `operator_key_screen.go`，测试文件 `tests/test_operator_key_screen_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
