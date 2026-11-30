package task

import (
	"crypto/sha256"
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-13"
)

func fpOf(b byte) impl.Fingerprint {
	var f impl.Fingerprint
	for i := range f {
		f[i] = b
	}
	return f
}

func certRaw(subject, issuer impl.Fingerprint) []byte {
	raw := make([]byte, 64)
	copy(raw[:32], subject[:])
	copy(raw[32:], issuer[:])
	return raw
}

func certPrint(raw []byte) impl.Fingerprint {
	return sha256.Sum256(raw)
}

func payloadImage(signer []byte, chain ...[]byte) impl.ModuleImage {
	payload := []byte("signed module payload")
	sum := sha256.Sum256(payload)
	return impl.ModuleImage{
		Name:      "gsb_test_module",
		Payload:   payload,
		Signature: sum[:],
		Signer:    signer,
		Chain:     chain,
	}
}

func TestSetEnforceToggles(t *testing.T) {
	m := impl.NewSignedModule()
	if m.Enforce() {
		t.Fatalf("fresh module reports enforce=true")
	}
	if err := m.SetEnforce(true); err != nil {
		t.Fatalf("SetEnforce(true): %v", err)
	}
	if !m.Enforce() {
		t.Fatalf("Enforce() = false after enabling")
	}
	if err := m.SetEnforce(false); err != nil {
		t.Fatalf("SetEnforce(false): %v", err)
	}
	if m.Enforce() {
		t.Fatalf("Enforce() = true after disabling")
	}
}

func TestVerifyValidSignedAllow(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	signer := certRaw(fpOf(0x22), rootSub)
	m := impl.NewSignedModule()
	if err := m.SetEnforce(true); err != nil {
		t.Fatalf("SetEnforce: %v", err)
	}
	if err := m.AddTrusted(root); err != nil {
		t.Fatalf("AddTrusted: %v", err)
	}
	v, err := m.Verify(payloadImage(signer), impl.Keyring{})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if v != impl.VerdictAllow {
		t.Fatalf("verdict = %v, want allow", v)
	}
}

func TestVerifyNonEnforceValidSignedAllow(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	signer := certRaw(fpOf(0x22), rootSub)
	m := impl.NewSignedModule()
	if err := m.AddTrusted(root); err != nil {
		t.Fatalf("AddTrusted: %v", err)
	}
	v, err := m.Verify(payloadImage(signer), impl.Keyring{})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if v != impl.VerdictAllow {
		t.Fatalf("verdict = %v, want allow", v)
	}
}

func TestVerifyNonEnforceUnsignedWarning(t *testing.T) {
	m := impl.NewSignedModule()
	v, err := m.Verify(impl.ModuleImage{Name: "unsigned", Payload: []byte("x")}, impl.Keyring{})
	if err != nil {
		t.Fatalf("want nil error in warning mode, got %v", err)
	}
	if v != impl.VerdictWarning {
		t.Fatalf("verdict = %v, want warning", v)
	}
}

func TestVerifyEnforceUnanchoredRejected(t *testing.T) {
	selfSigned := certRaw(fpOf(0x22), fpOf(0x22))
	m := impl.NewSignedModule()
	if err := m.SetEnforce(true); err != nil {
		t.Fatalf("SetEnforce: %v", err)
	}
	v, err := m.Verify(payloadImage(selfSigned), impl.Keyring{})
	if !errors.Is(err, impl.ErrChainUnanchored) {
		t.Fatalf("want ErrChainUnanchored, got %v", err)
	}
	if v != impl.VerdictReject {
		t.Fatalf("verdict = %v, want reject", v)
	}
}

func TestVerifyCorruptSignatureRejected(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	signer := certRaw(fpOf(0x22), rootSub)
	m := impl.NewSignedModule()
	if err := m.AddTrusted(root); err != nil {
		t.Fatalf("AddTrusted: %v", err)
	}
	img := payloadImage(signer)
	img.Signature = []byte("corrupt")
	v, err := m.Verify(img, impl.Keyring{})
	if !errors.Is(err, impl.ErrBadSignature) {
		t.Fatalf("want ErrBadSignature, got %v", err)
	}
	if v != impl.VerdictReject {
		t.Fatalf("verdict = %v, want reject", v)
	}
}

func TestVerifyRevokedSignerRejected(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	signer := certRaw(fpOf(0x22), rootSub)
	m := impl.NewSignedModule()
	if err := m.AddTrusted(root); err != nil {
		t.Fatalf("AddTrusted: %v", err)
	}
	if err := m.Revoke(certPrint(signer)); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	v, err := m.Verify(payloadImage(signer), impl.Keyring{})
	if !errors.Is(err, impl.ErrRevoked) {
		t.Fatalf("want ErrRevoked, got %v", err)
	}
	if v != impl.VerdictReject {
		t.Fatalf("verdict = %v, want reject", v)
	}
}

func TestAddTrustedMakesChainValid(t *testing.T) {
	signer := certRaw(fpOf(0x22), fpOf(0x11))
	m := impl.NewSignedModule()
	if err := m.SetEnforce(true); err != nil {
		t.Fatalf("SetEnforce: %v", err)
	}
	if err := m.AddTrusted(signer); err != nil {
		t.Fatalf("AddTrusted: %v", err)
	}
	v, err := m.Verify(payloadImage(signer), impl.Keyring{})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if v != impl.VerdictAllow {
		t.Fatalf("verdict = %v, want allow", v)
	}
}

func TestKeyringAnchorAccepted(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	signer := certRaw(fpOf(0x22), rootSub)
	m := impl.NewSignedModule()
	if err := m.SetEnforce(true); err != nil {
		t.Fatalf("SetEnforce: %v", err)
	}
	v, err := m.Verify(payloadImage(signer), impl.Keyring{Certs: [][]byte{root}})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if v != impl.VerdictAllow {
		t.Fatalf("verdict = %v, want allow", v)
	}
}

func TestAddTrustedRejectsMalformed(t *testing.T) {
	m := impl.NewSignedModule()
	if err := m.AddTrusted([]byte("short")); !errors.Is(err, impl.ErrInvalidCert) {
		t.Fatalf("want ErrInvalidCert, got %v", err)
	}
	if got := m.TrustEpoch(); got != 0 {
		t.Fatalf("epoch = %d after rejected cert, want 0", got)
	}
}

func TestTrustEpochAdvances(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	signer := certRaw(fpOf(0x22), rootSub)
	m := impl.NewSignedModule()
	if got := m.TrustEpoch(); got != 0 {
		t.Fatalf("initial epoch = %d, want 0", got)
	}
	if err := m.AddTrusted(root); err != nil {
		t.Fatalf("AddTrusted(root): %v", err)
	}
	if got := m.TrustEpoch(); got != 1 {
		t.Fatalf("epoch = %d, want 1", got)
	}
	if err := m.AddTrusted(signer); err != nil {
		t.Fatalf("AddTrusted(signer): %v", err)
	}
	if got := m.TrustEpoch(); got != 2 {
		t.Fatalf("epoch = %d, want 2", got)
	}
	if err := m.Revoke(certPrint(signer)); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if got := m.TrustEpoch(); got != 3 {
		t.Fatalf("epoch = %d, want 3", got)
	}
}

func TestFingerprintOfSigner(t *testing.T) {
	signer := certRaw(fpOf(0x22), fpOf(0x11))
	m := impl.NewSignedModule()
	got, err := m.Fingerprint(payloadImage(signer))
	if err != nil {
		t.Fatalf("Fingerprint: %v", err)
	}
	want := sha256.Sum256(signer)
	if got != want {
		t.Fatalf("fingerprint = %x, want %x", got, want)
	}
	if _, err := m.Fingerprint(impl.ModuleImage{Name: "unsigned"}); !errors.Is(err, impl.ErrUnsigned) {
		t.Fatalf("want ErrUnsigned for unsigned image, got %v", err)
	}
}

func TestExplainVerdicts(t *testing.T) {
	m := impl.NewSignedModule()
	cases := map[impl.SigVerdict]string{
		impl.VerdictAllow:   "signature trusted",
		impl.VerdictWarning: "signature accepted with warning",
		impl.VerdictReject:  "signature rejected",
	}
	for verdict, want := range cases {
		if got := m.Explain(verdict); got != want {
			t.Fatalf("Explain(%v) = %q, want %q", verdict, got, want)
		}
	}
}

func TestVerifyFollowsIntermediateChain(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	midSub := fpOf(0x33)
	mid := certRaw(midSub, rootSub)
	signer := certRaw(fpOf(0x22), midSub)
	m := impl.NewSignedModule()
	if err := m.SetEnforce(true); err != nil {
		t.Fatalf("SetEnforce: %v", err)
	}
	if err := m.AddTrusted(root); err != nil {
		t.Fatalf("AddTrusted: %v", err)
	}
	v, err := m.Verify(payloadImage(signer, mid), impl.Keyring{})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if v != impl.VerdictAllow {
		t.Fatalf("verdict = %v, want allow", v)
	}
}

func TestConcurrentVerifyEpoch(t *testing.T) {
	rootSub := fpOf(0x11)
	root := certRaw(rootSub, rootSub)
	signer := certRaw(fpOf(0x22), rootSub)
	m := impl.NewSignedModule()
	if err := m.SetEnforce(true); err != nil {
		t.Fatalf("SetEnforce: %v", err)
	}
	if err := m.AddTrusted(root); err != nil {
		t.Fatalf("AddTrusted: %v", err)
	}
	img := payloadImage(signer)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_, _ = m.Verify(img, impl.Keyring{})
				_ = m.TrustEpoch()
			}
		}()
	}
	wg.Wait()
	if got := m.TrustEpoch(); got != 1 {
		t.Fatalf("epoch = %d after concurrent verify, want 1", got)
	}
}
