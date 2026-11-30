# batch54-go-safety-d-06

## 题面

<!-- PROMPT:BEGIN -->
SELinux 布尔策略的提交链路在上周的变更窗口里出了故障：运维先在主机上预置了三个布尔，界面显示已经排入待提交，但脚本立刻读回时得到的仍是旧值；同一批操作在重启后再次执行，条件规则的结论和前一天对不上；更麻烦的是两台机器状态相同，落盘的 booleans.local 字节却不同，审计比对无法通过。追查发现旧代码把预置与生效混在一次写操作里，依赖规则的结论没有随布尔翻转重算，落盘顺序又跟着遍历顺序漂移。

现在把这块收敛到 gsb/batch54-go-safety-d-06 的 selinux_boolean_store.go，包名 task，类型 BooleanState 同时保存每个布尔的默认值、当前生效值与待提交值，以及一组依据布尔或其它规则求值的条件规则。需要提供的公开接口如下，签名不得改动：

```go
func NewBooleanState(defs []BooleanDef, rules []RuleDef) (*BooleanState, error)
func (s *BooleanState) SetPending(name string, v bool) error
func (s *BooleanState) Commit() (ChangeSet, error)
func (s *BooleanState) Rollback() error
func (s *BooleanState) Active(name string) (bool, error)
func (s *BooleanState) Default(name string) (bool, error)
func (s *BooleanState) Dependents(name string) []string
func (s *BooleanState) RuleVerdict(id string) (bool, error)
func (s *BooleanState) Reload(local []byte) error
func (s *BooleanState) Persist(w io.Writer) error
func (s *BooleanState) Names() []string
func (s *BooleanState) PendingCount() int
```

BooleanDef 由 Name 与 Default 组成；RuleDef 由 ID 与 Terms 组成，Term 的 Ref 先按布尔名解析，找不到再按规则 ID 解析，Neg 表示取反；一条规则的所有项都满足时结论为真。ChangeSet 的 Booleans 记录本次翻转的布尔名，Rules 记录结论因此改变的规则 ID。

故障与边界共 12 条，逐条落地：

① 布尔名与规则 ID 只允许小写字母、数字与下划线且以字母开头；重复定义返回 ErrDuplicateBoolean 或 ErrDuplicateRule，整份定义都不生效。
② 规则引用了不存在的布尔或规则时返回 ErrUnknownReference；规则之间成环时返回 ErrRuleCycle，不得在求值时死循环。
③ SetPending 遇到未定义的布尔返回 ErrUnknownBoolean，且不产生任何待提交项。
④ 待提交值与当前生效值相同时，这条待提交自动撤销，PendingCount 相应减少。
⑤ Commit 在没有待提交项时返回 ErrNoPending；有则一次性应用全部待提交值，返回的 ChangeSet 按名字升序列出变化的布尔，提交后待提交项清空。
⑥ Rollback 丢弃全部待提交项并返回 nil；没有待提交项时同样返回 nil，不得改变生效值。
⑦ 未待提交的布尔，Active 必须继续返回上一次提交后的值；Active 与 Default 对未定义布尔返回 ErrUnknownBoolean，Default 恒为构造时的值，不随提交变化。
⑧ Dependents 只返回直接引用该布尔的规则 ID，按字典序升序，不含经由其它规则间接依赖的条目；未定义的布尔返回空。
⑨ RuleVerdict 按当前生效值求值：项引用布尔取生效值，引用规则取该规则的结论，Neg 取反；未知规则返回 ErrUnknownRule。
⑩ 依赖图上的结论必须传递：一个布尔翻转后，直接引用它的规则以及经由这些规则间接受影响的规则，其结论变化都要记入 ChangeSet 的 Rules，顺序按依赖在前、依赖者在后。
⑪ Reload 解析 name=0 或 name=1 的行，忽略空行与井号开头的注释；出现未定义布尔返回 ErrInvalidLocal 且整份文件不生效；成功后待提交项清空。
⑫ Persist 只写出与默认值不同的布尔，格式为 name=1 或 name=0，按名字升序，保证同一状态输出字节稳定，再经 Reload 读回后状态不变。

硬约束有两条：Commit 必须在并发下保证只有一次成功，同一时刻多个调用里恰好一个返回 nil、其余返回 ErrNoPending，Active 与 PendingCount 的读取不得看到半提交状态；Reload 与 Persist 必须共用同一份稳定序列化口径，同一状态重复落盘字节一致，读回后再次落盘仍然一致。所有失败路径只返回上面列出的导出哨兵错误，调用方用 errors.Is 判定。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；并发与重入自行用多协程验证，不得靠睡眠凑时序；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-d-06`
- 包名：`task`
- 实现文件：`selinux_boolean_store.go`
- 测试目录：`tests/test_selinux_boolean_store_test.go`
