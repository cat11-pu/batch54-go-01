# batch54-go-safety-d-16

## 题面

某云平台的准入网关在灰度新策略后收到三组互相矛盾的工单：运维把一条拒绝规则改成只发警告，同一批部署请求仍然被拦下；安全同学发现对象缺少必填字段时，有的命名空间被静默放行，有的被直接拒绝，两边报表对不上；审计则抱怨同一批对象两次提交拿到的拒绝理由条数和顺序不同，无法归因。排查后问题集中在 gsb/batch54-go-safety-d-16 的 admission_policy_evaluator.go：包名 task，核心类型 AdmissionRule，需要把规则匹配、失败策略与警告通道重新对齐。

对外签名保持如下，不得改名：

- func NewRule(spec RuleSpec) (*AdmissionRule, error)
- func ValidateSpec(spec RuleSpec) error
- func NormalizeOp(op Operation) (Operation, error)
- func (r *AdmissionRule) Matches(obj Object, op Operation) (bool, error)
- func (r *AdmissionRule) SetFailurePolicy(p FailurePolicy) error
- func Evaluate(rules []*AdmissionRule, objs []Object, op Operation) (Decision, error)
- func Order(rules []*AdmissionRule) error
- func (d Decision) Reasons() []string
- func (d Decision) Warns() []string

规则表达式按逗号拆成若干项，key=value 查对象标签，field:key=value 查对象字段；Ops 为空表示对所有操作生效。

具体故障与边界如下：

① NewRule 拒绝空 ID 和未知动作，统一返回 ErrInvalidSpec；规则未显式设置失败策略时按 Deny 处理，避免漏配导致放行。
② 操作名大小写不敏感，create 规范化为 CREATE；未知操作返回 ErrInvalidOperation，不能静默当成放行。
③ Matches 对缺失标签返回 false 且错误为 nil，对缺失的 field: 引用返回 ErrMissingField，两种缺失必须区分开。
④ Matches 在操作不在 Ops 列表时返回 false 且错误为 nil；Ops 为空时该规则对所有操作参与求值。
⑤ Evaluate 先按 Order 升序、同值按 ID 升序处理规则；规则列表为空返回 ErrNoRules，不得返回放行。
⑥ 同一个对象上第一条命中的 deny 规则立即短路，后续规则的条件不再求值，该对象的拒绝理由只取这一条，防止后置规则的条件错误污染结论。
⑦ 各对象的拒绝理由按规则 ID 升序合并去重；Matched 同样按规则 ID 升序去重，保证两次提交的报表逐行一致。
⑧ 条件求值出错时按该规则自己的 failurePolicy 处置：Deny 记为拒绝，理由文本固定为「规则ID: evaluation error」；Ignore 放行且不得往警告通道写任何内容。
⑨ warn 规则即使唯一命中，也只把消息写入 Warns 通道，不改变 Allowed，也不产生任何拒绝理由。
⑩ SetFailurePolicy 只接受 Deny 与 Ignore，其他值返回 ErrInvalidPolicy；Order 发现重复 ID 返回 ErrDuplicateRuleID，且不得留下部分排序的切片。
⑪ Evaluate 与 Matches 允许并发调用，规则编译完成后不得被修改；Order 只重排传入切片，不改变规则自身内容。

硬约束：Evaluate 对多对象只做一次顺序遍历并保证短路，任何被短路跳过的规则不得产生副作用；同一批输入重复求值必须得到逐字节一致的 Reasons 与 Matched。验收要求：go test ./... 的 15 条用例全部通过，不得修改或跳过用例、不得按固定输入写死；并发调用、多对象合并与错误策略需要自行验证；只允许使用标准库并在本地完成。

## 运行方式

模块路径 `gsb/batch54-go-safety-d-16`，源文件 `admission_policy_evaluator.go`，包名 `task`。

在包目录执行：

```bash
go test ./...
```
