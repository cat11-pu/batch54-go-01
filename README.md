上周三凌晨，镜像发布流水线在最后一步做只读校验时出现互相矛盾的结论：同一份镜像在构建机上根哈希稳定，到了审计节点每次算出的根都不一致；安全组复检又发现，区间巡检一碰到第一个被篡改的块就整批中止，后面被改过的块完全没有进审计日志；更严重的是有一次从元数据恢复节点之后，明明数据块被动过，校验仍然放行。故障单落在 `gsb/batch54-go-safety-d-21` 的 `dm_verity_tree_checker.go`，包名 `task`，主类型 `HashTree`。需要在不改动现有调用方的前提下，把分块摘要、逐层归并、根锚定和区间校验一起补齐。

公开接口按下面签名落地，名字与参数不得改动：

```
func Build(data Blocks, h HashAlg, blockSize int) (*HashTree, error)
func LoadMeta(raw []byte) (*HashTree, error)
func (t *HashTree) Root() Digest
func (t *HashTree) VerifyBlock(idx uint64, block []byte) error
func (t *HashTree) VerifyRange(from, to uint64) ([]BlockErr, error)
func (t *HashTree) Depth() int
func (t *HashTree) BlockCount() uint64
func (t *HashTree) Meta() ([]byte, error)
func (t *HashTree) LeafDigest(idx uint64) (Digest, error)
func (t *HashTree) LevelDigest(level int, idx uint64) (Digest, error)
```

行为要求如下：

1) 构建参数校验：blockSize 必须不小于摘要长度且能被摘要长度整除，否则返回 ErrInvalidConfig；h 只接受 HashSHA256 与 HashSHA512，其余返回 ErrUnsupportedAlg；数据块为空返回 ErrEmptyTree。
2) 叶层按 blockSize 切块，块数按向上取整计算；末块不足 blockSize 时要在右侧补零到完整 blockSize 再参与摘要，补零不得省略。
3) 内部层扇出等于 blockSize 除以摘要长度；子摘要按顺序分组，末组不足扇出时用全零摘要补齐再整体做摘要，逐层归并到单根；深度包含叶层，超过 8 层返回 ErrTooDeep。
4) BlockCount 返回数据块总数，Depth 返回层数，Root 返回根摘要；单块数据时根就是该块的叶子摘要，深度为一。
5) VerifyBlock 在 idx 大于等于块总数时返回 ErrOutOfRange；否则把入参块补零到 blockSize 后与叶摘要比对，不一致返回 ErrDigestMismatch。
6) Build 保留对入参切片的引用而不复制内容，构建之后对原始块的原地改写必须能被区间校验发现。
7) VerifyRange 按左闭右开处理区间，from 不小于 to 或 to 超过块总数时返回 ErrBadRange；区间内必须收集全部失败块，并按 idx 升序返回，不能首错即返。
8) VerifyRange 在区间内没有失败块时返回空切片和 nil 错误，调用方据此区分全部通过与参数错误。
9) Meta 输出可重复、可跨进程传递；LoadMeta 恢复后 Root、BlockCount、Depth 与原树一致，VerifyBlock 与 VerifyRange 可以继续使用。
10) 元数据结构性损坏，例如截断、字段缺失、校验字段对不上，LoadMeta 立即返回 ErrMetaCorrupt；元数据记录的根与按其摘要重算出的根不一致时，恢复后的校验必须以 ErrRootMismatch 拒绝，不能放行。
11) LeafDigest 与 LevelDigest 对越界索引返回 ErrOutOfRange，对负数层号返回 ErrInvalidConfig。
12) 并发与恢复约束：同一棵树允许被多个协程并发只读校验，结果必须与串行一致；恢复出来的树同样满足这条，只读路径不得改写任何共享状态。

验收口径：`go build ./...`、`go vet ./...` 无告警，`go test ./...` 的 15 条测试全部通过；不得修改或跳过测试，不得按固定输入写死结果；并发与恢复场景需要自行验证；实现只用标准库，只做本地代码。