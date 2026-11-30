# batch54-go-safety-c-09

## 题面

计费侧在月初审计对账时发现同一批 NetFlow 流被重复计价：同一条五元组的字节数出现翻倍，短连接的正反两个方向各占一条记录，带采样的接口换算后的字节数又莫名少了一截。抓取导出报文后发现，乱序到达的旧记录被当成新增量累加，模板升级时在途流被直接丢弃，流表满后新流把仍在活跃的条目挤掉。需要修复 gsb/batch54-go-safety-c-09 模块中的 netflow_flow_aggregator.go，记录类型为 FlowRecord，聚合器为 Aggregator，包名 task，只允许使用标准库。

公开入口与签名如下：

```go
NewAggregator(cfg AggregatorConfig) *Aggregator
FlowKeyFor(meta PacketMeta) FlowKey
(a *Aggregator) Observe(meta PacketMeta, now time.Time) error
(a *Aggregator) Flush(now time.Time) []FlowRecord
(a *Aggregator) MergeTemplate(id uint32, tpl Template) error
(a *Aggregator) SetSampling(iface string, rate int) error
(a *Aggregator) SamplingRate(iface string) int
(a *Aggregator) Active(now time.Time) int
(a *Aggregator) Lookup(key FlowKey) (*FlowRecord, bool)
(a *Aggregator) Close(key FlowKey) (*FlowRecord, error)
(a *Aggregator) SetTimeouts(active, inactive time.Duration) error
(a *Aggregator) Stats() AggregatorStats
```

行为清单：

① Observe 先校验模板与五元组：模板未登记返回 ErrUnknownTemplate，地址为零或协议为零返回 ErrInvalidPacket。

② FlowKeyFor 把五元组按地址与端口的字典序归一，正反两个方向的包落到同一个 FlowKey。

③ 同一方向、导出序号递增时，用最新一次导出的累计字节数与包数覆盖旧值，不把两次累计值相加。

④ 乱序到达且序号更旧的导出，字节数与包数取绝对值较大者，绝不累加；序号相同的重复导出按幂等处理。

⑤ 正反两个方向在三十秒内到达时合并为一条双向记录，正向与反向字节分别记入 ForwardBytes 与 ReverseBytes；带 TCP 结束标志的流在三十秒后单独成流。

⑥ 活动超时从首次出现计时，非活动超时从最后更新计时；Flush 返回所有到期或已完成的记录，按 FirstSeen 再按五元组排序。

⑦ 模板版本变更时，使用旧模板的在途流立即完成并进入待取列表；MergeTemplate 的编号为零或与模板自身编号不一致返回 ErrInvalidTemplate，同一版本重复登记按幂等处理，不重复冲刷。

⑧ 活动流数量达到 MaxFlows 时，先淘汰最久未更新的流并放入待取列表，再接纳新流，表内条目数不得越界。

⑨ 采样率大于零时，字节数按采样率向上取整换算并置 Sampled 为 true；采样率为零时不换算且 Sampled 为 false；SetSampling 传入负数返回 ErrInvalidSampling，零表示关闭换算，SetTimeouts 任一参数非正返回 ErrInvalidTimeout。

⑩ Close 删除指定流并返回最终记录，未知键返回 ErrFlowNotFound；Stats 返回观察数、冲刷数、丢弃数、活动流数与模板数的快照；所有错误路径都不得改变流表、待取列表或统计计数，重复调用 Flush 不得重复返回同一条记录。

硬约束：

并发方面，按五元组哈希分片，每个分片只允许一个写者，读侧用原子快照替换；同一批导出被并发折叠时，包数与字节数只能生效一次。容量方面，活动流表与待取列表都有硬上限，超出时按最久未更新淘汰；模板变更与表满淘汰都必须原子完成，不能出现记录同时存在于两个列表的情况。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试，不得按固定输入写死；并发折叠、模板切换与表满淘汰自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

```bash
cd batch54-go-safety-c-09
go test ./... -count=1
```

模块路径为 `gsb/batch54-go-safety-c-09`，包名为 `task`，本文件为 `netflow_flow_aggregator.go`。
