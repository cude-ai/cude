package relay

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLegacyWorkScope(t *testing.T) {
	const raw = `{"Title":"Original","Criteria":"Preserve approvals","Priority":"P2","TaskIDs":null,"Changes":null,"ID":"original","Revision":1,"Evidence":null,"Confirmed":false}`
	var f Feature
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(f)
	if string(out) != raw || f.kind() != "feature" {
		t.Fatal(string(out))
	}
}

func TestWorkIntakeAndPersistence(t *testing.T) {
	r := statusFixture(t)
	for _, kind := range []string{"feature", "bug", "improvement", "technical-debt", "research"} {
		d := FeatureDraft{Title: "Check " + kind, Criteria: "Meets the outcome", Work: &WorkSpec{Kind: kind}}
		if kind == "bug" {
			d.Criteria = ""
			d.Priority = "P0"
		}
		before := copyJSON(*r.transfer("first"))
		a := Action{Op: "saveFeature", Text: "Reporter", Draft: &d}
		must(t, r, a)
		next := *r.transfer("first")
		if validateBoard(next) != nil || !before.permitsDelivery(next, recordChange{Actor: Actor{Name: "Reporter"}, Operation: a.Op, WorkHash: digest(encoded(d.normalized()))}, false) {
			t.Fatalf("invalid board %s", kind)
		}
		got := next.Plan.Features[len(next.Plan.Features)-1]
		if got.kind() != kind || got.ReportedBy != "Reporter" || got.Criteria == "" {
			t.Fatal(got)
		}
		if kind == "bug" && (got.triageGap() == "" || got.Work.Bug.Severity != "major") {
			t.Fatal("untriaged bug runnable")
		}
		if kind != "feature" {
			d.Work = nil
			d.Priority = "P2"
			a.FeatureID = got.ID
			if command(r, a) == nil {
				t.Fatal("legacy overwrite")
			}
		}
	}
	for _, w := range []*WorkSpec{{Kind: "other"}, {Kind: "feature", Bug: &BugReport{}}, {Kind: "bug", Bug: &BugReport{Severity: "urgent"}}, {Kind: "bug", Related: "another-project"}, {Kind: "bug", Bug: &BugReport{Repository: "github:5"}}} {
		if command(r, Action{Op: "saveFeature", Draft: &FeatureDraft{Title: "Invalid", Criteria: "Do not save", Work: w}}) == nil {
			t.Fatal(w)
		}
	}
	var m metricWindow
	if m.observe(recordEntry{Revision: 1}, *r.transfer("first")) != nil || m.WorkItems["bug"].Total != 1 || len(m.WorkItems) != 5 {
		t.Fatal(m.WorkItems)
	}
}

func TestWorkDependenciesAndScheduler(t *testing.T) {
	a := Feature{ID: "a", FeatureDraft: FeatureDraft{TaskIDs: []string{"x"}, Work: &WorkSpec{Kind: "feature", DependsOn: []string{"b"}}}}
	b := Feature{ID: "b", FeatureDraft: FeatureDraft{TaskIDs: []string{"y"}, Work: &WorkSpec{Kind: "improvement", Related: "a"}}}
	p := &Plan{Features: []Feature{a, b}}
	tasks := []Task{{ID: "x"}, {ID: "y", DependsOn: []string{"x"}}}
	if p.workGraph(tasks) != errWorkCycle {
		t.Fatal("missed mixed cycle")
	}
	tasks[1].DependsOn = nil
	if p.workGraph(tasks) != nil || p.workWait(a, false) == "" {
		t.Fatal("prerequisite not enforced")
	}
	b.Work.DependsOn = []string{"a"}
	if p.workGraph(tasks) != errWorkCycle {
		t.Fatal("missed cycle")
	}
	b.Work.DependsOn = nil
	a.Work.DependsOn = nil
	b.Work.Blocking = true
	if p.workWait(a, false) != "" || p.workWait(a, true) == "" {
		t.Fatal("block only completion")
	}
	p.Features[0].Confirmed = true
	if p.workGraph(tasks) != errLink {
		t.Fatal("cannot reopen completed work")
	}
	b.Work.Blocking = false
	if p.workGraph(tasks) != nil {
		t.Fatal("informational link rejected")
	}
	j := dispatchJob{jobSummary: jobSummary{Kind: "task", Priority: "P0"}}
	now := time.Now()
	top := j.rank(now)
	j.Priority = "P1"
	if j.rank(now) <= top {
		t.Fatal("urgent job not prioritized")
	}
}

func TestBugDecisionNeedsProofAndMerge(t *testing.T) {
	r := statusFixture(t)
	task := approvedTask("one")
	r.state.Tasks = []Task{task}
	d := verifiedFixture().FeatureDraft
	d.Links = map[string][]string{d.Changes[0].key(): {"one"}}
	d.FinalChanges = []string{d.Changes[0].key()}
	d.Work = &WorkSpec{Kind: "bug", Bug: &BugReport{Severity: "critical", Reproduction: "reproduced", Steps: "Export", Expected: "50 rows", Actual: "49 rows", Cause: "Off by one", Fix: "Include the end"}}
	save := Action{Op: "saveFeature", Choice: "managed", Draft: &d, Sources: []Source{{Key: "github:1"}}}
	must(t, r, save)
	f := &r.state.Plan.Features[0]
	save.FeatureID = f.ID
	review := Action{FeatureID: f.ID, Op: "reviewHeads", Heads: []string{sampleProof().Head}}
	approve := func() error {
		must(t, r, review)
		return command(r, Action{Op: "authorizeMerge", FeatureID: f.ID, Heads: review.Heads, Manifest: f.Review.Manifest})
	}
	if !errors.Is(approve(), errRegression) {
		t.Fatal("missing proof accepted")
	}
	d.Work = copyJSON(d.Work)
	d.Work.Bug.Exception = "UI-only check"
	d.Work.Bug.After = "Exported 50 rows"
	d.Work.Bug.Heads = strings.Repeat("f", 40)
	must(t, r, save)
	if !errors.Is(approve(), errRegression) {
		t.Fatal("stale proof accepted")
	}
	d.Work = copyJSON(d.Work)
	d.Work.Bug.Heads = sampleProof().Head
	must(t, r, save)
	if err := approve(); err != nil {
		t.Fatal(err)
	}
	done := Action{Op: "confirmFeature", FeatureID: f.ID}
	if command(r, done) == nil {
		t.Fatal("missing merge accepted")
	}
	must(t, r, Action{Op: "checkMerge", FeatureID: f.ID, Merge: sampleProof(), Comparison: map[string]Comparison{"one": {task.ApprovedRevision, sampleProof().Head, sampleProof().Commit, "match"}}})
	must(t, r, done)
	if !f.Confirmed || validateBoard(*r.transfer("first")) != nil {
		t.Fatal("verified fix not persisted")
	}
}

func TestBugDiscoveryAndRegression(t *testing.T) {
	report := ReviewFinding{Severity: "high", Category: "logic", File: "export.ts", Line: 35, Description: "Empty export", Recommendation: "Export all rows", Status: "open"}
	rev := CodeReview{checkAuthor: checkAuthor{Agent: "reviewer", Model: "fast", Revision: 1}, Verdict: "changes-requested", Summary: "Row lost", Findings: []ReviewFinding{report, report}}
	p := &Plan{Profiles: map[string]CheckProfile{"github:1": {Policy: &CheckPolicy{RequireReview: true}}}, Features: []Feature{{ID: "parent"}}}
	v := VerificationRun{ID: "review", Status: "failed", Feature: "parent", Repositories: []RepositoryCheck{{Repository: "github:1", Status: "failed", Review: &rev}}}
	p.recordCheck(v, nil)
	v.ID = "retry"
	p.recordCheck(v, nil)
	if len(p.Features) != 2 || p.Features[1].Work.Related != "parent" || len(p.Features[1].TaskIDs) != 0 || p.Features[1].FindingID == "" || p.Features[1].triageGap() == "" {
		t.Fatal("unexpected discovery", p.Features)
	}
	base := StepResult{Required: true, CommandHash: "x", ToolHash: "t", Format: "junit", Tests: TestSummary{Failed: 1}}
	step := base
	step.Tests = TestSummary{Fixed: 1, Cases: []TestCase{{Name: "export all", Change: "fixed", Status: "passed"}}}
	result := RepositoryCheck{Baseline: []StepResult{base}, Steps: []StepResult{step}}
	if !result.provesFix("export all") || result.provesFix("other") {
		t.Fatal("wrong regression identity")
	}
	result.Baseline[0].ToolHash = "changed"
	if result.provesFix("export all") {
		t.Fatal("tool mismatch")
	}
}
