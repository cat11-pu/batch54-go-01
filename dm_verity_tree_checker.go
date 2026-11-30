package task

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
)

var (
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

const (
	maxTreeDepth  = 8
	metaMagic     = "DMVTREE1"
	metaVersion   = 1
	metaAlgSHA256 = byte(1)
	metaAlgSHA512 = byte(2)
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
func (d Digest) String() string { return hex.EncodeToString(d) }

// Blocks 是待校验的数据块集合。
type Blocks [][]byte

// BlockErr 记录一个失败块及其原因。
type BlockErr struct {
	Index uint64
	Err   error
}

// HashTree 是由数据块构建出的分层摘要树。
type HashTree struct {
	alg          HashAlg
	blockSize    int
	source       Blocks
	levels       [][]Digest
	root         Digest
	rootMismatch bool
}

// Build 按 blockSize 切分数据块并逐层归并出根摘要。
func Build(data Blocks, h HashAlg, blockSize int) (*HashTree, error) {
	digestLen, err := digestLength(h)
	if err != nil {
		return nil, err
	}
	if blockSize < digestLen || blockSize%digestLen != 0 {
		return nil, ErrInvalidConfig
	}
	if len(data) == 0 {
		return nil, ErrEmptyTree
	}

	leaves := make([]Digest, len(data))
	for i, block := range data {
		leaves[i] = digestBlock(h, blockSize, block)
	}

	levels := [][]Digest{leaves}
	fanout := blockSize / digestLen
	for len(levels[len(levels)-1]) > 1 {
		if len(levels) >= maxTreeDepth {
			return nil, ErrTooDeep
		}
		levels = append(levels, mergeLevel(levels[len(levels)-1], h, blockSize, fanout))
	}

	root := cloneDigest(levels[len(levels)-1][0])
	return &HashTree{
		alg:       h,
		blockSize: blockSize,
		source:    data,
		levels:    levels,
		root:      root,
	}, nil
}

// LoadMeta 从元数据字节恢复一棵可继续校验的树。
func LoadMeta(raw []byte) (*HashTree, error) {
	minSize := len(metaMagic) + 4 + 1 + 8 + 8 + 4
	if len(raw) < minSize {
		return nil, ErrMetaCorrupt
	}

	// Keep restored digests and source data independent from the caller's buffer.
	raw = append([]byte(nil), raw...)
	reader := metaReader{data: raw}

	magic, ok := reader.take(uint64(len(metaMagic)))
	if !ok || string(magic) != metaMagic {
		return nil, ErrMetaCorrupt
	}
	version, ok := reader.uint32()
	if !ok || version != metaVersion {
		return nil, ErrMetaCorrupt
	}
	algCode, ok := reader.readByte()
	if !ok {
		return nil, ErrMetaCorrupt
	}
	var alg HashAlg
	switch algCode {
	case metaAlgSHA256:
		alg = HashSHA256
	case metaAlgSHA512:
		alg = HashSHA512
	default:
		return nil, ErrMetaCorrupt
	}
	digestLen, err := digestLength(alg)
	if err != nil {
		return nil, ErrMetaCorrupt
	}

	blockSizeU64, ok := reader.uint64()
	if !ok || blockSizeU64 > uint64(maxInt()) {
		return nil, ErrMetaCorrupt
	}
	blockSize := int(blockSizeU64)
	if blockSize < digestLen || blockSize%digestLen != 0 {
		return nil, ErrMetaCorrupt
	}
	fanout := blockSize / digestLen

	blockCount, ok := reader.uint64()
	if !ok || blockCount == 0 || blockCount > uint64(maxInt()) {
		return nil, ErrMetaCorrupt
	}
	depthU32, ok := reader.uint32()
	if !ok || depthU32 == 0 || depthU32 > maxTreeDepth {
		return nil, ErrMetaCorrupt
	}
	depth := int(depthU32)

	levels := make([][]Digest, depth)
	expectedCount := blockCount
	for level := 0; level < depth; level++ {
		count, ok := reader.uint64()
		if !ok || count != expectedCount || count == 0 || count > uint64(maxInt()) {
			return nil, ErrMetaCorrupt
		}
		if count > uint64(len(raw))/uint64(digestLen) {
			return nil, ErrMetaCorrupt
		}

		digests := make([]Digest, int(count))
		for i := range digests {
			encoded, ok := reader.take(uint64(digestLen))
			if !ok {
				return nil, ErrMetaCorrupt
			}
			digests[i] = cloneDigest(encoded)
		}
		levels[level] = digests
		expectedCount = ceilDiv(expectedCount, uint64(fanout))
	}
	if expectedCount != 1 || len(levels[depth-1]) != 1 {
		return nil, ErrMetaCorrupt
	}

	sourceCount, ok := reader.uint64()
	if !ok || sourceCount != blockCount || sourceCount > uint64(maxInt()) {
		return nil, ErrMetaCorrupt
	}
	source := make(Blocks, int(sourceCount))
	for i := range source {
		blockLen, ok := reader.uint64()
		if !ok {
			return nil, ErrMetaCorrupt
		}
		encoded, ok := reader.take(blockLen)
		if !ok {
			return nil, ErrMetaCorrupt
		}
		source[i] = append([]byte(nil), encoded...)
	}

	bodyEnd := reader.offset
	checksum, ok := reader.take(sha256.Size)
	if !ok {
		return nil, ErrMetaCorrupt
	}
	expectedChecksum := sha256.Sum256(raw[:bodyEnd])
	if !bytes.Equal(checksum, expectedChecksum[:]) {
		return nil, ErrMetaCorrupt
	}

	root, ok := reader.take(uint64(digestLen))
	if !ok || reader.offset != len(raw) {
		return nil, ErrMetaCorrupt
	}
	root = cloneDigest(root)

	computedRoot := computeRoot(levels, alg, blockSize, fanout)
	return &HashTree{
		alg:          alg,
		blockSize:    blockSize,
		source:       source,
		levels:       levels,
		root:         root,
		rootMismatch: !bytes.Equal(root, computedRoot),
	}, nil
}

// Root 返回根摘要。
func (t *HashTree) Root() Digest {
	if t == nil {
		return nil
	}
	return cloneDigest(t.root)
}

// VerifyBlock 校验单块内容是否与树中叶摘要一致。
func (t *HashTree) VerifyBlock(idx uint64, block []byte) error {
	if t == nil {
		return ErrInvalidConfig
	}
	if len(t.levels) == 0 || idx >= uint64(len(t.levels[0])) {
		return ErrOutOfRange
	}
	if t.rootMismatch {
		return ErrRootMismatch
	}
	if !bytes.Equal(digestBlock(t.alg, t.blockSize, block), t.levels[0][idx]) {
		return ErrDigestMismatch
	}
	return nil
}

// VerifyRange 校验左闭右开区间内的全部数据块。
func (t *HashTree) VerifyRange(from, to uint64) ([]BlockErr, error) {
	if t == nil || len(t.levels) == 0 {
		return nil, ErrInvalidConfig
	}
	blockCount := uint64(len(t.levels[0]))
	if from >= to || to > blockCount {
		return nil, ErrBadRange
	}
	if t.rootMismatch {
		return nil, ErrRootMismatch
	}

	failures := make([]BlockErr, 0)
	for idx := from; idx < to; idx++ {
		var block []byte
		if idx < uint64(len(t.source)) {
			block = t.source[idx]
		}
		if !bytes.Equal(digestBlock(t.alg, t.blockSize, block), t.levels[0][idx]) {
			failures = append(failures, BlockErr{Index: idx, Err: ErrDigestMismatch})
		}
	}
	return failures, nil
}

// Depth 返回树的层数，包含叶层。
func (t *HashTree) Depth() int {
	if t == nil {
		return 0
	}
	return len(t.levels)
}

// BlockCount 返回数据块总数。
func (t *HashTree) BlockCount() uint64 {
	if t == nil || len(t.levels) == 0 {
		return 0
	}
	return uint64(len(t.levels[0]))
}

// Meta 序列化树结构与根锚定信息。
func (t *HashTree) Meta() ([]byte, error) {
	if t == nil || len(t.levels) == 0 {
		return nil, ErrInvalidConfig
	}
	digestLen, err := digestLength(t.alg)
	if err != nil {
		return nil, err
	}
	if t.blockSize < digestLen || t.blockSize%digestLen != 0 ||
		len(t.levels) > maxTreeDepth || len(t.levels[t.Depth()-1]) != 1 ||
		len(t.source) != int(t.BlockCount()) {
		return nil, ErrInvalidConfig
	}

	algCode, ok := metaAlgorithmCode(t.alg)
	if !ok {
		return nil, ErrUnsupportedAlg
	}

	out := make([]byte, 0, len(metaMagic)+64+len(t.root))
	out = append(out, metaMagic...)
	out = binary.BigEndian.AppendUint32(out, metaVersion)
	out = append(out, algCode)
	out = binary.BigEndian.AppendUint64(out, uint64(t.blockSize))
	out = binary.BigEndian.AppendUint64(out, t.BlockCount())
	out = binary.BigEndian.AppendUint32(out, uint32(len(t.levels)))

	for _, level := range t.levels {
		out = binary.BigEndian.AppendUint64(out, uint64(len(level)))
		for _, digest := range level {
			if len(digest) != digestLen {
				return nil, ErrInvalidConfig
			}
			out = append(out, digest...)
		}
	}

	out = binary.BigEndian.AppendUint64(out, uint64(len(t.source)))
	for _, block := range t.source {
		out = binary.BigEndian.AppendUint64(out, uint64(len(block)))
		out = append(out, block...)
	}

	checksum := sha256.Sum256(out)
	out = append(out, checksum[:]...)
	if len(t.root) != digestLen {
		return nil, ErrInvalidConfig
	}
	out = append(out, t.root...)
	return out, nil
}

// LeafDigest 返回指定数据块的叶子摘要。
func (t *HashTree) LeafDigest(idx uint64) (Digest, error) {
	if t == nil || len(t.levels) == 0 {
		return nil, ErrInvalidConfig
	}
	if idx >= uint64(len(t.levels[0])) {
		return nil, ErrOutOfRange
	}
	return cloneDigest(t.levels[0][idx]), nil
}

// LevelDigest 返回指定层指定位置的摘要。
func (t *HashTree) LevelDigest(level int, idx uint64) (Digest, error) {
	if t == nil || level < 0 {
		return nil, ErrInvalidConfig
	}
	if level >= len(t.levels) || idx >= uint64(len(t.levels[level])) {
		return nil, ErrOutOfRange
	}
	return cloneDigest(t.levels[level][idx]), nil
}

func digestLength(h HashAlg) (int, error) {
	switch h {
	case HashSHA256:
		return sha256.Size, nil
	case HashSHA512:
		return sha512.Size, nil
	default:
		return 0, ErrUnsupportedAlg
	}
}

func newDigestHash(h HashAlg) hash.Hash {
	switch h {
	case HashSHA256:
		return sha256.New()
	case HashSHA512:
		return sha512.New()
	default:
		panic("task: unsupported hash algorithm")
	}
}

func digestBlock(h HashAlg, blockSize int, block []byte) Digest {
	padded := make([]byte, blockSize)
	copy(padded, block)
	sum := newDigestHash(h)
	_, _ = sum.Write(padded)
	return sum.Sum(nil)
}

func mergeLevel(children []Digest, h HashAlg, blockSize, fanout int) []Digest {
	nextCount := (len(children) + fanout - 1) / fanout
	next := make([]Digest, nextCount)
	for group := 0; group < nextCount; group++ {
		buf := make([]byte, blockSize)
		start := group * fanout
		for i := 0; i < fanout; i++ {
			child := start + i
			if child >= len(children) {
				break
			}
			copy(buf[i*len(children[child]):], children[child])
		}
		sum := newDigestHash(h)
		_, _ = sum.Write(buf)
		next[group] = sum.Sum(nil)
	}
	return next
}

func computeRoot(levels [][]Digest, h HashAlg, blockSize, fanout int) Digest {
	if len(levels) == 0 || len(levels[len(levels)-1]) != 1 {
		return nil
	}
	current := levels[0]
	if fanout <= 1 && len(current) > 1 {
		return nil
	}
	for len(current) > 1 {
		current = mergeLevel(current, h, blockSize, fanout)
	}
	if len(current) != 1 {
		return nil
	}
	return cloneDigest(current[0])
}

func cloneDigest(d Digest) Digest {
	if d == nil {
		return nil
	}
	return append(Digest(nil), d...)
}

func ceilDiv(value, divisor uint64) uint64 {
	return (value + divisor - 1) / divisor
}

func metaAlgorithmCode(h HashAlg) (byte, bool) {
	switch h {
	case HashSHA256:
		return metaAlgSHA256, true
	case HashSHA512:
		return metaAlgSHA512, true
	default:
		return 0, false
	}
}

func maxInt() int {
	return int(^uint(0) >> 1)
}

type metaReader struct {
	data   []byte
	offset int
}

func (r *metaReader) take(size uint64) ([]byte, bool) {
	if size > uint64(len(r.data)-r.offset) {
		return nil, false
	}
	start := r.offset
	r.offset += int(size)
	return r.data[start:r.offset], true
}

func (r *metaReader) readByte() (byte, bool) {
	if r.offset >= len(r.data) {
		return 0, false
	}
	value := r.data[r.offset]
	r.offset++
	return value, true
}

func (r *metaReader) uint32() (uint32, bool) {
	encoded, ok := r.take(4)
	if !ok {
		return 0, false
	}
	return binary.BigEndian.Uint32(encoded), true
}

func (r *metaReader) uint64() (uint64, bool) {
	encoded, ok := r.take(8)
	if !ok {
		return 0, false
	}
	return binary.BigEndian.Uint64(encoded), true
}
