# batch54-go-safety-b-02

OAuth 客户端在授权码流程里只比对回调地址的字符串前缀，结果 https://app.example.com/cb-evil 这类相邻地址被当成合法目标放行；还有请求把身份部分塞进地址，https://app.example.com@evil.io/cb 也被接受。有客户端在注册时把带查询串的地址写了进去，授权码随参数流向第三方；还有客户端在两个版本之间反复注册，旧地址没有整份失效，审计里也查不到某次跳转到底是放行还是拒绝，出事之后无法回溯是谁放行了哪一条地址。

请修 `gsb/batch54-go-safety-b-02` 下的 `redirect_uri_registry.go`，包名 `task`，核心类型为 `ClientRedirect` 与 `Registry`，并保持下列签名不变：

- `func NewRegistry() *Registry`
- `func (r *Registry) Register(clientID string, uris []string) error`
- `func (r *Registry) Match(clientID, raw string) (ClientRedirect, Verdict, error)`
- `func Normalize(raw string) (Normalized, error)`
- `func (r *Registry) AllowLoopback(clientID string, on bool) error`
- `func (r *Registry) AllowSubpaths(clientID string, on bool) error`
- `func (r *Registry) Diff(clientID string, next []string) (added, removed []string)`
- `func (r *Registry) Audit() []MatchRecord`
- `func (r *Registry) Registered(clientID string) []ClientRedirect`
- `func (r *Registry) Remove(clientID string) error`

行为与边界：

1. Register 校验：客户端标识为空返回 `ErrEmptyClientID`；地址列表为空返回 `ErrEmptyRedirectList`；超过 32 条返回 `ErrTooManyRedirects`；含查询串或片段返回 `ErrURIHasQueryAndFragment`；相对地址、缺少 scheme 或主机返回 `ErrInvalidURI`；同一客户端内规范化后重复返回 `ErrDuplicateRedirect`；32 条上限按规范化后的地址计数。任何一条不合法都整份失败，旧快照保持原样。
2. 非回环地址只接受 https；http 只允许 127.0.0.1 与 [::1] 这类回环 IP 字面量，其余 http 地址返回 `ErrInvalidURI`。
3. 再次 Register 覆盖该客户端的整份列表，旧地址立即失效；Remove 删除整个客户端，未知客户端不报错。
4. Normalize 解析绝对地址，scheme 与主机小写化，路径大小写与末尾斜杠原样保留，端口原样保留；地址里的用户信息单独放进 User 字段，不混进主机；解析失败、缺少主机返回 `ErrInvalidURI`。
5. Match 对未知客户端返回 `ErrUnknownClient`；raw 无法解析返回 `ErrInvalidURI`；这两类不产生审计记录。命中时返回的 ClientRedirect 带上 ClientID、规范化后的完整地址以及 scheme、host、port、path 四个分量。
6. scheme 与注册值不一致返回 `Verdict{Allowed: false, Reason: "scheme_mismatch"}`。
7. 主机必须逐字节一致，不做后缀、参数或尾点等宽松比较，不一致返回 `host_mismatch`。
8. 端口：注册值带端口时请求端口必须相同；注册值不带端口时请求也不能带端口，否则返回 `port_mismatch`。例外：AllowLoopback 打开的客户端，http 的 127.0.0.1 与 [::1] 允许任意端口，返回 `Allowed: true`、`Reason: "allow_loopback_port"`；localhost 与其他主机不享受该豁免。
9. 路径默认只接受与注册值完全相同的一条；AllowSubpaths 打开后额外接受以「注册路径 + /」开头且不含 `.`、`..` 段的子路径，返回 `allow_subpath`；/cb-evil 这类相邻字符串与含点段的路径必须是 `path_prefix`。
10. Diff 返回相对当前注册表新增与移除的规范化地址，两个列表各自升序，不修改注册表；例如当前注册 a、b 两条，传入 b、c 两条，则新增为 c、移除为 a。
11. Audit 按调用顺序返回最近的裁决记录，包含 ClientID、Raw、Allowed、Reason，最多保留 256 条，超出后丢弃最旧的记录；Match、Register、Audit 会被并发调用，快照替换与读取必须并发安全。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；并发与替换行为自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-b-02`，包名 `task`，实现文件 `redirect_uri_registry.go`，测试文件 `tests/test_redirect_uri_registry_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
