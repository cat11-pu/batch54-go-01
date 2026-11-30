# batch54-go-safety-d-07

## 题面

<!-- PROMPT:BEGIN -->
审计服务在一次规则热加载之后出现了互相矛盾的判定：同一条 execve 记录，有的节点报出两条告警，有的节点一条都没有；安全组要求归并的 key 在两条规则同时命中时被重复写进同一份报告；更严重的是带 never 的排除规则明明先命中，后面的规则仍然继续收集 key，导致本该被排除的进程又出现在告警里。值班同学手动删掉一条规则想验证，结果触发的是一条早已删除的旧规则，因为规则 ID 被回收后又发给了新规则。热加载与在途匹配之间也没有屏障，同一份记录在半新半旧的规则集上求出了两种结论。

现在把这块收敛到 gsb/batch54-go-safety-d-07 的 audit_rule_selector.go，包名 task，类型 AuditFilter 按系统调用分桶保存有序规则，对单条审计记录求值。需要提供的公开接口如下，签名不得改动：

```go
func NewAuditFilter() *AuditFilter
func (f *AuditFilter) AddRule(r FilterRule) (RuleID, error)
func (f *AuditFilter) Delete(id RuleID) error
func (f *AuditFilter) SetEnabled(id RuleID, enabled bool) error
func (f *AuditFilter) Rule(id RuleID) (FilterRule, bool)
func (f *AuditFilter) Match(rec AuditRecord) (MatchResult, error)
func (f *AuditFilter) Reload(spec []byte) error
func (f *AuditFilter) Order(ids []RuleID) error
func (f *AuditFilter) Stats() FilterStats
func (f *AuditFilter) Disabled() []RuleID
func (f *AuditFilter) Len() int
```

FilterRule 由 Syscall、Arch、Keys、Never、Disabled 组成；AuditRecord 由 Arch、Syscall、PID、UID 组成；MatchResult 含 Keys、Matched 与 Excluded；FilterStats 含 Buckets、Rules、Created、Matches、Excluded。

故障与边界共 12 条，逐条落地：

① AddRule 要求 Syscall 非空且 Keys 内不含空串，否则返回 ErrInvalidRule，失败不占用 ID；Arch 留空时按 b64 保存。
② 每个 syscall 桶最多容纳 128 条未删除规则，第 129 条返回 ErrBucketFull；其它桶不受影响。
③ 规则 ID 从 1 开始单调递增，删除后不复用，同一进程内并发调用也不得发出重复 ID。
④ Delete 对未知或已删除的 ID 返回 ErrUnknownRule；删除后该规则不再出现在任何匹配结果里。
⑤ SetEnabled 置 false 后规则不参与匹配并出现在 Disabled 返回的升序列表里，置 true 恢复；未知 ID 返回 ErrUnknownRule。
⑥ Match 先按记录的 Syscall 选桶，记录 Syscall 为空返回 ErrInvalidRec；桶内 Arch 为空或与记录 Arch 相同的规则参与求值，不同的跳过。
⑦ 同一桶内的规则按评估顺序逐条求值，Matched 按实际命中的先后顺序返回规则 ID。
⑧ never 规则命中后必须立即终止本次匹配并置 Excluded 为 true，它之后的所有规则都不得再收集 key。
⑨ 多条规则同时命中时，key 合并去重后按字典序升序输出，结果的先后与规则的插入顺序无关。
⑩ Order 把给定 ID 按给出顺序移到所属桶的最前，其余规则保持原有相对顺序；ID 未知返回 ErrUnknownRule，跨桶混排返回 ErrCrossBucket。
⑪ Reload 解析每行 syscall=... 加可选的 arch=、keys=、never= 字段，忽略空行与井号注释；缺 syscall、未知字段或 never 取值非法时返回 ErrInvalidSpec 且旧规则集保持不变；成功后新规则沿用同一 ID 计数器继续递增。
⑫ Stats 返回桶数、存活规则数、累计创建规则数、Match 调用次数与进入 excluded 的次数；计数在并发下不得丢失。

硬约束有两条：Reload 必须构造完整的新规则集后一次替换，与并发的 Match 交错时，单次 Match 要么看到全部旧规则、要么看到全部新规则，不得出现半新半旧；规则 ID 的发放与 Disabled 列表必须原子一致，同一 ID 不会既出现在 Disabled 里又从桶中消失。所有失败路径只返回上面列出的导出哨兵错误，调用方用 errors.Is 判定。

验收以 go test ./... 为准，15 条用例必须全部通过；不得修改或跳过测试、不得按固定输入写死；并发与热加载自行用多协程验证，不得靠睡眠凑时序；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go test ./...
```

- 模块路径：`gsb/batch54-go-safety-d-07`
- 包名：`task`
- 实现文件：`audit_rule_selector.go`
- 测试目录：`tests/test_audit_rule_selector_test.go`
