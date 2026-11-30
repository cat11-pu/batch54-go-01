会员点播的音视频许可服务在灰度之后收到三类投诉：有用户把账号里的影片投到第二台电视上，剩余次数照样能用，相当于一张许可被搬到了新设备；有运营把播放次数标成 0 的影片当成不限次发放，结果整季剧集都能看；还有用户的租期明明已经过期，工单里却显示许可还能续，手工续期之后对方的次数也被一起恢复了。日志里另有一处隐患：同一台设备在网络抖动时把同一个请求重发了三遍，服务端签出了三张许可证，撤销时只撤掉了其中一张。这个模块要把登记、签发、兑换、续期、撤销五条路径收拢到一处状态里。

代码在模块 gsb/batch54-go-game-c-13 的 drm_license_issuer.go，包名 task。许可记录类型是 LicenseGrant，签发服务由 NewLicenseIssuer(cfg IssuerConfig) *LicenseIssuer 构造；IssuerConfig 的 Clock 用于取当前时间，为空时用 time.Now，GraceWindow 是续期宽限，MaxOffline 是离线租约上限，零值按 0 处理。

需要实现的方法：

RegisterContent(id string, pol ContentPolicy) error
Issue(req LicenseRequest) (LicenseGrant, error)
Redeem(grantID, deviceID string) (PlaybackRight, error)
Renew(grantID string, now time.Time) (LicenseGrant, error)
Revoke(contentID string) int
SetMaxOffline(d time.Duration) error
Snapshot() IssuerSnapshot
Restore(s IssuerSnapshot) error
GrantState(grantID string) (LicenseGrant, bool)
GrantCount() int
ContentCount() int
RevokedCount() int
RemainingPlaysFor(grantID string) (int, bool)
ResolutionRank(r string) (int, bool)

故障与边界：

1. 内容标识为空返回 ErrInvalidContent；播放次数小于 UnlimitedPlays 或超过 MaxPlays、租期不为正、清晰度不属于 sd/hd/uhd，一律返回 ErrInvalidPolicy；重复登记返回 ErrContentExists。
2. 请求里内容不存在返回 ErrUnknownContent；请求号或设备号为空返回 ErrInvalidRequest。
3. 策略要求 HDCP 而请求未声明支持返回 ErrHDCPRequired；请求清晰度高于策略上限返回 ErrResolutionExceeds，许可上记录的上限始终等于策略上限。
4. 策略禁止离线而请求要求离线返回 ErrOfflineNotAllowed；离线租期超过 MaxOffline 返回 ErrOfflineLeaseLong；MaxOffline 设为负数返回 ErrInvalidPolicy。
5. 播放次数为 0 的内容不签发可播放许可，直接返回 ErrNoPlayRight。
6. 同一请求号重放必须返回同一条许可，不得新增许可，也不得重复扣次；请求号相同但设备不同时仍返回原许可，原许可只对原设备有效。
7. 兑换时设备不匹配返回 ErrDeviceMismatch 且不扣次；剩余次数为 0 返回 ErrNoPlayRemaining；已撤销返回 ErrGrantRevoked；已过期返回 ErrLeaseExpired；成功一次扣一次并返回 PlaybackRight。
8. 租期已过且超出宽限的续期请求返回 ErrLeaseExpired 且许可不变；宽限内的续期只把到期时间推到 now 加租期，不恢复已消耗的次数。
9. Revoke 级联该内容下所有未过期许可，返回撤销数量；已过期的许可不计入也不改写状态；未知内容返回 0；撤销墓碑必须保留到快照恢复之后。
10. 快照保存内容策略、全部许可、撤销墓碑与两个上限；恢复后计数、剩余次数、撤销状态与恢复前一致；出现重复许可号或引用了未登记内容返回 ErrSnapshotCorrupt。
11. 并发兑换同一条剩余 N 次的许可，恰好 N 次成功，其余返回 ErrNoPlayRemaining，剩余次数最终为 0。

硬约束：次数扣减与状态迁移必须原子，任何并发交错都不得把剩余次数压成负数；同一请求号重放与重复撤销必须幂等；快照恢复后行为与恢复前逐条一致。验收方式：go test ./... 全部通过，不得修改测试、跳过或按固定输入写死结果，只用标准库，并发与恢复自行验证。

## 运行方式

模块路径 `gsb/batch54-go-game-c-13`，包名 `task`，入口文件 `drm_license_issuer.go`，用例位于 `tests/test_drm_license_issuer_test.go`。在包目录下执行：

```bash
go test ./...
```

单条运行：`go test ./tests -run TestConcurrentRedeemIsAtomic -v`。
