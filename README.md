# batch54-go-safety-d-15

一次离线镜像导入里，manifest 声明某层 digest 与拉到的 blob 一致，size 却少写了一个字节，导入工具照样放行；另一次，同一层在清单里出现两次，去重后顺序被打乱，最终镜像的层索引与运行时对不上。离线导入窗口只有几分钟，任何一次重试都可能把损坏层写进本地缓存。现场要求把校验前置到打开任何 blob 之前，先判结构与上限，再逐层核对摘要、大小与未压缩内容摘要，任何一项不通过都拒绝整个 manifest。落点是模块路径 `gsb/batch54-go-safety-d-15`，实现文件 `image_layer_verifier.go`，包名 `task`，主类型 `LayerDigest`。

## 公开接口

- `func NewLayerDigest() *LayerDigest`
- `func (v *LayerDigest) MaxLayers(n int) error`
- `func (v *LayerDigest) Limit() int`
- `func (v *LayerDigest) VerifyManifest(m Manifest, src LayerSource) (Report, error)`
- `func (v *LayerDigest) VerifyChain(m Manifest) error`
- `func (v *LayerDigest) ConfigDigest(m Manifest) (Digest, error)`
- `func (v *LayerDigest) ExpectedDigest(d Descriptor) (Digest, error)`
- `func (v *LayerDigest) ClassifyLayer(mediaType string) (Compression, error)`
- `func (v *LayerDigest) Dedup(layers []Descriptor) ([]Descriptor, int)`

`LayerSource` 接口：

```go
type LayerSource interface {
    Open(d Digest) ([]byte, error)
}
```

## 行为要求

1. 摘要统一格式为 `sha256:` 加 64 位十六进制；`ExpectedDigest` 去首尾空白、转小写后校验，中间含空白按非法处理，非法返回 `ErrInvalidDigest`。
2. 层媒体类型三种：`application/vnd.oci.image.layer.v1.tar` 为无压缩，`+gzip` 为 gzip，`+zstd` 为 zstd；其他返回 `ErrUnknownMediaType`。
3. 默认层数上限 128，`MaxLayers` 接受正整数并返回 nil，0 或负数返回 `ErrInvalidLimit`，`Limit` 返回当前上限。
4. `VerifyChain` 只做结构校验：层数、每层与 config 的摘要格式、同 digest 但 size 冲突的重复项返回 `ErrDuplicateConflict`；同 digest 同 size 的重复项不算冲突，留给去重处理。
5. 层数超限必须在打开任何 blob 之前拦截并返回 `ErrTooManyLayers`，不能边读边报错。
6. `Dedup` 按 digest 去重，保留首次出现位置，返回被移除数量，输出保持原有相对顺序，不得把重复项挪到末尾。
7. `VerifyManifest` 对每层同时校验 digest 与 size；先比对长度再比对摘要，两者都通过才继续，size 不匹配即使 digest 相同也返回 `ErrSizeMismatch`。
8. gzip 层还要校验未压缩内容的 diff_id，不一致返回 `ErrDiffIDMismatch`；解压失败同样按不一致处理，错误不得被吞掉；zstd 层只校验压缩摘要与大小。
9. config blob 按 `ConfigDigest` 打开并校验摘要，不一致返回 `ErrConfigMismatch`。
10. 任一失败返回零值 `Report` 与对应错误，零值即所有计数与字节数都是 0；成功时 `Report` 记录校验层数、去重数、打开次数与声明字节总和。
11. 打开次数包含 config 与去重后的每个层各一次；`VerifyManifest` 不得修改传入的 manifest 与 layer 切片。
12. `MaxLayers`、`VerifyChain`、`VerifyManifest` 可并发调用，同一 manifest 重复校验结果一致。

## 硬约束

- 资源上限与性能预算：层数上限与结构校验先于任何 blob 打开；校验只按层数线性推进，不重复读取同一 blob，也不把整层内容复制多份。
- 幂等与顺序：去重保留首次位置，重复校验同一 manifest 得到相同 `Report` 与错误，不修改输入。
- 并发与原子性：上限读取与替换由读写锁保护，校验过程不共享可变中间状态。

## 验收

`go test ./...` 全部通过（共十五项）。不得修改或跳过测试，不得针对固定输入写死返回值，并发与上限行为自行验证，只做本地实现，不引入第三方依赖。

## 运行方式

本包为 Go 1.23 模块，模块路径 `gsb/batch54-go-safety-d-15`，包名 `task`，实现文件 `image_layer_verifier.go`。在包目录执行：

```bash
go test ./...
```
