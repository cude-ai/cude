package relay

import (
	"testing"
	"time"
)

func TestProjectMetrics(t *testing.T) {
	var w metricWindow
	at := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	task := approvedTask("one")
	task.Status = "backlog"
	task.Check = nil
	b := board{Plan: &Plan{}, Tasks: []Task{task}}
	observe := func(i int64, c recordChange) {
		t.Helper()
		if err := w.observe(recordEntry{Revision: i, At: at.Add(time.Duration(i) * time.Minute), recordSummary: recordSummary{Change: c}}, b); err != nil {
			t.Fatal(err)
		}
	}
	observe(1, recordChange{})
	if r := w.result(); r.Reopened != nil || r.Utilization != nil || r.Failed != nil {
		t.Fatal("missing is not zero")
	}
	start, end := at.Add(90*time.Second), at.Add(125*time.Second)
	b.Tasks[0].Status = "review"
	b.Tasks[0].Check = &LocalCheck{Revision: task.revision(), Status: "fail"}
	f := verifiedFixture()
	f.Evidence = nil
	b.Plan.Features = []Feature{f, f}
	observe(2, recordChange{Operation: "task", Generation: 1, StartedAt: &start, FinishedAt: &end})
	b.Tasks[0].Status = "rejected"
	observe(3, recordChange{})
	for i := range b.Plan.Features {
		b.Plan.Features[i].Evidence = []*MergeEvidence{sampleProof()}
	}
	observe(4, recordChange{})
	observe(5, recordChange{})
	r := w.result()
	if r.Reviews != 1 || *r.ReviewSeconds != 60 || r.Merges != 1 || r.TimedMerges != 1 || *r.MergeSeconds != 120 || *r.Failed != 1 || *r.Reopened != 1 || *r.Utilization != 12.5 || r.Runs != 1 {
		t.Fatalf("unexpected metrics %+v", r)
	}
	if w.observe(recordEntry{Revision: 7, At: end}, b) == nil {
		t.Fatal("accepted gap")
	}
}
func TestMetricsSkipPartialIntervals(t *testing.T) {
	var w metricWindow
	at := time.Now()
	b := board{Plan: &Plan{}, Tasks: []Task{{ID: "one", Status: "review"}}}
	if err := w.observe(recordEntry{Revision: 42, At: at}, b); err != nil {
		t.Fatal(err)
	}
	b.Plan.Features = []Feature{verifiedFixture()}
	b.Tasks[0].Status = "accepted"
	if err := w.observe(recordEntry{Revision: 43, At: at.Add(time.Hour)}, b); err != nil {
		t.Fatal(err)
	}
	r := w.result()
	if r.ReviewSeconds != nil || r.MergeSeconds != nil || r.Merges != 1 || r.Utilization != nil || *r.Failed != 0 || *r.Reopened != 0 {
		t.Fatal("inferred missing data", r)
	}
}
