# batch54-go-safety-d-17

## 题面

值班安全工程师接到告警：容器内一个被 seccomp 拦截的进程在打开敏感文件时一直卡住，运维重启监听器后又出现同一进程被两个监听器同时接管；另有进程在拒绝之后仍然收到第二次放行，审计日志里出现一对互斥的处置记录；监控还发现目标进程被杀之后待处理计数不会归零，新通知被永久卡在队头，排障窗口越拖越长。所有现象指向 gsb/batch54-go-safety-d-17 的 seccomp_notify_broker.go：包名 task，核心类型 NotifyTicket，需要把监听器独占、未决通知的终结与回复的一次性消费重新理顺。

对外签名保持如下，不得改名：

- func NewBroker(cfg BrokerConfig) *Broker
- func (b *Broker) Register(pid uint32) (NotifyTicket, error)
- func (b *Broker) Deliver(pid uint32, req Request) (uint64, error)
- func (b *Broker) Wait(t TicketID, d time.Duration) (Request, error)
- func (b *Broker) Reply(id uint64, act Action) error
- func (b *Broker) InjectFD(id uint64, fd, targetFD int) error
- func (b *Broker) Cancel(pid uint32) error
- func (b *Broker) Exit(pid uint32) error
- func (b *Broker) Pending() int
- func (b *Broker) Listener(pid uint32) (ListenerID, bool)

具体故障与边界如下：

① Register 为目标进程建立唯一监听器并返回票据；同一 pid 重复注册返回 ErrListenerBusy，pid 为 0 返回 ErrInvalidPID。
② Listener 返回监听器编号与是否在线；Cancel 或 Exit 之后该进程不再有监听器。
③ Deliver 只为已注册进程分配单调递增的通知编号；未注册返回 ErrNoListener，队列深度达到上限返回 ErrQueueFull。
④ Wait 按先进先出取出请求；队列为空时最多等待给定时间，超时返回 ErrTimeout；票据被 Cancel 之后返回 ErrCanceled，且已取消的票据不得再消耗队列中的通知。
⑤ Reply 只接受已投递且尚未回复的编号，未知编号返回 ErrInvalidID；回复成功后 Resolve 查不到该编号，Pending 相应减一。
⑥ 同一编号的第二次 Reply 必须返回 ErrInvalidID 且不得二次生效，目标进程最终只能看到第一次处置。
⑦ InjectFD 必须在 Reply 之前完成，按目标侧描述符记录并与回复原子生效；对未知或已回复的编号返回 ErrInvalidID。
⑧ 目标进程退出时，所有未决请求立即以 ErrNoTask 终结，不得退化成等待超时；Exit 收到未知 pid 返回 ErrNoTask。
⑨ Cancel 撤销监听器后，同一 pid 可以立即重新注册成功，旧票据上的 Wait 返回 ErrCanceled。
⑩ Pending 统计已投递但未回复的请求；NewBroker 未给出 QueueDepth 时默认 16；通知编号在单个 broker 生命周期内单调递增且不得复用；Register、Deliver、Wait、Reply 可被多个协程并发调用，同一编号只能成功回复一次，等待方在 Deliver 之后必须被及时唤醒而不是忙等。

硬约束：并发与原子性方面，Reply 与 InjectFD 的竞争只能有一个赢家，同一编号的处置不得被覆盖；资源上限方面，队列深度是硬上限，写满之后新的通知必须被拒绝而不是阻塞投递方。验收要求：go test ./... 的 15 条用例全部通过，不得修改或跳过用例、不得按固定输入写死；并发回复与进程退出路径需要自行验证；接口行为以本页列出的签名为准，导出名的含义不得替换；只允许使用标准库并在本地完成。

## 运行方式

模块路径 `gsb/batch54-go-safety-d-17`，源文件 `seccomp_notify_broker.go`，包名 `task`。

在包目录执行：

```bash
go test ./...
```
