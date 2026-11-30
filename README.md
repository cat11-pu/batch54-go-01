审计节点按 mount ID 缓存挂载身份，容器重建后内核复用了同一个 ID，审计程序把新挂载当成旧目录继续放行，实际扫描到了错误路径；同一批节点上，带 shared:、master: 可选字段的 mountinfo 行被解析成错误的文件系统类型，判断分支整条走偏；刷新期间还出现过查询瞬间空表，扫描任务误报挂载消失，值班同学只能把审计结果整批回滚重跑。三份现场记录指向同一个守护器：解析容错、身份代际和换表时机都不可靠。故障单落在 `gsb/batch54-go-safety-d-24` 的 `mount_id_reuser_guard.go`，包名 `task`，主类型 `MountRef`，守护器由 `NewMountGuard` 构造。需要把解析、代际映射、旧引用复核和原子换表一起补齐。

公开接口如下，签名不得改动：

```
func NewMountGuard() *MountGuard
func (g *MountGuard) Refresh(r io.Reader) (Delta, error)
func (g *MountGuard) Resolve(id uint32) (MountRef, bool)
func (g *MountGuard) Lookup(path string) (MountRef, bool)
func (g *MountGuard) Guard(id uint32, expect MountRef) error
func (g *MountGuard) Bind(mountID, parentID uint32) error
func (g *MountGuard) Generation() uint64
func (g *MountGuard) Forget(id uint32) bool
func (g *MountGuard) Len() int
func (g *MountGuard) Snapshot() []MountRef
```

行为要求如下：

1) Refresh 解析 mountinfo：挂载 ID、父 ID、主次号按十进制读取，root 与挂载点按原样保存，fstype 位于可选字段之后的分隔符 - 后面。
2) 可选字段长度可以为零也可以有多段，含 shared:、master:、propagate_from: 的行与不含的行都要取到正确的 fstype，不能按固定列号取值。
3) 必填字段缺失、ID 非十进制、主次号格式错误、缺少 - 分隔符时返回 ErrParseLine，整批拒绝，旧表保持原样。
4) 单表容量 8192，容量判定以解析后的有效条目数为准，超过上限返回 ErrTableFull，已发布的表保持不变。
5) 每次成功 Refresh 全局代际加一，Delta 的 Gen 字段与之一致；代际只增不减，回退到旧数据也不会复用旧代际。
6) Delta 分别报告 Added、Removed、Reused；Reused 收录同一个挂载 ID 但 root、主次号、挂载点任一变化的情况。
7) 同一个挂载 ID 身份发生变化时必须分配新代际，持有旧 MountRef 的调用方用 Guard 复核应得到 ErrStaleMount。
8) Resolve 与 Lookup 未命中返回 false；命中时 MountRef 带 ID、父 ID、root、主次号、挂载点、fstype 与代际，返回的是副本，调用方改写不得影响内部表。
9) Guard 在当前身份与传入 MountRef 完全一致时返回 nil；ID 已不存在或代际不符返回 ErrStaleMount。
10) Refresh 先在临时结构上完成解析与建表，再一次性替换对外可见的表；并发的 Resolve、Lookup 只允许看到完整旧表或完整新表，不允许看到部分构建的中间状态。
11) Bind 要求父子挂载的主次号与 root 完全一致且挂载点不同，否则返回 ErrBindMismatch；父 ID 不存在返回 ErrUnknownMount；绑定关系建立后父项代际推进时，子项代际随之推进。
12) Forget 删除条目并返回此前是否存在，Len 返回当前条目数，Snapshot 按 ID 升序返回副本；对已删除 ID 调 Guard 返回 ErrStaleMount；Snapshot 与 Len 对同一次刷新结果必须一致。

验收口径：`go build ./...`、`go vet ./...` 无告警，`go test ./...` 的 15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发与刷新场景需要自行验证；实现只用标准库，只做本地代码。