package task

import (
	"errors"
	"sync"
	"testing"
	"time"

	impl "gsb/batch54-go-safety-b-17"
)

func ev(kind, subject, session, sid string, at time.Time) impl.Event {
	return impl.Event{Kind: kind, Subject: subject, Session: session, SID: sid, At: at}
}

func TestIngestRejectsEmptySubject(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	if err := tr.Ingest(impl.Event{Kind: impl.KindRequest, Subject: "", At: time.Unix(1700000000, 0)}); !errors.Is(err, impl.ErrInvalidEvent) {
		t.Fatalf("want ErrInvalidEvent, got %v", err)
	}
	if got := tr.Count(); got != 0 {
		t.Fatalf("count=%d, want 0", got)
	}
}

func TestIngestRejectsUnknownKind(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	if err := tr.Ingest(impl.Event{Kind: "cookie_monster", Subject: "u1", At: time.Unix(1700000000, 0)}); !errors.Is(err, impl.ErrInvalidEvent) {
		t.Fatalf("want ErrInvalidEvent, got %v", err)
	}
}

func TestIngestRetainsLatestMaxEvents(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{MaxEvents: 3})
	base := time.Unix(1700000000, 0)
	for i := 0; i < 4; i++ {
		e := ev(impl.KindRequest, "u1", "s1", "sid-1", base.Add(time.Duration(i)*time.Second))
		if err := tr.Ingest(e); err != nil {
			t.Fatalf("ingest %d: %v", i, err)
		}
	}
	if got := tr.Count(); got != 3 {
		t.Fatalf("count=%d, want 3", got)
	}
	events := tr.Events("u1")
	if len(events) != 3 {
		t.Fatalf("events=%d, want 3", len(events))
	}
	if !events[0].At.Equal(base.Add(time.Second)) {
		t.Fatalf("oldest kept at %v, want %v", events[0].At, base.Add(time.Second))
	}
}

func TestEventsSortedAfterOutOfOrderIngest(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{ReorderWindow: 30 * time.Second})
	base := time.Unix(1700000000, 0)
	stamps := []time.Duration{0, 50 * time.Second, 40 * time.Second}
	for _, d := range stamps {
		if err := tr.Ingest(ev(impl.KindRequest, "u1", "s1", "sid-1", base.Add(d))); err != nil {
			t.Fatalf("ingest at +%v: %v", d, err)
		}
	}
	events := tr.Events("u1")
	if len(events) != 3 {
		t.Fatalf("events=%d, want 3", len(events))
	}
	want := []time.Duration{0, 40 * time.Second, 50 * time.Second}
	for i, d := range want {
		if !events[i].At.Equal(base.Add(d)) {
			t.Fatalf("events[%d]=+%v, want +%v", i, events[i].At.Sub(base), d)
		}
	}
}

func TestIngestRejectsEventOutsideReorderWindow(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{ReorderWindow: 30 * time.Second})
	base := time.Unix(1700000000, 0)
	if err := tr.Ingest(ev(impl.KindRequest, "u1", "s1", "sid-1", base.Add(100*time.Second))); err != nil {
		t.Fatalf("first ingest: %v", err)
	}
	if err := tr.Ingest(ev(impl.KindRequest, "u1", "s1", "sid-1", base.Add(10*time.Second))); !errors.Is(err, impl.ErrOutOfWindow) {
		t.Fatalf("want ErrOutOfWindow, got %v", err)
	}
	if got := tr.Count(); got != 1 {
		t.Fatalf("count=%d, want 1", got)
	}
}

func TestConcurrentIngestPreservesEventCount(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{MaxEvents: 64})
	base := time.Unix(1700000000, 0)
	var wg sync.WaitGroup
	errCh := make(chan error, 120)
	for w := 0; w < 6; w++ {
		w := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				subject := "u" + string(rune('a'+w))
				e := ev(impl.KindRequest, subject, "s1", "sid-1", base.Add(time.Duration(j)*time.Second))
				if err := tr.Ingest(e); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("ingest: %v", err)
	}
	if got := tr.Count(); got != 120 {
		t.Fatalf("count=%d, want 120", got)
	}
	if got := len(tr.Subjects()); got != 6 {
		t.Fatalf("subjects=%d, want 6", got)
	}
}

func TestCountAndSubjectsSorted(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	base := time.Unix(1700000000, 0)
	inputs := []struct {
		subject string
		offset  time.Duration
	}{
		{"b", 0}, {"a", time.Second}, {"b", 2 * time.Second},
	}
	for _, in := range inputs {
		if err := tr.Ingest(ev(impl.KindRequest, in.subject, "s1", "sid-1", base.Add(in.offset))); err != nil {
			t.Fatalf("ingest %s: %v", in.subject, err)
		}
	}
	if got := tr.Count(); got != 3 {
		t.Fatalf("count=%d, want 3", got)
	}
	subjects := tr.Subjects()
	if len(subjects) != 2 || subjects[0] != "a" || subjects[1] != "b" {
		t.Fatalf("subjects=%v, want [a b]", subjects)
	}
	if got := len(tr.Events("b")); got != 2 {
		t.Fatalf("events for b=%d, want 2", got)
	}
}

func TestAuditReportsEventCount(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	base := time.Unix(1700000000, 0)
	for i := 0; i < 2; i++ {
		if err := tr.Ingest(ev(impl.KindRequest, "u1", "s1", "sid-1", base.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatalf("ingest %d: %v", i, err)
		}
	}
	_, report, err := tr.Audit("u1")
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if report.Subject != "u1" {
		t.Fatalf("report subject=%q, want u1", report.Subject)
	}
	if report.Events != 2 {
		t.Fatalf("report events=%d, want 2", report.Events)
	}
	if report.Level != impl.LevelNone {
		t.Fatalf("report level=%q, want %q", report.Level, impl.LevelNone)
	}
}

func TestAuditUnknownSubjectReturnsErrSubjectUnknown(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	if _, _, err := tr.Audit("ghost"); !errors.Is(err, impl.ErrSubjectUnknown) {
		t.Fatalf("want ErrSubjectUnknown, got %v", err)
	}
}

func TestAuditSnapshotOnlyContainsSubjectEvents(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	base := time.Unix(1700000000, 0)
	if err := tr.Ingest(ev(impl.KindRequest, "u1", "s1", "sid-1", base)); err != nil {
		t.Fatalf("ingest u1: %v", err)
	}
	if err := tr.Ingest(ev(impl.KindRequest, "u2", "s1", "sid-1", base.Add(time.Second))); err != nil {
		t.Fatalf("ingest u2: %v", err)
	}
	snapshot, _, err := tr.Audit("u1")
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	if snapshot.Subject != "u1" {
		t.Fatalf("snapshot subject=%q, want u1", snapshot.Subject)
	}
	if got := snapshot.EventCount(); got != 1 {
		t.Fatalf("snapshot events=%d, want 1", got)
	}
}

func TestScoreEmptyReportIsNone(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	if got := tr.Score(impl.Report{}); got != impl.LevelNone {
		t.Fatalf("score=%q, want %q", got, impl.LevelNone)
	}
}

func TestScoreRotationMissingIsMedium(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	report := impl.Report{Findings: []impl.Finding{{Kind: impl.FindingRotationMissing}}}
	if got := tr.Score(report); got != impl.LevelMedium {
		t.Fatalf("score=%q, want %q", got, impl.LevelMedium)
	}
}

func TestScoreStaleSessionIsLow(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	report := impl.Report{Findings: []impl.Finding{{Kind: impl.FindingStaleSession}}}
	if got := tr.Score(report); got != impl.LevelLow {
		t.Fatalf("score=%q, want %q", got, impl.LevelLow)
	}
}

func TestRotationCheckDetectsRotatedSID(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	base := time.Unix(1700000000, 0)
	if err := tr.Ingest(impl.Event{Kind: impl.KindSessionCreated, Subject: "u1", Session: "s1", SID: "sid-old", At: base}); err != nil {
		t.Fatalf("created: %v", err)
	}
	if err := tr.Ingest(impl.Event{Kind: impl.KindRotate, Subject: "u1", Session: "s1", SID: "sid-new", PrevID: "sid-old", At: base.Add(time.Second)}); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	rotated, err := tr.RotationCheck("s1")
	if err != nil {
		t.Fatalf("rotation check: %v", err)
	}
	if !rotated {
		t.Fatal("want rotated=true after SID change")
	}
}

func TestResetClearsStoredEvents(t *testing.T) {
	tr := impl.NewSessionTrace(impl.TraceConfig{})
	base := time.Unix(1700000000, 0)
	for i := 0; i < 2; i++ {
		if err := tr.Ingest(ev(impl.KindRequest, "u1", "s1", "sid-1", base.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatalf("ingest %d: %v", i, err)
		}
	}
	tr.Reset()
	if got := tr.Count(); got != 0 {
		t.Fatalf("count after reset=%d, want 0", got)
	}
	if got := len(tr.Subjects()); got != 0 {
		t.Fatalf("subjects after reset=%v, want empty", tr.Subjects())
	}
}
