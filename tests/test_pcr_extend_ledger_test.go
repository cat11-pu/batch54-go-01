package task

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"

	impl "gsb/batch54-go-safety-d-01"
)

var zeros32 = make([]byte, 32)

func mustBank(t *testing.T, algs []impl.HashAlg, pcrs []uint32) *impl.PcrBank {
	t.Helper()
	b, err := impl.NewBank(algs, pcrs)
	if err != nil || b == nil {
		t.Fatalf("NewBank: %v", err)
	}
	return b
}

func extendSHA256(old, data []byte) []byte {
	buf := make([]byte, 0, len(old)+len(data))
	buf = append(buf, old...)
	buf = append(buf, data...)
	sum := sha256.Sum256(buf)
	return sum[:]
}

func TestNewBankRejectsDuplicateAlg(t *testing.T) {
	_, err := impl.NewBank([]impl.HashAlg{impl.HashSHA256, impl.HashSHA256}, []uint32{0})
	if !errors.Is(err, impl.ErrBadAlg) {
		t.Fatalf("want ErrBadAlg, got %v", err)
	}
}

func TestNewBankRejectsTooManyBanks(t *testing.T) {
	algs := []impl.HashAlg{impl.HashSHA1, impl.HashSHA256, impl.HashSHA384, impl.HashSHA512}
	_, err := impl.NewBank(algs, []uint32{0})
	if !errors.Is(err, impl.ErrTooManyBanks) {
		t.Fatalf("want ErrTooManyBanks, got %v", err)
	}
}

func TestNewBankRejectsTooManyPCRs(t *testing.T) {
	pcrs := make([]uint32, 0, 25)
	for i := uint32(0); i < 25; i++ {
		pcrs = append(pcrs, i)
	}
	_, err := impl.NewBank([]impl.HashAlg{impl.HashSHA256}, pcrs)
	if !errors.Is(err, impl.ErrTooManyPCRs) {
		t.Fatalf("want ErrTooManyPCRs, got %v", err)
	}
}

func TestReadFreshBankReturnsZeros(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{0, 7})
	got, err := b.Read(7, impl.HashSHA256)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(got) != 32 || !bytes.Equal(got, zeros32) {
		t.Fatalf("want 32 zero bytes, got %d bytes %x", len(got), got)
	}
}

func TestExtendAppliesSha256FromZero(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{7})
	data := bytes.Repeat([]byte{0x00}, 32)
	if err := b.Extend(7, impl.HashSHA256, data); err != nil {
		t.Fatalf("Extend: %v", err)
	}
	got, err := b.Read(7, impl.HashSHA256)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := extendSHA256(zeros32, data)
	if !bytes.Equal(got, want) {
		t.Fatalf("digest mismatch: got %x want %x", got, want)
	}
}

func TestExtendRejectsOversizeInput(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{7})
	if err := b.Extend(7, impl.HashSHA256, bytes.Repeat([]byte{0x01}, 33)); !errors.Is(err, impl.ErrExtendTooLong) {
		t.Fatalf("want ErrExtendTooLong, got %v", err)
	}
	got, err := b.Read(7, impl.HashSHA256)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !bytes.Equal(got, zeros32) {
		t.Fatalf("rejected extend changed digest: %x", got)
	}
}

func TestExtendRejectsUnknownPCR(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{7})
	err := b.Extend(30, impl.HashSHA256, bytes.Repeat([]byte{0x02}, 32))
	if !errors.Is(err, impl.ErrBadPCR) {
		t.Fatalf("want ErrBadPCR, got %v", err)
	}
}

func TestReadRejectsUnconfiguredBanks(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA1}, []uint32{0})
	_, err := b.Read(0, impl.HashSHA256)
	if !errors.Is(err, impl.ErrBankNotConfigured) {
		t.Fatalf("want ErrBankNotConfigured, got %v", err)
	}
}

func TestResetHighPCRAtLocalityFour(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{16})
	data := bytes.Repeat([]byte{0x5a}, 32)
	if err := b.Extend(16, impl.HashSHA256, data); err != nil {
		t.Fatalf("Extend: %v", err)
	}
	if err := b.ResetLocality(16, 4); err != nil {
		t.Fatalf("ResetLocality: %v", err)
	}
	got, err := b.Read(16, impl.HashSHA256)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !bytes.Equal(got, zeros32) {
		t.Fatalf("want reset to zeros, got %x", got)
	}
}

func TestResetRejectsInvalidLocality(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{16})
	data := bytes.Repeat([]byte{0x33}, 32)
	if err := b.Extend(16, impl.HashSHA256, data); err != nil {
		t.Fatalf("Extend: %v", err)
	}
	if err := b.ResetLocality(16, 6); !errors.Is(err, impl.ErrLocalityDenied) {
		t.Fatalf("want ErrLocalityDenied, got %v", err)
	}
	got, err := b.Read(16, impl.HashSHA256)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if want := extendSHA256(zeros32, data); !bytes.Equal(got, want) {
		t.Fatalf("denied reset changed digest: got %x want %x", got, want)
	}
}

func TestRestoreRoundTripMatchesSnapshot(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{0})
	data := bytes.Repeat([]byte{0x44}, 32)
	if err := b.Extend(0, impl.HashSHA256, data); err != nil {
		t.Fatalf("Extend: %v", err)
	}
	snap := b.Snapshot()
	if len(snap) != 1 || snap[0].PCR != 0 || len(snap[0].Value) != 32 {
		t.Fatalf("unexpected snapshot %+v", snap)
	}
	b2 := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{0})
	if err := b2.Restore(snap); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got, err := b2.Read(0, impl.HashSHA256)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := extendSHA256(zeros32, data)
	if !bytes.Equal(got, want) {
		t.Fatalf("restored digest mismatch: got %x want %x", got, want)
	}
}

func TestRestoreRejectsWrongDigestLength(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{0})
	data := bytes.Repeat([]byte{0x66}, 32)
	if err := b.Extend(0, impl.HashSHA256, data); err != nil {
		t.Fatalf("Extend: %v", err)
	}
	bad := []impl.PcrState{{PCR: 0, Alg: impl.HashSHA256, Value: bytes.Repeat([]byte{0x00}, 31)}}
	if err := b.Restore(bad); !errors.Is(err, impl.ErrBadStateLen) {
		t.Fatalf("want ErrBadStateLen, got %v", err)
	}
	got, err := b.Read(0, impl.HashSHA256)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if want := extendSHA256(zeros32, data); !bytes.Equal(got, want) {
		t.Fatalf("failed restore changed digest: got %x want %x", got, want)
	}
}

func TestReplayMatchesEventLogForTwoPCRs(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{0, 1})
	d0 := bytes.Repeat([]byte{0x10}, 32)
	d1 := bytes.Repeat([]byte{0x20}, 32)
	if err := b.Extend(0, impl.HashSHA256, d0); err != nil {
		t.Fatalf("Extend 0: %v", err)
	}
	if err := b.Extend(1, impl.HashSHA256, d1); err != nil {
		t.Fatalf("Extend 1: %v", err)
	}
	log := b.EventLog()
	if len(log) != 2 {
		t.Fatalf("want 2 events, got %d", len(log))
	}
	replayed, err := b.Replay(log)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if len(replayed) != 2 {
		t.Fatalf("want 2 pcr entries, got %d", len(replayed))
	}
	if want := extendSHA256(zeros32, d0); !bytes.Equal(replayed[0], want) {
		t.Fatalf("pcr 0 replay mismatch: got %x want %x", replayed[0], want)
	}
	if want := extendSHA256(zeros32, d1); !bytes.Equal(replayed[1], want) {
		t.Fatalf("pcr 1 replay mismatch: got %x want %x", replayed[1], want)
	}
}

func TestReplayRejectsMixedAlgorithms(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA1, impl.HashSHA256}, []uint32{0})
	evts := []impl.PcrEvent{
		{PCR: 0, Alg: impl.HashSHA1, Data: bytes.Repeat([]byte{0x01}, 20)},
		{PCR: 0, Alg: impl.HashSHA256, Data: bytes.Repeat([]byte{0x02}, 32)},
	}
	if _, err := b.Replay(evts); !errors.Is(err, impl.ErrMixedAlgs) {
		t.Fatalf("want ErrMixedAlgs, got %v", err)
	}
}

func TestQuoteDigestDeterministicAndEchoesNonce(t *testing.T) {
	b := mustBank(t, []impl.HashAlg{impl.HashSHA256}, []uint32{0, 1})
	nonce := []byte("fuse-nonce")
	sel := impl.Selection{PCRs: []uint32{0, 1}, Algs: []impl.HashAlg{impl.HashSHA256}}
	info, err := b.Quote(sel, nonce)
	if err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if !bytes.Equal(info.Nonce, nonce) {
		t.Fatalf("nonce not echoed: %x", info.Nonce)
	}
	if len(info.PCRs) != 2 || info.PCRs[0].PCR != 0 || info.PCRs[1].PCR != 1 {
		t.Fatalf("selected pcrs not sorted: %+v", info.PCRs)
	}
	body := append([]byte{}, nonce...)
	body = append(body, zeros32...)
	body = append(body, zeros32...)
	sum := sha256.Sum256(body)
	if !bytes.Equal(info.Digest, sum[:]) {
		t.Fatalf("quote digest mismatch: got %x want %x", info.Digest, sum[:])
	}
	again, err := b.Quote(sel, nonce)
	if err != nil {
		t.Fatalf("second Quote: %v", err)
	}
	if !bytes.Equal(again.Digest, info.Digest) {
		t.Fatalf("quote not deterministic: %x vs %x", again.Digest, info.Digest)
	}
}
