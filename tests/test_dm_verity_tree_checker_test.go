package task

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-21"
)

// refLeaf 独立计算一个数据块的叶子摘要。
func refLeaf(block []byte, blockSize int) []byte {
	padded := make([]byte, blockSize)
	copy(padded, block)
	sum := sha256.Sum256(padded)
	return sum[:]
}

// refRoot 独立按扇出分组的规则计算根摘要。
func refRoot(blocks [][]byte, blockSize int) []byte {
	fanout := blockSize / sha256.Size
	level := make([][]byte, len(blocks))
	for i := range blocks {
		level[i] = refLeaf(blocks[i], blockSize)
	}
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+fanout-1)/fanout)
		for start := 0; start < len(level); start += fanout {
			buf := make([]byte, 0, fanout*sha256.Size)
			for j := 0; j < fanout; j++ {
				if start+j < len(level) {
					buf = append(buf, level[start+j]...)
				} else {
					buf = append(buf, make([]byte, sha256.Size)...)
				}
			}
			sum := sha256.Sum256(buf)
			next = append(next, sum[:])
		}
		level = next
	}
	return level[0]
}

// sampleBlocks 生成确定性的测试数据块。
func sampleBlocks(n, blockSize int) [][]byte {
	blocks := make([][]byte, n)
	for i := range blocks {
		b := make([]byte, blockSize)
		for j := range b {
			b[j] = byte(i*37 + j*11)
		}
		blocks[i] = b
	}
	return blocks
}

// buildOK 构建一棵树并断言成功。
func buildOK(t *testing.T, blocks [][]byte, blockSize int) *impl.HashTree {
	t.Helper()
	tree, err := impl.Build(impl.Blocks(blocks), impl.HashSHA256, blockSize)
	if err != nil {
		t.Fatalf("build with blockSize=%d: %v", blockSize, err)
	}
	if tree == nil {
		t.Fatal("build returned nil tree")
	}
	return tree
}

func TestBuildRejectsNonPositiveBlockSize(t *testing.T) {
	blocks := impl.Blocks{make([]byte, 64)}
	if _, err := impl.Build(blocks, impl.HashSHA256, 0); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("blockSize 0: want ErrInvalidConfig, got %v", err)
	}
	if _, err := impl.Build(blocks, impl.HashSHA256, -64); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("blockSize -64: want ErrInvalidConfig, got %v", err)
	}
	if _, err := impl.Build(blocks, impl.HashSHA256, 48); !errors.Is(err, impl.ErrInvalidConfig) {
		t.Fatalf("blockSize not multiple of digest length: want ErrInvalidConfig, got %v", err)
	}
}

func TestBuildRejectsUnsupportedAlg(t *testing.T) {
	blocks := impl.Blocks{make([]byte, 64)}
	if _, err := impl.Build(blocks, impl.HashAlg("md5"), 64); !errors.Is(err, impl.ErrUnsupportedAlg) {
		t.Fatalf("want ErrUnsupportedAlg, got %v", err)
	}
}

func TestBuildRejectsEmptyData(t *testing.T) {
	if _, err := impl.Build(impl.Blocks{}, impl.HashSHA256, 64); !errors.Is(err, impl.ErrEmptyTree) {
		t.Fatalf("empty data: want ErrEmptyTree, got %v", err)
	}
	if _, err := impl.Build(nil, impl.HashSHA256, 64); !errors.Is(err, impl.ErrEmptyTree) {
		t.Fatalf("nil data: want ErrEmptyTree, got %v", err)
	}
}

func TestBuildRejectsTooDeepTree(t *testing.T) {
	blocks := impl.Blocks(sampleBlocks(256, 64))
	if _, err := impl.Build(blocks, impl.HashSHA256, 64); !errors.Is(err, impl.ErrTooDeep) {
		t.Fatalf("256 leaves at fanout 2: want ErrTooDeep, got %v", err)
	}
}

func TestBlockCountExactMultiple(t *testing.T) {
	tree := buildOK(t, sampleBlocks(4, 1024), 1024)
	if got := tree.BlockCount(); got != 4 {
		t.Fatalf("BlockCount = %d, want 4", got)
	}
}

func TestDepthSingleLeaf(t *testing.T) {
	blocks := sampleBlocks(1, 1024)
	tree := buildOK(t, blocks, 1024)
	if got := tree.Depth(); got != 1 {
		t.Fatalf("Depth = %d, want 1", got)
	}
	if !bytes.Equal(tree.Root(), refLeaf(blocks[0], 1024)) {
		t.Fatalf("single leaf root = %x, want leaf digest %x", tree.Root(), refLeaf(blocks[0], 1024))
	}
}

func TestDepthTwoLevels(t *testing.T) {
	tree := buildOK(t, sampleBlocks(4, 1024), 1024)
	if got := tree.Depth(); got != 2 {
		t.Fatalf("Depth = %d, want 2", got)
	}
}

func TestRootMatchesReference(t *testing.T) {
	blocks := sampleBlocks(4, 1024)
	tree := buildOK(t, blocks, 1024)
	root := tree.Root()
	if len(root) != sha256.Size {
		t.Fatalf("root length = %d, want %d", len(root), sha256.Size)
	}
	if !bytes.Equal(root, refRoot(blocks, 1024)) {
		t.Fatalf("root = %x, want %x", root, refRoot(blocks, 1024))
	}
}

func TestRootStableAcrossBuilds(t *testing.T) {
	blocks := sampleBlocks(4, 1024)
	first := buildOK(t, blocks, 1024)
	second := buildOK(t, blocks, 1024)
	if !bytes.Equal(first.Root(), second.Root()) {
		t.Fatalf("root not stable: %x vs %x", first.Root(), second.Root())
	}
}

func TestVerifyBlockAcceptsValidBlock(t *testing.T) {
	blocks := sampleBlocks(4, 1024)
	tree := buildOK(t, blocks, 1024)
	if err := tree.VerifyBlock(0, blocks[0]); err != nil {
		t.Fatalf("VerifyBlock(0): %v", err)
	}
	if err := tree.VerifyBlock(3, blocks[3]); err != nil {
		t.Fatalf("VerifyBlock(3): %v", err)
	}
}

func TestVerifyBlockRejectsTamperedBlock(t *testing.T) {
	blocks := sampleBlocks(4, 1024)
	tree := buildOK(t, blocks, 1024)
	tampered := append([]byte(nil), blocks[1]...)
	tampered[7] ^= 0xff
	if err := tree.VerifyBlock(1, tampered); !errors.Is(err, impl.ErrDigestMismatch) {
		t.Fatalf("want ErrDigestMismatch, got %v", err)
	}
}

func TestVerifyBlockOutOfRange(t *testing.T) {
	tree := buildOK(t, sampleBlocks(4, 1024), 1024)
	if err := tree.VerifyBlock(4, make([]byte, 1024)); !errors.Is(err, impl.ErrOutOfRange) {
		t.Fatalf("idx == count: want ErrOutOfRange, got %v", err)
	}
	if err := tree.VerifyBlock(99, make([]byte, 1024)); !errors.Is(err, impl.ErrOutOfRange) {
		t.Fatalf("idx far past count: want ErrOutOfRange, got %v", err)
	}
}

func TestVerifyRangeNoFailures(t *testing.T) {
	tree := buildOK(t, sampleBlocks(4, 1024), 1024)
	errs, err := tree.VerifyRange(0, 4)
	if err != nil {
		t.Fatalf("VerifyRange(0,4): %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("VerifyRange returned %d failures, want 0", len(errs))
	}
}

func TestVerifyRangeSingleTampered(t *testing.T) {
	blocks := sampleBlocks(4, 1024)
	tree := buildOK(t, blocks, 1024)
	blocks[2][0] ^= 0xff
	errs, err := tree.VerifyRange(0, 4)
	if err != nil {
		t.Fatalf("VerifyRange(0,4): %v", err)
	}
	if len(errs) != 1 {
		t.Fatalf("VerifyRange returned %d failures, want 1", len(errs))
	}
	if errs[0].Index != 2 {
		t.Fatalf("failed index = %d, want 2", errs[0].Index)
	}
	if !errors.Is(errs[0].Err, impl.ErrDigestMismatch) {
		t.Fatalf("failure err = %v, want ErrDigestMismatch", errs[0].Err)
	}
}

func TestMetaRoundTrip(t *testing.T) {
	blocks := sampleBlocks(4, 1024)
	tree := buildOK(t, blocks, 1024)
	raw, err := tree.Meta()
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	loaded, err := impl.LoadMeta(raw)
	if err != nil {
		t.Fatalf("LoadMeta: %v", err)
	}
	if !bytes.Equal(loaded.Root(), tree.Root()) {
		t.Fatalf("restored root = %x, want %x", loaded.Root(), tree.Root())
	}
	if got := loaded.BlockCount(); got != 4 {
		t.Fatalf("restored BlockCount = %d, want 4", got)
	}
	if got := loaded.Depth(); got != 2 {
		t.Fatalf("restored Depth = %d, want 2", got)
	}
	if err := loaded.VerifyBlock(0, blocks[0]); err != nil {
		t.Fatalf("restored VerifyBlock(0): %v", err)
	}
}
