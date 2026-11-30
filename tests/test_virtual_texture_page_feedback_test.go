package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch54-go-game-b-r1"
)

func page(x, y uint16) impl.PageID { return impl.PageID{X: x, Y: y} }

func fill(v *impl.VtPageTable, p impl.PageID, mip uint8) error {
	t, err := v.RequestPage(p, mip)
	if err != nil {
		return err
	}
	return v.Commit(t, make([]byte, v.PageBytes()))
}

func TestNewAppliesDefaults(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{})
	if got := v.Capacity(); got != impl.DefaultSlots {
		t.Fatalf("default slots: want %d, got %d", impl.DefaultSlots, got)
	}
	if got := v.PageBytes(); got != impl.DefaultPageBytes {
		t.Fatalf("default page bytes: want %d, got %d", impl.DefaultPageBytes, got)
	}
	if got := v.Bias(); got != 0 {
		t.Fatalf("default bias: want 0, got %v", got)
	}
	if st := v.Stats(); st.Resident != 0 || st.Commits != 0 {
		t.Fatalf("fresh table stats must be zero, got %+v", st)
	}
}

func TestRequestRejectsInvalidMip(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{})
	if _, err := v.RequestPage(page(0, 0), impl.DefaultMaxMip+1); !errors.Is(err, impl.ErrInvalidMip) {
		t.Fatalf("mip 13: want ErrInvalidMip, got %v", err)
	}
	if _, err := v.RequestPage(page(0, 0), 200); !errors.Is(err, impl.ErrInvalidMip) {
		t.Fatalf("mip 200: want ErrInvalidMip, got %v", err)
	}
}

func TestRequestAssignsIncreasingTickets(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 4})
	t1, err := v.RequestPage(page(1, 1), 0)
	if err != nil {
		t.Fatalf("first request: %v", err)
	}
	if t1.ID != 1 || t1.Hit {
		t.Fatalf("first ticket: id=%d hit=%v, want id=1 hit=false", t1.ID, t1.Hit)
	}
	t2, err := v.RequestPage(page(2, 2), 0)
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	if t2.ID != 2 {
		t.Fatalf("second ticket id: want 2, got %d", t2.ID)
	}
	if t2.Frame == t1.Frame {
		t.Fatalf("distinct pages must use distinct frames, both got %d", t2.Frame)
	}
	if t1.Frame < 0 || t1.Frame >= 4 || t2.Frame < 0 || t2.Frame >= 4 {
		t.Fatalf("frames out of range: %d %d", t1.Frame, t2.Frame)
	}
}

func TestRequestDuplicatePending(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 4})
	if _, err := v.RequestPage(page(5, 5), 1); err != nil {
		t.Fatalf("first request: %v", err)
	}
	if _, err := v.RequestPage(page(5, 5), 1); !errors.Is(err, impl.ErrPagePending) {
		t.Fatalf("want ErrPagePending, got %v", err)
	}
	if _, err := v.RequestPage(page(5, 5), 2); err != nil {
		t.Fatalf("same page at another mip must be allowed: %v", err)
	}
}

func TestRequestFillsFreeSlots(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 2})
	if err := fill(v, page(1, 1), 0); err != nil {
		t.Fatalf("fill a: %v", err)
	}
	if err := fill(v, page(2, 2), 0); err != nil {
		t.Fatalf("fill b: %v", err)
	}
	if st := v.Stats(); st.Resident != 2 || st.Evictions != 0 {
		t.Fatalf("two resident pages expected, got %+v", st)
	}
	tk, err := v.RequestPage(page(3, 3), 0)
	if err != nil {
		t.Fatalf("request when full: %v", err)
	}
	if tk.Frame < 0 || tk.Frame >= 2 {
		t.Fatalf("frame out of range: %d", tk.Frame)
	}
	if st := v.Stats(); st.Evictions != 1 {
		t.Fatalf("request when full must evict once, got %+v", st)
	}
	if err := v.Commit(tk, make([]byte, v.PageBytes())); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if st := v.Stats(); st.Resident != 2 {
		t.Fatalf("resident after refill: want 2, got %d", st.Resident)
	}
}

func TestCommitValidatesPageSize(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 2, PageBytes: 4096})
	tk, err := v.RequestPage(page(6, 6), 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := v.Commit(tk, []byte{1, 2, 3}); !errors.Is(err, impl.ErrInvalidPageData) {
		t.Fatalf("short payload: want ErrInvalidPageData, got %v", err)
	}
	if err := v.Commit(tk, make([]byte, 4096)); err != nil {
		t.Fatalf("valid payload after rejection: %v", err)
	}
}

func TestCommitStaleTicket(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 2})
	if err := v.Commit(impl.PageTicket{}, make([]byte, v.PageBytes())); !errors.Is(err, impl.ErrStaleTicket) {
		t.Fatalf("zero ticket: want ErrStaleTicket, got %v", err)
	}
	tk, err := v.RequestPage(page(7, 7), 0)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if err := v.Commit(tk, make([]byte, v.PageBytes())); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := v.Commit(tk, make([]byte, v.PageBytes())); !errors.Is(err, impl.ErrStaleTicket) {
		t.Fatalf("recommit: want ErrStaleTicket, got %v", err)
	}
}

func TestEvictLRUOrder(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 3})
	if err := fill(v, page(1, 1), 0); err != nil {
		t.Fatalf("fill a: %v", err)
	}
	if err := fill(v, page(2, 2), 0); err != nil {
		t.Fatalf("fill b: %v", err)
	}
	if err := fill(v, page(3, 3), 0); err != nil {
		t.Fatalf("fill c: %v", err)
	}
	hit, err := v.RequestPage(page(1, 1), 0)
	if err != nil {
		t.Fatalf("touch a: %v", err)
	}
	if !hit.Hit {
		t.Fatal("request for a resident page must report a hit")
	}
	evicted := v.Evict(1)
	if len(evicted) != 1 || evicted[0] != page(2, 2) {
		t.Fatalf("LRU victim: want page(2,2), got %+v", evicted)
	}
	if st := v.Stats(); st.Resident != 2 || st.Evictions != 1 {
		t.Fatalf("stats after evict: %+v", st)
	}
}

func TestEvictSkipsPending(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 2})
	if err := fill(v, page(1, 1), 0); err != nil {
		t.Fatalf("fill a: %v", err)
	}
	tk, err := v.RequestPage(page(2, 2), 0)
	if err != nil {
		t.Fatalf("pending request: %v", err)
	}
	evicted := v.Evict(1)
	if len(evicted) != 1 || evicted[0] != page(1, 1) {
		t.Fatalf("only the committed page is evictable, got %+v", evicted)
	}
	if err := v.Commit(tk, make([]byte, v.PageBytes())); err != nil {
		t.Fatalf("commit pending page after evict: %v", err)
	}
	if st := v.Stats(); st.Resident != 1 || st.Commits != 2 {
		t.Fatalf("stats: %+v", st)
	}
}

func TestBiasShiftsLayer(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 2, MaxMip: 8, MaxPending: 8})
	t1, err := v.RequestPage(page(1, 1), 4)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if t1.Mip != 4 {
		t.Fatalf("bias 0 layer: want 4, got %d", t1.Mip)
	}
	if err := v.Commit(t1, make([]byte, v.PageBytes())); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := v.SetMipBias(-1); err != nil {
		t.Fatalf("set bias: %v", err)
	}
	t2, err := v.RequestPage(page(2, 2), 4)
	if err != nil {
		t.Fatalf("request with bias -1: %v", err)
	}
	if t2.Mip != 3 {
		t.Fatalf("bias -1 layer: want 3, got %d", t2.Mip)
	}
	if err := v.Commit(t2, make([]byte, v.PageBytes())); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := v.SetMipBias(2); err != nil {
		t.Fatalf("set bias: %v", err)
	}
	t3, err := v.RequestPage(page(3, 3), 5)
	if err != nil {
		t.Fatalf("request with bias 2: %v", err)
	}
	if t3.Mip != 7 {
		t.Fatalf("bias 2 layer: want 7, got %d", t3.Mip)
	}
}

func TestBiasRejectsOutOfRange(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{})
	if err := v.SetMipBias(0.5); err != nil {
		t.Fatalf("valid bias: %v", err)
	}
	if err := v.SetMipBias(3.5); !errors.Is(err, impl.ErrInvalidBias) {
		t.Fatalf("bias 3.5: want ErrInvalidBias, got %v", err)
	}
	if got := v.Bias(); got != 0.5 {
		t.Fatalf("bias must stay 0.5, got %v", got)
	}
}

func TestFeedbackRejectsStaleFrame(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{FeedbackWindow: 4})
	if err := v.Feedback(page(1, 1), 2, 10); err != nil {
		t.Fatalf("first feedback: %v", err)
	}
	if err := v.Feedback(page(1, 1), 2, 5); !errors.Is(err, impl.ErrStaleFeedback) {
		t.Fatalf("want ErrStaleFeedback, got %v", err)
	}
	if err := v.Feedback(page(1, 1), 13, 11); !errors.Is(err, impl.ErrInvalidMip) {
		t.Fatalf("want ErrInvalidMip, got %v", err)
	}
	if st := v.Stats(); st.FeedbackEvents != 1 {
		t.Fatalf("feedback counter: want 1, got %d", st.FeedbackEvents)
	}
}

func TestPendingCapacityLimit(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 4, MaxPending: 2})
	if _, err := v.RequestPage(page(1, 1), 0); err != nil {
		t.Fatalf("first request: %v", err)
	}
	if _, err := v.RequestPage(page(2, 2), 0); err != nil {
		t.Fatalf("second request: %v", err)
	}
	if _, err := v.RequestPage(page(3, 3), 0); !errors.Is(err, impl.ErrTooManyPending) {
		t.Fatalf("want ErrTooManyPending, got %v", err)
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	v := impl.NewVtPageTable(impl.VtConfig{Slots: 4, MaxMip: 8})
	if err := fill(v, page(1, 1), 2); err != nil {
		t.Fatalf("fill a: %v", err)
	}
	if err := fill(v, page(2, 2), 2); err != nil {
		t.Fatalf("fill b: %v", err)
	}
	if err := v.Feedback(page(1, 1), 2, 8); err != nil {
		t.Fatalf("feedback: %v", err)
	}
	data, err := v.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("snapshot must not be empty")
	}
	v2 := impl.NewVtPageTable(impl.VtConfig{Slots: 1})
	if err := v2.Restore(data); err != nil {
		t.Fatalf("restore: %v", err)
	}
	st := v2.Stats()
	if st.Resident != 2 || st.Slots != 4 || st.Evictions != 0 || st.FeedbackEvents != 1 || st.Restores != 1 {
		t.Fatalf("restored stats: %+v", st)
	}
	ev1 := v.Evict(1)
	ev2 := v2.Evict(1)
	if len(ev1) != 1 || len(ev2) != 1 || ev1[0] != page(2, 2) || ev2[0] != ev1[0] {
		t.Fatalf("eviction order after restore diverged: before=%+v after=%+v", ev1, ev2)
	}
	tk, err := v2.RequestPage(page(3, 3), 0)
	if err != nil {
		t.Fatalf("request after restore: %v", err)
	}
	if tk.ID != 3 {
		t.Fatalf("ticket id continuity: want 3, got %d", tk.ID)
	}
}

func TestConcurrentInsertRespectsSlots(t *testing.T) {
	const workers = 16
	const rounds = 4
	v := impl.NewVtPageTable(impl.VtConfig{Slots: workers, MaxPending: workers, PageBytes: 4096})
	var wg sync.WaitGroup
	errCh := make(chan error, workers*rounds)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for r := 0; r < rounds; r++ {
				tk, err := v.RequestPage(page(uint16(w), uint16(r)), 0)
				if err != nil {
					errCh <- err
					continue
				}
				if err := v.Commit(tk, make([]byte, 4096)); err != nil {
					errCh <- err
				}
			}
		}(w)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent insert failed: %v", err)
	}
	st := v.Stats()
	if st.Resident != workers {
		t.Fatalf("resident: want %d, got %d", workers, st.Resident)
	}
	if st.Commits != workers*rounds {
		t.Fatalf("commits: want %d, got %d", workers*rounds, st.Commits)
	}
	if st.Evictions != workers*(rounds-1) {
		t.Fatalf("evictions: want %d, got %d", workers*(rounds-1), st.Evictions)
	}
}
