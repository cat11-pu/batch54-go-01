# batch54-go-game-b-10

## 题面

大世界副本里出现阴影闪烁：同一面石墙在两盏聚光灯下只有一盏投出影子，另一盏的阴影整块消失；某些投影物被移到画面外后，批次仍然占着本帧的重绘额度，导致真正需要更新的灯连续几帧拿不到配额。美术还发现，长时间不动的区域阴影会越来越旧，帧率一紧就彻底停更。相关代码在模块路径 gsb/batch54-go-game-b-10 的 shadow_map_redraw_scheduler.go，类型名 ShadowRequest，包名 task，需要按下面的口径重做请求合并、裁剪与逐帧配额调度。

关键签名如下：
func NewShadowRequest(cfg SchedulerConfig) *ShadowRequest
func (s *ShadowRequest) Request(light LightID, caster AABB, reason Reason) error
func (s *ShadowRequest) Merge() []Batch
func (s *ShadowRequest) Scissor(b Batch) Rect
func (s *ShadowRequest) Budget(n int) error
func (s *ShadowRequest) Next(frame uint64) []Batch
func (s *ShadowRequest) Commit(frame uint64)
func (s *ShadowRequest) StaleAge(light LightID) uint64
func (s *ShadowRequest) Pending() int
func (s *ShadowRequest) LastFrame() uint64
func (s *ShadowRequest) Reset()

行为与边界：
① Request 校验灯号非负、caster 的 MinX 小于 MaxX 且 MinY 小于 MaxY；非法输入分别返回 ErrInvalidLight 与 ErrInvalidCaster，并且不得进入请求表。
② 同一灯号、同一 caster 重复登记按幂等处理，只保留一条，原因取优先级最高者：投影体移动低于光源移动，光源移动低于显式重绘。
③ Merge 按灯号合并为批次，批次按灯号升序排列，批内 caster 保持登记顺序，批次原因取批内最强原因。
④ 同一个 caster 登记到多盏灯时，每盏灯各自产出批次并各自包含该 caster，不得跨灯去重，否则第二盏灯会缺影。
⑤ 裁剪矩形取批内全部 caster 的并集再与视口求交；并集完全落在视口外时该批次直接丢弃，且不占本帧配额，不能当成全屏处理。
⑥ 每帧重绘预算默认 4，Budget 只接受 1 到 32，越界返回 ErrInvalidBudget 并保持原值；Next 返回的批次数量不得超过预算。
⑦ Next 对同一帧重复调用必须返回同一结果，且不消费请求表；只有 Commit 才清空本帧请求并推进帧号。
⑧ Next 的排序规则：陈旧度达到 3 帧及以上的光源强制排到队首，其余批次按灯号升序；陈旧度只影响排队位置，不改变批次内容。
⑨ Commit 后，本轮被选中的灯号陈旧度归零，已登记但未被选中的灯号陈旧度加一；StaleAge 返回该计数，未知灯号返回 0。
⑩ 请求表按帧清空，而批次状态与陈旧度跨帧保留；Commit 之前可以反复调用 Merge 与 Next，读取不得部分消费请求。
⑪ Reset 清空请求、批次与陈旧度，帧号回到 0，但保留预算、视口与陈旧阈值。
⑫ 全部入口由同一把互斥锁串行化；并发重复登记同一组灯号与 caster 只能留下一条，Merge 不得看到只写了一半的请求表。

硬约束：逐帧配额是硬上限，超过预算的批次必须留到后续帧而不是直接丢弃；请求登记与批次读取必须幂等且顺序稳定；陈旧度与批次状态需要跨帧保留，同时每帧请求表必须整体清空，不能把两帧的请求混在一起。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发登记与跨帧调度自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-game-b-10`，实现文件为 `shadow_map_redraw_scheduler.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
