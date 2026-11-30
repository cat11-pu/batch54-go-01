package task

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	impl "gsb/batch54-go-safety-d-09"
)

func elfHead() []byte {
	return []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0}
}

func newProbe(t *testing.T, files map[string][]byte) *impl.ScriptProbe {
	t.Helper()
	return impl.NewScriptProbe(func(path string) ([]byte, error) {
		head, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return head, nil
	})
}

func TestParseShebangSplitsInterpAndArg(t *testing.T) {
	p := newProbe(t, nil)
	interp, arg, err := p.ParseShebang([]byte("#!/bin/sh -eu\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if interp != "/bin/sh" {
		t.Fatalf("interp = %q, want /bin/sh", interp)
	}
	if arg != "-eu" {
		t.Fatalf("arg = %q, want -eu", arg)
	}
}

func TestParseShebangWithoutArgument(t *testing.T) {
	p := newProbe(t, nil)
	interp, arg, err := p.ParseShebang([]byte("#!/usr/bin/python3\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if interp != "/usr/bin/python3" {
		t.Fatalf("interp = %q, want /usr/bin/python3", interp)
	}
	if arg != "" {
		t.Fatalf("arg = %q, want empty", arg)
	}
}

func TestParseShebangRejectsMissing(t *testing.T) {
	p := newProbe(t, nil)
	if _, _, err := p.ParseShebang([]byte("plain text\n")); !errors.Is(err, impl.ErrNoShebang) {
		t.Fatalf("want ErrNoShebang, got %v", err)
	}
	if _, _, err := p.ParseShebang(nil); !errors.Is(err, impl.ErrNoShebang) {
		t.Fatalf("empty head: want ErrNoShebang, got %v", err)
	}
}

func TestParseShebangRejectsEmptyInterp(t *testing.T) {
	p := newProbe(t, nil)
	if _, _, err := p.ParseShebang([]byte("#!\n")); !errors.Is(err, impl.ErrBadShebang) {
		t.Fatalf("want ErrBadShebang, got %v", err)
	}
	if _, _, err := p.ParseShebang([]byte("#!   \n")); !errors.Is(err, impl.ErrBadShebang) {
		t.Fatalf("blank interp: want ErrBadShebang, got %v", err)
	}
}

func TestInspectClassifiesELF(t *testing.T) {
	p := newProbe(t, nil)
	head := elfHead()
	f, err := p.Inspect("/srv/bin/tool", 0o100755, head)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if f.Kind != impl.KindELF {
		t.Fatalf("kind = %v, want ELF", f.Kind)
	}
	if f.Script {
		t.Fatalf("script = true, want false")
	}
	if len(f.Head) != len(head) {
		t.Fatalf("head length = %d, want %d", len(f.Head), len(head))
	}
	if f.Path != "/srv/bin/tool" {
		t.Fatalf("path = %q, want /srv/bin/tool", f.Path)
	}
}

func TestInspectClassifiesData(t *testing.T) {
	p := newProbe(t, nil)
	f, err := p.Inspect("/srv/data/notes.txt", 0o100644, []byte("hello world\n"))
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if f.Kind != impl.KindData {
		t.Fatalf("kind = %v, want DATA", f.Kind)
	}
	if f.Elevation != impl.ElevationNone {
		t.Fatalf("elevation = %v, want none", f.Elevation)
	}
}

func TestInspectScriptSetsInterpreter(t *testing.T) {
	p := newProbe(t, nil)
	f, err := p.Inspect("/srv/jobs/run.sh", 0o100644, []byte("#!/bin/bash\nexit 0\n"))
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if f.Kind != impl.KindScript {
		t.Fatalf("kind = %v, want SCRIPT", f.Kind)
	}
	if !f.Script {
		t.Fatalf("script = false, want true")
	}
	if f.Interp != "/bin/bash" {
		t.Fatalf("interp = %q, want /bin/bash", f.Interp)
	}
}

func TestInspectRejectsDirectoryMode(t *testing.T) {
	p := newProbe(t, nil)
	if _, err := p.Inspect("/srv/dir", 0o040755, nil); !errors.Is(err, impl.ErrNotRegular) {
		t.Fatalf("want ErrNotRegular, got %v", err)
	}
}

func TestActualElevationOwner(t *testing.T) {
	p := newProbe(t, nil)
	f := impl.Finding{Kind: impl.KindELF, Mode: 0o104755}
	if got := p.ActualElevation(f); got != impl.ElevationOwner {
		t.Fatalf("elevation = %v, want owner", got)
	}
}

func TestActualElevationGroup(t *testing.T) {
	p := newProbe(t, nil)
	f := impl.Finding{Kind: impl.KindELF, Mode: 0o102750}
	if got := p.ActualElevation(f); got != impl.ElevationGroup {
		t.Fatalf("elevation = %v, want group", got)
	}
}

func TestActualElevationBoth(t *testing.T) {
	p := newProbe(t, nil)
	f := impl.Finding{Kind: impl.KindELF, Mode: 0o106755}
	if got := p.ActualElevation(f); got != impl.ElevationBoth {
		t.Fatalf("elevation = %v, want both", got)
	}
}

func TestResolveInterpSimpleChain(t *testing.T) {
	p := newProbe(t, map[string][]byte{
		"/a": []byte("#!/b\n"),
		"/b": elfHead(),
	})
	chain, err := p.ResolveInterp("/a", 0)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(chain.Entries) != 2 {
		t.Fatalf("entries = %v, want 2 entries", chain.Entries)
	}
	if chain.Entries[0] != "/a" || chain.Entries[1] != "/b" {
		t.Fatalf("entries = %v, want [/a /b]", chain.Entries)
	}
	if chain.Final != "/b" {
		t.Fatalf("final = %q, want /b", chain.Final)
	}
}

func TestResolveInterpReportsReadFailure(t *testing.T) {
	p := newProbe(t, nil)
	if _, err := p.ResolveInterp("/missing", 0); !errors.Is(err, impl.ErrResolveFailed) {
		t.Fatalf("want ErrResolveFailed, got %v", err)
	}
}

func TestScanFindsAndSortsFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "beta.bin"), elfHead(), 0o644); err != nil {
		t.Fatalf("write beta: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha.txt"), []byte("notes\n"), 0o644); err != nil {
		t.Fatalf("write alpha: %v", err)
	}
	p := newProbe(t, nil)
	found, err := p.Scan(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("findings = %d, want 2", len(found))
	}
	if found[0].Path != filepath.Join(root, "alpha.txt") {
		t.Fatalf("first path = %q, want alpha.txt", found[0].Path)
	}
	if found[1].Path != filepath.Join(root, "beta.bin") {
		t.Fatalf("second path = %q, want beta.bin", found[1].Path)
	}
	if found[0].Kind != impl.KindData {
		t.Fatalf("alpha kind = %v, want DATA", found[0].Kind)
	}
	if found[1].Kind != impl.KindELF {
		t.Fatalf("beta kind = %v, want ELF", found[1].Kind)
	}
}

func TestExplainRendersKindAndElevation(t *testing.T) {
	p := newProbe(t, nil)
	f := impl.Finding{Path: "/srv/bin/tool", Kind: impl.KindELF, Mode: 0o104755}
	if got := p.Explain(f); got != "elf/setuid" {
		t.Fatalf("explain = %q, want elf/setuid", got)
	}
}
