周三凌晨的备份窗口里，一台宿主上的备份容器把同一块数据盘写满，运维确认 io.max 里已经写了 rbps 限额，实际却没有拦住；同一台机器上另一个容器照常写盘，日志里连一条拒绝记录都没有；另一台机器上出现了两行看着不同、实际指向同一块盘的配置，配额被拆成两份，上限被绕过；还有一次写方向的限速把读方向剩余的额度一起扣掉，第二天整组读请求被误拒。值班同学把三份 io.max 与内核计数贴在一起核对，才发现解析、设备归一和扣减顺序三处各有一套口径。现场记录落在 `gsb/batch54-go-safety-d-22` 的 `io_max_quota_enforcer.go`，包名 `task`，值类型 `IoBudget`，配额表由 `NewQuota` 构造。需要把行解析、设备归一、四维扣减和窗口重置一起补齐。

公开接口如下，签名不得改动：

```
func NewQuota() *Quota
func ParseLimit(line string) (IoBudget, error)
func (d Device) String() string
func (q *Quota) Apply(cg string, b IoBudget) error
func (q *Quota) Charge(cg string, dev Device, op Op, nbytes, iops uint64) error
func (q *Quota) Remaining(cg string) map[Device]IoBudget
func (q *Quota) Reset(cg string) error
func (q *Quota) Snapshot(cg string) ([]DeviceBudget, error)
func (q *Quota) Devices(cg string) []Device
```

行为要求如下：

1) ParseLimit 接受“主:次 键=值...”形式的行，键只允许 rbps、wbps、riops、wiops，重复键以最后一次为准；未知键、非法数字、缺少设备号、设备号格式错误都返回 ErrBadLine，一行里一个限额键都没有同样算错；解析失败必须整行拒绝并保留原有配额，不能只取前半段。
2) 值 max 记为 Unlimited；该维度不参与扣减，Remaining 原样返回 Unlimited；行中未出现的维度也按 Unlimited 处理。
3) 主次号一律按十进制归一，前导零不改变设备身份，8:00 与 8:0 必须命中同一份预算。
4) Apply 在 cg 为空时返回 ErrInvalidCgroup；同一 cgroup 同一设备重复 Apply 时覆盖旧限额，并把该设备用量清零。
5) Charge 先检查 cgroup 是否存在、设备是否已登记、op 是否为读或写，分别返回 ErrNoCgroup、ErrNoDevice、ErrBadOp。
6) 扣减顺序为先判 iops 再判 bps，任一维超额整体返回 ErrQuotaExceeded，两个维度都不得出现部分扣减。
7) 扣减成功时同时记账字节数与操作数，并按 op 落到读或写那一侧，另一侧保持不变。
8) Remaining 返回各设备剩余额度的副本，调用方改写返回值不得影响内部状态。
9) Reset 把一个 cgroup 下全部设备的用量清零，相当于进入新的一秒窗口；重置只动用量不动限额，未知 cgroup 返回 ErrNoCgroup。
10) Snapshot 按主次号升序返回设备、限额与用量，未知 cgroup 返回 ErrNoCgroup；Devices 与 Snapshot 同序。
11) 单个 cgroup 的设备数上限为 4096，超出后 Apply 返回 ErrTooManyDevices，已在册的设备不受影响。
12) 并发与原子性约束：同一 cgroup 上多设备并行扣减必须互不串扰，判额与扣减在同一临界区内完成，任何情况下不得超发；读侧与写侧计数分别存放，交叉扣减视为实现错误；快照返回的内容必须对应某一完整时刻。

验收口径：`go build ./...`、`go vet ./...` 无告警，`go test ./...` 的 15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发场景需要自行验证；实现只用标准库，只做本地代码。