# batch54-go-safety-d-14

主机加固巡检上线后，同一份基线在重启之后突然多出十几条漂移，人工核对发现大多是 `1` 与 `on`、`0 1` 与 `1 0` 这类写法差异；更严重的是，一个声明为 critical 的键在运行时被删除，巡检报告里却完全没有出现。巡检脚本每半小时跑一次，漂移清单直接决定主机评级；巡检结果会作为主机能否接入生产网络的策略依据，静默放行属于审计缺口，必须明确拒绝。现场需要一套类型感知的规范化比对与分级机制，并且要覆盖多网络命名空间。落点是模块路径 `gsb/batch54-go-safety-d-14`，实现文件 `sysctl_baseline_auditor.go`，包名 `task`，类型 `TunableEntry` 表示一条基线项，`Baseline` 承载期望值表与审计状态。

## 公开接口

- `func LoadBaseline(r io.Reader) (*Baseline, error)`
- `func ReadRuntime(fs ProcFS, key string) (string, error)`
- `func Normalize(key, raw string) (string, error)`
- `func (b *Baseline) Lookup(key string) (TunableEntry, bool)`
- `func (b *Baseline) Diff(fs ProcFS) ([]Drift, error)`
- `func (b *Baseline) SetSeverity(key string, s Severity) error`
- `func (b *Baseline) Report(w io.Writer) error`
- `func (b *Baseline) Missing() []string`

`ProcFS` 接口：

```go
type ProcFS interface {
    ReadValue(ns, key string) (string, error)
    Namespaces() ([]string, error)
}
```

## 行为要求

1. 基线每行格式为 `key = value [severity]`，`#` 开头与空行跳过；级别省略时按 info 处理，可写 `info`、`warn`、`critical`。
2. 缺少等号、键为空、值为空、键重复时返回 `ErrInvalidBaseline`。
3. `Normalize` 对整数值去掉前导零并保留符号；布尔值把 `yes`、`on`、`1`、`Y` 归一为 `1`，把 `no`、`off`、`0`、`N` 归一为 `0`；含空白且不是布尔的值按空白切分、排序后以单空格连接；其余值去首尾空白。
4. `ReadRuntime` 以主命名空间（ns 为空串）读取取值，读不到时返回 `ErrKeyNotFound`。
5. `Diff` 按基线声明顺序输出漂移；归一后相等的键不输出；顺序不能随运行时读取顺序或字母序变化。
6. 漂移级别取基线声明，`SetSeverity` 可覆盖；未声明级别的键按 info；`SetSeverity` 对未知键返回 `ErrUnknownKey`。
7. 漂移的 Kind 为 missing 或 mismatch，字段包含键、期望值、实际值、级别与类型；missing 的实际值记为空字符串。
8. 基线声明而运行时缺失的键必须产出 missing 漂移并按声明级别分级，不得静默跳过。
9. `net.` 开头的键除主命名空间外还要遍历 `Namespaces()` 返回的每个空间比对；主空间缺失一律按 critical；次级空间与期望不一致时 Namespace 字段记录空间标签。
10. 非 `net.` 键只在主命名空间比对，不因子空间取值不同产生漂移。
11. `Report` 每条漂移一行：`key=<键> expected=<期望> actual=<实际> severity=<级别> kind=<类型>`，级别按 info、warn、critical 渲染，类型按 missing、mismatch 渲染；次级空间行首加 `ns=<标签> `，无漂移时输出为空。
12. `Diff`、`SetSeverity`、`Missing`、`Report` 可并发调用，重复执行同一输入结果一致，不累积旧漂移。

## 硬约束

- 幂等与顺序：同一份基线与同一组运行时值重复比对，输出顺序与内容完全一致；失败不留下半份结果。
- 并发与原子性：比对结果与缺失列表在锁内整体替换，读取方拿到的是某一次完整结果，不能看到上一次与这一次混合的清单。
- 快照恢复：`Missing` 返回最近一次比对得到的缺失键列表，空结果返回空切片。

## 验收

`go test ./...` 全部通过（共十五项）。不得修改或跳过测试，不得针对固定输入写死返回值，并发与缺失键分级行为自行验证，只做本地实现，不引入第三方依赖。

## 运行方式

本包为 Go 1.23 模块，模块路径 `gsb/batch54-go-safety-d-14`，包名 `task`，实现文件 `sysctl_baseline_auditor.go`。在包目录执行：

```bash
go test ./...
```
