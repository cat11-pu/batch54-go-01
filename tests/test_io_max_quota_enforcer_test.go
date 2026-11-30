package task

import (
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-22"
)

// mustParse 解析一行配置并断言成功。
func mustParse(t *testing.T, line string) impl.IoBudget {
	t.Helper()
	b, err := impl.ParseLimit(line)
	if err != nil {
		t.Fatalf("ParseLimit(%q): %v", line, err)
	}
	return b
}

// mustApply 解析并登记一份设备限额。
func mustApply(t *testing.T, q *impl.Quota, cg, line string) impl.IoBudget {
	t.Helper()
	b := mustParse(t, line)
	if err := q.Apply(cg, b); err != nil {
		t.Fatalf("Apply(%q): %v", cg, err)
	}
	return b
}

func TestParseLimitRejectsNoLimits(t *testing.T) {
	if _, err := impl.ParseLimit("8:0"); !errors.Is(err, impl.ErrBadLine) {
		t.Fatalf("want ErrBadLine, got %v", err)
	}
	if _, err := impl.ParseLimit(""); !errors.Is(err, impl.ErrBadLine) {
		t.Fatalf("empty line: want ErrBadLine, got %v", err)
	}
}

func TestParseLimitRejectsUnknownKey(t *testing.T) {
	if _, err := impl.ParseLimit("8:0 rbps=1024 xbps=1"); !errors.Is(err, impl.ErrBadLine) {
		t.Fatalf("want ErrBadLine, got %v", err)
	}
}

func TestParseLimitRejectsBadNumber(t *testing.T) {
	if _, err := impl.ParseLimit("8:0 rbps=12x"); !errors.Is(err, impl.ErrBadLine) {
		t.Fatalf("want ErrBadLine, got %v", err)
	}
	if _, err := impl.ParseLimit("8:0 riops=-5"); !errors.Is(err, impl.ErrBadLine) {
		t.Fatalf("negative value: want ErrBadLine, got %v", err)
	}
}

func TestParseLimitReadsDimensions(t *testing.T) {
	b := mustParse(t, "8:0 rbps=1048576 wbps=2048 riops=100 wiops=50")
	if b.Device.Major != 8 || b.Device.Minor != 0 {
		t.Fatalf("device = %d:%d, want 8:0", b.Device.Major, b.Device.Minor)
	}
	if b.ReadBPS != 1048576 {
		t.Fatalf("ReadBPS = %d, want 1048576", b.ReadBPS)
	}
	if b.WriteBPS != 2048 {
		t.Fatalf("WriteBPS = %d, want 2048", b.WriteBPS)
	}
	if b.ReadIOPS != 100 {
		t.Fatalf("ReadIOPS = %d, want 100", b.ReadIOPS)
	}
	if b.WriteIOPS != 50 {
		t.Fatalf("WriteIOPS = %d, want 50", b.WriteIOPS)
	}
}

func TestParseLimitRejectsMalformedDevice(t *testing.T) {
	if _, err := impl.ParseLimit("8 rbps=1024"); !errors.Is(err, impl.ErrBadLine) {
		t.Fatalf("missing colon: want ErrBadLine, got %v", err)
	}
	if _, err := impl.ParseLimit("8:x rbps=1024"); !errors.Is(err, impl.ErrBadLine) {
		t.Fatalf("non-numeric minor: want ErrBadLine, got %v", err)
	}
}

func TestApplyRejectsEmptyCgroup(t *testing.T) {
	q := impl.NewQuota()
	b := mustParse(t, "8:0 rbps=1024 wbps=1024 riops=10 wiops=10")
	if err := q.Apply("", b); !errors.Is(err, impl.ErrInvalidCgroup) {
		t.Fatalf("want ErrInvalidCgroup, got %v", err)
	}
}

func TestDevicesListsAppliedDevice(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=4096 wbps=4096 riops=10 wiops=10")
	devs := q.Devices("backup")
	if len(devs) != 1 {
		t.Fatalf("Devices len = %d, want 1", len(devs))
	}
	if devs[0].Major != 8 || devs[0].Minor != 0 {
		t.Fatalf("device = %d:%d, want 8:0", devs[0].Major, devs[0].Minor)
	}
}

func TestChargeWithinLimitSucceeds(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=4096 wbps=4096 riops=10 wiops=10")
	dev := impl.Device{Major: 8, Minor: 0}
	if err := q.Charge("backup", dev, impl.OpRead, 100, 2); err != nil {
		t.Fatalf("charge within limit: %v", err)
	}
	rem := q.Remaining("backup")[dev]
	if rem.ReadBPS != 3996 {
		t.Fatalf("remaining ReadBPS = %d, want 3996", rem.ReadBPS)
	}
	if rem.ReadIOPS != 8 {
		t.Fatalf("remaining ReadIOPS = %d, want 8", rem.ReadIOPS)
	}
	if rem.WriteBPS != 4096 {
		t.Fatalf("remaining WriteBPS = %d, want 4096", rem.WriteBPS)
	}
}

func TestChargeOverIOPSRejected(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=1048576 wbps=1048576 riops=100 wiops=100")
	dev := impl.Device{Major: 8, Minor: 0}
	for i := 0; i < 100; i++ {
		if err := q.Charge("backup", dev, impl.OpRead, 1, 1); err != nil {
			t.Fatalf("charge %d within limit: %v", i+1, err)
		}
	}
	if err := q.Charge("backup", dev, impl.OpRead, 1, 1); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("101st charge: want ErrQuotaExceeded, got %v", err)
	}
}

func TestChargeOverBPSRejected(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=1000 wbps=1000 riops=1000 wiops=1000")
	dev := impl.Device{Major: 8, Minor: 0}
	if err := q.Charge("backup", dev, impl.OpRead, 1001, 1); !errors.Is(err, impl.ErrQuotaExceeded) {
		t.Fatalf("want ErrQuotaExceeded, got %v", err)
	}
}

func TestChargeUnknownDeviceRejected(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=4096 wbps=4096 riops=10 wiops=10")
	if err := q.Charge("backup", impl.Device{Major: 8, Minor: 1}, impl.OpRead, 1, 1); !errors.Is(err, impl.ErrNoDevice) {
		t.Fatalf("unknown device: want ErrNoDevice, got %v", err)
	}
	if err := q.Charge("other", impl.Device{Major: 8, Minor: 0}, impl.OpRead, 1, 1); !errors.Is(err, impl.ErrNoCgroup) {
		t.Fatalf("unknown cgroup: want ErrNoCgroup, got %v", err)
	}
}

func TestChargeUnknownOpRejected(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=4096 wbps=4096 riops=10 wiops=10")
	dev := impl.Device{Major: 8, Minor: 0}
	if err := q.Charge("backup", dev, impl.Op(9), 1, 1); !errors.Is(err, impl.ErrBadOp) {
		t.Fatalf("want ErrBadOp, got %v", err)
	}
}

func TestChargeUsesWriteDimensions(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=4096 wbps=4096 riops=10 wiops=10")
	dev := impl.Device{Major: 8, Minor: 0}
	if err := q.Charge("backup", dev, impl.OpWrite, 700, 3); err != nil {
		t.Fatalf("write charge: %v", err)
	}
	rem := q.Remaining("backup")[dev]
	if rem.WriteBPS != 3396 {
		t.Fatalf("remaining WriteBPS = %d, want 3396", rem.WriteBPS)
	}
	if rem.WriteIOPS != 7 {
		t.Fatalf("remaining WriteIOPS = %d, want 7", rem.WriteIOPS)
	}
	if rem.ReadBPS != 4096 {
		t.Fatalf("remaining ReadBPS = %d, want 4096", rem.ReadBPS)
	}
}

func TestResetRestoresBudget(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:0 rbps=4096 wbps=4096 riops=10 wiops=10")
	dev := impl.Device{Major: 8, Minor: 0}
	if err := q.Charge("backup", dev, impl.OpRead, 100, 1); err != nil {
		t.Fatalf("charge: %v", err)
	}
	if err := q.Reset("backup"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	rem := q.Remaining("backup")[dev]
	if rem.ReadBPS != 4096 || rem.ReadIOPS != 10 {
		t.Fatalf("after reset remaining = %d bps / %d iops, want 4096 / 10", rem.ReadBPS, rem.ReadIOPS)
	}
	if err := q.Reset("missing"); !errors.Is(err, impl.ErrNoCgroup) {
		t.Fatalf("reset unknown cgroup: want ErrNoCgroup, got %v", err)
	}
}

func TestSnapshotSortedByDevice(t *testing.T) {
	q := impl.NewQuota()
	mustApply(t, q, "backup", "8:16 rbps=4096 wbps=4096 riops=10 wiops=10")
	mustApply(t, q, "backup", "8:0 rbps=4096 wbps=4096 riops=10 wiops=10")
	snap, err := q.Snapshot("backup")
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap) != 2 {
		t.Fatalf("Snapshot len = %d, want 2", len(snap))
	}
	if snap[0].Device.Minor != 0 || snap[1].Device.Minor != 16 {
		t.Fatalf("order = %d:%d then %d:%d, want 8:0 then 8:16",
			snap[0].Device.Major, snap[0].Device.Minor, snap[1].Device.Major, snap[1].Device.Minor)
	}
	if snap[0].Used.ReadBPS != 0 || snap[1].Used.WriteBPS != 0 {
		t.Fatal("fresh snapshot usage must be zero")
	}
	if _, err := q.Snapshot("missing"); !errors.Is(err, impl.ErrNoCgroup) {
		t.Fatalf("snapshot unknown cgroup: want ErrNoCgroup, got %v", err)
	}
}
