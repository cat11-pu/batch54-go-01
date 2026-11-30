# CoAP 观察关系的 24 位序号新鲜度、每资源通知限速与满员淘汰

- 模块路径：`gsb/batch54-go-safety-c-15`
- 包名：`task`
- 文件：`coap_observe_registry.go`
- 核心类型：`ObserverLink`

## 题面

消防温控网关最近频繁出现通知丢失：一部分观察者在网关重启后收不到任何温度变化，另一部分观察者则被同一条旧读数反复刷屏；资源下线时观察关系没有清理，注册表越跑越大，最终把内存吃满。CoAP 观察关系表要在 gsb/batch54-go-safety-c-15 的 coap_observe_registry.go 里重做，包名 task，核心观察关系类型 ObserverLink，对外行为以该文件导出的名字为准。

现场排查还发现两类隐患：令牌由设备随机生成，长度参差不齐；同一资源可能同时被几十个观察者订阅，其中一部分长期不再上报。注册表需要在不阻塞读路径的前提下清理这些关系，重启后也不能把旧序号当成新序号，否则会重复推送，消费者侧的去重会被彻底打穿。观察关系以资源路径、地址与令牌三者共同定位，恢复时的写入顺序不允许影响任何一条关系的判定结果。

对外接口：

```go
func NewRegistry(cfg RegistryConfig) *Registry
func (r *Registry) Register(resource string, addr string, token []byte, now time.Time) (*ObserverLink, error)
func (r *Registry) Freshness(link *ObserverLink, seq uint32) bool
func (r *Registry) ShouldNotify(link *ObserverLink, now time.Time) bool
func (r *Registry) NoteNotify(link *ObserverLink, seq uint32, now time.Time) error
func (r *Registry) Cancel(resource string, addr string, token []byte) bool
func (r *Registry) ResourceGone(resource string) int
func (r *Registry) Links(resource string) []*ObserverLink
func (r *Registry) Sweep(now time.Time) int
func (r *Registry) Stats() RegistryStats
func (r *Registry) Snapshot() RegistrySnapshot
func (r *Registry) Restore(s RegistrySnapshot) error
```

行为与边界如下：

1. Register 的资源路径必须以斜杠开头且非空，否则返回 ErrBadResource；令牌长度必须在 1 到 8 字节之间，否则返回 ErrBadToken。
2. 同一资源、地址与令牌重复注册时返回原有的观察关系，不新增计数，也不重置序号与通知次数。
3. Freshness 用 24 位序号做回绕比较：差值非零且小于 2 的 23 次方判为新鲜，过期序号判为不新鲜但不返回错误。
4. 重注册视为新关系：同地址换新令牌时替换旧关系，新关系的起始序号为 0，旧关系的序号不影响新关系。
5. ShouldNotify 对从未成功通知过的关系返回 true；否则距上次成功通知不足 MinNotifyInterval 返回 false，正好等于间隔时允许通知。
6. NoteNotify 只在新序号新鲜时推进 LastSeq、LastNotify 与通知计数并返回 nil；不在表中的关系返回 ErrNotRegistered。
7. Cancel 要求资源、地址与令牌三者全部匹配才删除并返回 true，不匹配返回 false 且观察表不变。
8. 每个资源的观察者上限为 MaxObserversPerResource，满员时按最久未成功通知淘汰一条再接纳新观察者，不拒绝新的注册请求。
9. ResourceGone 删除该资源下全部观察关系并返回条数；Sweep 清理超过 StaleAfter 未活动的观察关系并返回条数。
10. 并发与恢复约束：每个资源一把锁，Links 返回副本；Snapshot 与 Restore 保存观察关系与序号，重启后 Freshness 能从原序号继续判定。

验收要求：go test ./... 的 15 条用例必须全部通过；不得修改测试、跳过用例或按固定输入写死结果；并发与重启后的状态自行验证；实现只允许使用 Go 标准库，只做本地代码实现。

## 运行方式

在任务包目录执行：

```bash
go test ./...
```

只使用 Go 1.23 标准库，不需要额外依赖。
