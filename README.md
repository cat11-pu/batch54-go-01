# batch54-go-safety-b-06

## 题面

<!-- PROMPT:BEGIN -->
模板站的多个租户共用一套渲染服务，包含关系一律写逻辑名（如 views/home），由注册表在启动阶段固化。上周的故障单显示：有租户把包含名写成 php://filter/convert.base64-encode/resource=views/home，渲染服务未做检查就交给文件层读取，返回了编码后的源码；另一单里有人提交 /etc/passwd 也被当成普通名字放过，因为旧代码只检查了字符串里有没有两点。更糟的是注册表在启动后仍能被写入，两个实例各自注册了同名条目，线上解析结果来回漂移，审计里同一份被污染的包含名在两次请求中指向了不同目标，日志无法对齐。

现在把这块收敛到 gsb/batch54-go-safety-b-06 的 include_registry_resolver.go：包名 task，类型 IncludeTarget 表示一条已固化的包含目标，Registry 持有注册表，root 是唯一的文件根。需要提供的公开接口如下，签名不得改动：

```go
func NewRegistry(root string) *Registry
func (r *Registry) Register(logical string, target IncludeTarget) error
func (r *Registry) Resolve(name string) (IncludeTarget, error)
func (r *Registry) ResolveAll(names []string) ([]IncludeTarget, error)
func (r *Registry) Normalize(name string) (string, error)
func (r *Registry) RejectWrapper(raw string) error
func (r *Registry) Seal() error
func (r *Registry) Sealed() bool
func (r *Registry) Snapshot() Registry
func (r *Registry) Names() []string
func (r *Registry) Len() int
func (r *Registry) Closure(names []string) ([]string, error)
```

故障与边界共 11 条，逐条落地：

① 逻辑名只允许由单斜杠分隔的段组成，段内仅限字母、数字、下划线与点，单段最长 128 字节，超长返回 ErrSegmentTooLong。
② 名字总深度最多 16 段，第 17 段出现时返回 ErrTooDeep，层数只按名字里的分隔符计算，与注册先后无关。
③ 流包装与协议前缀，包括 php://、phar://、data:、file:// 以及大小写混写的形式，必须在任何归一动作之前拒绝，返回 ErrWrapperForbidden。
④ 绝对路径、盘符路径、UNC 形式、含两点段、重复分隔符和百分号编码段一律不接受为逻辑名，返回 ErrPathNotLogical。
⑤ 未注册的逻辑名、末尾带点号的名字、内嵌 NUL 的名字一律返回 ErrUnknownInclude，不得回退到文件系统查找。
⑥ 同一逻辑名重复注册返回 ErrDuplicateLogical，先前条目保持不变，后续解析仍返回旧目标。
⑦ Register 的目标必须带非空 Path 与 64 位十六进制 Digest，否则返回 ErrInvalidTarget，且不产生任何条目。
⑧ Seal 之后注册表转只读：Register 返回 ErrRegistrySealed，Resolve 与 ResolveAll 继续可用；重复 Seal 幂等返回 nil，Sealed 恒为 true。
⑨ ResolveAll 按请求顺序返回目标，任一名字解析失败则整体失败，不返回部分结果。
⑩ Snapshot 返回已封存注册表的副本，对副本的注册请求被拒，原表条目数不变；Names 按字典序升序，Len 返回条目数。
⑪ Closure 从给定名字出发按声明顺序做深度优先展开并去重，返回闭包序列；Requires 成环返回 ErrIncludeCycle，展开深度超过 16 返回 ErrTooDeep。

硬约束有两条：封存后 Resolve 必须支持并发调用，结果与单线程一致，自行用多协程验证，不得靠睡眠凑时序；所有失败路径只能返回上面列出的导出哨兵错误，调用方统一用 errors.Is 判定，不得把内部错误原样透出。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-b-06`
- 包名：`task`
- 实现文件：`include_registry_resolver.go`
- 测试目录：`tests/test_include_registry_resolver_test.go`
