package task

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strconv"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-21"
)

func chainCfg() impl.ChainConfig {
	return impl.ChainConfig{MaxHops: 8, MaxHopBytes: 4096, SkewWindow: 60 * time.Second}
}

func hopTime() time.Time {
	return time.Unix(1700000000, 0).UTC()
}

func hopMessage(a impl.HopAssertion) []byte {
	return []byte(a.HopID + "\n" +
		a.ClientAddr.String() + "\n" +
		strconv.FormatInt(a.Timestamp.Unix(), 10) + "\n" +
		hex.EncodeToString(a.PrevDigest))
}

func hopDigest(a impl.HopAssertion) []byte {
	sum := sha256.Sum256(hopMessage(a))
	return sum[:]
}

func signedHop(hopID, addr, kid string, ts time.Time, prev []byte, priv ed25519.PrivateKey) impl.HopAssertion {
	a := impl.HopAssertion{
		HopID:      hopID,
		ClientAddr: netip.MustParseAddr(addr),
		Kid:        kid,
		Timestamp:  ts,
		PrevDigest: prev,
	}
	a.Signature = ed25519.Sign(priv, hopMessage(a))
	return a
}

func keyLookup(keys map[string]ed25519.PublicKey) func(string) ([]byte, error) {
	return func(kid string) ([]byte, error) {
		if pub, ok := keys[kid]; ok {
			return pub, nil
		}
		return nil, errors.New("unknown kid")
	}
}

type localSigner struct {
	kid  string
	priv ed25519.PrivateKey
}

func (s localSigner) Kid() string { return s.kid }

func (s localSigner) Sign(msg []byte) ([]byte, error) { return ed25519.Sign(s.priv, msg), nil }

func TestAppendStoresHops(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "10.0.0.1", "k1", hopTime(), nil, priv)
	h2 := signedHop("h2", "10.0.0.2", "k1", hopTime().Add(time.Second), hopDigest(h1), priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	if err := c.Append(h2); err != nil {
		t.Fatalf("append h2: %v", err)
	}
	hops := c.Hops()
	if len(hops) != 2 || hops[0].HopID != "h1" || hops[1].HopID != "h2" {
		t.Fatalf("hops = %+v, want h1 then h2", hops)
	}
	if st := c.Stats(); st.Hops != 2 || st.Appended != 2 {
		t.Fatalf("stats = %+v, want 2 appended hops", st)
	}
}

func TestAppendRejectsDuplicateHop(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "10.0.0.1", "k1", hopTime(), nil, priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	dup := signedHop("h1", "10.0.0.9", "k1", hopTime().Add(time.Second), hopDigest(h1), priv)
	if err := c.Append(dup); !errors.Is(err, impl.ErrDuplicateHop) {
		t.Fatalf("duplicate hop: want ErrDuplicateHop, got %v", err)
	}
	if got := len(c.Hops()); got != 1 {
		t.Fatalf("hops = %d, want 1 after a rejected duplicate", got)
	}
}

func TestAppendRejectsInvalidAddr(t *testing.T) {
	c := impl.NewChain(chainCfg())
	bad := impl.HopAssertion{HopID: "h1", ClientAddr: netip.Addr{}, Kid: "k1", Timestamp: hopTime()}
	if err := c.Append(bad); !errors.Is(err, impl.ErrBadAssertion) {
		t.Fatalf("zero addr: want ErrBadAssertion, got %v", err)
	}
}

func TestAppendRejectsEmptyHopID(t *testing.T) {
	c := impl.NewChain(chainCfg())
	bad := impl.HopAssertion{ClientAddr: netip.MustParseAddr("10.0.0.1"), Kid: "k1", Timestamp: hopTime()}
	if err := c.Append(bad); !errors.Is(err, impl.ErrBadAssertion) {
		t.Fatalf("empty hop id: want ErrBadAssertion, got %v", err)
	}
}

func TestAppendRejectsBrokenLink(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "10.0.0.1", "k1", hopTime(), nil, priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	broken := signedHop("h2", "10.0.0.2", "k1", hopTime().Add(time.Second), []byte("stale-digest"), priv)
	if err := c.Append(broken); !errors.Is(err, impl.ErrPrevMismatch) {
		t.Fatalf("broken link: want ErrPrevMismatch, got %v", err)
	}
	if got := len(c.Hops()); got != 1 {
		t.Fatalf("hops = %d, want 1 after a rejected hop", got)
	}
}

func TestAppendRejectsOversizedAssertion(t *testing.T) {
	cfg := chainCfg()
	cfg.MaxHopBytes = 60
	c := impl.NewChain(cfg)
	longID := ""
	for len(longID) < 40 {
		longID += "x"
	}
	big := impl.HopAssertion{
		HopID:      longID,
		ClientAddr: netip.MustParseAddr("10.0.0.1"),
		Kid:        "k1",
		Timestamp:  hopTime(),
		Signature:  make([]byte, 32),
	}
	if err := c.Append(big); !errors.Is(err, impl.ErrAssertionTooLarge) {
		t.Fatalf("oversized hop: want ErrAssertionTooLarge, got %v", err)
	}
	if got := len(c.Hops()); got != 0 {
		t.Fatalf("hops = %d, want 0", got)
	}
}

func TestSealLinksPrevDigest(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	signer := localSigner{kid: "k1", priv: priv}
	if err := c.SetClientAddr(netip.MustParseAddr("10.0.0.1")); err != nil {
		t.Fatalf("set client addr: %v", err)
	}
	h1, err := c.Seal("h1", signer)
	if err != nil {
		t.Fatalf("seal h1: %v", err)
	}
	if h1.Kid != "k1" || len(h1.PrevDigest) != 0 {
		t.Fatalf("h1 = %+v, want kid k1 and an empty previous digest", h1)
	}
	if !ed25519.Verify(pub, hopMessage(h1), h1.Signature) {
		t.Fatalf("h1 signature does not verify over the canonical bytes")
	}
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	if err := c.SetClientAddr(netip.MustParseAddr("10.0.0.2")); err != nil {
		t.Fatalf("set client addr: %v", err)
	}
	h2, err := c.Seal("h2", signer)
	if err != nil {
		t.Fatalf("seal h2: %v", err)
	}
	want := hopDigest(h1)
	if string(h2.PrevDigest) != string(want) {
		t.Fatalf("h2 prev digest = %x, want %x", h2.PrevDigest, want)
	}
	if !ed25519.Verify(pub, hopMessage(h2), h2.Signature) {
		t.Fatalf("h2 signature does not verify over the canonical bytes")
	}
	if err := c.Append(h2); err != nil {
		t.Fatalf("append h2: %v", err)
	}
	trusted, err := c.Verify(keyLookup(map[string]ed25519.PublicKey{"k1": pub}), time.Now())
	if err != nil {
		t.Fatalf("verify sealed chain: %v", err)
	}
	if trusted.Depth != 2 {
		t.Fatalf("depth = %d, want 2", trusted.Depth)
	}
}

func TestSealRejectsDuplicateHop(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "10.0.0.1", "k1", hopTime(), nil, priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	if err := c.SetClientAddr(netip.MustParseAddr("10.0.0.2")); err != nil {
		t.Fatalf("set client addr: %v", err)
	}
	if _, err := c.Seal("h1", localSigner{kid: "k1", priv: priv}); !errors.Is(err, impl.ErrDuplicateHop) {
		t.Fatalf("seal duplicate: want ErrDuplicateHop, got %v", err)
	}
}

func TestVerifySingleHopTrusted(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "203.0.113.7", "k1", hopTime(), nil, priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	trusted, err := c.Verify(keyLookup(map[string]ed25519.PublicKey{"k1": pub}), hopTime())
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if trusted.Depth != 1 || len(trusted.Hops) != 1 || trusted.Hops[0].HopID != "h1" {
		t.Fatalf("trusted = %+v, want only h1", trusted)
	}
	if trusted.ClientAddr != netip.MustParseAddr("203.0.113.7") {
		t.Fatalf("client addr = %v, want 203.0.113.7", trusted.ClientAddr)
	}
}

func TestVerifyTwoHopsTrusted(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "198.51.100.10", "k1", hopTime(), nil, priv)
	h2 := signedHop("h2", "10.0.0.2", "k1", hopTime().Add(time.Second), hopDigest(h1), priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	if err := c.Append(h2); err != nil {
		t.Fatalf("append h2: %v", err)
	}
	trusted, err := c.Verify(keyLookup(map[string]ed25519.PublicKey{"k1": pub}), hopTime().Add(2*time.Second))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if trusted.Depth != 2 || len(trusted.Hops) != 2 {
		t.Fatalf("trusted = %+v, want both hops", trusted)
	}
	if trusted.Hops[0].HopID != "h1" || trusted.Hops[1].HopID != "h2" {
		t.Fatalf("trusted order = %v, want h1 then h2", []string{trusted.Hops[0].HopID, trusted.Hops[1].HopID})
	}
	if trusted.ClientAddr != netip.MustParseAddr("198.51.100.10") {
		t.Fatalf("client addr = %v, want the h1 recorded address", trusted.ClientAddr)
	}
	if got, err := c.ClientAddr(); err != nil || got != netip.MustParseAddr("198.51.100.10") {
		t.Fatalf("ClientAddr = %v err=%v, want 198.51.100.10", got, err)
	}
	if c.TrustDepth() != 2 {
		t.Fatalf("trust depth = %d, want 2", c.TrustDepth())
	}
	if st := c.Stats(); st.LastDepth != 2 {
		t.Fatalf("stats = %+v, want last depth 2", st)
	}
}

func TestVerifyRejectsUnknownKid(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "10.0.0.1", "k9", hopTime(), nil, priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	pub, _, _ := ed25519.GenerateKey(nil)
	_, err := c.Verify(keyLookup(map[string]ed25519.PublicKey{"k1": pub}), hopTime())
	if !errors.Is(err, impl.ErrUnknownKey) {
		t.Fatalf("head kid unknown: want ErrUnknownKey, got %v", err)
	}
}

func TestVerifyRejectsBadHeadSignature(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "10.0.0.1", "k1", hopTime(), nil, priv)
	h2 := signedHop("h2", "10.0.0.2", "k1", hopTime().Add(time.Second), hopDigest(h1), priv)
	h2.Signature = append([]byte(nil), h2.Signature...)
	h2.Signature[0] ^= 0xff
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	if err := c.Append(h2); err != nil {
		t.Fatalf("append h2: %v", err)
	}
	_, err := c.Verify(keyLookup(map[string]ed25519.PublicKey{"k1": pub}), hopTime().Add(2*time.Second))
	if !errors.Is(err, impl.ErrNoTrustedHop) {
		t.Fatalf("bad head signature: want ErrNoTrustedHop, got %v", err)
	}
	if c.TrustDepth() != 0 {
		t.Fatalf("trust depth = %d, want 0", c.TrustDepth())
	}
}

func TestVerifyRejectsEmptyChain(t *testing.T) {
	c := impl.NewChain(chainCfg())
	pub, _, _ := ed25519.GenerateKey(nil)
	_, err := c.Verify(keyLookup(map[string]ed25519.PublicKey{"k1": pub}), hopTime())
	if !errors.Is(err, impl.ErrEmptyChain) {
		t.Fatalf("empty chain: want ErrEmptyChain, got %v", err)
	}
}

func TestClientAddrBeforeVerifyFails(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	if _, err := c.ClientAddr(); !errors.Is(err, impl.ErrNoTrustedHop) {
		t.Fatalf("before verify: want ErrNoTrustedHop, got %v", err)
	}
	if c.TrustDepth() != 0 {
		t.Fatalf("trust depth = %d, want 0", c.TrustDepth())
	}
	if err := c.Reset(); err != nil {
		t.Fatalf("reset: %v", err)
	}
	h1 := signedHop("h1", "10.0.0.1", "k1", hopTime(), nil, priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append after reset: %v", err)
	}
	if got := len(c.Hops()); got != 1 {
		t.Fatalf("hops = %d, want 1", got)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	c := impl.NewChain(chainCfg())
	h1 := signedHop("h1", "10.0.0.1", "k1", hopTime(), nil, priv)
	h2 := signedHop("h2", "10.0.0.2", "k1", hopTime().Add(time.Second), hopDigest(h1), priv)
	if err := c.Append(h1); err != nil {
		t.Fatalf("append h1: %v", err)
	}
	if err := c.Append(h2); err != nil {
		t.Fatalf("append h2: %v", err)
	}
	state, err := c.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	restored := impl.NewChain(chainCfg())
	if err := restored.Restore(state); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := len(restored.Hops()); got != 2 {
		t.Fatalf("restored hops = %d, want 2", got)
	}
	trusted, err := restored.Verify(keyLookup(map[string]ed25519.PublicKey{"k1": pub}), hopTime().Add(2*time.Second))
	if err != nil {
		t.Fatalf("verify after restore: %v", err)
	}
	if trusted.Depth != 2 {
		t.Fatalf("depth after restore = %d, want 2", trusted.Depth)
	}
	broken := impl.ChainState{Hops: []impl.HopAssertion{h1, h2}}
	broken.Hops[1].PrevDigest = []byte("forged")
	if err := restored.Restore(broken); !errors.Is(err, impl.ErrBadState) {
		t.Fatalf("broken state: want ErrBadState, got %v", err)
	}
	if got := len(restored.Hops()); got != 2 {
		t.Fatalf("rejected restore changed the chain: %d hops", got)
	}
}
