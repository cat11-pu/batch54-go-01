package task

import "errors"

var (
	errNotImplemented = errors.New("not implemented")

	// ErrInvalidConfig 表示块大小、层号或分块参数不合法。
	ErrInvalidConfig = errors.New("invalid config")
	// ErrUnsupportedAlg 表示摘要算法不受支持。
	ErrUnsupportedAlg = errors.New("unsupported hash algorithm")
	// ErrEmptyTree 表示没有可构建的数据块。
	ErrEmptyTree = errors.New("empty block set")
	// ErrTooDeep 表示构建出的层数超过上限。
	ErrTooDeep = errors.New("hash tree too deep")
	// ErrOutOfRange 表示块或层索引越界。
	ErrOutOfRange = errors.New("block index out of range")
	// ErrBadRange 表示区间参数不合法。
	ErrBadRange = errors.New("invalid block range")
	// ErrDigestMismatch 表示数据块与叶子摘要不一致。
	ErrDigestMismatch = errors.New("digest mismatch")
	// ErrRootMismatch 表示元数据锚定的根与重算结果不一致。
	ErrRootMismatch = errors.New("root digest mismatch")
	// ErrMetaCorrupt 表示元数据结构损坏。
	ErrMetaCorrupt = errors.New("metadata corrupt")
)

// HashAlg 是摘要算法标识。
type HashAlg string

const (
	// HashSHA256 使用 SHA-256。
	HashSHA256 HashAlg = "sha256"
	// HashSHA512 使用 SHA-512。
	HashSHA512 HashAlg = "sha512"
)

// Digest 是一段原始摘要字节。
type Digest []byte

// String 返回摘要的十六进制文本。
func (d Digest) String() string { return "" }

// Blocks 是待校验的数据块集合。
type Blocks [][]byte

// BlockErr 记录一个失败块及其原因。
type BlockErr struct {
	Index uint64
	Err   error
}

// HashTree 是由数据块构建出的分层摘要树。
type HashTree struct {
	alg       HashAlg
	blockSize int
	source    Blocks
	levels    [][]Digest
	root      Digest
}

// Build 按 blockSize 切分数据块并逐层归并出根摘要。
func Build(data Blocks, h HashAlg, blockSize int) (*HashTree, error) {
	return nil, errNotImplemented
}

// LoadMeta 从元数据字节恢复一棵可继续校验的树。
func LoadMeta(raw []byte) (*HashTree, error) {
	return nil, errNotImplemented
}

// Root 返回根摘要。
func (t *HashTree) Root() Digest { return nil }

// VerifyBlock 校验单块内容是否与树中叶摘要一致。
func (t *HashTree) VerifyBlock(idx uint64, block []byte) error { return errNotImplemented }

// VerifyRange 校验左闭右开区间内的全部数据块。
func (t *HashTree) VerifyRange(from, to uint64) ([]BlockErr, error) {
	return nil, errNotImplemented
}

// Depth 返回树的层数，包含叶层。
func (t *HashTree) Depth() int { return 0 }

// BlockCount 返回数据块总数。
func (t *HashTree) BlockCount() uint64 { return 0 }

// Meta 序列化树结构与根锚定信息。
func (t *HashTree) Meta() ([]byte, error) { return nil, errNotImplemented }

// LeafDigest 返回指定数据块的叶子摘要。
func (t *HashTree) LeafDigest(idx uint64) (Digest, error) { return nil, errNotImplemented }

// LevelDigest 返回指定层指定位置的摘要。
func (t *HashTree) LevelDigest(level int, idx uint64) (Digest, error) {
	return nil, errNotImplemented
}
