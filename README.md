# 出口队列的 DRR 轮转调度与配额借用

## 题面

晚高峰，出口链路的监控面板出现一组互相矛盾的数字：某个视频类队列的队首是一个 2500 字节的大报文，按配置每轮只该拿 1000 字节量子，结果这个类连续三个轮次占着出口，旁边的小报文类被饿死，端到端时延从 20 毫秒涨到 400 毫秒；另一头，一个已经空闲的类配额被别的类提前借走，等它重新活跃时又拿到满额量子，瞬时速率直接打穿限速策略，触发了上游的流量清洗。运维还发现借用记录只加不减，长时间运行后共享池数值与各队列的实际欠账对不上，快照恢复后连轮转顺序都乱了。相关逻辑集中在 gsb/batch54-go-safety-c-22 的 egress_drr_scheduler.go，类状态类型 DeficitClass 与调度器 Scheduler 目前不可用，请按下面的契约补齐。

调用方按以下签名使用：NewScheduler(cfg SchedulerConfig) *Scheduler、Register(class string, quantum int) error、Enqueue(class string, pkt Packet, now time.Time) error、Dequeue(now time.Time) (Packet, string, error)、SetQuantum(class string, q int) error、SetWeight(class string, w int) error、Borrow(class string, n int) int、Return(class string, n int) error、SweepIdle(now time.Time) int、Deficit(class string) int、Classes() []string、Snapshot() (SchedState, error)、Restore(state SchedState) error、Stats() SchedulerStats。

需要落地的行为：

① Register 要求类名非空、量子为正，重复类返回 ErrClassExists，超过 MaxClasses 返回 ErrTooManyClasses；新类的权重默认为 1。

② Enqueue 对未知类返回 ErrUnknownClass，包标识为空或字节数非正返回 ErrBadPacket，该类已排队字节加上新包超过 MaxClassBytes 返回 ErrClassQueueFull；任何一种拒绝都不能改动队列与计数。

③ 出队按注册顺序轮转，每次成功出队后游标推进到下一类，空队列的类直接跳过，不许空转占用轮次。

④ 每次访问一个类时给它加上有效量子，有效量子等于基础量子乘以权重；赤字大于等于零时才取队首包并扣除包长，赤字为负则跳到下一类。

⑤ 包长大于本轮可用额度时照常发出，赤字变成负值并跨轮结转，在赤字回正之前这个类不能连续发包，其它类必须先得到发送机会。

⑥ 量子必须为正，否则 ErrBadQuantum；权重取值 1 到 64，越界返回 ErrBadWeight；参数调整只影响后续轮次，不重排已排队报文。

⑦ 借入的配额属于欠账，类重新活跃后每轮的有效量子要先抵扣欠账，欠账清零后才轮到自身量子；归还数量非正或超过欠账返回 ErrBadBorrow。

⑧ 类队列为空且空闲时间达到 IdleWindow 后，它当轮的未用配额才允许进入共享池，未满窗口一律不得提前计入；共享池总量不得超过 PoolLimit。

⑨ Borrow 从共享池取走至多 n 字节并返回实际取到的数量，池不足时按剩余量给；Return 把额度还给共享池，SweepIdle 负责搬移空闲类的配额并返回本次搬移字节数。

⑩ Dequeue 不阻塞：没有可发报文时立即返回 ErrNoPacket 与空类名；Deficit 返回指定类当前赤字，未知类返回零；Classes 按注册顺序返回类名。

⑪ Snapshot 导出各类状态、共享池与游标，Restore 整体替换并要求类名唯一、量子为正、权重合法、队列字节自洽，不合法返回 ErrBadState 且原状态保持不变。

⑫ Stats 汇总类数、排队包数与字节数以及入队、出队、丢弃、借出、归还计数；Classes、Deficit、Stats 返回的都是快照值，改动不能回写调度器。

硬约束：调度决策必须单锁顺序化，Enqueue、Dequeue、SetQuantum 并发时不能出现同一个包被发出两次，也不能出现队列字节数与实际报文不一致；Dequeue 不允许阻塞等待；每类队列字节上限与共享池上限都是硬上限。验收：go test ./... 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发与快照恢复自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-safety-c-22`
- 实现文件：`egress_drr_scheduler.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`DeficitClass`
