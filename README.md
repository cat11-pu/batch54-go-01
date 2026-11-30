# 证书透明度日志的包含证明与一致性证明校验

## 题面

证书透明度监控侧的值班同学发现一个矛盾现象：同一张已入日志的证书，用日志自己公布的三叶树根去校验包含证明，本地工具一律报失败，而对四叶、八叶的日志却一切正常；另一头，某日志公布的树头规模从两叶涨到四叶，运维拿着日志给的一致性证明复核，工具把旧树头判成与新版不兼容，导致监控面板整片误报。再往下查，还发现一张越界索引的证明让校验进程直接崩掉，把整批待校验任务拖停；日志公钥登记表也没有上限，长期运行后内存只涨不落。相关逻辑集中在 gsb/batch54-go-safety-c-20 的 ct_inclusion_verifier.go，证明记录类型 AuditPath 与校验器 Verifier 目前不可用，请按下面的契约补齐。

调用方按以下签名使用：NewVerifier(cfg VerifierConfig) *Verifier、LeafHash(entry []byte) []byte、NodeHash(left, right []byte) []byte、Root(leaves [][]byte) []byte、VerifyInclusion(leafIndex, treeSize uint64, leaf []byte, path [][]byte, root []byte) error、VerifyConsistency(oldSize, newSize uint64, oldRoot, newRoot []byte, proof [][]byte) error、CheckPath(a AuditPath, leaf []byte) error、SetLogKey(logID string, key []byte) error、VerifySTH(sth SignedHead, sig []byte) error、CacheHead(logID string, sth SignedHead) error、KnownHead(logID string) (SignedHead, bool)、Stats() VerifierStats。

需要落地的行为：

① 叶哈希为 SHA256 对 0x00 前缀加原始条目的摘要，内部节点为 SHA256 对 0x01 前缀加左右子哈希的摘要，两处前缀不得混用，子节点顺序颠倒必须得到不同结果。

② Root 分半递归：条目数为零返回空串的 SHA256，为一返回该叶哈希，大于一时取小于条目数的最大 2 的幂 k，根等于 NodeHash(左 k 条的根, 右剩余条目的根)。

③ VerifyInclusion 按叶索引、树规模与路径自底向上重建根，与给定根逐字节比较，不一致返回 ErrBadProof。

④ 叶索引越界、路径长度与树高不符、路径里出现空节点时一律返回 ErrBadProof，任何输入都不能让调用方崩溃。  ← BS1
⑤ 条目数不是 2 的幂时，最右侧那个没有配对的孤立子树直接上提到上一层，不得复制自身凑成一对再计算。  ← BS2
⑥ VerifyConsistency 以老树规模作为新树的前缀规模，证明元素是把老根补齐成新根所需的兄弟哈希，按自底向上排列，合并结果必须同时等于新根；任何一步对不上返回 ErrBadProof。

⑦ 老树规模为零时，老根必须等于空树的 SHA256 且证明为空才通过，老根不是空树根返回 ErrBadProof；新旧规模相等时证明必须为空且两棵树根必须相同。  ← BS3

⑧ VerifySTH 用该日志登记的公钥验证签名，签名原文为日志标识、十进制树规模、小写十六进制根哈希、十进制时间戳四段以换行连接；日志未登记返回 ErrUnknownLog，验签失败返回 ErrBadSignature，树规模为零或根哈希长度不是 32 字节返回 ErrBadHead。

⑨ SetLogKey 只接受 32 字节的 ed25519 公钥，长度不符返回 ErrBadKey；登记表达到 MaxLogKeys 后再登记新日志返回 ErrKeyTableFull；同一日志重复登记按新公钥覆盖且不占用新位置。

⑩ CacheHead 与 KnownHead 维护已验证树头缓存，条数超过 MaxHeads 时淘汰最久未被查询的日志树头，KnownHead 命中要刷新其最近使用次序。

⑪ CheckPath 与 VerifyInclusion 对同一份证明必须给出完全一致的结论，空路径只接受只有一片叶子的树。

⑫ Stats 返回登记表与缓存的当前条数及校验通过、拒绝计数，LogKeys 按字典序返回已登记日志标识，DropLogKey 删除并返回删除条数。

硬约束：证明校验是纯函数，多个调用方并发校验同一棵树时不得读写共享可变状态，相同输入必须得到逐字节相同的结果；登记表与树头缓存的条数都是硬上限，不能靠反复覆盖绕开；重复登记、重复删除必须幂等。验收：go test ./... 的 15 条测试必须全部通过，测试不得修改、跳过或按固定输入写死；并发自行验证；只做本地实现。

## 运行方式

```bash
go test ./...
```

## 模块与包

- 模块路径：`gsb/batch54-go-safety-c-20`
- 实现文件：`ct_inclusion_verifier.go`
- 包名：`task`；测试目录 `tests/` 同样声明 `package task`，通过导入路径引用本模块
- 主要类型：`AuditPath`
