# 故障单：命名查找引用的协议白名单、远程类工厂拒绝与嵌套表达式展开封堵

上周目录查询网关被安全通报点名：日志里有人把 rmi://、factory=、javaCodebase 和 ${jndi: 开头的串当查找名直接送给了目录服务，网关不但没拦，还把原始串写进审计，事后无法解释这些请求为什么被放行。网关每天要处理几十万次查找，审计记录是唯一的复盘依据。修复点就在 gsb/batch54-go-safety-b-12 的 lookup_reference_screener.go：任何用户可控的名字进目录之前，必须先做本地裁决，包名 task，类型名 LookupRef，只允许标准库。

对外签名必须逐字一致：
func NewScreener() *Screener
func (s *Screener) Screen(raw string) (LookupRef, error)
func (s *Screener) ParseScheme(raw string) (Scheme, string, error)
func (s *Screener) AllowHost(host string, port int) error
func (s *Screener) RejectAttributes(name string) error
func (s *Screener) ExpandNested(raw string) (string, error)
func (s *Screener) Audit() []ScreenRecord
func (s *Screener) AllowedHosts() []string
func (s *Screener) Len() int
func (s *Screener) ResetAudit()
func (l LookupRef) String() string
func (sc Scheme) String() string

数据结构：Scheme 是字符串类型，SchemeLDAP 取值 ldap，SchemeLDAPS 取值 ldaps；LookupRef{Scheme Scheme, Host string, Port int, Name string, Raw string}；ScreenRecord{Raw string, Scheme Scheme, Host string, Allowed bool, Reason string}。

故障与边界清单：
一、NewScreener 返回的实例白名单为空、审计为空；AllowHost 把主机与端口登记进白名单，主机为空返回 ErrInvalidHost，端口不在 1 到 65535 之间返回 ErrInvalidPort，同一主机加端口重复登记按幂等处理只保留一条。
二、AllowedHosts 返回主机冒号端口形式的升序副本，改动返回值不影响白名单。
三、Screen 先判空名字与超长：名字为空或全是空白返回 ErrEmptyName，原始输入按字节超过 1024 返回 ErrNameTooLong，长度按原始输入计算，编码后变长的输入同样受限，这两条判定都排在协议与主机校验之前。
四、只有 ldap 与 ldaps 两种协议能过，主机与端口必须和白名单里的某一条完全一致，否则返回 ErrHostNotAllowed。
五、放行时 LookupRef 里协议转小写、主机转小写，缺省端口按 ldap 补 389、按 ldaps 补 636，Name 取路径部分并去掉开头斜杠、保留原始大小写，归一化后的引用要能直接回填到目录查询里。
六、ParseScheme 返回协议与双斜杠之后的剩余串；空串返回 ErrEmptyName，缺分隔符或协议不认识返回 ErrSchemeNotAllowed。
七、每一次 Screen 无论放行还是拒绝都要追加一条审计，记录原始串、能解析出的协议与主机、是否放行以及原因；Audit 按发生顺序返回副本，Len 返回条数，ResetAudit 清空。
八、登记完成后的白名单视为只读快照，重复筛查同一输入结果一致，过程中不得改动已登记的条目，筛查逻辑不写全局可变状态，多个请求各自持有自己的实例。
九、rmi://、dns://、iiop:// 以及 LDAP%3A//、ldap%3a// 这类编码或大小写变体，必须先解码或归一化再按同一规则判定，不能只比对字面前缀，多一层百分号编码不能成为绕过理由。
十、ldap://host/ou=x?factory=...、javaCodebase、javaClassName 等属性一律返回 ErrRemoteFactory 并指出违规属性，绝不把类加载交给目录上下文自行处理，违规项要能被调用方逐条打印。
十一、${jndi:ldap://...} 与 ${${lower:l}dap://...} 一律返回 ErrNestedExpression；展开后即使落回合法主机也不能放行，嵌套展开最多两层，避免二阶展开，也不允许把整串当普通名字继续传。

验收：tests 目录下 15 条测试全部通过，不得修改或跳过测试、不得按固定输入写死；并发与幂等行为自行验证；只做本地实现。

## 运行方式

模块路径：`gsb/batch54-go-safety-b-12`；包名：`task`；实现文件：`lookup_reference_screener.go`；测试文件：`tests/test_lookup_reference_screener_test.go`。

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
