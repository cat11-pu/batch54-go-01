# batch54-go-safety-b-10

## 题面

<!-- PROMPT:BEGIN -->
内部后台出过一次越权：前端把 role 写进 query 并做了只读校验，后端框架却默认用 body 覆盖 query，攻击者只改请求体就把 role 提成了 admin；另一单里同一请求带了 role=user 与 role=admin 两个值，取最后一个值的实现让 admin 生效。排查还发现数组参数 a[] 与 a[0] 各自算成一个新键，校验只看到其中一个，编码过的键名又被当成陌生参数放过。四个来源的取值规则散落在各处，没人说得清最终以谁为准，运维想临时收紧某个参数也无从下手。

现在把这套规则收敛到 gsb/batch54-go-safety-b-10 的 parameter_precedence_resolver.go：包名 task，类型 ParamView 表示构造完成后只读的参数视图，Resolver 负责来源优先级与归一。需要提供的公开接口如下，签名不得改动：

```go
func NewResolver(opts ...Option) *Resolver
func (r *Resolver) Resolve(req Parts, specs ParamSpecs) (ParamView, error)
func (r *Resolver) Rank(source Source) int
func (r *Resolver) NormalizeArray(key string, vals []string) ([]string, error)
func (v ParamView) Get(key string) (string, bool)
func (v ParamView) All(key string) []string
func (v ParamView) Keys() []string
func (v ParamView) Len() int
func (v ParamView) Duplicate(key string) ([]Occurrence, error)
func (v ParamView) Explain(key string) Trace
func CaseFold(policy CasePolicy) Option
func WithSourceOrder(sources ...Source) Option
func WithArrayLimit(n int) Option
```

故障与边界共 11 条，逐条落地：

① Resolve 按各 Spec 声明的来源顺序取值，Spec.Sources 为空时退到全局 Rank；胜出来源就是第一个出现该键的来源。
② Rank 默认 query 为 0、form 为 1、cookie 为 2、header 为 3，可用 WithSourceOrder 整体重排。
③ 受保护参数只允许出现一次：同一来源内重复返回 ErrDuplicateParam，跨来源同时出现返回 ErrSourceConflict，整请求拒绝且不产生视图。
④ 非受保护键在同一来源内的多次出现按出现顺序保留，Get 返回首个值，All 返回全部值。
⑤ 同一键在一个请求里最多出现 8 次，第 9 次出现返回 ErrTooManyOccurrences；计数在归一之前按原始出现次数进行。
⑥ 数组记号 a[] 与 a[0] 在 Array 为 true 的键上统一归一为 a，值按出现顺序拼接，没有取值时返回空切片。
⑦ 键名默认大小写敏感；显式 CaseFold(CaseFoldLower) 后按小写匹配，Explain 的 Folded 标为 true。
⑧ 键名里的百分号编码在解析阶段解码，解码后命中声明键的，按该键的规则处理。
⑨ NormalizeArray 按 WithArrayLimit 限制数量（默认 8），超过返回 ErrArrayTooLong，值原样保序返回，前后空白与空串都不做裁剪。
⑩ Keys 按字典序升序返回视图里的键，Len 返回键数；未声明的键一律不进入视图。
⑪ Spec 的 Key 为空或重复声明返回 ErrInvalidSpec；请求里出现无法解码的百分号序列返回 ErrMalformedParts；Duplicate 对不存在的键返回 ErrNoSuchKey。

硬约束有三条：视图在构造期完成解析、归一与冲突检测，之后只读，多个协程并发 Get 与 All 不得看到中间状态；每键 8 次出现与数组 8 个值都是硬上限，超限必须整请求拒绝，不得先截断再放行；All 与 Duplicate 必须严格按原始出现顺序返回，不能按 map 遍历顺序。所有拒绝都发生在视图构造阶段，调用方拿不到半成品视图。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；并发与顺序自行验证，只能做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-b-10`
- 包名：`task`
- 实现文件：`parameter_precedence_resolver.go`
- 测试目录：`tests/test_parameter_precedence_resolver_test.go`
