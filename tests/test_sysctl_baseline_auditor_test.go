package task

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-d-14"
)

type fakeProc struct {
	mu       sync.Mutex
	mainVals map[string]string
	nsVals   map[string]map[string]string
	nsList   []string
	reads    int
}

func (f *fakeProc) ReadValue(ns, key string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if ns == "" {
		if v, ok := f.mainVals[key]; ok {
			return v, nil
		}
		return "", errors.New("no such key")
	}
	if vals, ok := f.nsVals[ns]; ok {
		if v, ok := vals[key]; ok {
			return v, nil
		}
	}
	return "", errors.New("no such key")
}

func (f *fakeProc) Namespaces() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.nsList...), nil
}

func baselineOf(t *testing.T, text string) *impl.Baseline {
	t.Helper()
	b, err := impl.LoadBaseline(strings.NewReader(text))
	if err != nil {
		t.Fatalf("LoadBaseline: %v", err)
	}
	return b
}

func TestLoadBaselineParsesEntries(t *testing.T) {
	text := "# managed by ops\nnet.ipv4.ip_forward = 1 critical\nkernel.kptr_restrict = 2\n\nvm.swappiness = 007 warn\n"
	b := baselineOf(t, text)
	e, ok := b.Lookup("net.ipv4.ip_forward")
	if !ok || e.Value != "1" || e.Severity != impl.SeverityCritical {
		t.Fatalf("net.ipv4.ip_forward = %+v ok=%v, want value 1 critical", e, ok)
	}
	e, ok = b.Lookup("kernel.kptr_restrict")
	if !ok || e.Value != "2" || e.Severity != impl.SeverityInfo {
		t.Fatalf("kernel.kptr_restrict = %+v ok=%v, want value 2 info", e, ok)
	}
	e, ok = b.Lookup("vm.swappiness")
	if !ok || e.Value != "007" || e.Severity != impl.SeverityWarn {
		t.Fatalf("vm.swappiness = %+v ok=%v, want raw value 007 warn", e, ok)
	}
}

func TestLoadBaselineRejectsMalformed(t *testing.T) {
	cases := []string{
		"no separator here\n",
		"= 1\n",
		"vm.swappiness = \n",
	}
	for _, text := range cases {
		if _, err := impl.LoadBaseline(strings.NewReader(text)); !errors.Is(err, impl.ErrInvalidBaseline) {
			t.Fatalf("input %q: want ErrInvalidBaseline, got %v", text, err)
		}
	}
}

func TestLoadBaselineRejectsDuplicateKey(t *testing.T) {
	text := "vm.swappiness = 60\nvm.swappiness = 10\n"
	if _, err := impl.LoadBaseline(strings.NewReader(text)); !errors.Is(err, impl.ErrInvalidBaseline) {
		t.Fatalf("want ErrInvalidBaseline for duplicate key, got %v", err)
	}
}

func TestNormalizeStripsIntegerLeadingZeros(t *testing.T) {
	cases := []struct {
		key  string
		raw  string
		want string
	}{
		{"vm.swappiness", "007", "7"},
		{"vm.swappiness", " 0042 ", "42"},
		{"net.core.somaxconn", "-007", "-7"},
	}
	for _, tc := range cases {
		got, err := impl.Normalize(tc.key, tc.raw)
		if err != nil {
			t.Fatalf("Normalize(%q, %q): %v", tc.key, tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("Normalize(%q, %q) = %q, want %q", tc.key, tc.raw, got, tc.want)
		}
	}
}

func TestNormalizeTrimsPlainText(t *testing.T) {
	got, err := impl.Normalize("kernel.hostname", "  web-01  ")
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if got != "web-01" {
		t.Fatalf("Normalize = %q, want web-01", got)
	}
}

func TestReadRuntimeReadsMainNamespace(t *testing.T) {
	fs := &fakeProc{mainVals: map[string]string{"net.ipv4.ip_forward": "1"}}
	got, err := impl.ReadRuntime(fs, "net.ipv4.ip_forward")
	if err != nil {
		t.Fatalf("ReadRuntime: %v", err)
	}
	if got != "1" {
		t.Fatalf("ReadRuntime = %q, want 1", got)
	}
}

func TestReadRuntimeWrapsMissingKey(t *testing.T) {
	fs := &fakeProc{mainVals: map[string]string{}}
	if _, err := impl.ReadRuntime(fs, "net.ipv9.missing"); !errors.Is(err, impl.ErrKeyNotFound) {
		t.Fatalf("want ErrKeyNotFound, got %v", err)
	}
}

func TestDiffReportsMismatchWithSeverity(t *testing.T) {
	b := baselineOf(t, "kernel.kptr_restrict = 2 critical\n")
	fs := &fakeProc{mainVals: map[string]string{"kernel.kptr_restrict": "0"}}
	drifts, err := b.Diff(fs)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(drifts) != 1 {
		t.Fatalf("drift count = %d, want 1", len(drifts))
	}
	d := drifts[0]
	if d.Key != "kernel.kptr_restrict" || d.Expected != "2" || d.Actual != "0" {
		t.Fatalf("drift = %+v, want key/expected/actual mismatch", d)
	}
	if d.Severity != impl.SeverityCritical || d.Kind != impl.DriftMismatch || d.Namespace != "" {
		t.Fatalf("drift metadata = %+v, want critical mismatch in main namespace", d)
	}
}

func TestDiffEmptyWhenValuesEqual(t *testing.T) {
	b := baselineOf(t, "vm.swappiness = 7\n")
	fs := &fakeProc{mainVals: map[string]string{"vm.swappiness": "007"}}
	drifts, err := b.Diff(fs)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(drifts) != 0 {
		t.Fatalf("drift count = %d, want 0", len(drifts))
	}
}

func TestSetSeverityOverridesDeclaration(t *testing.T) {
	b := baselineOf(t, "vm.swappiness = 10\n")
	if err := b.SetSeverity("vm.swappiness", impl.SeverityCritical); err != nil {
		t.Fatalf("SetSeverity: %v", err)
	}
	fs := &fakeProc{mainVals: map[string]string{"vm.swappiness": "60"}}
	drifts, err := b.Diff(fs)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(drifts) != 1 || drifts[0].Severity != impl.SeverityCritical {
		t.Fatalf("drifts = %+v, want one critical drift", drifts)
	}
	if err := b.SetSeverity("missing.key", impl.SeverityWarn); !errors.Is(err, impl.ErrUnknownKey) {
		t.Fatalf("want ErrUnknownKey, got %v", err)
	}
}

func TestReportWritesDriftLines(t *testing.T) {
	b := baselineOf(t, "kernel.kptr_restrict = 2 critical\n")
	fs := &fakeProc{mainVals: map[string]string{"kernel.kptr_restrict": "0"}}
	if _, err := b.Diff(fs); err != nil {
		t.Fatalf("Diff: %v", err)
	}
	var buf bytes.Buffer
	if err := b.Report(&buf); err != nil {
		t.Fatalf("Report: %v", err)
	}
	want := "key=kernel.kptr_restrict expected=2 actual=0 severity=critical kind=mismatch\n"
	if buf.String() != want {
		t.Fatalf("report = %q, want %q", buf.String(), want)
	}
}

func TestDiffAuditsSecondaryNamespaces(t *testing.T) {
	b := baselineOf(t, "net.ipv4.ip_forward = 1\n")
	fs := &fakeProc{
		mainVals: map[string]string{"net.ipv4.ip_forward": "1"},
		nsList:   []string{"pid:4242"},
		nsVals:   map[string]map[string]string{"pid:4242": {"net.ipv4.ip_forward": "0"}},
	}
	drifts, err := b.Diff(fs)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(drifts) != 1 {
		t.Fatalf("drift count = %d, want 1", len(drifts))
	}
	d := drifts[0]
	if d.Namespace != "pid:4242" || d.Kind != impl.DriftMismatch || d.Expected != "1" || d.Actual != "0" {
		t.Fatalf("drift = %+v, want mismatch in pid:4242", d)
	}
}

func TestDiffSkipsNonNetKeysInNamespaces(t *testing.T) {
	b := baselineOf(t, "kernel.kptr_restrict = 2\n")
	fs := &fakeProc{
		mainVals: map[string]string{"kernel.kptr_restrict": "2"},
		nsList:   []string{"pid:9"},
		nsVals:   map[string]map[string]string{"pid:9": {"kernel.kptr_restrict": "0"}},
	}
	drifts, err := b.Diff(fs)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(drifts) != 0 {
		t.Fatalf("drift count = %d, want 0 for non net key", len(drifts))
	}
}

func TestLookupUnknownKey(t *testing.T) {
	b := baselineOf(t, "vm.swappiness = 60\n")
	if _, ok := b.Lookup("vm.swappiness"); !ok {
		t.Fatalf("Lookup(vm.swappiness) = false, want true")
	}
	if _, ok := b.Lookup("net.ipv4.ip_forward"); ok {
		t.Fatalf("Lookup(net.ipv4.ip_forward) = true, want false")
	}
}

func TestConcurrentDiffAndMissing(t *testing.T) {
	b := baselineOf(t, "vm.swappiness = 10\n")
	fs := &fakeProc{mainVals: map[string]string{"vm.swappiness": "60"}}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_, _ = b.Diff(fs)
				_ = b.Missing()
			}
		}()
	}
	wg.Wait()
	drifts, err := b.Diff(fs)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(drifts) != 1 || drifts[0].Kind != impl.DriftMismatch {
		t.Fatalf("drifts = %+v, want one mismatch", drifts)
	}
}
