直播推流端在弱网机房里出现两类事故。第一类：主播从地铁站进站，网络断了十几秒，重连回来的第一帧是 P 帧，服务端照单收下，观众端一直花屏到下一个关键帧；还有主播连续断线七八次，客户端每次要等八秒以上，退避叠加抖动之后等待时间被撑大，观众端直接提示超时。第二类：断线期间推流端把关键帧连同后面十几帧一起塞进缓冲，缓冲按字节淘汰时把 IDR 淘汰掉了，恢复之后从半个 GOP 的中间开始推，解码器报错；另外断线期间缓冲做过一次缩容，旧实现只改了上限没有淘汰旧帧，字节数一直超过配额。

代码在模块 gsb/batch54-go-game-c-16 的 push_session_resumer.go，包名 task，核心类型 PushSession，用 NewPushSession() 构造后调用 Start(cfg PushConfig) error 启动。退避参数是 BaseDelay、Factor、Cap、JitterPercent、MaxRetries、RingBytes，零值或越界一律拒绝；环形缓冲最小 MinRingBytes 字节，单次等待硬上限 MaxBackoff，抖动比例上限 MaxJitterPercent。

需要实现的方法：

Start(cfg PushConfig) error
OnDisconnect(reason string) (RetryPlan, error)
OnConnected(sessionID string) (ResumeAction, error)
Enqueue(f EncodedFrame) error
DrainReady() []EncodedFrame
SetRingCap(bytes int) error
Stats() PushStats
Snapshot() SessionSnapshot
Restore(s SessionSnapshot) error
State() string
QueuedFrames() int

故障与边界：

1. 启动参数不合法（BaseDelay 非正、Factor 小于 1、Cap 小于 BaseDelay 或大于 MaxBackoff、抖动比例越界、MaxRetries 小于 1、RingBytes 小于 MinRingBytes）返回 ErrInvalidConfig；重复启动返回 ErrAlreadyStarted。
2. 未启动或已停止时 OnDisconnect 返回 ErrNotStreaming；断线重试期间再次断线视为本次故障的第 n 次失败，Attempt 递增。
3. 第 n 次重试的等待时间等于 BaseDelay 乘 Factor 的 n-1 次方，再按 (100 加 JitterPercent) 整除 100 放大，最后与 Cap 取小；超过 MaxRetries 之后返回 Reconnect 为 false 并进入 stopped。
4. 抖动叠加后单次等待不得超过 Cap：必须先放大再封顶，顺序反过来会让高次重试多等两成。
5. 非 reconnecting 状态调用 OnConnected 返回 ErrNotReconnecting；同一 sessionID 重复调用必须幂等，第二次返回空动作，不重发序列头，也不再请求关键帧。
6. 重连成功后重试计数归零、状态回到 streaming，ResendSequenceHeader 为 true，FromSeq 取缓冲队首帧序号，Frames 取缓冲帧数。
7. 缓冲队首不是关键帧时，ResumeAction 必须要求关键帧，并且在收到新关键帧之前 DrainReady 不得吐出这些 P 帧。
8. 只有 streaming 与 reconnecting 允许 Enqueue；单帧超过 RingBytes 返回 ErrFrameTooLarge，空数据返回 ErrInvalidFrame。
9. PTS 小于上一帧 PTS 返回 ErrTimestampRewind，跨重连同样生效，相等允许。
10. 缓冲按整帧淘汰：入队导致超出字节上限时从队首淘汰，Dropped 按帧计数，QueuedBytes 永不超过上限。
11. DrainReady 只在 streaming 可用；队首不是关键帧时先丢弃直到关键帧并计入 Dropped，然后按序返回连续帧并从缓冲移除，Sent 递增。
12. SetRingCap 小于 MinRingBytes 返回 ErrInvalidRingCap，缩容立即按整帧淘汰旧帧直到不超上限；快照保存缓冲、状态、重试计数与末帧 PTS，恢复后行为与恢复前一致，状态非法或缓冲字节为负返回 ErrSnapshotCorrupt。

硬约束：退避次数、等待时长与环形缓冲字节数三重封顶，任何路径都不能突破；同一 sessionID 的重复恢复幂等，重复调用不得重复初始化服务端；Enqueue 与 DrainReady 可并发调用，不得丢帧或重复输出。验收方式：go test ./... 全部通过，不得修改测试、跳过或按固定输入写死结果，只用标准库，并发与恢复自行验证。

## 运行方式

模块路径 `gsb/batch54-go-game-c-16`，包名 `task`，入口文件 `push_session_resumer.go`，用例位于 `tests/test_push_session_resumer_test.go`。在包目录下执行：

```bash
go test ./...
```

单条运行：`go test ./tests -run TestConcurrentEnqueueAndDrain -v`。
