package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch54-go-safety-b-02"
)

func TestRegisterRejectsEmptyClientID(t *testing.T) {
	reg := impl.NewRegistry()
	err := reg.Register("", []string{"https://app.example.com/cb"})
	if !errors.Is(err, impl.ErrEmptyClientID) {
		t.Fatalf("want ErrEmptyClientID, got %v", err)
	}
}

func TestRegisterRejectsEmptyList(t *testing.T) {
	reg := impl.NewRegistry()
	if err := reg.Register("web", nil); !errors.Is(err, impl.ErrEmptyRedirectList) {
		t.Fatalf("nil list: want ErrEmptyRedirectList, got %v", err)
	}
	if err := reg.Register("web", []string{}); !errors.Is(err, impl.ErrEmptyRedirectList) {
		t.Fatalf("empty list: want ErrEmptyRedirectList, got %v", err)
	}
}

func TestRegisterRejectsTooManyURIs(t *testing.T) {
	reg := impl.NewRegistry()
	uris := make([]string, 33)
	for i := range uris {
		uris[i] = fmt.Sprintf("https://app.example.com/cb%d", i)
	}
	if err := reg.Register("web", uris); !errors.Is(err, impl.ErrTooManyRedirects) {
		t.Fatalf("want ErrTooManyRedirects, got %v", err)
	}
	if _, _, err := reg.Match("web", "https://app.example.com/cb0"); !errors.Is(err, impl.ErrUnknownClient) {
		t.Fatalf("rejected registration leaked a client: %v", err)
	}
}

func TestRegisterRejectsRelativeURI(t *testing.T) {
	reg := impl.NewRegistry()
	if err := reg.Register("web", []string{"/cb"}); !errors.Is(err, impl.ErrInvalidURI) {
		t.Fatalf("want ErrInvalidURI, got %v", err)
	}
}

func TestRegisterRejectsQueryOrFragment(t *testing.T) {
	reg := impl.NewRegistry()
	for _, uri := range []string{
		"https://app.example.com/cb?state=1",
		"https://app.example.com/cb#frag",
	} {
		if err := reg.Register("web", []string{uri}); !errors.Is(err, impl.ErrURIHasQueryAndFragment) {
			t.Fatalf("uri %q: want ErrURIHasQueryAndFragment, got %v", uri, err)
		}
	}
}

func TestRegisterRejectsDuplicateURIs(t *testing.T) {
	reg := impl.NewRegistry()
	err := reg.Register("web", []string{
		"https://app.example.com/cb",
		"https://app.example.com/cb",
	})
	if !errors.Is(err, impl.ErrDuplicateRedirect) {
		t.Fatalf("want ErrDuplicateRedirect, got %v", err)
	}
}

func TestRegisterKeepsOldSnapshotOnError(t *testing.T) {
	reg := impl.NewRegistry()
	const uri = "https://app.example.com/cb"
	if err := reg.Register("web", []string{uri}); err != nil {
		t.Fatalf("initial Register: %v", err)
	}
	err := reg.Register("web", []string{"https://app.example.com/next", "not a uri"})
	if !errors.Is(err, impl.ErrInvalidURI) {
		t.Fatalf("bad re-register: want ErrInvalidURI, got %v", err)
	}
	redirect, verdict, err := reg.Match("web", uri)
	if err != nil {
		t.Fatalf("Match after failed register: %v", err)
	}
	if !verdict.Allowed || verdict.Reason != "allow" {
		t.Fatalf("verdict = %+v, want allow", verdict)
	}
	if redirect.URI != uri {
		t.Fatalf("redirect.URI = %q, want %q", redirect.URI, uri)
	}
}

func TestNormalizeLowercasesSchemeAndHost(t *testing.T) {
	normalized, err := impl.Normalize("HTTPS://App.Example.COM/Cb")
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if normalized.Scheme != "https" {
		t.Fatalf("scheme = %q, want https", normalized.Scheme)
	}
	if normalized.Host != "app.example.com" {
		t.Fatalf("host = %q, want app.example.com", normalized.Host)
	}
	if normalized.Port != "" {
		t.Fatalf("port = %q, want empty", normalized.Port)
	}
	if normalized.Path != "/Cb" {
		t.Fatalf("path = %q, want /Cb", normalized.Path)
	}
}

func TestNormalizeRejectsMalformed(t *testing.T) {
	for _, raw := range []string{"https://", "://missing-scheme", "not a uri"} {
		if _, err := impl.Normalize(raw); !errors.Is(err, impl.ErrInvalidURI) {
			t.Fatalf("raw %q: want ErrInvalidURI, got %v", raw, err)
		}
	}
}

func TestMatchExactURIAllowed(t *testing.T) {
	reg := impl.NewRegistry()
	const uri = "https://app.example.com/cb"
	if err := reg.Register("web", []string{uri}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	redirect, verdict, err := reg.Match("web", uri)
	if err != nil {
		t.Fatalf("Match: %v", err)
	}
	if !verdict.Allowed || verdict.Reason != "allow" {
		t.Fatalf("verdict = %+v, want allow", verdict)
	}
	if redirect.ClientID != "web" || redirect.URI != uri {
		t.Fatalf("redirect = %+v, want clientID web uri %q", redirect, uri)
	}
	if redirect.Host != "app.example.com" || redirect.Path != "/cb" {
		t.Fatalf("redirect components = %+v", redirect)
	}
}

func TestMatchUnknownClient(t *testing.T) {
	reg := impl.NewRegistry()
	if _, _, err := reg.Match("ghost", "https://app.example.com/cb"); !errors.Is(err, impl.ErrUnknownClient) {
		t.Fatalf("want ErrUnknownClient, got %v", err)
	}
}

func TestMatchSchemeMismatch(t *testing.T) {
	reg := impl.NewRegistry()
	if err := reg.Register("web", []string{"https://app.example.com/cb"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	_, verdict, err := reg.Match("web", "http://app.example.com/cb")
	if err != nil {
		t.Fatalf("Match: %v", err)
	}
	if verdict.Allowed {
		t.Fatal("http downgrade was allowed")
	}
	if verdict.Reason != "scheme_mismatch" {
		t.Fatalf("reason = %q, want scheme_mismatch", verdict.Reason)
	}
}

func TestMatchPortMismatch(t *testing.T) {
	reg := impl.NewRegistry()
	if err := reg.Register("web", []string{"https://app.example.com/cb"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	_, verdict, err := reg.Match("web", "https://app.example.com:8443/cb")
	if err != nil {
		t.Fatalf("Match: %v", err)
	}
	if verdict.Allowed {
		t.Fatal("unexpected port was allowed")
	}
	if verdict.Reason != "port_mismatch" {
		t.Fatalf("reason = %q, want port_mismatch", verdict.Reason)
	}
}

func TestAuditRecordsDecisionsInOrder(t *testing.T) {
	reg := impl.NewRegistry()
	const uri = "https://app.example.com/cb"
	if err := reg.Register("web", []string{uri}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, _, err := reg.Match("web", uri); err != nil {
		t.Fatalf("allow Match: %v", err)
	}
	if _, _, err := reg.Match("web", "http://app.example.com/cb"); err != nil {
		t.Fatalf("deny Match: %v", err)
	}
	records := reg.Audit()
	if len(records) != 2 {
		t.Fatalf("Audit len = %d, want 2", len(records))
	}
	if records[0].ClientID != "web" || records[0].Raw != uri || !records[0].Allowed || records[0].Reason != "allow" {
		t.Fatalf("record[0] = %+v", records[0])
	}
	if records[1].Allowed || records[1].Reason != "scheme_mismatch" {
		t.Fatalf("record[1] = %+v", records[1])
	}
}

func TestMatchConcurrentWithRegister(t *testing.T) {
	reg := impl.NewRegistry()
	const uri = "https://app.example.com/cb"
	if err := reg.Register("web", []string{uri}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	const workers = 8
	const rounds = 25
	var wg sync.WaitGroup
	errs := make(chan error, workers+1)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				_, verdict, err := reg.Match("web", uri)
				if err != nil {
					errs <- fmt.Errorf("match: %w", err)
					return
				}
				if !verdict.Allowed || verdict.Reason != "allow" {
					errs <- fmt.Errorf("verdict = %+v", verdict)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			if err := reg.Register("web", []string{uri}); err != nil {
				errs <- fmt.Errorf("register: %w", err)
				return
			}
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent access: %v", err)
	}
}
