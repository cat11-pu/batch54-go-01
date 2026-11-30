package task

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-a-15"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time { return c.now }

func newVault() (*impl.RecoveryVault, *testClock) {
	clk := &testClock{now: time.Date(2026, 11, 2, 16, 0, 0, 0, time.UTC)}
	return impl.NewRecoveryVault(clk.Now), clk
}

var codePattern = regexp.MustCompile(`^[A-Z2-7]{5}-[A-Z2-7]{5}$`)

func normalize(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(code, "-", ""), " ", ""))
}

func unknownCode(t *testing.T, codes []impl.RecoveryCode) string {
	t.Helper()
	seen := map[string]bool{}
	for _, c := range codes {
		seen[normalize(c.Code)] = true
	}
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	raw := []byte(normalize(codes[0].Code))
	for i := 0; i < len(alphabet); i++ {
		raw[len(raw)-1] = alphabet[i]
		candidate := string(raw)
		if !seen[candidate] {
			return candidate[:5] + "-" + candidate[5:]
		}
	}
	t.Fatalf("failed to build an unknown code")
	return ""
}

func TestGenerateBatchSizeAndFormat(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(codes) != 3 {
		t.Fatalf("want 3 codes, got %d", len(codes))
	}
	if got := vault.Batch("u1"); got != 1 {
		t.Fatalf("want batch 1, got %d", got)
	}
	if got := vault.Remaining("u1"); got != 3 {
		t.Fatalf("want 3 remaining, got %d", got)
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if !codePattern.MatchString(code.Code) {
			t.Fatalf("unexpected code format %q", code.Code)
		}
		if code.Batch != 1 || code.State != "active" || code.UserID != "u1" {
			t.Fatalf("unexpected code record: %+v", code)
		}
		if seen[code.Code] {
			t.Fatalf("duplicate code %q", code.Code)
		}
		seen[code.Code] = true
	}
}

func TestGenerateRejectsInvalidCount(t *testing.T) {
	vault, _ := newVault()
	if _, err := vault.Generate("u1", 0); !errors.Is(err, impl.ErrBatchSize) {
		t.Fatalf("count 0: want ErrBatchSize, got %v", err)
	}
	if _, err := vault.Generate("u1", 11); !errors.Is(err, impl.ErrBatchSize) {
		t.Fatalf("count 11: want ErrBatchSize, got %v", err)
	}
}

func TestGenerateTwiceRejected(t *testing.T) {
	vault, _ := newVault()
	if _, err := vault.Generate("u1", 10); err != nil {
		t.Fatalf("first generate: %v", err)
	}
	if _, err := vault.Generate("u1", 10); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("want ErrBatchExists, got %v", err)
	}
}

func TestConsumeReturnsRemaining(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	remaining, err := vault.Consume("u1", codes[2].Code)
	if err != nil {
		t.Fatalf("consume: %v", err)
	}
	if remaining.UserID != "u1" || remaining.Count != 9 || remaining.Batch != 1 {
		t.Fatalf("want remaining {u1 9 1}, got %+v", remaining)
	}
	if got := vault.Remaining("u1"); got != 9 {
		t.Fatalf("want 9 remaining, got %d", got)
	}
	if state, err := vault.Status("u1", codes[2].Code); err != nil || state != "consumed" {
		t.Fatalf("want consumed, got %q err=%v", state, err)
	}
}

func TestConsumeNormalizesInput(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	lowered := strings.ToLower(strings.ReplaceAll(codes[1].Code, "-", ""))
	if _, err := vault.Consume("u1", lowered); err != nil {
		t.Fatalf("consume normalized input: %v", err)
	}
	if got := vault.Remaining("u1"); got != 9 {
		t.Fatalf("want 9 remaining, got %d", got)
	}
}

func TestConsumeUnknownCodeRejected(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := vault.Consume("u1", unknownCode(t, codes)); !errors.Is(err, impl.ErrInvalidCode) {
		t.Fatalf("want ErrInvalidCode, got %v", err)
	}
	if got := vault.Remaining("u1"); got != 10 {
		t.Fatalf("want 10 remaining, got %d", got)
	}
}

func TestConsumeTwiceRejected(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := vault.Consume("u1", codes[0].Code); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if _, err := vault.Consume("u1", codes[0].Code); !errors.Is(err, impl.ErrCodeConsumed) {
		t.Fatalf("want ErrCodeConsumed, got %v", err)
	}
	if got := vault.Remaining("u1"); got != 9 {
		t.Fatalf("want 9 remaining, got %d", got)
	}
}

func TestConsumeEmptyCodeRejected(t *testing.T) {
	vault, _ := newVault()
	if _, err := vault.Generate("u1", 10); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := vault.Consume("u1", ""); !errors.Is(err, impl.ErrInvalidCode) {
		t.Fatalf("want ErrInvalidCode, got %v", err)
	}
}

func TestRegenerateNewBatch(t *testing.T) {
	vault, _ := newVault()
	if _, err := vault.Generate("u1", 10); err != nil {
		t.Fatalf("generate: %v", err)
	}
	codes, err := vault.Regenerate("u1")
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	if len(codes) != impl.DefaultBatchSize {
		t.Fatalf("want %d codes, got %d", impl.DefaultBatchSize, len(codes))
	}
	if got := vault.Batch("u1"); got != 2 {
		t.Fatalf("want batch 2, got %d", got)
	}
	if got := vault.Remaining("u1"); got != 10 {
		t.Fatalf("want 10 remaining, got %d", got)
	}
	for _, code := range codes {
		if code.Batch != 2 || code.State != "active" {
			t.Fatalf("unexpected regenerated code: %+v", code)
		}
	}
}

func TestRegenerateCodesDisjoint(t *testing.T) {
	vault, _ := newVault()
	oldCodes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	newCodes, err := vault.Regenerate("u1")
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	used := map[string]bool{}
	for _, code := range oldCodes {
		used[normalize(code.Code)] = true
	}
	for _, code := range newCodes {
		if used[normalize(code.Code)] {
			t.Fatalf("regenerated code %q collides with old batch", code.Code)
		}
	}
}

func TestDisableCode(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if err := vault.Disable("u1", codes[0].Code); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if got := vault.Remaining("u1"); got != 9 {
		t.Fatalf("want 9 remaining, got %d", got)
	}
	if _, err := vault.Consume("u1", codes[0].Code); !errors.Is(err, impl.ErrCodeConsumed) {
		t.Fatalf("want ErrCodeConsumed, got %v", err)
	}
}

func TestDisableUnknownCode(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 5)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if err := vault.Disable("u1", unknownCode(t, codes)); !errors.Is(err, impl.ErrInvalidCode) {
		t.Fatalf("want ErrInvalidCode, got %v", err)
	}
}

func TestSnapshotRestoreKeepsRemaining(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, err := vault.Consume("u1", codes[0].Code); err != nil {
		t.Fatalf("consume: %v", err)
	}
	snap, err := vault.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	other, _ := newVault()
	if err := other.Restore(snap); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := other.Remaining("u1"); got != 9 {
		t.Fatalf("want 9 remaining after restore, got %d", got)
	}
	if got := other.Batch("u1"); got != 1 {
		t.Fatalf("want batch 1 after restore, got %d", got)
	}
	if _, err := other.Consume("u1", codes[1].Code); err != nil {
		t.Fatalf("consume after restore: %v", err)
	}
	if got := other.Remaining("u1"); got != 8 {
		t.Fatalf("want 8 remaining, got %d", got)
	}
}

func TestRestoreRejectsConsumedRollback(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	snap, err := vault.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err := vault.Consume("u1", codes[0].Code); err != nil {
		t.Fatalf("consume: %v", err)
	}
	if err := vault.Restore(snap); !errors.Is(err, impl.ErrVaultRollback) {
		t.Fatalf("want ErrVaultRollback, got %v", err)
	}
	if got := vault.Remaining("u1"); got != 9 {
		t.Fatalf("want 9 remaining preserved, got %d", got)
	}
}

func TestStatusReportsActive(t *testing.T) {
	vault, _ := newVault()
	codes, err := vault.Generate("u1", 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if state, err := vault.Status("u1", codes[0].Code); err != nil || state != "active" {
		t.Fatalf("want active, got %q err=%v", state, err)
	}
	if _, err := vault.Consume("u1", codes[0].Code); err != nil {
		t.Fatalf("consume: %v", err)
	}
	if state, err := vault.Status("u1", codes[0].Code); err != nil || state != "consumed" {
		t.Fatalf("want consumed, got %q err=%v", state, err)
	}
	if _, err := vault.Status("u1", unknownCode(t, codes)); !errors.Is(err, impl.ErrInvalidCode) {
		t.Fatalf("want ErrInvalidCode, got %v", err)
	}
}
