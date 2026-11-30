# 会话固定痕迹审计异常（安全 / 漏洞检测与攻防）

## 现象

单点登录平台上线前做最后一轮会话安全复核，三份记录互相打架：一份说登录完成后会话标识已经换新，另一份抓包里登录前后的会话 ID 完全相同，还有一份显示兄弟子域收到过 Domain 覆盖整站的会话 Cookie。更麻烦的是，有请求先带着一个服务端并不认识的会话 ID 进来，紧接着系统就用这个值创建了会话，事后没有任何风险记录。现有审计逻辑只在事件到达时计数，既不做登录前后比对，也不看 Cookie 作用域，导致会话固定类攻击完全没有留痕，值班同学无法判断哪些会话需要强制下线。审计器收口在 `gsb/batch54-go-safety-b-17` 模块，文件名 `fixation_trace_auditor.go`，包名 `task`，核心类型 `SessionTrace`。

## 接口

审计器收口在 `gsb/batch54-go-safety-b-17`，文件名 `fixation_trace_auditor.go`，包名 `task`，核心类型 `SessionTrace`。`NewSessionTrace(cfg TraceConfig) *SessionTrace` 创建审计器；`Ingest(ev Event) error` 写入事件；`Audit(subject string) (SessionTrace, Report, error)` 返回该 subject 的事件快照与审计报告；`AdoptionCheck(session string) (bool, error)`、`RotationCheck(session string) (bool, error)`、`CookieScopeCheck(session string) ([]Finding, error)` 分别检查客户端预置标识采用、标识轮换与 Cookie 作用域；`Score(report Report) Level` 定级；`Events(subject string) []Event`、`EventCount() int`、`Count() int`、`Subjects() []string`、`Reset()`、`Replay(events []Event) error` 用于读取、快照计数、总数、列举、清空与幂等重放。

## 类型

```go
type Event struct {
	Kind    string
	Subject string
	Session string
	SID     string
	PrevID  string
	Cookie  CookieAttrs
	Seq     int
	At      time.Time
}

type CookieAttrs struct {
	Name     string
	Value    string
	Domain   string
	Path     string
	Secure   bool
	HTTPOnly bool
}

type Finding struct {
	Kind    string
	Subject string
	Session string
	Detail  string
}

type Report struct {
	Subject  string
	Level    Level
	Findings []Finding
	Events   int
}

type TraceConfig struct {
	MaxEvents     int
	ReorderWindow time.Duration
}
```

## 行为要求

1. `Event` 的 `Kind` 只接受 `session_created`、`login`、`rotate`、`set_cookie`、`request` 五类，`Subject` 为空或 `Kind` 未知时 `Ingest` 返回 `ErrInvalidEvent`，拒绝的事件不得进入计数。
2. 每个 subject 最多保留 `MaxEvents` 条事件，缺省 512，超出后丢弃时间最早的一条，`Count` 与 `Events` 的长度都必须反映这个上限。
3. 乱序容忍窗口缺省 30 秒：事件时间比该 subject 已见最新时间早出窗口时 `Ingest` 返回 `ErrOutOfWindow`；窗口内到达的乱序事件要按时间升序出现在 `Events` 中。
4. `Ingest` 必须并发安全，多个写入方同时处理不同 subject 时事件计数不得丢失，`Subjects` 也不得出现重复项。
5. `Audit` 返回该 subject 的快照与 `Report`，`Report` 带 subject、事件数和发现列表；未知 subject 返回 `ErrSubjectUnknown`；快照的 `EventCount` 与 `Events` 只能看到该 subject 自己的事件。
6. `Score` 按发现种类定级：没有发现为 `none`，仅低危为 `low`，中危为 `medium`，高危为 `high`，多个发现取最高级。
7. `RotationCheck` 判断登录或轮换后会话标识是否已经变化，未知会话返回错误；正常的标识更换必须返回 true。
8. 登录前后会话标识相同必须判为高危，即便期间有 Set-Cookie 重发或 Cookie 属性变更，也不能因为看到重发就认为已经修复。
9. 请求携带服务端不认识的 SID、随后系统直接以该值创建会话时，`AdoptionCheck` 必须判定为预置标识被采用，不能默认认为新会话一定使用随机标识。
10. 兄弟子域设置 `Domain=.example.com` 的会话 Cookie，或 `Secure`、`HttpOnly` 缺失，`CookieScopeCheck` 必须分别给出 `domain_widened` 与 `missing_secure` 或 `missing_httponly` 的 `Finding`，不能只解析单条 Cookie 的 Path。
11. `Replay` 对同一批事件重复调用必须幂等，`Reset` 清空全部 subject 与事件；事件始终按 subject 聚合，不能跨 subject 串扰。

## 硬约束

容量：每个 subject 最多保留 512 条事件，超出淘汰最旧。顺序与幂等：乱序窗口外的事件必须拒绝，窗口内的事件按时间排序，重放同一批事件不产生重复。并发：多写入方同时到达时计数与索引保持一致。

## 验收

`go test ./... -count=1` 的 15 条用例全部通过；不得修改或跳过测试，不得按固定输入写死；并发写入与乱序到达自行验证；只做本地内存实现，不引入第三方依赖。模块路径 `gsb/batch54-go-safety-b-17`，包名 `task`，测试位于 `tests/` 目录，在模块目录执行 `go test ./... -count=1`。
