# batch54-go-safety-b-09

## 题面

<!-- PROMPT:BEGIN -->
上周的渗透报告把 XML 解析服务判成了高危：攻击者在文档里写 SYSTEM "file:///etc/passwd"，解析器直接把本机文件内容当实体读回；换个写法用外部 DTD，DTD 里再声明第二个 SYSTEM 指向自己的服务器，第一跳的主机检查完全没管第二跳，数据被带外取走。更麻烦的是错误信道：文件不存在和无权抓取返回的错误文本不一样，攻击者据此判断文件是否存在。服务还完全没有抓取配额，一篇文档能拉几百次外部实体。

现在把外部实体的仲裁收敛到 gsb/batch54-go-safety-b-09 的 entity_fetch_arbiter.go：包名 task，类型 EntityFetch 表示一次实体请求的裁决结果，Arbiter 负责主机清单、文档预算与带外计数。需要提供的公开接口如下，签名不得改动：

```go
func NewArbiter(cfg ArbiterConfig) *Arbiter
func (a *Arbiter) Request(docID, systemID string, kind EntityKind) (EntityFetch, error)
func (a *Arbiter) AllowHost(host string, paths []string) error
func (a *Arbiter) RevokeHost(host string) error
func (a *Arbiter) Allowed(host string) bool
func (a *Arbiter) SetBudget(docID string, fetches, bytes int) error
func (a *Arbiter) Budget(docID string) (int, int, bool)
func (a *Arbiter) RecordBytes(docID string, n int) error
func (a *Arbiter) RecordOOB(docID string, attempt OOBAttempt)
func (a *Arbiter) SanitizeError(err error) error
func (a *Arbiter) Report(docID string) FetchReport
func (a *Arbiter) ResetDocument(docID string) error
```

故障与边界共 11 条，逐条落地：

① 每个文档的抓取预算默认 0 次、0 字节，未显式开启时任何外部实体请求都记 blocked 且原因 budget，不发起任何网络动作。
② SetBudget 的抓取次数与字节数都必须落在配置上限内（默认 4 次、8192 字节），超限返回 ErrBudgetTooHigh，负值返回 ErrInvalidArgument。
③ AllowHost 只接受裸主机名，空串、带协议、带路径、含空格的输入返回 ErrInvalidHost；同一主机可以分多次追加路径前缀。
④ Request 只放行 https 且主机在清单内、路径命中已登记前缀、预算仍有余量的实体；任一条件不满足时返回 Allowed 为 false 的 EntityFetch，Reason 依次为 scheme、host、path、budget、bytes，这种情况不算错误。
⑤ 被拦截的请求不消耗预算、不增加抓取计数；放行的请求每次消耗一次抓取配额。
⑥ file://、file:////host/share、ftp://、gopher:// 等协议变体，以及大小写混写、尾点形式的主机一律 blocked，不做任何豁免。
⑦ 参数实体与外层实体共用同一文档预算，外部 DTD 内再次声明 SYSTEM 的第二跳必须重新仲裁，并按同一个预算扣减。
⑧ RecordBytes 累加已读字节，超过字节预算返回 ErrBudgetExceeded 且不累加；负数字节返回 ErrInvalidArgument。
⑨ RecordOOB 按文档累计带外尝试次数，并按主机去重记录；Report 返回该文档的抓取次数、字节、拦截次数与带外尝试。
⑩ SanitizeError 把任何底层错误统一收敛为 ErrMalformedDocument，实体不存在与无权抓取对外呈现完全相同的错误文本与状态。
⑪ 结构非法的 systemID（缺协议、无法解析）返回 ErrMalformedDocument；未知的 EntityKind 返回 ErrInvalidKind。

硬约束有三条：预算扣减必须原子，多个协程同时请求同一文档的额度时放行数不得超过剩余配额，不得用先读后写的方式扣减；每文档 4 次与 8KB 是硬上限，任何路径都不得先抓取再记账；对外错误只有一种文本，不得把底层错误原样透出。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；并发与预算自行验证，只能做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-b-09`
- 包名：`task`
- 实现文件：`entity_fetch_arbiter.go`
- 测试目录：`tests/test_entity_fetch_arbiter_test.go`
