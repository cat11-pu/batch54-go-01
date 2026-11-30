# batch54-go-safety-b-23

模块路径：`gsb/batch54-go-safety-b-23`
包名：`task`
源文件：`rate_bucket_canonicalizer.go`

## 题面

<!-- PROMPT:BEGIN -->
上周的限流绕过事件里，攻击者只用了一个改大小写的路径和轮换的 API key，就把原本每账号每分钟 5 次的登录限制放大成几十次；值班同学在网关日志里看到同一个主体被拆成十几个桶。现在要把限流键的派生与识别沉淀成一层规范化组件：只信任来自已知代理链的转发证据，路径、查询串与身份别名先归一再建桶，同时能对可疑的主体分叉给出信号。实现放在 gsb/batch54-go-safety-b-23 的 rate_bucket_canonicalizer.go，包名 task，核心类型为 BucketKey；键表按 subject 分片，桶计数为进程内滑动窗口。

公开接口如下，签名必须逐字保持：

```
func NewCanonicalizer(cfg RateConfig) *Canonicalizer
func (c *Canonicalizer) Key(req Request, id Identity) (BucketKey, error)
func (c *Canonicalizer) CanonicalPath(raw string) (string, error)
func (c *Canonicalizer) TrustProxyChain(peer string, chain []string) ([]string, error)
func (c *Canonicalizer) AliasMerge(id Identity) (SubjectID, error)
func (c *Canonicalizer) DetectBypass(b BucketKey, prev []BucketKey) (Signal, error)
func (c *Canonicalizer) Window(b BucketKey) Counter
func (c *Canonicalizer) Stats() CanonStats
func CanonicalQuery(raw string) (string, error)
func (k BucketKey) IsZero() bool
func (c *Counter) Allow(now time.Time) bool
func (c *Counter) Count(now time.Time) int
```

需要落实的行为与边界：

1. Key 要求 Request.Path 非空，否则返回 ErrInvalidRequest；Identity 的账号、邮箱、密钥三个字段全空时返回 ErrInvalidIdentity；同一份输入必须得到同样的键。
2. 路径归一：大小写、重复斜杠、末尾斜杠、%2f、点段与查询串顺序都不能产生新桶；CanonicalPath 对缺失前导斜杠、非法百分号编码与空串返回 ErrInvalidPath。
3. 代理信任：X-Forwarded-For 只取已知代理链末端之前的第一个不可信地址，直连请求必须忽略该头；peer 或链上地址无法解析时分别返回 ErrInvalidPeer 与 ErrInvalidChain。
4. TrustProxyChain 的空链返回只含 peer 的切片，非空链按客户端到对端的顺序输出，且不重复、不留空白项。
5. 身份别名：同一 subject 轮换 API key、邮箱大小写与加点加号变体、不同 header 携带同一身份，都必须合并到同一 SubjectID；优先级为账号、邮箱、密钥。
6. AliasMerge 对空身份返回 ErrInvalidIdentity；同一身份重复调用结果稳定，返回的 SubjectID 必须通过 Valid 判定。
7. 桶计数：Limit 控制窗口内允许的次数，Count 只统计已被放行的请求，Limit 回填配置值；被拒绝的请求不进入计数。
8. 滑动窗口按半开区间计算，事件超过 Window 后自然滑出，同一时刻重复调用结果一致，不依赖睡眠。
9. 容量：Capacity 限制桶总数，溢出时按最久未被 Window 访问的桶驱逐，Stats 的 Evictions 递增；WindowsPerSubject 限制单个 subject 的窗口数，溢出同样驱逐最旧的一个。
10. Window 调用本身算一次访问；Counter 上的 Allow 与 Count 不改变淘汰顺序，避免读操作把冷键保活。
11. DetectBypass：同 subject 不同路径返回 SignalPathFanout，同路径不同 subject 返回 SignalKeyRotation，两者都不命中返回 SignalNone；prev 为空时直接返回 SignalNone，命中时回填主体与路径。
12. Stats 返回 Keys、Windows、Evictions、Rejections 的快照；任何非法输入都不得写入键表或窗口表。

硬约束：同一 subject 的并发建桶只能产生一个键，计数与驱逐必须在锁保护下原子完成，不能出现总数超过 Capacity 的瞬间；单 subject 的窗口数上限与总容量对每次调用一致生效；同一请求重复派生不得新增桶或改变既有计数。

验收：go test ./... 必须 15 条全部通过；不得修改或跳过测试、不得按固定输入写死；并发建桶与容量驱逐自行验证；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```

在包根目录执行，Go 1.23，无第三方依赖；测试位于 `tests/test_rate_bucket_canonicalizer_test.go`。
