短视频版权方在批量比对泄露片段时发现，倒排索引给出的候选置信度虚高：一段三十秒的音频里有大量重复出现的谱峰对，同一条指纹里同一个哈希被写了三遍，投票时按三票计算，只要片段开头对上一次就能压过阈值，人工回听发现根本不是同一段。另一类漏检来自时间轴方向：用户上传的片段比曲库里的原始版本更早开始，偏移是负的，旧实现把负偏移直接丢掉，这段翻唱永远搜不到。运维还遇到过索引容量打满时查询进程直接崩掉：一边遍历 posting 一边做淘汰，链表指针被改掉，取到空桶就退出。

代码在模块 gsb/batch54-go-game-c-15 的 fingerprint_index_voter.go，包名 task，核心类型 PeakPosting，用 NewFingerprintIndex(cfg IndexConfig) *PeakPosting 构造；IndexConfig 零值字段取默认值：IndexCap 4096、MinVotes 2、DecayAfter 1 小时；BucketMS 固定 10 毫秒，单条指纹最多 MaxPairs 对谱峰。

需要实现的方法：

Add(mediaID string, fp PeakSet) error
Query(fp PeakSet, topK int) ([]Candidate, error)
Remove(mediaID string) int
SetIndexCap(n int) error
SetMinVotes(v int) error
SetDecayAfter(d time.Duration) error
Decay(now time.Time) int
Snapshot() IndexSnapshot
Restore(s IndexSnapshot) error
MediaCount() int
PostingCount() int
HasMedia(id string) bool

故障与边界：

1. 媒体标识为空返回 ErrInvalidMedia；谱峰对为空返回 ErrEmptyFingerprint；超过 MaxPairs 返回 ErrFingerprintTooBig；重复入库返回 ErrMediaExists。
2. 同一指纹内出现重复哈希时只保留一条 posting，投票时不得重复计票。
3. 投票按媒体加偏移桶聚合：偏移等于库中锚点时间减去查询锚点时间，按 BucketMS 归档，候选的 OffsetMS 取桶起点。
4. 查询锚点早于库中锚点时偏移为负，仍要按同一桶宽归档并命中，返回的 OffsetMS 等于实际位移的桶起点。
5. 票数低于 MinVotes 的候选不得出现在结果里；结果按票数降序排列，票数相同时按媒体标识升序。
6. Confidence 等于该候选票数除以查询谱峰对数；topK 小于等于 0 返回 ErrInvalidTopK。
7. 查询谱峰对为空返回 ErrEmptyFingerprint；索引为空时返回空结果且不报错。
8. Remove 返回清除的谱峰对数，未知媒体返回 0；删除后查询不得再命中该媒体。
9. 写入后总谱峰对超过 IndexCap 时先按入库先后淘汰最旧的整条媒体，再尝试写入；单条指纹本身就超过容量返回 ErrIndexFull 且不落任何 posting。
10. Decay 清理入库时间早于 now 减去 DecayAfter 的媒体并返回清理条数；SetIndexCap 小于 1、SetMinVotes 小于 1、SetDecayAfter 非正分别返回 ErrInvalidCap、ErrInvalidVotes、ErrInvalidDecay。
11. 快照保存全部媒体指纹、容量、阈值与保留窗口；恢复后查询结果与恢复前一致；出现空标识、重复媒体或空指纹返回 ErrSnapshotCorrupt。
12. 查询必须基于开始时的一致性视图，淘汰与在途查询并发时不得 panic、不得漏桶。

硬约束：索引容量与单指纹上限双重封顶，任何时刻 posting 总数都不得超过 IndexCap；同一媒体重复入库与重复删除必须幂等；快照恢复后计数与查询结果逐条一致。验收方式：go test ./... 全部通过，不得修改测试、跳过或按固定输入写死结果，只用标准库，并发与恢复自行验证。

## 运行方式

模块路径 `gsb/batch54-go-game-c-15`，包名 `task`，入口文件 `fingerprint_index_voter.go`，用例位于 `tests/test_fingerprint_index_voter_test.go`。在包目录下执行：

```bash
go test ./...
```

单条运行：`go test ./tests -run TestQueryReportsTimeShift -v`。
