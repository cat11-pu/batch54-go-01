# batch54-go-safety-b-22

模块路径：`gsb/batch54-go-safety-b-22`
包名：`task`
源文件：`imds_endpoint_guard.go`

## 题面

<!-- PROMPT:BEGIN -->
周一的云主机告警复盘发现，一条从业务容器发出的请求经过三层重定向后打到了实例元数据地址，事后在网关日志里还能搜到完整的会话令牌。运维要求把出站目标判定与令牌门控合并成一个可复用的守卫：任何编码写法的元数据地址都要先归一再判定，重定向必须逐跳复核，令牌只能出现在请求头里，任何日志与错误都不能带出原文。实现放在 gsb/batch54-go-safety-b-22 的 imds_endpoint_guard.go，包名 task，核心类型为 MetadataEndpoint；端点表与令牌密钥是构造后不可变的快照，并按小时轮换。

公开接口如下，签名必须逐字保持：

```
func NewGuard(cfg GuardConfig) *Guard
func (g *Guard) Classify(raw string) (MetadataEndpoint, error)
func (g *Guard) Normalize(host string) (netip.Addr, error)
func (g *Guard) RequireToken(kind Kind, method string) (bool, error)
func (g *Guard) IssueToken(audience string) (Token, error)
func (g *Guard) VerifyToken(t Token, audience string) error
func (g *Guard) CheckHop(hop Hop) error
func (g *Guard) CheckChain(hops []Hop) error
func (g *Guard) Scrub(text string) string
func (g *Guard) Endpoints() []Endpoint
func (g *Guard) Rotate(now time.Time) error
func (g *Guard) HopBudget() int
```

需要落实的行为与边界：

1. 空串或无法解析的主机返回 ErrInvalidHost；Normalize 先去掉首尾空白，只接受数字地址，纯域名不接受，成功时返回的地址必须已经规范化。
2. 十进制 2852039166、八进制 0251.0376.0251.0376、IPv4 映射写法 ::ffff:169.254.169.254、带 zone 的 fe80::1%eth0 都要先归一到同一地址族，再进入端点判定，不能因为写法不同就漏判。
3. 端点表必须覆盖 169.254.169.254、fd00:ec2::254、100.100.100.200、169.254.170.2 与 metadata.google.internal.；主机名大小写与结尾点不得成为豁免，Classify 要回填对应的 Kind、Vendor 与规范地址。
4. 非元数据目标返回 ErrNotMetadata；Classify 接受 host 与 host:port 两种写法，端口不参与判定。
5. RequireToken：KindIMDSv1 对任何方法都要求令牌；KindIMDSv2 的 PUT 是取令牌路径、放行，其余方法要求令牌；KindGCP 与 KindECS 不使用该令牌，返回 false；未知 Kind 返回 ErrUnknownKind；方法先去空白并转大写，空方法返回 ErrInvalidMethod 且优先于 Kind 判定。
6. IssueToken 要求 audience 非空，否则返回 ErrInvalidAudience；令牌值恰好 64 个小写十六进制字符，Audience 原样回填。
7. VerifyToken 校验令牌属于当前纪元且 audience 一致；audience 不符返回 ErrTokenAudience，伪造、截断或非十六进制的值返回 ErrTokenInvalid，校验通过返回 nil。
8. Rotate 每次调用推进一个密钥纪元，此前签发的令牌一律返回 ErrTokenStale，新纪元签发的令牌继续可用；轮换必须能被并发校验安全观察到，不能出现半新半旧的窗口。
9. CheckHop 放行 2xx 与合法的 3xx；3xx 缺少 Location 返回 ErrInvalidHop；Location 指向元数据端点时返回 ErrMetadataRedirect，逐跳都要复核。
10. CheckChain 先检查跳数，超过 HopBudget 立即返回 ErrTooManyHops（零值配置按 8 处理，正数配置覆盖默认），未超限再逐跳调用同一套判定；恰好 8 跳必须通过。
11. Scrub 从文本里抹掉令牌原文，覆盖 x-aws-ec2-metadata-token 头、token= 查询参数与 Authorization 值；重复调用结果保持不变，不含敏感值的普通文本原样返回。
12. Endpoints 返回按 Kind 与 Host 升序排列的快照副本，调用方修改返回的切片不得影响守卫内部状态。

硬约束：守卫必须可被多个 goroutine 同时调用，令牌校验与纪元的读取必须原子，不得出现读到旧密钥又拒绝新令牌的情况；每请求最多 8 跳重定向的预算对每个调用一致生效，超限请求在发生任何网络动作前就被拒绝。

验收：go test ./... 必须 15 条全部通过；不得修改或跳过测试、不得按固定输入写死；并发校验与轮换自行验证；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```

在包根目录执行，Go 1.23，无第三方依赖；测试位于 `tests/test_imds_endpoint_guard_test.go`。
