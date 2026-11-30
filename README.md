# 会话令牌复用与失效异常（安全 / 漏洞检测与攻防）

## 现象

结算网关在一周内收到两类互相矛盾的工单：一类是用户双击提交后本应只成功一次，实际两次请求都返回通过，同一笔转账被扣了两遍；另一类是同一个防跨站令牌出现在两条不同请求里都被判为有效，服务端日志里看不到任何复用拦截。安全审计进一步发现，令牌被消费之后同会话的其他令牌仍然能继续提交，等于整个会话的校验没有真正失效；轮换动作执行过之后，旧令牌也照样能被重放。问题集中在令牌账本上：签发、校验、消费、失效与清理没有闭环，复用检测和会话级吊销都缺位。相关代码在 `gsb/batch54-go-safety-b-16` 模块，文件名 `csrf_token_reuse_detector.go`，包名 `task`，核心类型 `ReuseLedger`。

## 接口

授权网关在 `gsb/batch54-go-safety-b-16` 模块收口，文件名 `csrf_token_reuse_detector.go`，包名 `task`，核心类型 `ReuseLedger`。`NewReuseLedger(cfg LedgerConfig) *ReuseLedger` 创建账本；`Issue(session, action string) (Token, error)` 为会话的指定动作签发一次性令牌；`Verify(session, action, token string) (Verdict, error)` 校验并消费；`Consume(token string) error` 按令牌值直接消费；`OnReuse(session string) (int, error)` 吊销会话全部在途令牌；`Rotate(session string) error` 切换会话代际；`GC(now time.Time) int` 清理墓碑；`HashToken(raw string) string` 返回摘要；`Pending(session string) int`、`Tombstones() int`、`Stats() LedgerStats`、`SessionStatus(session string) SessionState` 分别用于在途计数、墓碑计数、聚合统计与族状态查询。

## 类型

```go
type LedgerConfig struct {
	TTL          time.Duration
	Grace        time.Duration
	TombstoneTTL time.Duration
	MaxPending   int
	Now          func() time.Time
}

type Token struct {
	Raw       string
	Session   string
	Action    string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

type Verdict string

type SessionState string

type LedgerStats struct {
	Sessions   int
	Pending    int
	Consumed   int
	Tombstones int
}
```

## 行为要求

1. `LedgerConfig` 的 `TTL` 缺省 30 分钟、`Grace` 缺省 10 秒、`TombstoneTTL` 缺省 24 小时、`MaxPending` 缺省 32；`Now` 是取时函数，缺省 `time.Now`。
2. `Issue` 返回的 `Token` 必须绑定 `session` 与 `action`，`Raw` 每条唯一，`IssuedAt` 取当前时间，`ExpiresAt` 等于 `IssuedAt` 加 `TTL`；账本只保存 SHA-256 十六进制摘要，`HashToken` 对同一输入稳定、对不同输入不同，不得回显原值。
3. 单会话在途令牌数达到 `MaxPending` 后再次 `Issue` 必须返回 `ErrTooManyPending`，不能挤掉旧令牌。
4. `Verify` 命中合法且未消费的令牌时返回 `VerdictOK` 并在同一临界区内消费，`Pending` 随之减少。
5. 未知令牌返回 `VerdictInvalid`；超过 `ExpiresAt` 的令牌返回 `VerdictExpired`；这两种拒绝都不以 error 返回。
6. `Consume` 对未知令牌返回 `ErrUnknownToken`，对已消费令牌返回 `ErrTokenConsumed`，成功后 `Pending` 减一。
7. 消费后的令牌进入墓碑，`Tombstones` 可计数；`GC` 删除存活超过 `TombstoneTTL` 的墓碑并返回清理条数，未到期的墓碑不得被清掉。
8. `OnReuse` 使会话全部在途令牌失效并返回失效条数，`SessionStatus` 由 `active` 变为 `invalidated`；未知会话返回 `ErrSessionUnknown`，且不得凭空创建会话。
9. 已消费令牌再次 `Verify` 必须返回 `VerdictReused`，并触发该会话令牌族整体失效；此后同会话其他未消费令牌返回 `VerdictSessionInvalidated`，不能降级成普通无效。
10. 动作不匹配返回 `VerdictActionMismatch`，跨会话使用返回 `VerdictSessionMismatch`；两种情况都不得消费或删除合法令牌，原令牌仍然可用。
11. `Rotate` 切换会话代际，旧代令牌在 `Grace` 内只允许成功校验一次，宽限期结束后必须返回 `VerdictExpired` 或 `VerdictReused`，不能无限重放。
12. 并发与原子性：同一令牌被并发 `Verify` 时至多一次 `VerdictOK`，其余按复用处理；账本按会话分片加锁，`Issue`、`Verify`、`GC` 并发调用不得破坏计数或产生重复令牌。

## 硬约束

并发：同令牌并发校验只能有一次成功，失败方必须看到复用裁决而不是过期或无效。容量：每个会话的在途令牌数有硬上限，超限一律显式报错。幂等：已消费令牌与墓碑记录不得被重复消费或重复清理。

## 验收

`go test ./... -count=1` 的 15 条用例全部通过；不得修改或跳过测试，不得按固定输入写死；并发与轮换场景自行验证；只做本地内存实现，不引入第三方依赖。模块路径 `gsb/batch54-go-safety-b-16`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。
