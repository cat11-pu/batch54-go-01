package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-20"
)

var errSysRead = errors.New("sys read failed")

type fakeSys struct {
	tables map[string][]string
	keys   map[string]bool
	err    error
}

func newFakeSys() *fakeSys {
	return &fakeSys{
		tables: map[string][]string{
			"dm-1": {"crypt cipher=aes-xts-plain64 key=K1 keyring=1"},
		},
		keys: map[string]bool{"K1": true},
	}
}

func (f *fakeSys) ReadTable(dev string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.tables[dev], nil
}

func (f *fakeSys) KeyringHas(ref string) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.keys[ref], nil
}

func TestInspectParsesCryptTable(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	v, err := a.Inspect("dm-1")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !v.Mapped || !v.Encrypted {
		t.Fatalf("want mapped+encrypted, got %+v", v)
	}
	if v.Cipher != "aes-xts-plain64" || v.KeyRef != impl.KeyRef("K1") || !v.Keyring {
		t.Fatalf("unexpected parse result: %+v", v)
	}
}

func TestInspectUnmappedDevice(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	v, err := a.Inspect("sda")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if v.Mapped || v.Encrypted {
		t.Fatalf("want unmapped and unencrypted, got %+v", v)
	}
}

func TestInspectPropagatesSysError(t *testing.T) {
	sys := newFakeSys()
	sys.err = errSysRead
	a := impl.NewAuditor(sys)
	if _, err := a.Inspect("dm-1"); !errors.Is(err, errSysRead) {
		t.Fatalf("want wrapped errSysRead, got %v", err)
	}
}

func TestInspectRejectsEmptyDev(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	if _, err := a.Inspect(""); !errors.Is(err, impl.ErrInvalidDevice) {
		t.Fatalf("want ErrInvalidDevice, got %v", err)
	}
}

func TestVerifyRejectsUnmapped(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	_, err := a.Verify(impl.SwapVolume{Dev: "sda"})
	if !errors.Is(err, impl.ErrNoMapping) {
		t.Fatalf("want ErrNoMapping, got %v", err)
	}
}

func TestVerifyAcceptsEncrypted(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	verdict, err := a.Verify(impl.SwapVolume{
		Dev:       "dm-1",
		Mapped:    true,
		Cipher:    "aes-xts-plain64",
		KeyRef:    impl.KeyRef("K1"),
		Keyring:   true,
		Encrypted: true,
	})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !verdict.OK || verdict.Code != "ok" {
		t.Fatalf("want ok verdict, got %+v", verdict)
	}
}

func TestVerifyRejectsMissingKeyring(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	_, err := a.Verify(impl.SwapVolume{Dev: "dm-2", Mapped: true, Cipher: "aes-xts-plain64", KeyRef: impl.KeyRef("K9")})
	if !errors.Is(err, impl.ErrNoKeyring) {
		t.Fatalf("want ErrNoKeyring, got %v", err)
	}
}

func TestAllowUnencryptedWaivesPlain(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	if err := a.AllowUnencrypted(true); err != nil {
		t.Fatalf("AllowUnencrypted: %v", err)
	}
	verdict, err := a.Verify(impl.SwapVolume{Dev: "dm-3", Mapped: true, Keyring: true, Encrypted: false})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !verdict.OK || verdict.Code != "waived" {
		t.Fatalf("want waived verdict, got %+v", verdict)
	}
}

func TestKeyRefOfReturnsRef(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	ref, err := a.KeyRefOf(impl.SwapVolume{Dev: "dm-1", KeyRef: impl.KeyRef("K1")})
	if err != nil {
		t.Fatalf("KeyRefOf: %v", err)
	}
	if ref != impl.KeyRef("K1") {
		t.Fatalf("want K1, got %q", ref)
	}
}

func TestKeyRefOfRejectsEmpty(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	if _, err := a.KeyRefOf(impl.SwapVolume{Dev: "dm-1"}); !errors.Is(err, impl.ErrNoKey) {
		t.Fatalf("want ErrNoKey, got %v", err)
	}
}

func TestReuseSingleDevice(t *testing.T) {
	m := impl.Reuse([]impl.SwapVolume{{Dev: "sda", KeyRef: impl.KeyRef("K1")}})
	devs, ok := m[impl.KeyRef("K1")]
	if !ok {
		t.Fatalf("want key K1 in map, got %v", m)
	}
	if len(devs) != 1 || devs[0] != "sda" {
		t.Fatalf("want [sda], got %v", devs)
	}
}

func TestBlockRecordsViolationOnce(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	if err := a.Block("sda", "plain swap"); err != nil {
		t.Fatalf("first Block: %v", err)
	}
	if err := a.Block("sda", "plain swap"); err != nil {
		t.Fatalf("second Block: %v", err)
	}
	v := a.Violations()
	if len(v) != 1 || v[0].Dev != "sda" || v[0].Reason != "plain swap" {
		t.Fatalf("want single violation for sda, got %+v", v)
	}
}

func TestBlockRejectsEmptyDev(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	if err := a.Block("", "no reason"); !errors.Is(err, impl.ErrInvalidDevice) {
		t.Fatalf("want ErrInvalidDevice, got %v", err)
	}
}

func TestBlockedReportsReason(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	if err := a.Block("sdc", "no-dm"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	reason, ok := a.Blocked("sdc")
	if !ok || reason != "no-dm" {
		t.Fatalf("want sdc/no-dm, got %q/%v", reason, ok)
	}
	if _, ok := a.Blocked("sdd"); ok {
		t.Fatalf("sdd must not be blocked")
	}
}

func TestUnblockRemovesViolation(t *testing.T) {
	a := impl.NewAuditor(newFakeSys())
	if err := a.Block("sdb", "plain swap"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	if err := a.Unblock("sdb"); err != nil {
		t.Fatalf("Unblock: %v", err)
	}
	if got := a.Violations(); len(got) != 0 {
		t.Fatalf("want no violations, got %+v", got)
	}
	if _, ok := a.Blocked("sdb"); ok {
		t.Fatalf("sdb must not be blocked after Unblock")
	}
}
