package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-20"
)

func newExtraSys() *fakeSys {
	return &fakeSys{
		tables: map[string][]string{
			"dm-plain":  {"crypt cipher=plain key=K1 keyring=1"},
			"dm-nociph": {"crypt key=K1 keyring=1"},
			"dm-order":  {"crypt keyring=1 key=K1 cipher=aes-xts-plain64"},
			"dm-linear": {"linear 0 2048 block 254:0"},
			"dm-nokey":  {"crypt cipher=aes-xts-plain64 key=K9 keyring=1"},
			"dm-ok":     {"crypt cipher=aes-xts-plain64 key=K1 keyring=1"},
		},
		keys: map[string]bool{"K1": true},
	}
}

func TestExtraPlainCipherIsNotEncrypted(t *testing.T) {
	a := impl.NewAuditor(newExtraSys())

	for _, dev := range []string{"dm-plain", "dm-nociph"} {
		v, err := a.Inspect(dev)
		if err != nil {
			t.Fatalf("Inspect %s: %v", dev, err)
		}
		if !v.Mapped || v.Encrypted {
			t.Fatalf("%s: want mapped but unencrypted, got %+v", dev, v)
		}

		verdict, err := a.Verify(v)
		if !errors.Is(err, impl.ErrPlainSwap) {
			t.Fatalf("%s: want ErrPlainSwap, got %v", dev, err)
		}
		if verdict.OK || verdict.Code != "plain" {
			t.Fatalf("%s: want plain verdict, got %+v", dev, verdict)
		}
	}
}

func TestExtraWaiverDoesNotMutateInspectedFlag(t *testing.T) {
	a := impl.NewAuditor(newExtraSys())
	v, err := a.Inspect("dm-plain")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if v.Encrypted {
		t.Fatalf("plain device must inspect as unencrypted")
	}

	if err := a.AllowUnencrypted(true); err != nil {
		t.Fatalf("AllowUnencrypted: %v", err)
	}
	verdict, err := a.Verify(v)
	if err != nil || !verdict.OK || verdict.Code != "waived" {
		t.Fatalf("want waived verdict, got %+v / %v", verdict, err)
	}

	v2, err := a.Inspect("dm-plain")
	if err != nil {
		t.Fatalf("re-Inspect: %v", err)
	}
	if v2.Encrypted {
		t.Fatalf("waiver must not change Inspect Encrypted flag")
	}

	if err := a.AllowUnencrypted(false); err != nil {
		t.Fatalf("AllowUnencrypted(false): %v", err)
	}
	if _, err := a.Verify(v2); !errors.Is(err, impl.ErrPlainSwap) {
		t.Fatalf("want ErrPlainSwap again after waiver off, got %v", err)
	}
}

func TestExtraFieldOrderAndNonCryptRows(t *testing.T) {
	a := impl.NewAuditor(newExtraSys())

	v, err := a.Inspect("dm-order")
	if err != nil {
		t.Fatalf("Inspect dm-order: %v", err)
	}
	if !v.Mapped || !v.Encrypted || v.Cipher != "aes-xts-plain64" || v.KeyRef != impl.KeyRef("K1") || !v.Keyring {
		t.Fatalf("order-independent parse failed: %+v", v)
	}

	lin, err := a.Inspect("dm-linear")
	if err != nil {
		t.Fatalf("Inspect dm-linear: %v", err)
	}
	if lin.Mapped || lin.Encrypted {
		t.Fatalf("non-crypt row must be unmapped, got %+v", lin)
	}
	if _, err := a.Verify(lin); !errors.Is(err, impl.ErrNoMapping) {
		t.Fatalf("want ErrNoMapping, got %v", err)
	}

	nk, err := a.Inspect("dm-nokey")
	if err != nil {
		t.Fatalf("Inspect dm-nokey: %v", err)
	}
	if !nk.Mapped || nk.Encrypted || nk.Keyring {
		t.Fatalf("missing keyring device must be mapped but unencrypted: %+v", nk)
	}
	if _, err := a.Verify(nk); !errors.Is(err, impl.ErrNoKeyring) {
		t.Fatalf("want ErrNoKeyring, got %v", err)
	}
}

func TestExtraKeyringErrorPropagates(t *testing.T) {
	sys := newExtraSys()
	sys.err = errSysRead
	a := impl.NewAuditor(sys)
	if _, err := a.Inspect("dm-ok"); !errors.Is(err, errSysRead) {
		t.Fatalf("want raw sys error, got %v", err)
	}
}

func TestExtraReuseGroupsStaySeparateAndSorted(t *testing.T) {
	vols := []impl.SwapVolume{
		{Dev: "dm-z", KeyRef: impl.KeyRef("K1")},
		{Dev: "dm-a", KeyRef: impl.KeyRef("K1")},
		{Dev: "dm-m", KeyRef: impl.KeyRef("K2")},
		{Dev: "dm-empty"},
		{Dev: "dm-b", KeyRef: impl.KeyRef("K1")},
	}
	groups := impl.Reuse(vols)
	if len(groups) != 2 {
		t.Fatalf("want exactly 2 keyref groups, got %v", groups)
	}
	if got := groups[impl.KeyRef("K1")]; len(got) != 3 || got[0] != "dm-a" || got[1] != "dm-b" || got[2] != "dm-z" {
		t.Fatalf("K1 group wrong: %v", got)
	}
	if got := groups[impl.KeyRef("K2")]; len(got) != 1 || got[0] != "dm-m" {
		t.Fatalf("K2 group wrong: %v", got)
	}
	if _, ok := groups[impl.KeyRef("")]; ok {
		t.Fatalf("empty keyref must not be aggregated")
	}
	if impl.Reuse(nil) == nil {
		t.Fatalf("Reuse should return an initialized map")
	}
}

func TestExtraBlockIdempotentKeepsFirstReasonAndSorted(t *testing.T) {
	a := impl.NewAuditor(newExtraSys())
	if err := a.Block("dm-c", "first"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	if err := a.Block("dm-a", "x"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	if err := a.Block("dm-c", "second"); err != nil {
		t.Fatalf("re-Block: %v", err)
	}
	if err := a.Unblock(""); !errors.Is(err, impl.ErrInvalidDevice) {
		t.Fatalf("Unblock empty: want ErrInvalidDevice, got %v", err)
	}

	got := a.Violations()
	if len(got) != 2 || got[0].Dev != "dm-a" || got[1].Dev != "dm-c" || got[1].Reason != "first" {
		t.Fatalf("want sorted single record per device, first reason kept, got %+v", got)
	}

	if err := a.Unblock("dm-missing"); err != nil {
		t.Fatalf("Unblock unknown device should be a no-op, got %v", err)
	}
	if reason, ok := a.Blocked("dm-c"); !ok || reason != "first" {
		t.Fatalf("Blocked before unblock wrong: %q %v", reason, ok)
	}
	if err := a.Unblock("dm-c"); err != nil {
		t.Fatalf("Unblock: %v", err)
	}
	if _, ok := a.Blocked("dm-c"); ok {
		t.Fatalf("Blocked must be false immediately after Unblock")
	}
}

func TestExtraInspectNeverCachesTable(t *testing.T) {
	sys := newExtraSys()
	a := impl.NewAuditor(sys)

	first, err := a.Inspect("dm-ok")
	if err != nil {
		t.Fatalf("first Inspect: %v", err)
	}
	if !first.Encrypted {
		t.Fatalf("first inspect should be encrypted: %+v", first)
	}

	sys.tables["dm-ok"] = []string{"crypt cipher=plain key=K1 keyring=1"}
	second, err := a.Inspect("dm-ok")
	if err != nil {
		t.Fatalf("second Inspect: %v", err)
	}
	if second.Encrypted || !second.Mapped {
		t.Fatalf("second inspect must reflect fresh table, got %+v", second)
	}

	delete(sys.tables, "dm-ok")
	third, err := a.Inspect("dm-ok")
	if err != nil {
		t.Fatalf("third Inspect: %v", err)
	}
	if third.Mapped || third.Encrypted {
		t.Fatalf("removed table must read as unmapped, got %+v", third)
	}
}

func TestExtraConcurrentAccess(t *testing.T) {
	sys := newExtraSys()
	a := impl.NewAuditor(sys)
	devs := []string{"dm-ok", "dm-plain", "dm-nokey", "dm-linear", "dm-order"}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				dev := devs[i%len(devs)]
				vol, err := a.Inspect(dev)
				if err != nil {
					t.Errorf("Inspect %s: %v", dev, err)
					return
				}
				_, _ = a.Verify(vol)
				_ = a.AllowUnencrypted(i%2 == 0)

				if err := a.Block(dev, "race"); err != nil {
					t.Errorf("Block: %v", err)
					return
				}
				list := a.Violations()
				seen := make(map[string]bool, len(list))
				for j, verdict := range list {
					if seen[verdict.Dev] {
						t.Errorf("duplicate violation record: %s", verdict.Dev)
						return
					}
					seen[verdict.Dev] = true
					if j > 0 && list[j-1].Dev >= verdict.Dev {
						t.Errorf("violations not sorted: %+v", list)
						return
					}
				}
				if _, ok := a.Blocked(dev); !ok {
					t.Errorf("device %s should read as blocked", dev)
					return
				}
			}
		}()
	}
	wg.Wait()

	got := a.Violations()
	if len(got) != len(devs) {
		t.Fatalf("want %d unique violations, got %+v", len(devs), got)
	}
}
