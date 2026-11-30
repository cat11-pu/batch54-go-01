安全巡检发现某容器仍然能写宿主机的设备节点。复核时看到白名单里先放行了读写、随后又补了一条只读的收窄规则，收窄没有生效，巡检脚本据此判定策略失效；另一个节点上先写了设备规则再写入 a 全放行，旧的拒绝规则没有被清掉，策略和预期完全相反，审计日志里连一条拒绝记录都没有；还有一条只针对块设备次号 7 的通配规则，把字符设备同号也放了进来，等于给容器多开了一扇门。故障单落在 `gsb/batch54-go-safety-d-25` 的 `device_cgroup_rule_engine.go`，包名 `task`，规则值类型 `DeviceRule`，引擎由 `NewEngine` 构造。需要把规则解析、顺序求值、全放行重置和通配匹配一起补齐。

公开接口如下，签名不得改动：

```
func ParseRule(line string) (DeviceRule, error)
func NewEngine() *Engine
func Compile(rules []DeviceRule) (*Engine, error)
func (e *Engine) AddRule(r DeviceRule) (RuleID, error)
func (e *Engine) Allow(dev Device) (bool, error)
func (e *Engine) Remove(id RuleID) error
func (e *Engine) Explain(dev Device) string
func (e *Engine) Default(allow bool) error
func (e *Engine) Rules() []DeviceRule
```

行为要求如下：

1) ParseRule 接受 a 与“设备类型 主:次 权限”两种文本，主或次可写星号表示通配；类型不是块或字符设备、权限缺位或含非法字符、字段数量不对都返回 ErrBadRule。
2) AddRule 校验规则本身：除全放行规则外，类型只能是块或字符设备，权限位不能为空，否则 ErrBadRule；规则 ID 从 1 开始单调递增，删除后也不复用旧 ID。
3) 单引擎规则上限 512，超出返回 ErrTooManyRules。
4) Compile 按输入顺序生成只读引擎，规则 ID 从 1 连续分配，对只读引擎调用 AddRule 或 Remove 返回 ErrImmutable。
5) 未命中任何规则时按默认裁决，默认拒绝，Default(true) 之后才默认放行，切换后立即对后续未命中设备生效。
6) Allow 要求规则权限位完整覆盖设备请求的全部权限位才放行，只覆盖一部分按拒绝处理。
7) 同一个设备命中多条规则时末条获胜，先放宽再加收窄，收窄必须立刻生效。
8) 全放行规则清空此前全部规则并全部放行，之后追加的规则仍然可以重新收窄。
9) 通配规则只匹配指定设备类型与次号，例如块设备通配规则不得命中同号的字符设备；主号通配同理。
10) Remove 按 ID 删除规则，未知 ID 返回 ErrNoRule，删除后立即影响后续裁决；Rules 按插入顺序返回规则副本，外部改写副本不影响引擎。
11) Explain 返回命中的规则序号与裁决结果，未命中时返回默认裁决的说明文本，便于安全审计留痕。
12) 并发与不可变约束：AddRule、Remove 与 Allow 并发时裁决只能看到一致的规则集合，不得出现半更新；Compile 产出的引擎在并发裁决下保持只读不变。

验收口径：`go build ./...`、`go vet ./...` 无告警，`go test ./...` 的 15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发场景需要自行验证；实现只用标准库，只做本地代码。