# batch54-go-safety-d-02

## 题面

某金融终端的合规巡检发现，主机的完整性度量列表和现场运行状态有三处对不上：同一份被反复打开的配置文件在列表里出现三次，PCR 10 的读数却只变化了一次，审计同事无法判断到底度量了几次；把同一批条目按相反顺序重放，得到的 PCR 10 摘要与列表当前值竟然相同，说明重放没有按列表顺序累积；另有一个摘要与基线不符的可执行文件，在策略为 appraise 的情况下仍被放行，列表里却留下了记录，事后追责时基线库与现场证据互相矛盾。取证组要求把度量、去重、重放和裁决这四条链一次理顺，并把每次行为的计数留痕。

需要交付模块 `gsb/batch54-go-safety-d-02`，实现文件 `ima_measurement_ledger.go`，包名 `task`，条目类型 `MeasurementEntry`，账本类型 `MeasurementLedger`。公开接口如下，签名必须逐字一致：

```go
func NewMeasurementLedger(policy PolicyMode, capacity int) *MeasurementLedger
func (l *MeasurementLedger) ParseTemplate(line []byte) (MeasurementEntry, error)
func (l *MeasurementLedger) Append(e MeasurementEntry) (bool, error)
func (l *MeasurementLedger) ExtendPCR10(e MeasurementEntry) error
func (l *MeasurementLedger) ReplayPCR10(entries []MeasurementEntry) ([]byte, error)
func (l *MeasurementLedger) Appraise(path string, digest []byte, euid uint32) (Verdict, error)
func (l *MeasurementLedger) Stats() MeasurementStats
func (l *MeasurementLedger) Since(at time.Time) []MeasurementEntry
func (l *MeasurementLedger) PCR10() []byte
func (l *MeasurementLedger) SetBaseline(path string, digest []byte) error
func (l *MeasurementLedger) EntryCount() int
```

行为与边界：

① `NewMeasurementLedger(policy, capacity)` 建立账本；capacity 小于等于 0 时按 4096 条处理；policy 只有 `PolicyAppraise` 与 `PolicyDontAppraise` 两种。

② `ParseTemplate` 解析形如 `<pcr> <template-hash-hex> <path>` 的一行：字段数不是 3、模板哈希不是 64 个十六进制字符时返回 `ErrBadTemplate`；pcr 不在 0–23 返回 `ErrBadPCR`；path 不是绝对路径返回 `ErrBadPath`；十六进制大小写都要接受，按解析出的原始字节保存。

③ `Append` 在互斥区内完成校验、去重、计数和扩展；首次出现的 (path, digest) 返回 true 并把模板哈希扩展进 PCR 10；同一组合重复出现返回 false，只把 `Duplicates` 加一，PCR 10 不得再变。

④ 列表容量达到上限后 `Append` 返回 `ErrListFull`，已有条目和 PCR 10 当前值都不得改变，也不得先扩展再回滚。

⑤ 每条成功入列的条目分配递增 Seq；Time 为零值时用当前时间填充；Total、Extended、Duplicates、Denied 四项计数按实际行为累加。

⑥ `ExtendPCR10` 把条目模板哈希按 H(旧值 || digest) 扩展；digest 不是 32 字节返回 `ErrBadEntry` 且不扩展。

⑦ `ReplayPCR10` 从 32 字节全零出发，按传入切片的顺序逐条重放，不得直接取最后一条，也不得读取列表当前值；返回副本。

⑧ `Appraise` 在 `PolicyAppraise` 下比对基线：与基线一致返回 `VerdictAllow`；不一致返回 `VerdictDeny` 且不写入度量列表；没有基线返回 `ErrNoBaseline`；`PolicyDontAppraise` 下直接放行。

⑨ `SetBaseline` 登记 path 的期望摘要，path 必须绝对、digest 必须 32 字节，后登记的覆盖先前的。

⑩ `Since(at)` 按追加顺序返回 Time 不早于 at 的条目副本，调用方改动返回值不得影响账本。

⑪ 并发：`Append`、`ExtendPCR10`、`Appraise`、`Stats`、`PCR10` 都可能被多个 goroutine 同时调用，去重判定与 PCR 扩展必须在同一互斥区内完成，不能出现同一组合被扩展两次或计数丢失。

⑫ 失败路径：任何校验失败或容量拒绝都必须保持列表、PCR 10 与计数不变，不允许出现半写条目。

验收：`go test ./...` 的 15 条必须全部通过；不得修改或跳过测试、不得按固定输入写死结果；并发与重启恢复自行验证；只允许使用标准库完成本地实现。

## 运行方式

在本目录执行：

```bash
go test ./...
```

模块路径 `gsb/batch54-go-safety-d-02`，包名 `task`，实现文件 `ima_measurement_ledger.go`。
