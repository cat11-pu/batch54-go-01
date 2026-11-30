package task

import (
	"errors"
	"fmt"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-c-15"
)

var observeBase = time.Date(2026, 5, 3, 10, 15, 0, 0, time.UTC)

func newRegistry() *impl.Registry {
	return impl.NewRegistry(impl.RegistryConfig{MaxObserversPerResource: 64, MinNotifyInterval: 5 * time.Second, StaleAfter: time.Minute})
}

func TestRegisterReturnsLink(t *testing.T) {
	r := newRegistry()
	link, err := r.Register("/sensors/temp", "10.0.0.1:5683", []byte{0x01}, observeBase)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if link.Resource != "/sensors/temp" || link.Addr != "10.0.0.1:5683" {
		t.Fatalf("link = %+v, want resource and addr preserved", link)
	}
	if len(link.Token) != 1 || link.Token[0] != 0x01 {
		t.Fatalf("Token = %v, want [1]", link.Token)
	}
	st := r.Stats()
	if st.Resources != 1 || st.Observers != 1 {
		t.Fatalf("Stats = %+v, want 1 resource and 1 observer", st)
	}
}

func TestRegisterRejectsBadResource(t *testing.T) {
	r := newRegistry()
	for _, resource := range []string{"", "sensors/temp"} {
		if _, err := r.Register(resource, "10.0.0.1:5683", []byte{0x01}, observeBase); !errors.Is(err, impl.ErrBadResource) {
			t.Fatalf("Register(%q) error = %v, want ErrBadResource", resource, err)
		}
	}
}

func TestRegisterRejectsBadToken(t *testing.T) {
	r := newRegistry()
	for _, token := range [][]byte{nil, {}, {1, 2, 3, 4, 5, 6, 7, 8, 9}} {
		if _, err := r.Register("/r", "10.0.0.1:5683", token, observeBase); !errors.Is(err, impl.ErrBadToken) {
			t.Fatalf("Register token len %d error = %v, want ErrBadToken", len(token), err)
		}
	}
}

func TestRegisterSameTokenIsIdempotent(t *testing.T) {
	r := newRegistry()
	first, err := r.Register("/r", "10.0.0.1:5683", []byte{0x07}, observeBase)
	if err != nil {
		t.Fatalf("first Register: %v", err)
	}
	if err := r.NoteNotify(first, 3, observeBase); err != nil {
		t.Fatalf("NoteNotify: %v", err)
	}
	second, err := r.Register("/r", "10.0.0.1:5683", []byte{0x07}, observeBase.Add(time.Second))
	if err != nil {
		t.Fatalf("second Register: %v", err)
	}
	if second.LastSeq != 3 || second.Notifies != 1 {
		t.Fatalf("re-registered link = %+v, want seq 3 notifies 1", second)
	}
	if st := r.Stats(); st.Observers != 1 {
		t.Fatalf("Observers = %d, want 1", st.Observers)
	}
}

func TestFreshnessComparesSequences(t *testing.T) {
	r := newRegistry()
	link, err := r.Register("/r", "10.0.0.1:5683", []byte{0x01}, observeBase)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := r.NoteNotify(link, 2, observeBase); err != nil {
		t.Fatalf("NoteNotify: %v", err)
	}
	if !r.Freshness(link, 3) {
		t.Fatalf("Freshness(3) = false, want true")
	}
	if r.Freshness(link, 2) {
		t.Fatalf("Freshness(2) = true, want false for equal sequence")
	}
	if r.Freshness(link, 1) {
		t.Fatalf("Freshness(1) = true, want false for older sequence")
	}
}

func TestNoteNotifyAdvancesState(t *testing.T) {
	r := newRegistry()
	link, err := r.Register("/r", "10.0.0.1:5683", []byte{0x01}, observeBase)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	when := observeBase.Add(time.Second)
	if err := r.NoteNotify(link, 7, when); err != nil {
		t.Fatalf("NoteNotify: %v", err)
	}
	if link.LastSeq != 7 {
		t.Fatalf("LastSeq = %d, want 7", link.LastSeq)
	}
	if !link.LastNotify.Equal(when) {
		t.Fatalf("LastNotify = %v, want %v", link.LastNotify, when)
	}
	if link.Notifies != 1 {
		t.Fatalf("Notifies = %d, want 1", link.Notifies)
	}
}

func TestNoteNotifyRejectsUnknownLink(t *testing.T) {
	r := newRegistry()
	if err := r.NoteNotify(nil, 1, observeBase); !errors.Is(err, impl.ErrNotRegistered) {
		t.Fatalf("NoteNotify error = %v, want ErrNotRegistered", err)
	}
}

func TestShouldNotifyFirstObservation(t *testing.T) {
	r := newRegistry()
	link, err := r.Register("/r", "10.0.0.1:5683", []byte{0x01}, observeBase)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if !r.ShouldNotify(link, observeBase) {
		t.Fatalf("ShouldNotify on fresh link = false, want true")
	}
}

func TestShouldNotifyRespectsInterval(t *testing.T) {
	r := newRegistry()
	link, err := r.Register("/r", "10.0.0.1:5683", []byte{0x01}, observeBase)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := r.NoteNotify(link, 1, observeBase); err != nil {
		t.Fatalf("NoteNotify: %v", err)
	}
	if r.ShouldNotify(link, observeBase.Add(4*time.Second)) {
		t.Fatalf("ShouldNotify before interval = true, want false")
	}
	if !r.ShouldNotify(link, observeBase.Add(5*time.Second)) {
		t.Fatalf("ShouldNotify at interval = false, want true")
	}
}

func TestCancelRemovesLink(t *testing.T) {
	r := newRegistry()
	if _, err := r.Register("/r", "10.0.0.1:5683", []byte{0x01}, observeBase); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if !r.Cancel("/r", "10.0.0.1:5683", []byte{0x01}) {
		t.Fatalf("Cancel = false, want true")
	}
	if n := r.Stats().Observers; n != 0 {
		t.Fatalf("Observers = %d, want 0", n)
	}
	if r.Cancel("/r", "10.0.0.1:5683", []byte{0x01}) {
		t.Fatalf("second Cancel = true, want false")
	}
}

func TestCancelRequiresMatchingToken(t *testing.T) {
	r := newRegistry()
	if _, err := r.Register("/r", "10.0.0.1:5683", []byte{0x01}, observeBase); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if r.Cancel("/r", "10.0.0.1:5683", []byte{0x02}) {
		t.Fatalf("Cancel with wrong token = true, want false")
	}
	if n := r.Stats().Observers; n != 1 {
		t.Fatalf("Observers = %d, want 1 after rejected cancel", n)
	}
	if !r.Cancel("/r", "10.0.0.1:5683", []byte{0x01}) {
		t.Fatalf("Cancel with right token = false, want true")
	}
}

func TestResourceGoneRemovesAll(t *testing.T) {
	r := newRegistry()
	if _, err := r.Register("/a", "10.0.0.1:5683", []byte{0x01}, observeBase); err != nil {
		t.Fatalf("Register a1: %v", err)
	}
	if _, err := r.Register("/a", "10.0.0.2:5683", []byte{0x02}, observeBase); err != nil {
		t.Fatalf("Register a2: %v", err)
	}
	if _, err := r.Register("/b", "10.0.0.3:5683", []byte{0x03}, observeBase); err != nil {
		t.Fatalf("Register b: %v", err)
	}
	if n := r.ResourceGone("/a"); n != 2 {
		t.Fatalf("ResourceGone = %d, want 2", n)
	}
	if st := r.Stats(); st.Observers != 1 || st.Resources != 1 {
		t.Fatalf("Stats = %+v, want 1 observer and 1 resource", st)
	}
	if got := r.Links("/a"); len(got) != 0 {
		t.Fatalf("Links(/a) = %d, want 0", len(got))
	}
}

func TestSweepRemovesStaleObservers(t *testing.T) {
	r := newRegistry()
	if _, err := r.Register("/r", "10.0.0.1:5683", []byte{0x01}, observeBase); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if n := r.Sweep(observeBase.Add(30 * time.Second)); n != 0 {
		t.Fatalf("Sweep inside window = %d, want 0", n)
	}
	if n := r.Sweep(observeBase.Add(61 * time.Second)); n != 1 {
		t.Fatalf("Sweep past window = %d, want 1", n)
	}
	if n := r.Stats().Observers; n != 0 {
		t.Fatalf("Observers = %d, want 0", n)
	}
}

func TestConcurrentRegisterDistinctTokens(t *testing.T) {
	r := impl.NewRegistry(impl.RegistryConfig{MaxObserversPerResource: 200, MinNotifyInterval: time.Second, StaleAfter: time.Minute})
	done := make(chan struct{}, 40)
	for i := 0; i < 40; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			addr := fmt.Sprintf("10.0.1.%d:5683", i+1)
			_, _ = r.Register("/hot", addr, []byte{byte(i + 1)}, observeBase)
		}(i)
	}
	for i := 0; i < 40; i++ {
		<-done
	}
	st := r.Stats()
	if st.Observers != 40 {
		t.Fatalf("Observers = %d, want 40", st.Observers)
	}
	if st.Resources != 1 {
		t.Fatalf("Resources = %d, want 1", st.Resources)
	}
}

func TestLinksReturnsResourceView(t *testing.T) {
	r := newRegistry()
	if _, err := r.Register("/a", "10.0.0.1:5683", []byte{0x01}, observeBase); err != nil {
		t.Fatalf("Register a1: %v", err)
	}
	if _, err := r.Register("/a", "10.0.0.2:5683", []byte{0x02}, observeBase); err != nil {
		t.Fatalf("Register a2: %v", err)
	}
	if _, err := r.Register("/b", "10.0.0.3:5683", []byte{0x03}, observeBase); err != nil {
		t.Fatalf("Register b: %v", err)
	}
	if got := r.Links("/a"); len(got) != 2 {
		t.Fatalf("Links(/a) = %d, want 2", len(got))
	}
	if got := r.Links("/b"); len(got) != 1 {
		t.Fatalf("Links(/b) = %d, want 1", len(got))
	}
	if got := r.Links("/none"); len(got) != 0 {
		t.Fatalf("Links(/none) = %d, want 0", len(got))
	}
}
