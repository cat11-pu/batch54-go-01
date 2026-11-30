# batch54-go-safety-b-03

客服后台的批量读取接口在灰度环境被安全审计点名：同一批里一半有权一半无权时，响应直接少了无权的那几条，外部只要对比请求与返回的条数就能判断哪些编号真实存在；某账号连续两批把 100 到 119 号对象逐段扫了一遍，接口每次都当普通查询处理，没有留下任何告警。另一个账号用 acme 租户的身份读取 acmeX 租户的 42 号对象，接口居然放行，越权请求直接落到数据层。值班同学把两批请求的编号拼起来才发现它们是按整数递增的连续扫描，说明接口既没有对同一主体的连续枚举做跨批累计，也没有把无权与不存在压成同一形状。

请修 `gsb/batch54-go-safety-b-03` 下的 `batch_object_scope_guard.go`，包名 `task`，核心类型为 `ObjectGrant` 与 `Guard`，并保持下列签名不变：

- `func NewGuard() *Guard`
- `func (g *Guard) LoadIndex(entries []Entry) error`
- `func (g *Guard) Authorize(subject Subject, ids []string) ([]ObjectGrant, error)`
- `func (g *Guard) DecideOne(subject Subject, id string) (ObjectGrant, error)`
- `func (g *Guard) Uniformize(grants []ObjectGrant) []Response`
- `func (g *Guard) Observe(subject Subject, ids []string) (Signal, error)`
- `func (g *Guard) Window(subject Subject) EnumWindow`
- `func (g *Guard) Snapshot() Stats`
- `func (g *Guard) ResetWindows()`
- `func (g *Guard) BatchLimit() int`

行为与边界：

1. LoadIndex 校验 Entry 的 Tenant、ID、Owner 均非空，否则返回 `ErrInvalidEntry`；同一 Tenant 与 ID 组合重复出现返回 `ErrDuplicateEntry`；传空列表表示清空索引；任何一次校验失败都不改动旧快照。
2. 索引是不可变快照，LoadIndex 整份原子替换；Authorize 与 DecideOne 只读当前快照，和 LoadIndex、ResetWindows 并发调用必须安全。
3. Authorize 空批次返回 `ErrEmptyBatch`；请求 id 数超过 `BatchLimit()`（固定 200）时整批返回 `ErrBatchTooLarge`，上限按请求里的原始条数计算；id 是空白串返回 `ErrInvalidID`。
4. 同一批内重复 id 只保留首次出现的一条，返回条数与去重后一致；结果顺序与请求顺序一致，允许与拒绝的项都要返回，不得过滤无权或不存在的那几条。
5. 归属判定：同租户且 Owner 等于主体 ID 才允许，Reason 为 `owner`；对象同租户但 Owner 是别人，Reason 为 `forbidden`；对象不存在或属于其他租户，Reason 为 `not_found`，此时 ObjectGrant.Tenant 留空串。
6. DecideOne 对单条 id 的裁决必须与 Authorize 对同一条 id 的结果完全一致；空白 id 返回 `ErrInvalidID`。
7. Uniformize 把允许项映射为 Status 200、Error 空串；`forbidden` 与 `not_found` 必须压成完全相同的形状（Status 404、Error 为 `not_found`），响应条数与顺序和输入一致，不得附带任何能区分对象是否存在的字段。
8. Observe 统计本批中不属于该主体的 id，按主体记入 10 分钟枚举窗口，批内重复只算一次；窗口内不同 id 数达到 20 返回 `SignalSequentialSweep`，否则返回 `SignalNormal`；空批次返回 `ErrEmptyBatch`。
9. 枚举窗口跨批次累计，新批次不得清零，过期条目按 10 分钟滑出；Window 返回该主体窗口的计数与 `租户:主体` 形式的 Subject 字段，未知主体计数为 0。
10. 归属索引必须按完整 tenant 与 id 精确匹配，不能按 `tenant:id` 字符串前缀判断：acme 主体读不到 acmeX 租户的对象。
11. Snapshot 返回批次总数、允许条数、拒绝条数，其中 Uniform 累计 Uniformize 产出的响应条数；ResetWindows 清空所有主体的枚举窗口；Window 与 Observe 会被并发调用，必须并发安全。

验收：`go test ./...` 15 条必须全过；不得改动测试、跳过或用固定输入写死；并发与窗口累积行为自行验证；只做本地实现。

## 运行方式

模块路径 `gsb/batch54-go-safety-b-03`，包名 `task`，实现文件 `batch_object_scope_guard.go`，测试文件 `tests/test_batch_object_scope_guard_test.go`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
go test ./... -count=1
```
