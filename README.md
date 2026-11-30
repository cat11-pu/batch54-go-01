# 目录分页快照与并发变更下的结果集固定

身份治理平台的用户同步任务在月末盘点时出了岔子：同一次 SCIM 列表翻页，第一页和第三页出现了同一个人，另一个人从头到尾没出现；运维核对后发现翻页期间有批量导入在跑，分页每次都按实时列表重新取数。更麻烦的是有客户端把 startIndex 传成 0，直接跳过了第一条记录；还有几个部门共用一个显示名，按 displayName 排序时每页的顺序都不一样，对账脚本反复报差异。

改动落在 `gsb/batch54-go-safety-a-08` 的 `scim_page_snapshot_guard.go`，包名 `task`，核心类型 `PageSnapshotGuard`，结果结构为 `ResultPage`，句柄结构为 `PageHandle`，持久化视图为 `PageState`。对外形态如下：

```go
func NewPageSnapshotGuard(clock func() time.Time) *PageSnapshotGuard
func (g *PageSnapshotGuard) Put(tenant string, res Resource) error
func (g *PageSnapshotGuard) Delete(tenant, id string) error
func (g *PageSnapshotGuard) Count(tenant string) int
func (g *PageSnapshotGuard) Query(tenant, filter, sortBy string) (PageHandle, error)
func (g *PageSnapshotGuard) Page(handle string, startIndex, count int) (ResultPage, error)
func (g *PageSnapshotGuard) Refresh(handle string) (PageHandle, error)
func (g *PageSnapshotGuard) Release(handle string) error
func (g *PageSnapshotGuard) ActiveSnapshots(tenant string) int
func (g *PageSnapshotGuard) Snapshot() (PageState, error)
func (g *PageSnapshotGuard) Restore(state PageState) error
```

行为要求：

1. `Query` 创建 `open` 状态的快照链并返回句柄；tenant 为空返回 `ErrInvalidInput`；过滤只支持空串与 `userName sw "前缀"`，其它写法返回 `ErrInvalidFilter`；sortBy 只支持空、`userName`、`displayName` 及带 `-` 前缀的降序，其它返回 `ErrInvalidSort`。
2. `Page` 的 startIndex 从 1 开始，传入 0 或负数返回 `ErrInvalidIndex`；count 小于 1 返回 `ErrInvalidCount`，超过 100 一律截断为 100，结果里的 ItemsPerPage 返回截断后的值。
3. 第一次 `Page` 冻结满足过滤条件的有序 ID 列表与 generation，后续页只在这份列表上切片；startIndex 超出 totalResults 时返回空 Resources，但 totalResults 保持不变。
4. 排序值并列时按资源 id 字典序升序裁决，降序排序也用 id 升序作为兜底，保证同一份数据的顺序稳定。
5. 快照冻结之后新建的资源不进入旧链，即使新 ID 排序靠前也不能插到第二页首位；只有 `Refresh` 才基于当前集合生成新链。
6. 快照冻结之后删除的 ID 在结果中跳过，但位置不重排：第二页的条数与末元素要按快照位置计算，totalResults 仍是冻结时的值，不能按实时集合重算。
7. 快照链空闲超过 600 秒即过期，再访问返回 `ErrHandleExpired`；`Release` 之后访问返回 `ErrHandleNotFound`，重复 Release 同样返回 `ErrHandleNotFound`。
8. 单租户最多 5 条活跃快照链，第 6 条 `Query` 返回 `ErrTooManySnapshots`；`Release` 掉一条后可以再建，`ActiveSnapshots` 要如实反映当前数量。
9. 单租户资源数超过 10000 条时，`Query` 返回 `ErrSnapshotTooLarge`，不得先建链再失败。
10. `Refresh` 基于当前资源集合新建快照链并释放旧链，新句柄状态为 `open`、ID 必须与旧句柄不同。
11. `Snapshot` 与 `Restore` 必须保留句柄、冻结顺序、过滤与排序条件以及最后访问时间；恢复后继续翻页仍从原快照的第 101 条开始，不得按恢复时的实时集合重排。

硬约束：快照的冻结与切片必须在同一把锁内完成，资源写入、删除与分页并发时不得读到半更新的顺序；快照链的过期清理与配额判定也要在锁内完成，`Restore` 可以重复执行且结果一致。

验收：`go test ./...` 的 15 条用例全过；不要修改或跳过用例、不要按固定输入写死；并发与重启恢复由实现自行保证；只做本地实现，不引入外部依赖。

## 运行方式

模块路径 `gsb/batch54-go-safety-a-08`，包名 `task`，实现文件 `scim_page_snapshot_guard.go`。

```
go test ./...
```

单条用例可用 `go test ./tests -run TestName -v` 运行。
