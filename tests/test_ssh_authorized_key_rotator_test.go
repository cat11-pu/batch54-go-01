package task

import (
	"bytes"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-d-29"
)

const (
	blobA = "AAAAC3NzaC1lZDI1NTE5AAAAIKq7"
	blobB = "AAAAC3NzaC1lZDI1NTE5AAAAIAA0"
	blobC = "AAAAC3NzaC1lZDI1NTE5AAAAIAA1"
	blobD = "AAAAC3NzaC1lZDI1NTE5AAAAIAA2"
)

func parseKeys(t *testing.T, r *impl.KeyRotation, raw string) []impl.AuthorizedKey {
	t.Helper()
	keys, err := r.ParseKeys([]byte(raw))
	if err != nil {
		t.Fatalf("parse keys: %v", err)
	}
	if len(keys) == 0 {
		t.Fatalf("parse returned no keys")
	}
	return keys
}

func TestParseKeysSingleLine(t *testing.T) {
	r := impl.NewKeyRotation(2048)
	keys := parseKeys(t, r, "ssh-ed25519 "+blobA+" alice@laptop\n")
	if len(keys) != 1 {
		t.Fatalf("keys = %d, want 1", len(keys))
	}
	k := keys[0]
	if k.Algorithm != "ssh-ed25519" {
		t.Fatalf("algorithm = %q", k.Algorithm)
	}
	if k.Comment != "alice@laptop" {
		t.Fatalf("comment = %q", k.Comment)
	}
	if len(k.Blob) == 0 {
		t.Fatalf("blob is empty")
	}
	if k.Fingerprint == "" {
		t.Fatalf("fingerprint is empty")
	}
}

func TestParseKeysSkipsBlankAndCommentLines(t *testing.T) {
	r := impl.NewKeyRotation(2048)
	keys := parseKeys(t, r, "# 运维公钥\n\nssh-ed25519 "+blobA+" alice@laptop\n\n")
	if len(keys) != 1 {
		t.Fatalf("keys = %d, want 1", len(keys))
	}
}

func TestParseKeysRejectsMalformedLine(t *testing.T) {
	r := impl.NewKeyRotation(2048)
	if _, err := r.ParseKeys([]byte("ssh-ed25519\n")); !errors.Is(err, impl.ErrInvalidKey) {
		t.Fatalf("single field: want ErrInvalidKey, got %v", err)
	}
	if _, err := r.ParseKeys([]byte("ssh-ed25519 !!!not-base64 alice\n")); !errors.Is(err, impl.ErrInvalidKey) {
		t.Fatalf("bad blob: want ErrInvalidKey, got %v", err)
	}
}

func TestParseKeysEnforcesEntryLimit(t *testing.T) {
	r := impl.NewKeyRotation(3)
	raw := strings.Join([]string{
		"ssh-ed25519 AAAA a",
		"ssh-ed25519 AAAB b",
		"ssh-ed25519 AAAC c",
		"ssh-ed25519 AAAD d",
	}, "\n")
	if _, err := r.ParseKeys([]byte(raw)); !errors.Is(err, impl.ErrTooManyKeys) {
		t.Fatalf("want ErrTooManyKeys, got %v", err)
	}
}

func TestParseKeysFingerprintStableAcrossParses(t *testing.T) {
	r := impl.NewKeyRotation(2048)
	raw := "ssh-ed25519 " + blobA + " alice@laptop\n"
	first := parseKeys(t, r, raw)
	second := parseKeys(t, r, raw)
	if first[0].Fingerprint == "" || first[0].Fingerprint != second[0].Fingerprint {
		t.Fatalf("fingerprints differ: %q vs %q", first[0].Fingerprint, second[0].Fingerprint)
	}
}

func TestRotateProducesPlanWithNewKey(t *testing.T) {
	r := impl.NewKeyRotation(8)
	cur := []impl.AuthorizedKey{{Algorithm: "ssh-ed25519", Blob: []byte{1, 2, 3}, Comment: "old"}}
	next := impl.AuthorizedKey{Algorithm: "ssh-ed25519", Blob: []byte{4, 5, 6}, Comment: "new"}
	plan, err := r.Rotate(cur, next, time.Hour)
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if len(plan.Keys) != 2 {
		t.Fatalf("plan keys = %d, want 2", len(plan.Keys))
	}
	if plan.Added == "" {
		t.Fatalf("plan added fingerprint is empty")
	}
	if plan.Overlap != time.Hour {
		t.Fatalf("overlap = %v, want 1h", plan.Overlap)
	}
	if plan.ApplyAt.IsZero() {
		t.Fatalf("apply time is zero")
	}
}

func TestRotateRejectsZeroOverlap(t *testing.T) {
	r := impl.NewKeyRotation(8)
	next := impl.AuthorizedKey{Algorithm: "ssh-ed25519", Blob: []byte{4, 5, 6}}
	if _, err := r.Rotate(nil, next, 0); !errors.Is(err, impl.ErrInvalidOverlap) {
		t.Fatalf("want ErrInvalidOverlap, got %v", err)
	}
}

func TestRotateEnforcesCapacity(t *testing.T) {
	r := impl.NewKeyRotation(2)
	cur := []impl.AuthorizedKey{
		{Algorithm: "ssh-ed25519", Blob: []byte{1}},
		{Algorithm: "ssh-ed25519", Blob: []byte{2}},
	}
	next := impl.AuthorizedKey{Algorithm: "ssh-ed25519", Blob: []byte{3}}
	if _, err := r.Rotate(cur, next, time.Hour); !errors.Is(err, impl.ErrTooManyKeys) {
		t.Fatalf("want ErrTooManyKeys, got %v", err)
	}
}

func TestRotateRejectsInvalidKey(t *testing.T) {
	r := impl.NewKeyRotation(8)
	if _, err := r.Rotate(nil, impl.AuthorizedKey{Blob: []byte{1}}, time.Hour); !errors.Is(err, impl.ErrInvalidKey) {
		t.Fatalf("missing algorithm: want ErrInvalidKey, got %v", err)
	}
	if _, err := r.Rotate(nil, impl.AuthorizedKey{Algorithm: "ssh-ed25519"}, time.Hour); !errors.Is(err, impl.ErrInvalidKey) {
		t.Fatalf("missing blob: want ErrInvalidKey, got %v", err)
	}
}

func TestCommitReturnsPlanKeys(t *testing.T) {
	r := impl.NewKeyRotation(8)
	plan := impl.Plan{Keys: []impl.AuthorizedKey{
		{Algorithm: "ssh-ed25519", Blob: []byte{1}, Comment: "a", Fingerprint: "SHA256:aaa"},
		{Algorithm: "ssh-ed25519", Blob: []byte{2}, Comment: "b", Fingerprint: "SHA256:bbb"},
	}}
	keys, err := r.Commit(plan)
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("keys = %d, want 2", len(keys))
	}
	if keys[0].Fingerprint != "SHA256:aaa" || keys[1].Fingerprint != "SHA256:bbb" {
		t.Fatalf("fingerprints = %q,%q", keys[0].Fingerprint, keys[1].Fingerprint)
	}
}

func TestPublishSortsByFingerprint(t *testing.T) {
	r := impl.NewKeyRotation(8)
	keys := []impl.AuthorizedKey{
		{Algorithm: "ssh-ed25519", Blob: []byte{7, 7, 7}, Comment: "c1"},
		{Algorithm: "ssh-ed25519", Blob: []byte{1, 1, 1}, Comment: "c2"},
		{Algorithm: "ssh-ed25519", Blob: []byte{4, 4, 4}, Comment: "c3"},
	}
	type entry struct {
		fp      string
		comment string
	}
	ordered := make([]entry, 0, len(keys))
	for _, k := range keys {
		fp := r.Fingerprint(k.Blob)
		if fp == "" {
			t.Fatalf("fingerprint of %v is empty", k.Blob)
		}
		ordered = append(ordered, entry{fp: string(fp), comment: k.Comment})
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].fp < ordered[j].fp })

	var buf bytes.Buffer
	if err := r.Publish(&buf, keys); err != nil {
		t.Fatalf("publish: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 3 in %q", len(lines), buf.String())
	}
	for i, line := range lines {
		if !strings.Contains(line, ordered[i].comment) {
			t.Fatalf("line %d = %q, want comment %q", i, line, ordered[i].comment)
		}
	}
}

func TestPublishPreservesComments(t *testing.T) {
	r := impl.NewKeyRotation(8)
	keys := []impl.AuthorizedKey{{
		Options:   []string{`command="id"`},
		Algorithm: "ssh-ed25519",
		Blob:      []byte{1, 2, 3},
		Comment:   "alice@laptop",
	}}
	var buf bytes.Buffer
	if err := r.Publish(&buf, keys); err != nil {
		t.Fatalf("publish: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "alice@laptop") {
		t.Fatalf("output %q lost comment", out)
	}
	if !strings.Contains(out, `command="id"`) {
		t.Fatalf("output %q lost options", out)
	}
}

func TestVerifyFindsPinnedFingerprint(t *testing.T) {
	r := impl.NewKeyRotation(2048)
	raw := []byte("ssh-ed25519 " + blobA + " alice@laptop\n")
	keys := parseKeys(t, r, string(raw))
	fp := keys[0].Fingerprint
	ok, found, err := r.Verify(raw, fp)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !ok || found != fp {
		t.Fatalf("verify = %v,%q want true,%q", ok, found, fp)
	}
}

func TestVerifyMissingFingerprintReturnsFalse(t *testing.T) {
	r := impl.NewKeyRotation(2048)
	raw := []byte("ssh-ed25519 " + blobA + " alice@laptop\n")
	ok, _, err := r.Verify(raw, impl.Fingerprint("SHA256:not-present"))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if ok {
		t.Fatalf("verify reported match for absent fingerprint")
	}
}

func TestExpireDropsOldKeyAfterOverlap(t *testing.T) {
	r := impl.NewKeyRotation(8)
	base := time.Unix(1700000000, 0)
	oldKey := impl.AuthorizedKey{Algorithm: "ssh-ed25519", Blob: []byte{1}, Comment: "old", Fingerprint: "SHA256:old"}
	newKey := impl.AuthorizedKey{Algorithm: "ssh-ed25519", Blob: []byte{2}, Comment: "new", Fingerprint: "SHA256:new"}
	plan := impl.Plan{Keys: []impl.AuthorizedKey{oldKey, newKey}, Added: "SHA256:new", ApplyAt: base, Overlap: time.Hour}

	before, err := r.Expire(plan, base.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("expire before: %v", err)
	}
	if len(before) != 2 {
		t.Fatalf("before overlap end = %d keys, want 2", len(before))
	}
	after, err := r.Expire(plan, base.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("expire after: %v", err)
	}
	if len(after) != 1 {
		t.Fatalf("after overlap end = %d keys, want 1", len(after))
	}
	if after[0].Fingerprint != "SHA256:new" {
		t.Fatalf("remaining = %q, want SHA256:new", after[0].Fingerprint)
	}
}
