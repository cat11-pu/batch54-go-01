package task

import (
	"errors"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-b-12"
)

func newScreener(t *testing.T) *impl.Screener {
	t.Helper()
	s := impl.NewScreener()
	if s == nil {
		t.Fatalf("NewScreener returned nil")
	}
	return s
}

func TestScreenRejectsEmptyName(t *testing.T) {
	s := newScreener(t)
	if _, err := s.Screen(""); !errors.Is(err, impl.ErrEmptyName) {
		t.Fatalf("Screen empty err = %v, want ErrEmptyName", err)
	}
	if got := s.Len(); got != 1 {
		t.Fatalf("Len = %d, want 1 audit record", got)
	}
	rec := s.Audit()
	if len(rec) != 1 {
		t.Fatalf("Audit len = %d, want 1", len(rec))
	}
	if rec[0].Allowed {
		t.Fatalf("record marked allowed for empty name")
	}
}

func TestScreenRejectsBlankName(t *testing.T) {
	s := newScreener(t)
	if _, err := s.Screen("   "); !errors.Is(err, impl.ErrEmptyName) {
		t.Fatalf("Screen blank err = %v, want ErrEmptyName", err)
	}
}

func TestScreenRejectsOverlongName(t *testing.T) {
	s := newScreener(t)
	raw := "ldap://dir.example/" + strings.Repeat("a", 1100)
	if _, err := s.Screen(raw); !errors.Is(err, impl.ErrNameTooLong) {
		t.Fatalf("Screen overlong err = %v, want ErrNameTooLong", err)
	}
}

func TestAllowHostRejectsEmptyHost(t *testing.T) {
	s := newScreener(t)
	if err := s.AllowHost("", 389); !errors.Is(err, impl.ErrInvalidHost) {
		t.Fatalf("AllowHost empty err = %v, want ErrInvalidHost", err)
	}
}

func TestAllowHostRejectsInvalidPort(t *testing.T) {
	s := newScreener(t)
	for _, port := range []int{0, -1, 65536} {
		if err := s.AllowHost("dir.example", port); !errors.Is(err, impl.ErrInvalidPort) {
			t.Fatalf("AllowHost port %d err = %v, want ErrInvalidPort", port, err)
		}
	}
}

func TestAllowHostDedupesAndSorts(t *testing.T) {
	s := newScreener(t)
	for _, host := range []string{"b.example", "a.example", "b.example"} {
		if err := s.AllowHost(host, 389); err != nil {
			t.Fatalf("AllowHost(%q): %v", host, err)
		}
	}
	got := s.AllowedHosts()
	want := []string{"a.example:389", "b.example:389"}
	if len(got) != len(want) {
		t.Fatalf("AllowedHosts = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("AllowedHosts = %v, want %v", got, want)
		}
	}
}

func TestAllowedHostsReturnsCopy(t *testing.T) {
	s := newScreener(t)
	if err := s.AllowHost("dir.example", 389); err != nil {
		t.Fatalf("AllowHost: %v", err)
	}
	hosts := s.AllowedHosts()
	if len(hosts) != 1 {
		t.Fatalf("AllowedHosts len = %d, want 1", len(hosts))
	}
	hosts[0] = "mutated"
	if got := s.AllowedHosts()[0]; got != "dir.example:389" {
		t.Fatalf("allowlist mutated through returned slice: %q", got)
	}
}

func TestScreenAcceptsAllowlistedHost(t *testing.T) {
	s := newScreener(t)
	if err := s.AllowHost("dir.example", 10636); err != nil {
		t.Fatalf("AllowHost: %v", err)
	}
	ref, err := s.Screen("ldaps://dir.example:10636/ou=people")
	if err != nil {
		t.Fatalf("Screen: %v", err)
	}
	if ref.Scheme != impl.SchemeLDAPS {
		t.Fatalf("Scheme = %q, want ldaps", ref.Scheme)
	}
	if ref.Host != "dir.example" {
		t.Fatalf("Host = %q, want dir.example", ref.Host)
	}
	if ref.Port != 10636 {
		t.Fatalf("Port = %d, want 10636", ref.Port)
	}
	if ref.Name != "ou=people" {
		t.Fatalf("Name = %q, want ou=people", ref.Name)
	}
	rec := s.Audit()
	if len(rec) != 1 || !rec[0].Allowed {
		t.Fatalf("audit = %+v, want one allowed record", rec)
	}
}

func TestScreenRejectsUnknownHost(t *testing.T) {
	s := newScreener(t)
	if err := s.AllowHost("dir.example", 389); err != nil {
		t.Fatalf("AllowHost: %v", err)
	}
	if _, err := s.Screen("ldap://evil.example/ou=x"); !errors.Is(err, impl.ErrHostNotAllowed) {
		t.Fatalf("err = %v, want ErrHostNotAllowed", err)
	}
}

func TestScreenRejectsPortMismatch(t *testing.T) {
	s := newScreener(t)
	if err := s.AllowHost("dir.example", 389); err != nil {
		t.Fatalf("AllowHost: %v", err)
	}
	if _, err := s.Screen("ldap://dir.example:10636/ou=x"); !errors.Is(err, impl.ErrHostNotAllowed) {
		t.Fatalf("err = %v, want ErrHostNotAllowed", err)
	}
}

func TestScreenFillsDefaultPort(t *testing.T) {
	s := newScreener(t)
	if err := s.AllowHost("dir.example", 389); err != nil {
		t.Fatalf("AllowHost: %v", err)
	}
	if err := s.AllowHost("secure.example", 636); err != nil {
		t.Fatalf("AllowHost: %v", err)
	}
	plain, err := s.Screen("ldap://dir.example/ou=x")
	if err != nil {
		t.Fatalf("Screen ldap: %v", err)
	}
	if plain.Port != 389 {
		t.Fatalf("ldap default port = %d, want 389", plain.Port)
	}
	if plain.Name != "ou=x" {
		t.Fatalf("Name = %q, want ou=x", plain.Name)
	}
	secure, err := s.Screen("ldaps://secure.example/ou=y")
	if err != nil {
		t.Fatalf("Screen ldaps: %v", err)
	}
	if secure.Port != 636 {
		t.Fatalf("ldaps default port = %d, want 636", secure.Port)
	}
}

func TestAuditOrderAndCopy(t *testing.T) {
	s := newScreener(t)
	if err := s.AllowHost("dir.example", 389); err != nil {
		t.Fatalf("AllowHost: %v", err)
	}
	if _, err := s.Screen("ldap://dir.example/ou=a"); err != nil {
		t.Fatalf("Screen allowed: %v", err)
	}
	if _, err := s.Screen("ldap://evil.example/ou=b"); !errors.Is(err, impl.ErrHostNotAllowed) {
		t.Fatalf("Screen denied err = %v, want ErrHostNotAllowed", err)
	}
	if got := s.Len(); got != 2 {
		t.Fatalf("Len = %d, want 2", got)
	}
	rec := s.Audit()
	if len(rec) != 2 {
		t.Fatalf("Audit len = %d, want 2", len(rec))
	}
	if !rec[0].Allowed || rec[0].Host != "dir.example" {
		t.Fatalf("record 0 = %+v", rec[0])
	}
	if rec[1].Allowed || rec[1].Host != "evil.example" {
		t.Fatalf("record 1 = %+v", rec[1])
	}
	rec[0].Host = "mutated"
	if got := s.Audit()[0].Host; got != "dir.example" {
		t.Fatalf("audit mutated through returned slice: %q", got)
	}
}

func TestParseSchemeSplits(t *testing.T) {
	s := newScreener(t)
	scheme, rest, err := s.ParseScheme("ldap://dir.example/ou=x")
	if err != nil {
		t.Fatalf("ParseScheme: %v", err)
	}
	if scheme != impl.SchemeLDAP {
		t.Fatalf("scheme = %q, want ldap", scheme)
	}
	if rest != "dir.example/ou=x" {
		t.Fatalf("rest = %q, want dir.example/ou=x", rest)
	}
	if _, _, err := s.ParseScheme(""); !errors.Is(err, impl.ErrEmptyName) {
		t.Fatalf("ParseScheme empty err = %v, want ErrEmptyName", err)
	}
	if _, _, err := s.ParseScheme("dir.example/ou=x"); !errors.Is(err, impl.ErrSchemeNotAllowed) {
		t.Fatalf("ParseScheme no separator err = %v, want ErrSchemeNotAllowed", err)
	}
}

func TestLenAndResetAudit(t *testing.T) {
	s := newScreener(t)
	s.Screen("")
	s.Screen("   ")
	s.Screen("noscheme")
	if got := s.Len(); got != 3 {
		t.Fatalf("Len = %d, want 3", got)
	}
	s.ResetAudit()
	if got := s.Len(); got != 0 {
		t.Fatalf("Len after reset = %d, want 0", got)
	}
	if got := len(s.Audit()); got != 0 {
		t.Fatalf("Audit len after reset = %d, want 0", got)
	}
}

func TestLookupRefAndSchemeString(t *testing.T) {
	ref := impl.LookupRef{Scheme: impl.SchemeLDAP, Host: "h.example", Port: 389, Name: "ou=x"}
	if got := ref.String(); got != "ldap://h.example:389/ou=x" {
		t.Fatalf("LookupRef.String() = %q", got)
	}
	if got := impl.SchemeLDAP.String(); got != "ldap" {
		t.Fatalf("SchemeLDAP.String() = %q", got)
	}
	if got := impl.SchemeLDAPS.String(); got != "ldaps" {
		t.Fatalf("SchemeLDAPS.String() = %q", got)
	}
}
