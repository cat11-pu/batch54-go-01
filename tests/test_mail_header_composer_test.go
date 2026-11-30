package task

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	impl "gsb/batch54-go-safety-b-14"
)

func header(name, value string) impl.MailHeader {
	return impl.MailHeader{Name: name, Value: value}
}

func TestComposeFromOnly(t *testing.T) {
	out, err := impl.Compose(impl.MailMessage{
		Headers: []impl.MailHeader{header("From", "alice@example.com")},
		Body:    "hi\n",
	})
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	if got, want := string(out), "From: alice@example.com\r\n\r\nhi\n"; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

func TestComposePreservesHeaderOrder(t *testing.T) {
	out, err := impl.Compose(impl.MailMessage{
		Headers: []impl.MailHeader{
			header("Subject", "status"),
			header("From", "alice@example.com"),
			header("To", "bob@example.com"),
		},
		Body: "body",
	})
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	s := string(out)
	iSubject := strings.Index(s, "Subject: status\r\n")
	iFrom := strings.Index(s, "From: alice@example.com\r\n")
	iTo := strings.Index(s, "To: bob@example.com\r\n")
	if iSubject < 0 || iFrom < 0 || iTo < 0 {
		t.Fatalf("missing header line in %q", s)
	}
	if !(iSubject < iFrom && iFrom < iTo) {
		t.Fatalf("headers out of order: %q", s)
	}
}

func TestComposeDropsBccHeader(t *testing.T) {
	out, err := impl.Compose(impl.MailMessage{
		Headers: []impl.MailHeader{
			header("From", "alice@example.com"),
			header("Bcc", "victim@example.com"),
		},
		Body: "hello",
	})
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	if got, want := string(out), "From: alice@example.com\r\n\r\nhello"; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

func TestComposeRejectsMissingFrom(t *testing.T) {
	_, err := impl.Compose(impl.MailMessage{
		Headers: []impl.MailHeader{header("Subject", "hi")},
		Body:    "x",
	})
	if !errors.Is(err, impl.ErrMissingFrom) {
		t.Fatalf("err = %v, want ErrMissingFrom", err)
	}
}

func TestComposeReserializesAddressHeader(t *testing.T) {
	out, err := impl.Compose(impl.MailMessage{
		Headers: []impl.MailHeader{
			header("From", "alice@example.com"),
			header("To", "Bob <bob@example.com>"),
		},
		Body: "hello",
	})
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	want := "From: alice@example.com\r\nTo: Bob <bob@example.com>\r\n\r\nhello"
	if got := string(out); got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

func TestValidateValueAcceptsPlainText(t *testing.T) {
	if err := impl.ValidateValue("Subject", "hello"); err != nil {
		t.Fatalf("ValidateValue err = %v, want nil", err)
	}
}

func TestValidateValueRejectsEmptyName(t *testing.T) {
	if err := impl.ValidateValue("", "x"); !errors.Is(err, impl.ErrBadHeaderName) {
		t.Fatalf("ValidateValue err = %v, want ErrBadHeaderName", err)
	}
}

func TestValidateValueRejectsNameWithSpace(t *testing.T) {
	if err := impl.ValidateValue("X Bad", "x"); !errors.Is(err, impl.ErrBadHeaderName) {
		t.Fatalf("ValidateValue err = %v, want ErrBadHeaderName", err)
	}
}

func TestParseAddressListBareAddress(t *testing.T) {
	addrs, err := impl.ParseAddressList("bob@example.com")
	if err != nil {
		t.Fatalf("ParseAddressList: %v", err)
	}
	if len(addrs) != 1 {
		t.Fatalf("got %d addresses, want 1", len(addrs))
	}
	if addrs[0].Name != "" || addrs[0].Value != "bob@example.com" {
		t.Fatalf("address = %+v", addrs[0])
	}
}

func TestParseAddressListNamedAddress(t *testing.T) {
	addrs, err := impl.ParseAddressList("Bob <bob@example.com>")
	if err != nil {
		t.Fatalf("ParseAddressList: %v", err)
	}
	if len(addrs) != 1 {
		t.Fatalf("got %d addresses, want 1", len(addrs))
	}
	if addrs[0].Name != "Bob" {
		t.Fatalf("display name = %q, want Bob", addrs[0].Name)
	}
	if addrs[0].Value != "bob@example.com" {
		t.Fatalf("addr-spec = %q, want bob@example.com", addrs[0].Value)
	}
}

func TestParseAddressListMultiple(t *testing.T) {
	addrs, err := impl.ParseAddressList("a@x.com, b@y.com")
	if err != nil {
		t.Fatalf("ParseAddressList: %v", err)
	}
	if len(addrs) != 2 {
		t.Fatalf("got %d addresses, want 2", len(addrs))
	}
	if addrs[0].Value != "a@x.com" || addrs[1].Value != "b@y.com" {
		t.Fatalf("addresses = %+v", addrs)
	}
}

func TestEncodeWordUsesBase64UTF8(t *testing.T) {
	word := impl.EncodeWord("你好")
	if !strings.HasPrefix(word, "=?UTF-8?B?") || !strings.HasSuffix(word, "?=") {
		t.Fatalf("encoded word = %q", word)
	}
	payload := strings.TrimSuffix(strings.TrimPrefix(word, "=?UTF-8?B?"), "?=")
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("payload %q: %v", payload, err)
	}
	if string(raw) != "你好" {
		t.Fatalf("decoded = %q, want 你好", string(raw))
	}
}

func TestEncodeWordKeepsASCII(t *testing.T) {
	if got := impl.EncodeWord("hello"); got != "hello" {
		t.Fatalf("EncodeWord(hello) = %q", got)
	}
}

func TestFoldKeepsShortLine(t *testing.T) {
	lines, err := impl.Fold("Subject: hi", 78)
	if err != nil {
		t.Fatalf("Fold: %v", err)
	}
	if len(lines) != 1 || lines[0] != "Subject: hi" {
		t.Fatalf("lines = %#v", lines)
	}
}

func TestFoldRejectsTinyLimit(t *testing.T) {
	if _, err := impl.Fold("Subject: hi", 10); !errors.Is(err, impl.ErrInvalidLimit) {
		t.Fatalf("Fold err = %v, want ErrInvalidLimit", err)
	}
}
