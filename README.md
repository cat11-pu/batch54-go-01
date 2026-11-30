# batch54-go-safety-b-01

安全组在护网复盘时发现：同一个查询在客户端侧只把别名换了名字、把字段顺序调了一下，接口侧就把它当成一条全新的操作放行，白名单越跑越大；反过来，两个明显不同的查询因为空白不同被算成两条。审计还抓到同一条操作在 60 秒内被换了变量值连续调用十几次，全部按首次见到处理，漂移预警一次没报。另外有攻击者用同一个响应键把两个不同参数的字段塞进一条查询，响应里只剩后一个分支，前面的校验被整段跳过。

请修 `gsb/batch54-go-safety-b-01` 下的 `operation_fingerprint_guard.go`，包名 `task`，核心类型为 `OpFingerprint` 与 `Guard`，并保持下列签名不变：

- `func NewGuard(policy Policy) *Guard`
- `func (g *Guard) Fingerprint(doc []byte) (OpFingerprint, error)`
- `func (g *Guard) Normalize(sel []Selection) []Canon`
- `func (g *Guard) Allowed(fp OpFingerprint) Verdict`
- `func (g *Guard) RecordDrift(fp OpFingerprint, vars map[string]any) (bool, error)`
- `func (g *Guard) Explain(fp OpFingerprint) []string`
- `func (g *Guard) ReplaceAllowlist(fps []OpFingerprint) error`
- `func (g *Guard) Allowlist() []OpFingerprint`
- `func (g *Guard) ResetDrift(fp OpFingerprint)`
- `func (g *Guard) DriftCount(fp OpFingerprint) int`
- `func (g *Guard) Stats() Snapshot`

行为与边界：

1. 空文档、纯空白或只有 `#` 注释的输入返回 `ErrEmptyDocument`；括号、花括号、引号不闭合返回 `ErrMalformedDocument`。
2. 空白、换行、注释与变量名不参与指纹：`query($id:ID!){user(id:$id){name}}` 与 `query($key:ID!){user(id:$key){name}}` 必须得到同一指纹。
3. 同一文档重复计算返回同一指纹并命中缓存；`Snapshot.Operations` 只累计不同指纹数，`Snapshot.CacheHits` 累计命中次数。
4. 字面量参数的取值属于指纹内容：`user(id:1)` 与 `user(id:2)` 必须得到不同指纹。
5. 别名改名、同一选择集内字段书写顺序调整、fragment 内联展开之后，指纹必须保持不变。
6. 同一响应键（别名或字段名）指向不同字段或不同参数属于非法合并，整条操作以 `ErrConflictingResponseKey` 拒绝，不得静默取其一。
7. `@skip`、`@include` 指令与变量定义里的默认值不进入指纹；同一指纹下运行期变量取值变化按漂移记账处理，不得产生新指纹。
8. `Normalize` 把选择集压平成能力路径：忽略别名，同级按字段名排序，参数按参数名排序，变量引用统一渲染成 `$`，没参数时不带括号；每段写成 `字段名(参数=值,...)`（逗号分隔、无空格），路径用点连接，父路径出现在子路径之前；`Canon.Args` 是排好序的 `参数=值` 切片。
9. `Allowed` 按当前白名单快照返回 `VerdictAllow` 或 `VerdictDeny`；`ReplaceAllowlist` 原子替换快照，旧指纹立即失效；`Allowlist` 返回副本，改动副本不影响判定。
10. `Explain` 返回该指纹的规范化路径列表，顺序与 `Normalize` 一致；从未计算过的指纹返回空。
11. `RecordDrift` 以指纹为维度、在 60 秒滚动窗口内记录变量取值的规范化签名，返回本次是否发生漂移；同一签名重复登记必须幂等（返回 false、计数不增）；对白名单内的指纹调用返回 `ErrAllowlistedOperation`；`DriftCount` 给出该指纹窗口内的签名数，未动用过的指纹为 0。
12. 指纹缓存默认上限 4096 条，超出后淘汰最久未用的条目，`Snapshot.CacheSize` 不得超过该上限；`Fingerprint`、`Normalize`、`RecordDrift` 会被并发调用，计数与缓存必须并发安全，同一指纹只计一次。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；并发与缓存行为自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-b-01`，包名 `task`，实现文件 `operation_fingerprint_guard.go`，测试文件 `tests/test_operation_fingerprint_guard_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
