# batch54-go-safety-d-20

## 题面

安全巡检在季度审计里发现两台数据库主机的 swap 明明是明文设备，报告却写着已加密；另一台设备换了同一个密钥引用后，复用统计把不同密钥的设备并成一组，审计抽样因此漏掉三台机器；值班手动打开明文放行开关之后，解析结果里的加密标记也跟着变了，历史报表全部失真；更麻烦的是阻断清单里同一台设备出现三条重复记录，撤销一条后页面仍显示被阻断。这些现象落在 gsb/batch54-go-safety-d-20 的 swap_cipher_auditor.go：包名 task，核心类型 SwapVolume，需要把 dm-crypt 判别、密钥引用聚合与策略化阻断重新理顺。

对外签名保持如下，不得改名：

- func NewAuditor(sys SwapSys) *Auditor
- func (a *Auditor) Inspect(dev string) (SwapVolume, error)
- func (a *Auditor) Verify(v SwapVolume) (Verdict, error)
- func (a *Auditor) AllowUnencrypted(on bool) error
- func (a *Auditor) KeyRefOf(v SwapVolume) (KeyRef, error)
- func Reuse(vols []SwapVolume) map[KeyRef][]string
- func (a *Auditor) Block(dev string, reason string) error
- func (a *Auditor) Unblock(dev string) error
- func (a *Auditor) Blocked(dev string) (string, bool)
- func (a *Auditor) Violations() []Verdict

SwapSys 接口由外部注入，提供映射表读取与密钥环查询。

具体故障与边界如下：

① Inspect 收到空设备名返回 ErrInvalidDevice；底层读表出错必须原样带回，不得吞掉后按明文处理。
② 表项为空表示设备没有 dm 映射，Mapped 与 Encrypted 都为 false，且不返回错误。
③ 只有 crypt 表项才算有效映射；解析 cipher=、key=、keyring= 三个字段，key 的取值写入 KeyRef，表项先后顺序不影响判定结果。
④ 加密判定必须同时满足：存在 dm-crypt 映射、cipher 非空且不等于 plain、密钥在 keyring 中；cipher=plain 或 cipher 为空的设备即使挂着 dm 设备名也判为未加密。
⑤ Verify 对未映射设备返回 ErrNoMapping；对映射存在但密钥不在 keyring 的设备返回 ErrNoKeyring，错误码必须能被调用方用 errors.Is 判别。
⑥ 已加密设备 Verify 返回 OK 且 Code 为 ok；明文设备在未放行时返回 ErrPlainSwap 且 Code 为 plain。
⑦ AllowUnencrypted(true) 之后，明文设备 Verify 返回 OK 且 Code 为 waived；该开关只改变裁决，不改变 Inspect 解析出的 Encrypted 字段。
⑧ KeyRefOf 对空引用返回 ErrNoKey；Reuse 按 keyref 分组、组内设备名升序排列，不同 keyref 不得合并，空引用设备不进入聚合结果。
⑨ Block 对同一设备重复登记只保留一条记录，Violations 按设备名升序返回；空设备名返回 ErrInvalidDevice；Unblock 撤销之后 Blocked 立即变为 false。
⑩ 并发与原子性：Inspect、Verify、Block、Violations 可被多个协程同时调用，放行开关的读取不得与解析共享可变状态，重复阻断不得产生重复条目；核验过程不得缓存上一次读取的映射表。

硬约束：幂等与顺序方面，同一设备的多次阻断必须收敛为一条记录，阻断清单的排序必须稳定；并发方面，核验与阻断清单的读写不得出现撕裂，任一时刻读到的清单都是完整快照。验收要求：go test ./... 的 15 条用例全部通过，不得修改或跳过用例、不得按固定输入写死；明文判别、密钥聚合与并发路径需要自行验证；只允许使用标准库并在本地完成。

## 运行方式

模块路径 `gsb/batch54-go-safety-d-20`，源文件 `swap_cipher_auditor.go`，包名 `task`。

在包目录执行：

```bash
go test ./...
```
