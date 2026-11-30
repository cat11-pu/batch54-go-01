# batch54-go-safety-c-10

## 题面

安全运营在夜间审计告警里发现 eBPF 采集链路的两头都不对：内核侧报告丢了五万个事件，采样器却按丢事件数量反向放大了采样比例，噪声把真正的提权事件淹没；同一段短命进程的重复事件在窗口内反复进入队列，预算耗尽时又总是先丢高优先级的安全事件、留下低价值调用。需要修复 gsb/batch54-go-safety-c-10 模块中的 ebpf_ring_sampler.go，采样记录类型为 PerfSample，采样器为 Sampler，包名 task，只允许使用标准库。

公开入口与签名如下：

```go
NewSampler(cfg SamplerConfig) *Sampler
(s *Sampler) Digest(raw []byte) (EventDigest, error)
(s *Sampler) Submit(cpu int, raw []byte, now time.Time) (Verdict, error)
(s *Sampler) SetBudget(perSec int) error
(s *Sampler) NoteLost(cpu int, n uint64) error
(s *Sampler) SetPriority(key string, p int) error
(s *Sampler) Drain(now time.Time) []PerfSample
(s *Sampler) Stats() SamplerStats
(s *Sampler) QueueLen() int
(s *Sampler) CPUQueueLen(cpu int) int
(s *Sampler) SetDedupWindow(d time.Duration) error
(s *Sampler) Reset() error
```

行为清单：

① raw 记录前四个字节为大端键长度，随后是键与负载；长度为零或越界返回 ErrMalformedRecord。

② Digest 返回键、整条记录的 FNV-1a 64 位散列与记录长度，解析失败不得返回半成品。

③ Submit 的 CPU 必须落在零到 MaxCPUs 减一之间，越界返回 ErrInvalidCPU；记录损坏返回 ErrMalformedRecord。

④ 同一指纹在去重窗口内再次提交返回 Dropped 且原因为 duplicate，窗口外重新放行；窗口容量满时淘汰最久未使用的指纹。

⑤ NoteLost 只把丢失数累加进统计，不改变预算、不放宽采样比例，也不把丢失数当成已采样事件补算。

⑥ 每秒预算使用原子令牌扣减，预算为零表示不限额；令牌耗尽返回 Dropped 且原因为 budget，进入下一秒恢复。

⑦ 预算耗尽时优先保留高优先级事件，低优先级事件按 key 轮转丢弃，不得整批丢尾部或连高优先级一起丢。

⑧ 每个 CPU 队列有独立容量，队列满时丢弃新事件并返回 Dropped 且原因为 queue_full，已在队列中的事件不得被挤掉。

⑨ Drain 按 CPU 升序、同 CPU 按到达顺序返回，返回后清空对应队列；每条样本的 Seq 从 1 开始严格递增。

⑩ SetBudget 传负数返回 ErrInvalidBudget；SetPriority 超出零到三返回 ErrInvalidPriority；SetDedupWindow 传非正数返回 ErrInvalidWindow。

⑪ Stats 返回接受数、丢弃数、去重数、丢失数、队列长度与当前预算的快照，读取快照不得阻塞提交路径；记录损坏、预算不足、队列满与重复都计入丢弃数，重复事件另外累加去重数。

⑫ Reset 清空所有 CPU 队列、去重窗口与统计计数，重置后 Seq 从 1 重新开始；任何错误路径都不得部分修改状态。

硬约束：

并发方面，每个 CPU 的队列只允许一个写者，预算令牌必须原子扣减；多个 CPU 同时提交时不得出现同一令牌被扣两次或队列越界。容量方面，去重窗口与每 CPU 队列都有硬上限，任何突发流量都不得突破；Drain 与 Reset 并发调用时，已取出的样本不得重复出现。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发提交、队列满与预算切换自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
cd batch54-go-safety-c-10
go test ./... -count=1
```

模块路径为 `gsb/batch54-go-safety-c-10`，包名为 `task`，本文件为 `ebpf_ring_sampler.go`。
