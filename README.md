# 悬空别名接管核验异常（安全 / 漏洞检测与攻防）

## 现象

资产巡检平台在上周一次性收到四十多条高危告警，复核后发现大部分是误报：脚本只要看到 CNAME 就判定悬空，完全没有看终点返回的是认领页还是未认领页；还有几条链在 `a→b→c→b` 处原地打转，探测任务跑了整晚没有结束。真正需要处理的几个例子反而被漏掉：`a.example.com` 指向对象存储桶，桶已被删除，返回的 404 页面里带着提供方特征，却没有进入待认领列表；另一个主机的 CNAME 链在第 6 跳仍然是 CNAME，脚本没有终止，也没留下前几跳的证据。接管声明的核验同样形同虚设，同一个 nonce 可以被不同主机反复使用，任意租户都能冒领别人的域名。相关代码在 `gsb/batch54-go-safety-b-19` 模块，文件名 `dangling_alias_verifier.go`，包名 `task`，核心类型 `DanglingAlias`。

## 接口

核验器收口在 `gsb/batch54-go-safety-b-19`，文件名 `dangling_alias_verifier.go`，包名 `task`，核心类型 `DanglingAlias`。`NewDanglingAlias(cfg AliasConfig) *DanglingAlias` 创建核验器；`Observe(host string, chain []string, probe ProbeResult) (DanglingAlias, error)` 记录一次观察并返回快照；`Fingerprint(provider string) []Matcher` 返回提供方指纹；`Classify(probe ProbeResult) ClaimState` 判断认领状态；`VerifyClaim(host, nonce string) (bool, error)` 核验接管声明；`Score(alias DanglingAlias) Level` 与 `State(host string) HostState` 给出级别与状态；`Probes(host string) int`、`ChainDepth(chain []string) int`、`HasCycle(chain []string) bool`、`Providers() []string`、`EvidenceFor(host string) []string`、`Summary(alias DanglingAlias) string`、`Reset()` 用于配额、链形态、指纹库、证据与状态清理。

## 类型

```go
type Matcher struct {
	Provider     string
	StatusCode   int
	BodyContains string
}

type ProbeResult struct {
	StatusCode int
	Body       string
	NXDomain   bool
	Err        string
}

type AliasConfig struct {
	MaxProbes int
	MaxChain  int
}

type DanglingAlias struct {
	Host     string
	Chain    []string
	Provider string
	Status   HostState
	Level    Level
	Evidence []string
	// 其余内部字段由实现决定
}
```

## 行为要求

1. `Observe` 校验 host 非空、chain 非空、`chain[0]` 与 host 一致、每一跳非空；分别返回 `ErrInvalidHost`、`ErrInvalidChain`、`ErrChainMismatch`，非法输入不得消耗探测配额。
2. 每主机每小时最多探测 20 次（`MaxProbes` 可配），超出返回 `ErrProbeQuota`；`Probes` 按主机独立计数且不超过上限。
3. `State` 初始为 `unknown`，一次成功观察后变为 `observed`，结果按 host 保存在内存状态机里。
4. `Observe` 返回快照，包含 Host、Chain 副本、Status、Level 与 Evidence；调用方事后修改传入的 chain 切片不得改变快照内容。
5. 指纹库内置 `aws-s3`、`azure-blob`、`github-pages` 等提供方，`Providers` 返回有序且唯一的列表，`Fingerprint` 返回匹配器副本，未知提供方返回空列表。
6. `ChainDepth` 返回跳数，单跳链为 0；`HasCycle` 判断链中是否出现重复主机；超过 `MaxChain` 的链必须终止。
7. `Score` 按状态定级：`observed` 为 `none`，`candidate` 为 `high`，`chain_too_long` 为 `medium`，`cycle` 为 `low`，`claimed` 与 `verified` 为 `none`。
8. 未认领判定：CNAME 终点 NXDOMAIN，或返回带提供方指纹的 404 页面，才可进入 `candidate`；返回 403、401 的认领页只能算 `claimed` 或 `unknown`，不能报悬空。
9. 链与环：多跳 CNAME、环和自引用必须终止并给出 `cycle` 或 `chain_too_long` 的具体状态，不能只比较首跳与末跳。
10. 声明核验：接管声明必须是一次性 nonce 的 TXT 且与待接管 host 绑定，重复 nonce 返回 `ErrNonceUsed`，使用其他主机的 nonce 返回 `ErrClaimMismatch`。
11. `Reset` 清空主机状态、探测计数与 nonce 记录；指纹库为不可变快照，观察过程不得改写它；同一主机的状态迁移只能前进，不能因为一次普通 200 响应退回 `unknown`。

## 硬约束

资源上限：每主机每小时探测次数与链长都有硬上限，超限必须终止并显式报错。幂等：nonce 只能消费一次，重复声明不得再次生效。状态：按 host 持久化的状态机在进程内保持一致，清空后回到初始态。

## 验收

`go test ./... -count=1` 的 15 条用例全部通过；不得修改或跳过测试，不得按固定输入写死；配额、快照隔离与环检测自行验证；只做本地内存实现，不引入第三方依赖。模块路径 `gsb/batch54-go-safety-b-19`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。
