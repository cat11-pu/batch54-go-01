package task

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-02"
)

var zeros32 = make([]byte, 32)

func extendSHA256(old, data []byte) []byte {
	buf := make([]byte, 0, len(old)+len(data))
	buf = append(buf, old...)
	buf = append(buf, data...)
	sum := sha256.Sum256(buf)
	return sum[:]
}

func templateLine(pcr string, digest []byte, path string) []byte {
	return []byte(pcr + " " + hex.EncodeToString(digest) + " " + path)
}

func TestParseTemplateAcceptsValidLine(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	digest := bytes.Repeat([]byte{0xA1}, 32)
	e, err := l.ParseTemplate(templateLine("10", digest, "/usr/bin/bash"))
	if err != nil {
		t.Fatalf("ParseTemplate: %v", err)
	}
	if e.PCR != 10 || e.Path != "/usr/bin/bash" || e.Template != "sha256" {
		t.Fatalf("unexpected entry %+v", e)
	}
	if len(e.Digest) != 32 || !bytes.Equal(e.Digest, digest) {
		t.Fatalf("digest mismatch: %x", e.Digest)
	}
}

func TestParseTemplateNormalizesUppercaseHex(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	lower := bytes.Repeat([]byte{0xAB}, 32)
	line := []byte("10 " + strings.ToUpper(hex.EncodeToString(lower)) + " /etc/shadow")
	e, err := l.ParseTemplate(line)
	if err != nil {
		t.Fatalf("ParseTemplate: %v", err)
	}
	if !bytes.Equal(e.Digest, lower) {
		t.Fatalf("uppercase hex not normalised: %x", e.Digest)
	}
}

func TestParseTemplateRejectsWrongFieldCount(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	line := []byte("10 " + hex.EncodeToString(bytes.Repeat([]byte{0x01}, 32)))
	if _, err := l.ParseTemplate(line); !errors.Is(err, impl.ErrBadTemplate) {
		t.Fatalf("want ErrBadTemplate, got %v", err)
	}
}

func TestParseTemplateRejectsInvalidHex(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	line := []byte("10 " + strings.Repeat("zz", 32) + " /usr/bin/bash")
	if _, err := l.ParseTemplate(line); !errors.Is(err, impl.ErrBadTemplate) {
		t.Fatalf("want ErrBadTemplate, got %v", err)
	}
}

func TestParseTemplateRejectsRelativePath(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	line := templateLine("10", bytes.Repeat([]byte{0x02}, 32), "usr/bin/bash")
	if _, err := l.ParseTemplate(line); !errors.Is(err, impl.ErrBadPath) {
		t.Fatalf("want ErrBadPath, got %v", err)
	}
}

func TestParseTemplateRejectsPCROutOfRange(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	line := templateLine("24", bytes.Repeat([]byte{0x03}, 32), "/usr/bin/bash")
	if _, err := l.ParseTemplate(line); !errors.Is(err, impl.ErrBadPCR) {
		t.Fatalf("want ErrBadPCR, got %v", err)
	}
}

func TestAppendUniqueEntryExtendsPCR10(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	digest := bytes.Repeat([]byte{0xAB}, 32)
	added, err := l.Append(impl.MeasurementEntry{PCR: 10, Template: "sha256", Digest: digest, Path: "/usr/bin/bash"})
	if err != nil {
		t.Fatalf("Append: %v", err)
	}
	if !added {
		t.Fatal("first append must report a new entry")
	}
	stats := l.Stats()
	if stats.Total != 1 || stats.Extended != 1 || stats.Duplicates != 0 {
		t.Fatalf("unexpected stats %+v", stats)
	}
	if want := extendSHA256(zeros32, digest); !bytes.Equal(l.PCR10(), want) {
		t.Fatalf("pcr10 mismatch: got %x want %x", l.PCR10(), want)
	}
}

func TestAppendRejectsEntryWithoutDigest(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	if _, err := l.Append(impl.MeasurementEntry{PCR: 10, Path: "/usr/bin/bash"}); !errors.Is(err, impl.ErrBadEntry) {
		t.Fatalf("want ErrBadEntry, got %v", err)
	}
	if l.EntryCount() != 0 {
		t.Fatalf("invalid entry stored, count %d", l.EntryCount())
	}
	if !bytes.Equal(l.PCR10(), zeros32) {
		t.Fatalf("invalid entry extended pcr10: %x", l.PCR10())
	}
}

func TestAppendRejectsWhenListFull(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 2)
	if l == nil {
		t.Fatal("nil ledger")
	}
	for i := 0; i < 2; i++ {
		e := impl.MeasurementEntry{PCR: 10, Digest: bytes.Repeat([]byte{byte(i + 1)}, 32), Path: "/bin/tool"}
		if _, err := l.Append(e); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	before := l.PCR10()
	extra := impl.MeasurementEntry{PCR: 10, Digest: bytes.Repeat([]byte{0x09}, 32), Path: "/bin/other"}
	if _, err := l.Append(extra); !errors.Is(err, impl.ErrListFull) {
		t.Fatalf("want ErrListFull, got %v", err)
	}
	if l.EntryCount() != 2 {
		t.Fatalf("list size changed: %d", l.EntryCount())
	}
	if !bytes.Equal(l.PCR10(), before) {
		t.Fatalf("rejected append changed pcr10: %x vs %x", l.PCR10(), before)
	}
}

func TestExtendPCR10AppliesTemplateHash(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	digest := bytes.Repeat([]byte{0x11}, 32)
	if err := l.ExtendPCR10(impl.MeasurementEntry{PCR: 10, Digest: digest}); err != nil {
		t.Fatalf("ExtendPCR10: %v", err)
	}
	if want := extendSHA256(zeros32, digest); !bytes.Equal(l.PCR10(), want) {
		t.Fatalf("pcr10 mismatch: got %x want %x", l.PCR10(), want)
	}
}

func TestReplayPCR10SingleEntryMatchesExtend(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	e := impl.MeasurementEntry{PCR: 10, Digest: bytes.Repeat([]byte{0x22}, 32), Path: "/opt/app"}
	if err := l.ExtendPCR10(e); err != nil {
		t.Fatalf("ExtendPCR10: %v", err)
	}
	want := l.PCR10()
	got, err := l.ReplayPCR10([]impl.MeasurementEntry{e})
	if err != nil {
		t.Fatalf("ReplayPCR10: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("replay mismatch: got %x want %x", got, want)
	}
}

func TestReplayPCR10RejectsOversizeDigest(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	bad := []impl.MeasurementEntry{{PCR: 10, Digest: bytes.Repeat([]byte{0x33}, 31), Path: "/opt/app"}}
	if _, err := l.ReplayPCR10(bad); !errors.Is(err, impl.ErrBadEntry) {
		t.Fatalf("want ErrBadEntry, got %v", err)
	}
}

func TestSinceReturnsEntriesInAppendOrder(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 8)
	if l == nil {
		t.Fatal("nil ledger")
	}
	t1 := time.Unix(1000, 0)
	t2 := time.Unix(2000, 0)
	e1 := impl.MeasurementEntry{PCR: 10, Digest: bytes.Repeat([]byte{0x01}, 32), Path: "/bin/a", Time: t1}
	e2 := impl.MeasurementEntry{PCR: 10, Digest: bytes.Repeat([]byte{0x02}, 32), Path: "/bin/b", Time: t2}
	if _, err := l.Append(e1); err != nil {
		t.Fatalf("append e1: %v", err)
	}
	if _, err := l.Append(e2); err != nil {
		t.Fatalf("append e2: %v", err)
	}
	all := l.Since(t1)
	if len(all) != 2 || all[0].Path != "/bin/a" || all[1].Path != "/bin/b" {
		t.Fatalf("unexpected since(t1): %+v", all)
	}
	recent := l.Since(t2)
	if len(recent) != 1 || recent[0].Path != "/bin/b" {
		t.Fatalf("unexpected since(t2): %+v", recent)
	}
}

func TestAppraiseAllowsMatchingBaseline(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	digest := bytes.Repeat([]byte{0x55}, 32)
	if err := l.SetBaseline("/etc/passwd", digest); err != nil {
		t.Fatalf("SetBaseline: %v", err)
	}
	v, err := l.Appraise("/etc/passwd", digest, 1000)
	if err != nil {
		t.Fatalf("Appraise: %v", err)
	}
	if v != impl.VerdictAllow {
		t.Fatalf("want VerdictAllow, got %v", v)
	}
}

func TestAppraiseRejectsRelativePath(t *testing.T) {
	l := impl.NewMeasurementLedger(impl.PolicyAppraise, 16)
	if l == nil {
		t.Fatal("nil ledger")
	}
	digest := bytes.Repeat([]byte{0x66}, 32)
	if _, err := l.Appraise("etc/passwd", digest, 1000); !errors.Is(err, impl.ErrBadPath) {
		t.Fatalf("want ErrBadPath, got %v", err)
	}
}
