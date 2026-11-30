package task

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-c-20"
)

func verifierCfg() impl.VerifierConfig {
	return impl.VerifierConfig{MaxLogKeys: 8, MaxHeads: 8}
}

func leafOf(s string) []byte {
	h := sha256.New()
	h.Write([]byte{0x00})
	h.Write([]byte(s))
	return h.Sum(nil)
}

func nodeOf(left, right []byte) []byte {
	h := sha256.New()
	h.Write([]byte{0x01})
	h.Write(left)
	h.Write(right)
	return h.Sum(nil)
}

func sthMessage(h impl.SignedHead) []byte {
	return []byte(h.LogID + "\n" +
		strconv.FormatUint(h.TreeSize, 10) + "\n" +
		hex.EncodeToString(h.RootHash) + "\n" +
		strconv.FormatInt(h.Timestamp, 10))
}

func TestLeafHashUsesLeafPrefix(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	for _, entry := range []string{"", "entry-a", "entry-bb"} {
		got := v.LeafHash([]byte(entry))
		want := leafOf(entry)
		if !bytes.Equal(got, want) {
			t.Fatalf("LeafHash(%q) = %x, want %x", entry, got, want)
		}
	}
}

func TestNodeHashUsesNodePrefix(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	left := leafOf("a")
	right := leafOf("b")
	got := v.NodeHash(left, right)
	want := nodeOf(left, right)
	if !bytes.Equal(got, want) {
		t.Fatalf("NodeHash = %x, want %x", got, want)
	}
	if swapped := v.NodeHash(right, left); bytes.Equal(swapped, got) {
		t.Fatalf("NodeHash ignores the child order")
	}
}

func TestRootComposesLeaves(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	if got, want := v.Root([][]byte{[]byte("x")}), leafOf("x"); !bytes.Equal(got, want) {
		t.Fatalf("single leaf root = %x, want %x", got, want)
	}
	if got, want := v.Root([][]byte{[]byte("a"), []byte("b")}), nodeOf(leafOf("a"), leafOf("b")); !bytes.Equal(got, want) {
		t.Fatalf("two leaf root = %x, want %x", got, want)
	}
	four := [][]byte{[]byte("a"), []byte("b"), []byte("c"), []byte("d")}
	want := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	if got := v.Root(four); !bytes.Equal(got, want) {
		t.Fatalf("four leaf root = %x, want %x", got, want)
	}
}

func TestVerifyInclusionFirstLeaf(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	root := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	path := [][]byte{leafOf("b"), nodeOf(leafOf("c"), leafOf("d"))}
	if err := v.VerifyInclusion(0, 4, []byte("a"), path, root); err != nil {
		t.Fatalf("verify leaf 0 of 4: %v", err)
	}
}

func TestVerifyInclusionLastLeaf(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	root := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	path := [][]byte{leafOf("c"), nodeOf(leafOf("a"), leafOf("b"))}
	if err := v.VerifyInclusion(3, 4, []byte("d"), path, root); err != nil {
		t.Fatalf("verify leaf 3 of 4: %v", err)
	}
}

func TestVerifyInclusionRejectsWrongRoot(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	root := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	path := [][]byte{leafOf("c"), nodeOf(leafOf("a"), leafOf("b"))}
	tampered := append([]byte(nil), root...)
	tampered[0] ^= 0xff
	if err := v.VerifyInclusion(3, 4, []byte("d"), path, tampered); !errors.Is(err, impl.ErrBadProof) {
		t.Fatalf("tampered root: want ErrBadProof, got %v", err)
	}
}

func TestVerifyInclusionRejectsWrongPath(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	root := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	path := [][]byte{nodeOf(leafOf("a"), leafOf("b")), leafOf("c")}
	if err := v.VerifyInclusion(3, 4, []byte("d"), path, root); !errors.Is(err, impl.ErrBadProof) {
		t.Fatalf("swapped path: want ErrBadProof, got %v", err)
	}
}

func TestVerifyConsistencyGrowth(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	oldRoot := nodeOf(leafOf("a"), leafOf("b"))
	newRoot := nodeOf(oldRoot, nodeOf(leafOf("c"), leafOf("d")))
	proof := [][]byte{nodeOf(leafOf("c"), leafOf("d"))}
	if err := v.VerifyConsistency(2, 4, oldRoot, newRoot, proof); err != nil {
		t.Fatalf("consistency 2 -> 4: %v", err)
	}
}

func TestVerifyConsistencyRejectsWrongNewRoot(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	oldRoot := nodeOf(leafOf("a"), leafOf("b"))
	newRoot := nodeOf(oldRoot, nodeOf(leafOf("c"), leafOf("d")))
	proof := [][]byte{nodeOf(leafOf("c"), leafOf("d"))}
	tampered := append([]byte(nil), newRoot...)
	tampered[len(tampered)-1] ^= 0x01
	if err := v.VerifyConsistency(2, 4, oldRoot, tampered, proof); !errors.Is(err, impl.ErrBadProof) {
		t.Fatalf("tampered new root: want ErrBadProof, got %v", err)
	}
}

func TestVerifyConsistencyRejectsWrongProof(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	oldRoot := nodeOf(leafOf("a"), leafOf("b"))
	newRoot := nodeOf(oldRoot, nodeOf(leafOf("c"), leafOf("d")))
	proof := [][]byte{oldRoot}
	if err := v.VerifyConsistency(2, 4, oldRoot, newRoot, proof); !errors.Is(err, impl.ErrBadProof) {
		t.Fatalf("wrong proof: want ErrBadProof, got %v", err)
	}
}

func TestVerifyConsistencySameSize(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	root := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	if err := v.VerifyConsistency(4, 4, root, root, nil); err != nil {
		t.Fatalf("same size with equal roots: %v", err)
	}
	other := nodeOf(leafOf("z"), leafOf("w"))
	if err := v.VerifyConsistency(4, 4, root, other, nil); !errors.Is(err, impl.ErrBadProof) {
		t.Fatalf("same size with different roots: want ErrBadProof, got %v", err)
	}
}

func TestVerifySTHChecksSignature(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	if err := v.SetLogKey("log-1", pub); err != nil {
		t.Fatalf("set log key: %v", err)
	}
	root := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	sth := impl.SignedHead{LogID: "log-1", TreeSize: 4, RootHash: root, Timestamp: 1700000000}
	sig := ed25519.Sign(priv, sthMessage(sth))
	if err := v.VerifySTH(sth, sig); err != nil {
		t.Fatalf("verify sth: %v", err)
	}
	tampered := sth
	tampered.TreeSize = 5
	if err := v.VerifySTH(tampered, sig); !errors.Is(err, impl.ErrBadSignature) {
		t.Fatalf("tampered size: want ErrBadSignature, got %v", err)
	}
}

func TestSetLogKeyRejectsBadKeyAndUnknownLog(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	if err := v.SetLogKey("log-1", make([]byte, 31)); !errors.Is(err, impl.ErrBadKey) {
		t.Fatalf("short key: want ErrBadKey, got %v", err)
	}
	if err := v.SetLogKey("log-1", make([]byte, 32)); err != nil {
		t.Fatalf("32 byte key: %v", err)
	}
	sth := impl.SignedHead{LogID: "log-9", TreeSize: 2, RootHash: leafOf("a"), Timestamp: 1}
	if err := v.VerifySTH(sth, make([]byte, ed25519.SignatureSize)); !errors.Is(err, impl.ErrUnknownLog) {
		t.Fatalf("unknown log: want ErrUnknownLog, got %v", err)
	}
}

func TestSetLogKeyTableCapacity(t *testing.T) {
	cfg := verifierCfg()
	cfg.MaxLogKeys = 2
	v := impl.NewVerifier(cfg)
	if err := v.SetLogKey("log-1", make([]byte, 32)); err != nil {
		t.Fatalf("set log-1: %v", err)
	}
	if err := v.SetLogKey("log-2", make([]byte, 32)); err != nil {
		t.Fatalf("set log-2: %v", err)
	}
	if err := v.SetLogKey("log-3", make([]byte, 32)); !errors.Is(err, impl.ErrKeyTableFull) {
		t.Fatalf("third log: want ErrKeyTableFull, got %v", err)
	}
	if st := v.Stats(); st.LogKeys != 2 {
		t.Fatalf("log keys = %d, want 2", st.LogKeys)
	}
	if err := v.SetLogKey("log-1", make([]byte, 32)); err != nil {
		t.Fatalf("replacing an existing key: %v", err)
	}
	if keys := v.LogKeys(); len(keys) != 2 || keys[0] != "log-1" || keys[1] != "log-2" {
		t.Fatalf("log keys = %v, want [log-1 log-2]", keys)
	}
}

func TestConcurrentInclusionAndRoot(t *testing.T) {
	v := impl.NewVerifier(verifierCfg())
	four := [][]byte{[]byte("a"), []byte("b"), []byte("c"), []byte("d")}
	root := nodeOf(nodeOf(leafOf("a"), leafOf("b")), nodeOf(leafOf("c"), leafOf("d")))
	paths := map[uint64][][]byte{
		0: {leafOf("b"), nodeOf(leafOf("c"), leafOf("d"))},
		1: {leafOf("a"), nodeOf(leafOf("c"), leafOf("d"))},
		2: {leafOf("d"), nodeOf(leafOf("a"), leafOf("b"))},
		3: {leafOf("c"), nodeOf(leafOf("a"), leafOf("b"))},
	}
	leaves := map[uint64][]byte{0: []byte("a"), 1: []byte("b"), 2: []byte("c"), 3: []byte("d")}
	var wg sync.WaitGroup
	var mu sync.Mutex
	failures := 0
	for i := uint64(0); i < 4; i++ {
		wg.Add(1)
		go func(idx uint64) {
			defer wg.Done()
			for n := 0; n < 25; n++ {
				err := v.VerifyInclusion(idx, 4, leaves[idx], paths[idx], root)
				if err != nil {
					mu.Lock()
					failures++
					mu.Unlock()
					return
				}
				if got := v.Root(four); !bytes.Equal(got, root) {
					mu.Lock()
					failures++
					mu.Unlock()
					return
				}
			}
		}(i)
	}
	wg.Wait()
	if failures != 0 {
		t.Fatalf("concurrent failures = %d, want 0", failures)
	}
}
