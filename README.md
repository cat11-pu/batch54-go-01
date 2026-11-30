# 跨源来源裁决异常（安全 / 漏洞检测与攻防）

## 现象

前端与网关联调时出现一组很典型的跨源事故：应用从 `https://app.example.com` 调接口，预检请求有时放行、有时被拒；另一个租户把允许来源配成通配符后，网关仍然把 Allow-Credentials 一起返回，浏览器把任意站点都当成可信来源。更细的抓包显示，允许列表里写了 `*.example.com`，结果 `https://example.com.evil.io` 也被放行；还有 sandbox iframe 发来的 `Origin: null` 被当成普通字符串直接回显。运维在三个环境分别复现后确认这不是偶发：策略改动、缓存命中与预检方法都会改变结果，同一份允许列表在不同实例上返回的响应头甚至不一致，前端表现为时好时坏。网关需要一套可预测的来源裁决引擎，把是否回显、是否允许凭据、是否必须加 Vary 这三件事一次算清。相关代码在 `gsb/batch54-go-safety-b-18` 模块，文件名 `cors_origin_verdict_engine.go`，包名 `task`，核心类型 `OriginVerdict`。

## 接口

裁决引擎收口在 `gsb/batch54-go-safety-b-18`，文件名 `cors_origin_verdict_engine.go`，包名 `task`，核心类型 `OriginVerdict`。`Evaluate(origin string, cfg OriginPolicy, credentials bool) (OriginVerdict, error)` 给出裁决；`MatchExact(origin, allowed string) bool` 与 `MatchSubdomain(origin, pattern string) bool` 判断匹配；`VaryRequired(v OriginVerdict) bool` 判断是否需要 Vary；`Deny(reason string) OriginVerdict` 与 `Allow(origin string) OriginVerdict` 构造裁决；`ParseOrigin(raw string) (OriginParts, error)` 解析来源；`NormalizeHost(host string) string` 归一化主机；`OriginPolicy.Clone() OriginPolicy` 复制策略快照；`NewVerdictCache(capacity int) *VerdictCache`、`Get(origin string) (OriginVerdict, bool)`、`Put(origin string, v OriginVerdict) bool`、`Size() int` 提供容量受限的裁决缓存。

## 类型

```go
type OriginParts struct {
	Scheme string
	Host   string
	Port   string
}

type OriginPolicy struct {
	Tenant           string
	Allowed          []string
	AllowNull        bool
	AllowCredentials bool
}

type OriginVerdict struct {
	Origin           string
	Allowed          bool
	EchoOrigin       string
	AllowCredentials bool
	Vary             bool
	Reason           string
	Notes            []string
}

type VerdictCache struct {
	// 内部字段由实现决定
}
```

## 行为要求

1. `ParseOrigin` 严格按 `scheme://host[:port]` 解析，scheme 与 host 归一为小写，path 与 query 不参与匹配；缺少 scheme 或 host 的来源返回 `ErrInvalidOrigin`。
2. `MatchExact` 先归一化再比较 scheme、host 与 port，端口不同不算命中，同一来源必须命中。
3. `MatchSubdomain` 只接受 `*.example.com` 这类通配模式，至少要求一级子域命中。
4. `Evaluate` 对允许列表精确命中返回允许裁决，回显归一化后的具体 Origin，`VaryRequired` 为 true，`Reason` 为空。
5. 允许列表包含 `*` 且请求不带凭据时回显 `*`，`VaryRequired` 为 false，`HeaderValue` 返回 `*`。
6. 未命中任何规则时返回 `Deny("origin_not_allowed")`，`Allowed` 为 false，`HeaderValue` 为空字符串；`Allow` 构造的裁决必须回显传入来源并要求 Vary，`Deny` 构造的裁决必须携带 reason、说明非空且 `HeaderValue` 为空。
7. 允许列表为 `*` 且请求要求凭据时必须 `Deny("wildcard_with_credentials")`；精确命中具体来源并要求凭据时只能回显该来源并加 Vary，绝不能回显 `*`。
8. 通配子域必须按点边界匹配：`*.example.com` 不得命中 `example.com.evil.io`、`evilexample.com`、带尾点的 `example.com.` 以及含用户信息的 URL。
9. `Origin: null` 默认 `Deny("null_origin")`；只有策略显式允许 null 且请求不带凭据时才能放行，null 与凭据组合必须拒绝。
10. 策略是不可变快照：`Clone` 必须深拷贝 `Allowed` 切片，`Evaluate`、`MatchExact`、`MatchSubdomain` 不得修改传入策略；调用方修改原始切片后已克隆的策略不受影响。
11. 裁决缓存容量上限缺省 1024，超出后按插入顺序淘汰最旧条目，`Put` 返回是否发生淘汰，`Get` 只对仍存在的键返回值；缓存必须可并发读写。

## 硬约束

快照：策略以不可变快照参与裁决，克隆必须与原始切片脱钩。容量：缓存条目数有硬上限，超限按插入顺序淘汰并显式报告。并发：缓存读写与多租户裁决并发执行时不得串数据。

## 验收

`go test ./... -count=1` 的 15 条用例全部通过；不得修改或跳过测试，不得按固定输入写死；并发读写与缓存淘汰自行验证；只做本地内存实现，不引入第三方依赖。模块路径 `gsb/batch54-go-safety-b-18`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。
