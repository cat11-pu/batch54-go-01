# 依赖来源审计异常（安全 / 漏洞检测与攻防）

## 现象

供应链审计在季度盘点时发现三类说不清来源的依赖：锁文件里 `corp.example/util` 明明属于公司私有命名空间，实际下载来源却是公共代理；同一个版本在镜像索引里的摘要和锁文件对不上，构建却照样通过；还有 `corp-example-util`、`util` 这类近似名字混进了内部依赖清单，被前缀匹配直接放行。更严重的是，某个内部包被公共源上一个更高的版本顶替，审计报表按版本号取了最大值，把真正的私有版本静默丢掉了。审计流程需要只读、离线、可复算的来源判定，并把每类问题落成固定规则与分级。相关代码在 `gsb/batch54-go-safety-b-20` 模块，文件名 `registry_provenance_auditor.go`，包名 `task`，核心类型 `RegistryOrigin`。

## 接口

审计器收口在 `gsb/batch54-go-safety-b-20`，文件名 `registry_provenance_auditor.go`，包名 `task`，核心类型 `RegistryOrigin`。`NewProvenanceAuditor(cfg ResolverConfig, index []IndexEntry) *ProvenanceAuditor` 创建审计器；`Audit(lock Lockfile, cfg ResolverConfig) ([]Finding, error)` 审计整份锁文件；`ResolveSource(name string) (RegistryOrigin, error)` 返回实际来源；`ScopeOwned(scope string) bool` 判断私有归属；`CompareVersion(a, b string) (int, error)` 比较版本；`IntegrityMatch(name, version, sum string) (bool, error)` 比较摘要；`Pin(name, version, sum string) error` 固定依赖；`Pins() map[string]string`、`Scopes() []string`、`LevelForRule(rule string) Level`、`RuleOrder() []string`、`RegistryOrigin.Label() string` 用于读取快照、规则顺序与标签。

## 类型

```go
type LockEntry struct {
	Name    string
	Version string
	Sum     string
	Replace string
}

type Lockfile struct {
	Dependencies []LockEntry
}

type ResolverConfig struct {
	PrivateScopes map[string]string
	PublicProxy   string
	MaxDeps       int
}

type IndexEntry struct {
	Name    string
	Version string
	Sum     string
	Source  string
}

type Finding struct {
	Name    string
	Version string
	Rule    string
	Level   Level
	Detail  string
}

type RegistryOrigin struct {
	Name    string
	Version string
	Source  string
	Scope   string
	Public  bool
	Sum     string
}
```

## 行为要求

1. `Audit` 只读，不修改传入的锁文件与解析配置；单锁文件依赖上限 5000（`MaxDeps` 可配），超限返回 `ErrTooManyDependencies`，且必须在任何发现计算之前返回。
2. 发现按 name、version、rule 三元组去重，输出按 name 与规则固定顺序稳定排序，同一问题不得重复出现。
3. 依赖摘要为空时报告 `missing_sum`，级别 `low`；不得静默跳过或当成通过。
4. `CompareVersion` 按语义化版本逐段比较数值，预发布版本低于同号正式版，非法版本返回 `ErrInvalidVersion`；返回值只能是 -1、0、1。
5. `ScopeOwned` 只对配置里精确声明的私有前缀返回 true，空串与未声明前缀返回 false；`Scopes` 返回有序唯一的前缀列表。
6. `ResolveSource` 按离线索引返回依赖的实际来源，并标明是否公共源；索引中不存在的模块返回 `ErrUnknownModule`，默认不发起任何网络查询。
7. `IntegrityMatch` 对索引中存在的同名同版本依赖比较摘要，一致返回 true；name 或 version 不存在返回 `ErrUnknownModule`。
8. 私有前缀模块出现在公共源，或公共源存在同名更高版本时，必须报 `scope_from_public` 且级别 `critical`，不能按版本最高者静默选择。
9. 同版本摘要与锁文件不一致必须报 `sum_mismatch` 并拒绝；依赖被 replace 到未审计来源必须报 `replace_unaudited`，不能只比较版本号。
10. `corp.example/util` 与 `corp-example-util` 这类近似名必须报 `typosquat`，与 `util` 这类缺失前缀的裸名必须报 `unresolved_scope`，不能只做前缀字符串匹配。
11. `Pin` 校验版本格式与摘要格式，摘要必须以 `h1:` 开头且非空，否则返回 `ErrInvalidVersion` 或 `ErrInvalidSum`；同名不同版本或不同摘要返回 `ErrPinConflict`，`Pins` 返回快照副本；审计过程保持离线，只读本地索引。

## 硬约束

只读快照：审计不得改写锁文件、解析配置与离线索引。幂等与顺序：发现按三元组去重，输出顺序固定，重复审计同一输入得到同一结果。容量：单锁文件依赖数有硬上限，超限在计算之前报错。

## 验收

`go test ./... -count=1` 的 15 条用例全部通过；不得修改或跳过测试，不得按固定输入写死；只读性、去重与上限自行验证；只做本地内存实现，不引入第三方依赖，不发起网络查询。模块路径 `gsb/batch54-go-safety-b-20`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。
