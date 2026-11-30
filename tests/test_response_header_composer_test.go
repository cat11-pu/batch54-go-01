package task

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-b-15"
)

func newResponse(t *testing.T) *impl.Response {
	t.Helper()
	r, err := impl.NewResponse(200, "OK")
	if err != nil {
		t.Fatalf("NewResponse: %v", err)
	}
	if r == nil {
		t.Fatalf("NewResponse returned nil")
	}
	return r
}

func TestNewResponseRejectsInvalidStatus(t *testing.T) {
	for _, status := range []int{0, 99, 600} {
		if _, err := impl.NewResponse(status, "OK"); !errors.Is(err, impl.ErrInvalidStatus) {
			t.Fatalf("NewResponse(%d) err = %v, want ErrInvalidStatus", status, err)
		}
	}
}

func TestNewResponseRejectsEmptyReason(t *testing.T) {
	if _, err := impl.NewResponse(200, ""); !errors.Is(err, impl.ErrIllegalReason) {
		t.Fatalf("err = %v, want ErrIllegalReason", err)
	}
}

func TestNewResponseRejectsLongReason(t *testing.T) {
	if _, err := impl.NewResponse(200, strings.Repeat("a", 65)); !errors.Is(err, impl.ErrIllegalReason) {
		t.Fatalf("err = %v, want ErrIllegalReason", err)
	}
}

func TestSetRejectsEmptyName(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("", "1"); !errors.Is(err, impl.ErrIllegalHeaderName) {
		t.Fatalf("err = %v, want ErrIllegalHeaderName", err)
	}
}

func TestSetRejectsOverlongValue(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("X-Trace", strings.Repeat("a", 1025)); !errors.Is(err, impl.ErrIllegalHeaderValue) {
		t.Fatalf("err = %v, want ErrIllegalHeaderValue", err)
	}
}

func TestSetKeepsValueBytes(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("X-Trace", "  spaced  "); err != nil {
		t.Fatalf("Set: %v", err)
	}
	lines, err := r.HeaderLines()
	if err != nil {
		t.Fatalf("HeaderLines: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("HeaderLines len = %d, want 1", len(lines))
	}
	if lines[0].Name != "X-Trace" || lines[0].Value != "  spaced  " {
		t.Fatalf("line = %+v", lines[0])
	}
}

func TestSetRejectsDuplicateHeader(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("X-Trace", "1"); err != nil {
		t.Fatalf("first Set: %v", err)
	}
	if err := r.Set("X-Trace", "2"); !errors.Is(err, impl.ErrDuplicateHeader) {
		t.Fatalf("second Set err = %v, want ErrDuplicateHeader", err)
	}
}

func TestSetEnforcesHeaderCountLimit(t *testing.T) {
	r := newResponse(t)
	for i := 0; i < 64; i++ {
		if err := r.Set("X-H"+strconv.Itoa(i), "1"); err != nil {
			t.Fatalf("Set %d: %v", i, err)
		}
	}
	if err := r.Set("X-H64", "1"); !errors.Is(err, impl.ErrHeaderLimit) {
		t.Fatalf("65th Set err = %v, want ErrHeaderLimit", err)
	}
}

func TestHeaderLinesOrderAndCopy(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("X-A", "1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := r.Set("X-B", "2"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	lines, err := r.HeaderLines()
	if err != nil {
		t.Fatalf("HeaderLines: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("HeaderLines len = %d, want 2", len(lines))
	}
	if lines[0].Name != "X-A" || lines[1].Name != "X-B" {
		t.Fatalf("order = %+v", lines)
	}
	lines[0].Value = "mutated"
	again, err := r.HeaderLines()
	if err != nil {
		t.Fatalf("HeaderLines: %v", err)
	}
	if again[0].Value != "1" {
		t.Fatalf("headers mutated through returned slice: %+v", again[0])
	}
}

func TestAddCookieAppendsSetCookieLine(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("Content-Type", "text/plain"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := r.AddCookie(impl.Cookie{Name: "sid", Value: "abc", Path: "/", HttpOnly: true}); err != nil {
		t.Fatalf("AddCookie: %v", err)
	}
	lines, err := r.HeaderLines()
	if err != nil {
		t.Fatalf("HeaderLines: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("HeaderLines len = %d, want 2", len(lines))
	}
	last := lines[1]
	if last.Name != "Set-Cookie" {
		t.Fatalf("cookie line name = %q, want Set-Cookie", last.Name)
	}
	if last.Value != "sid=abc; Path=/; HttpOnly" {
		t.Fatalf("cookie line value = %q", last.Value)
	}
}

func TestWriteToSerializesResponse(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("X-A", "1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	var buf bytes.Buffer
	n, err := r.WriteTo(&buf)
	if err != nil {
		t.Fatalf("WriteTo: %v", err)
	}
	want := "HTTP/1.1 200 OK\r\nX-A: 1\r\n\r\n"
	if got := buf.String(); got != want {
		t.Fatalf("wire = %q, want %q", got, want)
	}
	if n != int64(len(want)) {
		t.Fatalf("n = %d, want %d", n, len(want))
	}
}

func TestValidateTokenEmptyAndPlain(t *testing.T) {
	if err := impl.ValidateToken(""); !errors.Is(err, impl.ErrIllegalHeaderName) {
		t.Fatalf("ValidateToken empty err = %v, want ErrIllegalHeaderName", err)
	}
	if err := impl.ValidateToken("X-Trace"); err != nil {
		t.Fatalf("ValidateToken(X-Trace) err = %v, want nil", err)
	}
}

func TestHeaderLineString(t *testing.T) {
	line := impl.HeaderLine{Name: "X-A", Value: "1"}
	if got := line.String(); got != "X-A: 1" {
		t.Fatalf("HeaderLine.String() = %q", got)
	}
}

func TestDelRemovesHeader(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("X-A", "1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := r.Set("X-B", "2"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := r.Del("X-A"); err != nil {
		t.Fatalf("Del: %v", err)
	}
	if got := r.Len(); got != 1 {
		t.Fatalf("Len = %d, want 1", got)
	}
	lines, err := r.HeaderLines()
	if err != nil {
		t.Fatalf("HeaderLines: %v", err)
	}
	if len(lines) != 1 || lines[0].Name != "X-B" {
		t.Fatalf("remaining lines = %+v", lines)
	}
	if err := r.Del("X-Z"); err != nil {
		t.Fatalf("Del absent err = %v, want nil", err)
	}
}

func TestLenAndReset(t *testing.T) {
	r := newResponse(t)
	if err := r.Set("X-A", "1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := r.Set("X-B", "2"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got := r.Len(); got != 2 {
		t.Fatalf("Len = %d, want 2", got)
	}
	r.Reset()
	if got := r.Len(); got != 0 {
		t.Fatalf("Len after reset = %d, want 0", got)
	}
	lines, err := r.HeaderLines()
	if err != nil {
		t.Fatalf("HeaderLines: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("HeaderLines after reset = %+v", lines)
	}
	if got := r.Status(); got != 200 {
		t.Fatalf("Status = %d, want 200", got)
	}
	if got := r.Reason(); got != "OK" {
		t.Fatalf("Reason = %q, want OK", got)
	}
}
