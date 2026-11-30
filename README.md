# batch54-go-safety-c-02

模块路径：`gsb/batch54-go-safety-c-02`
包名：`task`
源文件：`doh_response_cache.go`

## 题面

<!-- PROMPT:BEGIN -->
周一早高峰，边缘节点的 DoH 缓存对同一条 A 查询出现了两种键：客户端轮换 EDNS padding 长度后缓存全部落空，回源压力翻了三倍；另一个机房里，TC=1 的截断应答被当成正常结果缓存了一小时，解析端持续拿到空答案。现在要把线格式查询的规范化、过期计算与后台刷新做成一个可复用的缓存：键只由语义决定，生存期取应答里最保守的那个值，过期后先给 stale 再单飞刷新，刷新失败不能把旧条目直接删掉。实现放在 gsb/batch54-go-safety-c-02 的 doh_response_cache.go，包名 task，核心类型为 DohEntry。

公开接口如下，签名必须逐字保持：

```
func NewCache(cfg CacheConfig) *Cache
func (c *Cache) CanonicalKey(media string, body []byte) (Key, error)
func (c *Cache) Put(k Key, resp Response, now time.Time) error
func (c *Cache) Get(k Key, now time.Time) (Response, bool)
func (c *Cache) BeginRefresh(k Key, now time.Time) (RefreshToken, bool)
func (c *Cache) CompleteRefresh(tok RefreshToken, resp Response, now time.Time) error
func (c *Cache) Purge(prefix []byte) int
func (c *Cache) Stats() CacheStats
func (e DohEntry) ExpiredAt(now time.Time) bool
```

需要落实的行为与边界：

1. CanonicalKey 只接受 application/dns-message，其他媒体返回 ErrUnsupportedMedia；报文短于 12 字节、QDCOUNT 不为 1、opcode 非 0、question 被截断都返回 ErrMalformedQuery。
2. 规范化键要把 ID 归零、QNAME 转小写、剔除 EDNS padding 选项、保留 DO 位：仅 padding 长度不同的两条查询必须得到同一个键，DO 位翻转必须得到不同的键。
3. 键只由 question 与 EDNS 语义位决定，附加选项的顺序与多余字节不得影响键；同一报文重复规范化必须稳定。
4. Put 拒绝 TC=1 或 question 与键内 question 不一致的应答，返回 ErrNotCacheable；最小 TTL 取 answer、authority、additional 三组记录的最小值，OPT 伪记录的 TTL 字段不参与比较，最小值为 0 时不入缓存。
5. 过期时刻等于存储时刻加最小 TTL；过期后进入 StaleWindow，窗口为零时过期即不可命中；Get 返回应答副本并回填 Stale 标记；DohEntry 的 ExpiredAt 用传入时刻与过期时刻比较，越过即返回真。
6. Get 命中刷新 LRU 顺序，未命中计入 Misses，stale 命中计入 StaleHits；命中次数与淘汰顺序必须可复核。
7. BeginRefresh 只对已存在且已过期的键启动刷新，新鲜条目返回 false；同一键已有刷新在途时再次调用同样返回 false；令牌携带键与纪元，可以区分不同轮刷新。
8. CompleteRefresh 校验令牌确实对应一个在途刷新，未知或已过期的令牌返回 ErrUnknownRefresh；成功时用新应答替换条目、清除 stale 标记并递增 Refreshes。
9. 刷新应答携带 TransportError 时 CompleteRefresh 返回 ErrRefreshFailed，旧条目必须保留到 stale 窗口结束，窗口内的 Get 仍然返回 stale 为真。
10. 同键 Put 是覆盖而不是新增；MaxEntries 超限时按最久未使用淘汰并递增 Evictions；MaxBytes 按同样的顺序淘汰，单条超过上限直接返回 ErrCacheFull。
11. Purge 按规范化键的字节前缀清除并返回删除数量，没有命中的前缀返回 0，不影响其他条目。
12. Stats 返回 Entries、Bytes、Hits、Misses、StaleHits、Evictions、Refreshes 的快照，HitRate 为命中数除以命中数与未命中数之和。

硬约束：同一键同时只能有一个刷新在途，单飞状态与条目替换必须原子完成，不能出现两个刷新同时回源；容量按条目数与字节数双限控制，淘汰顺序与计数在并发 Put 下保持一致；stale 窗口为固定时长，刷新失败只允许在窗口内继续返回旧值。

验收：go test ./... 必须 15 条全部通过；不得修改或跳过测试、不得按固定输入写死；并发刷新与容量淘汰自行验证；只做本地实现，不引入第三方依赖。
<!-- PROMPT:END -->

## 运行方式

```bash
go build ./...
go vet ./...
gofmt -l .
go test ./... -count=1
```

在包根目录执行，Go 1.23，无第三方依赖；测试位于 `tests/test_doh_response_cache_test.go`。
