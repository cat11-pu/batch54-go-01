# batch54-go-safety-d-01

## 题面

某数据中心的安全审计团队在做远程证明联调时，碰上一组互相矛盾的现象：同一台启用 TPM 2.0 的机器上，自检脚本对 PCR 7 连续扩展两次，平台配置寄存器的读数却只反映出最后一次写入的内容；另一台只启用 SHA-1 bank 的旧机型，同一寄存器读出的摘要时而 20 字节、时而 32 字节且尾部带零，证明请求因此被判为签名不符；运维人员在 locality 3 下调用复位接口后，PCR 0 被直接清零，整条开机度量链失效，事件日志却仍保留旧记录，重放结果与实时读数对不上。审计要求把这些行为一次性纠正，并留下可重放的证据链。

需要交付的是模块 `gsb/batch54-go-safety-d-01`，实现文件 `pcr_extend_ledger.go`，包名 `task`，主类型 `PcrBank`。公开接口如下，签名必须逐字一致：

```go
func NewBank(algs []HashAlg, pcrs []uint32) (*PcrBank, error)
func (b *PcrBank) Extend(pcr uint32, alg HashAlg, d []byte) error
func (b *PcrBank) Read(pcr uint32, alg HashAlg) ([]byte, error)
func (b *PcrBank) ResetLocality(pcr uint32, locality uint8) error
func (b *PcrBank) Replay(evts []PcrEvent) (map[uint32][]byte, error)
func (b *PcrBank) Quote(sel Selection, nonce []byte) (QuoteInfo, error)
func (b *PcrBank) Snapshot() []PcrState
func (b *PcrBank) Restore(states []PcrState) error
func (b *PcrBank) EventLog() []PcrEvent
func (b *PcrBank) PCRCount() int
func (b *PcrBank) BankCount() int
```

行为与边界：

① `NewBank` 按 algs 建立 bank、按 pcrs 建立累加器；algs 为空、重复或不在 HashSHA1/HashSHA256/HashSHA384/HashSHA512 之内返回 `ErrBadAlg`；bank 超过 3 个返回 `ErrTooManyBanks`；pcr 超过 24 个、重复或编号越界返回 `ErrTooManyPCRs` 或 `ErrBadPCR`。

② 每个 (pcr, bank) 的初值为该 bank 摘要长度的全零缓冲：SHA-1 为 20 字节，SHA-256 为 32 字节，SHA-384 为 48 字节，SHA-512 为 64 字节。

③ `Extend` 在互斥区内完成“读旧值—拼接—摘要—写回”，新值等于 H(旧值 || d)；连续多次扩展必须逐次累积，单次调用不得用 d 的摘要覆盖历史值。

④ 单次扩展输入的长度不得超过该 bank 的摘要长度，超出返回 `ErrExtendTooLong`；被拒绝的调用不得改变当前值，也不得写入事件日志。

⑤ `Read` 返回摘要副本；pcr 未登记返回 `ErrBadPCR`，bank 未启用返回 `ErrBankNotConfigured`。

⑥ 复位只认 locality 4 与 locality 5：PCR 0–15 仅在 locality 4 下允许复位，locality 0–3 调用必须返回 `ErrLocalityDenied` 且寄存器值保持原样；PCR 16–23 在 locality 4、5 下允许复位。

⑦ 复位成功后该 pcr 在所有 bank 上回到全零，同时从事件日志中移除它的历史事件，保证重放结果与实时读数一致。

⑧ `Replay` 从全零出发按事件顺序重建；同一 pcr 的事件混用不同 bank 返回 `ErrMixedAlgs`，事件数据超长返回 `ErrExtendTooLong`；重放不得改动在线状态。

⑨ `Snapshot` 输出按 pcr 升序、bank 升序排列的状态副本；`Restore` 先整体校验（pcr 与 bank 必须已登记、摘要长度必须匹配），任一不合法返回 `ErrBadStateLen` 且不产生部分写入。

⑩ `Quote` 的 `Selection` 至少包含一个 pcr 和一个已启用的 bank，否则返回 `ErrBadSelection`；`Digest` 等于 SHA256(nonce || 按 pcr 升序、bank 升序拼接的选中摘要)，相同状态与 nonce 重复调用必须得到相同结果。

⑪ 所有读写接口允许并发调用，扩展与复位之间不得出现半更新状态；`EventLog` 与 `Snapshot` 返回的切片都是副本，调用方修改后不得影响内部状态。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试、不得按固定输入写死结果；并发与快照恢复自行验证；只允许使用标准库完成本地实现。

## 运行方式

在本目录执行：

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-01`，包名 `task`，实现文件 `pcr_extend_ledger.go`。
