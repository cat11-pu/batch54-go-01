# 故障单：目录过滤器与 DN 的 RFC 转义、通配符语义隔离与属性白名单

一次账号接管排查把登录链路的问题摆上了台面：前端把用户名原样拼进过滤器，黑产提交星号加右括号再拼一个恒真条件，就登进了管理员账号；同一周另一个租户把组织名改成带逗号的形式，目录里生成的 DN 被拆成两段，权限全部错位。登录接口每晚要跑几十万次过滤，任何一次退化成匹配全部都是事故。要改的就是 gsb/batch54-go-safety-b-13 的 directory_filter_escaper.go：过滤器与 DN 一律由结构化字段生成，包名 task，类型名 FilterEscape，标准库之外不加依赖。

对外签名必须逐字一致：
func NewFilterEscape(attrs []string) *FilterEscape
func (f *FilterEscape) Attrs() []string
func (f *FilterEscape) EscapeFilter(v string) string
func (f *FilterEscape) EscapeDN(v string) string
func (f *FilterEscape) Build(attr, op string, value any) (LdapFilter, error)
func (f *FilterEscape) MatchInMemory(filter LdapFilter, attrs map[string][]string) (bool, error)
func (f *FilterEscape) AllowAttr(attr string) error
func (f *FilterEscape) Explain() string
func And(filters ...LdapFilter) (LdapFilter, error)
func Or(filters ...LdapFilter) (LdapFilter, error)
func (l LdapFilter) String() string
func (l LdapFilter) Nodes() int

数据结构：FilterKind 是字符串类型，取 KindSimple、KindAnd、KindOr；LdapFilter{Kind FilterKind, Attr string, Op string, Value string, Children []LdapFilter}，Value 存转义后的文本。

故障与边界清单：
一、NewFilterEscape 把传入的属性名做成白名单快照，Attrs 返回排序后的副本，改动返回值不影响生成器；白名单为空时 Build 一律返回 ErrBadAttr。
二、不含特殊字符的普通值原样返回：普通名字经转义仍是原名，空串返回空串，UTF-8 中文按原字节保留，只有真正需要转义的字符才产生反斜杠序列。
三、Build 的属性名必须命中白名单，否则返回 ErrBadAttr，属性名位置不接受任何用户输入片段。
四、Build 的操作符只接受等号、大于等于、小于等于与约等于四种，其它返回 ErrBadOp。
五、Build 的值只接受 string 或 []byte，其它类型返回 ErrBadValue；转义后超过 1024 字节返回 ErrValueTooLong，超限直接拒绝，不做截断。
六、Build 成功时返回 KindSimple，Nodes 为 1，String 形如括号包住属性名、操作符与值，Value 是完成转义的结果，生成结果可以反复复用，不依赖生成器内部状态。
七、And 与 Or 的节点数是 1 加所有子节点之和，超过 64 返回 ErrNodeLimit，参数为空返回 ErrBadFilter；组合节点分别输出 (&...) 与 (|...)，子节点按原顺序直接拼接，嵌套组合同样计入上限。
八、MatchInMemory 的等号做精确比较，约等于大小写不敏感，大于等于与小于等于按字典序比较；比较前先还原转义序列再比属性值，多值属性任意一个值命中即算命中，属性缺失按不命中。
九、MatchInMemory 对 And 与 Or 递归求值，遇到未知 Kind 或者零值过滤器返回 ErrBadFilter，组合树过深时同样受节点上限约束。
十、过滤器里的星号、左右括号、反斜杠与 NUL 必须转成反斜杠加两位十六进制，转义结果不得再被当成通配符或分组符号参与解析，转义只作用于值的位置。
十一、登录值就是一个星号时必须转义，MatchInMemory 对任何条目都返回不命中，不能退化成匹配全部；DN 值里的逗号、加号、双引号、反斜杠、尖括号、分号与首尾空格按 RFC 4514 处理，属性名位置只接受白名单里的标识符，用户输入不得进入属性名或操作符位置，也不得改写整棵过滤树的结构。

验收：tests 目录下 15 条测试全部通过，不得修改或跳过测试、不得按固定输入写死；边界与幂等行为自行验证；只做本地实现。

## 运行方式

模块路径：`gsb/batch54-go-safety-b-13`；包名：`task`；实现文件：`directory_filter_escaper.go`；测试文件：`tests/test_directory_filter_escaper_test.go`。

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
