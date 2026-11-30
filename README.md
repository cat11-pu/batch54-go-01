# batch54-go-game-b-r1

## 题面

开放世界关卡验收时，玩家骑马从峡谷冲上雪线，远处山体的纹理先糊成一团再慢慢变清晰，转身回看又出现同样的抖动；显存监控同时报警，说页表驻留数超过了物理槽位。抓帧记录里还有两处异常：同一页在同一帧窗口内被连续上报了三次反馈，之后它再也挤不掉；美术切了一次 mip 偏差想看远景细节，结果整张页表被清空，刚加载好的地形贴图全部重新加载。渲染组把问题定位到虚拟纹理页表的驻留、驱逐与 mip 反馈收敛，代码位于模块路径 gsb/batch54-go-game-b-r1 的 virtual_texture_page_feedback.go，类型名 VtPageTable，包名 task，对外签名固定如下：

```go
func NewVtPageTable(cfg VtConfig) *VtPageTable
func (v *VtPageTable) Capacity() int
func (v *VtPageTable) PageBytes() int
func (v *VtPageTable) RequestPage(page PageID, mip uint8) (PageTicket, error)
func (v *VtPageTable) Commit(ticket PageTicket, data []byte) error
func (v *VtPageTable) Evict(n int) []PageID
func (v *VtPageTable) Feedback(page PageID, mip uint8, frame uint64) error
func (v *VtPageTable) FeedbackCount(page PageID, mip uint8) int
func (v *VtPageTable) SetMipBias(bias float32) error
func (v *VtPageTable) Bias() float32
func (v *VtPageTable) Snapshot() ([]byte, error)
func (v *VtPageTable) Restore(data []byte) error
func (v *VtPageTable) Stats() VtStats
```

行为与边界：

① Slots 为 0 时取 32，PageBytes 为 0 时取 4096，MaxMip 为 0 时取 12，FeedbackWindow 为 0 时取 4，MaxPending 为 0 时取当前槽位数。

② RequestPage 的 mip 超过 MaxMip 返回 ErrInvalidMip；请求的页已经处于待提交状态时返回 ErrPagePending；同一页在不同 mip 层视为两个独立请求。

③ 请求按偏差选层：有效层等于 clamp(mip 加 round(bias), 0, MaxMip)，票面 Mip 记录有效层；命中已驻留页时 Hit 为真、帧号复用、Hits 加一，未命中才占用新帧并让 Misses 加一。

④ 槽位数量固定：没有空闲帧时按 LRU 驱逐一张已驻留页再复用其帧；待提交请求占用的帧不得被驱逐。

⑤ Evict 最多驱逐 n 张并返回被驱逐页，n 小于等于 0 直接返回 nil；未在保留窗口内收到反馈的页先被驱逐，都收到过反馈时按 LRU 顺序。

⑥ Commit 要求 data 长度恰好等于 PageBytes，否则返回 ErrInvalidPageData 且请求保持待提交；票号与待提交记录不匹配、或同一张票据已经提交过时返回 ErrStaleTicket。

⑦ 待提交请求数量达到 MaxPending 时再次请求返回 ErrTooManyPending，不得挤掉已有请求。

⑧ 反馈按帧窗口合并：同一页同一层在同一个窗口内重复上报只计一次，不能把计数刷高影响驱逐顺序；帧号小于已经见过的最大帧返回 ErrStaleFeedback；只保留最近两个窗口的反馈记录。

⑨ SetMipBias 只接受绝对值不超过 3 的值，越界返回 ErrInvalidBias 并保持原值；偏差变化只影响之后 RequestPage 的选层，已经驻留的页不立刻失效。

⑩ Snapshot 输出可读 JSON，驻留页、待提交请求与反馈记录按页和层升序排列；Restore 校验版本、槽位数、帧号唯一性与计数自洽，损坏输入返回 ErrBadSnapshot 并保留原状态；恢复后驻留页、LRU 顺序、票号与统计继续生效。

⑪ 并发请求与提交在同一把互斥锁下串行，驻留页数量永不超过槽位数，提交数与驱逐数在并发下保持自洽。

硬约束：页表是容量受限的共享状态，驻留页加待提交请求占用的帧不得超过槽位总数，任何一次驱逐都必须整体完成；快照必须足以在重启后恢复驻留页、LRU 顺序、反馈窗口与票号，恢复后第一次请求的票号严格衔接快照；并发请求、提交、驱逐、快照不得出现数据竞争或计数丢失。

验收：go test ./... 的 15 条测试必须全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发与重启恢复自行验证；只做本地实现，不引入第三方依赖。

## 运行方式

模块路径为 `gsb/batch54-go-game-b-r1`，实现文件为 `virtual_texture_page_feedback.go`，包名为 `task`。

在任务包根目录执行：

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```
