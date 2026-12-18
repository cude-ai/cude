package relay

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const proposalScript = `
 *'Plan incremental development only'*) result='{"outcome":"Members see a useful guide.","items":[{"title":"Draft a guide","criteria":"Give a worked example","priority":"P1"},{"title":"List checks","criteria":"Verify the guide","priority":"P2"}]}';;
 *'Review the product scope'*'architect_feedback'*) result='{"decision":"ready","design":"Separate content and checks.","steps":[{"approach":"Write the guide","output":"document","after":[]},{"approach":"Review the examples","output":"report","after":[1]}]}';;
 *'Review the product scope'*) result='{"decision":"revise","question":"Include test cases","design":"Need checks"}';;
 *'Step: Technical review.'*'previous_candidate'*) result='{"text":"Example now present","ok":true}';;
 *'Step: Technical review.'*) result='{"text":"Missing example","ok":false}';;
 *'Step: Product acceptance.'*) result='{"text":"Criteria met","ok":true}';;
 *'Output: draft'*'previous_candidate'*) result='{"text":"Added example","code":"An example of the safe default.","ok":true}';;
`

func TestDeliveryScheduled(t *testing.T) {
	h, s, k, dsn := scheduleFixture(t)
	fake(t, os.Getenv("PATH"), "codex", strings.Replace(actor, " *'Recommend a development workflow'", proposalScript+" *'Recommend a development workflow'", 1))
	p := copyJSON(h.schedule.policy)
	for _, agent := range []string{"product-owner", "architect", "reviewer"} {
		p.Agents[agent] = agentRule{Models: []string{"codex"}}
	}
	p.Projects["first"] = projectRule{Mode: "autonomous", ReworkLimit: 1}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Policy: &p, Version: p.Version}, 200)
	fill := func(a Action) Action {
		a.Machine = s.ID
		a.PlanID = s.Current.ID
		a.Version = s.Version
		a.CatalogVersion = h.catalog.Version
		return a
	}
	edit := func(a Action) {
		t.Helper()
		apiCheck(t, h, "action", h.admin, fill(a), 200)
		cmd := h.machines[s.ID].next
		if cmd == nil {
			t.Fatal("missing board command")
		}
		r := runner{state: copyJSON(s), publish: func(State) {}}
		if err := r.apply(t.Context(), *cmd); err != nil {
			t.Fatal(err)
		}
		s = r.state
		s.Version++
		s.RecordPermit = cmd.RecordPermit
		apiCheck(t, h, "poll", k, s, 200)
		if e := h.machines[s.ID].RecordProblem; e != "" {
			t.Fatal("commit", e)
		}
	}
	refresh := func() {
		t.Helper()
		var reply response
		if json.Unmarshal(apiCheck(t, h, "poll", k, s, 200).Body.Bytes(), &reply) != nil || reply.Refresh == nil {
			t.Fatal("no refresh")
		}
		s.Tasks = reply.Refresh.Tasks
		s.Plan = reply.Refresh.Plan
		s.Version++
		apiCheck(t, h, "poll", k, s, 200)
	}
	work := func() workReport {
		t.Helper()
		offer := pullFixture(t, h, k, workPoll{Free: true}).Offer
		if offer == nil {
			t.Fatal("missing offer", h.jobsView(localAdmin, false).Jobs)
		}
		v := executeOffer(t.Context(), options{Dir: directory(t)}, offer, func(workReport) {})
		if v.Outcome != "succeeded" {
			t.Fatal("failed", v.Outcome, v.Stage)
		}
		pullFixture(t, h, k, workPoll{Active: []workReport{v, v}})
		return v
	}
	edit(Action{Op: "saveFeature", Draft: &FeatureDraft{Title: "Guide", Priority: "P1", Criteria: "Useful examples"}})
	id := s.Plan.Features[1].ID
	req := fill(Action{Op: "planTasks", FeatureID: id})
	apiCheck(t, h, "action", h.admin, req, 200)
	apiCheck(t, h, "action", h.admin, req, 409)
	v := work()
	if v.Proposal == nil || v.Proposal.Rounds != 2 || h.schedule.jobs[v.ID].Status != "completed" {
		t.Fatal("missing plan", h.schedule.jobs[v.ID].Reason)
	}
	refresh()
	if len(s.Tasks) != 3 || s.Plan.feature(id).Proposal == nil {
		t.Fatal("premature changes")
	}
	apiCheck(t, h, "action", h.admin, fill(Action{Op: "decidePlan", FeatureID: id, Choice: "adopt", Manifest: digest("old")}), 409)
	adopt := Action{Op: "decidePlan", FeatureID: id, Choice: "adopt", Manifest: v.Proposal.ID}
	edit(adopt)
	apiCheck(t, h, "action", h.admin, fill(adopt), 409)
	if len(s.Tasks) != 5 || s.Tasks[4].DependsOn[0] != s.Tasks[3].ID || s.Plan.feature(id).Revision != 2 || pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("adoption")
	}
	apiCheck(t, h, "action", h.admin, fill(Action{Op: "approvePlan", FeatureID: id, PlanRevision: 2}), 200)
	blocked := work()
	job := h.schedule.jobs[blocked.ID]
	if job.Reworks != 1 || job.Status != "queued" || job.Checkpoint == nil {
		t.Fatal("rework", job.Status, job.Reason)
	}
	restore := newHub(h.dir)
	if err := openRecords(t.Context(), restore, dsn); err != nil {
		t.Fatal(err)
	}
	saved := restore.schedule.jobs[job.ID]
	restore.records.db.Close()
	if saved.Reworks != 1 || saved.Checkpoint == nil || saved.Checkpoint.Decision != "Missing example" {
		t.Fatal("lost budget")
	}
	policy := h.schedule.policy.Projects[job.Project]
	h.schedule.policy.Projects[job.Project] = projectRule{Mode: "autonomous"}
	if state, why, err := h.ready(t.Context(), job, nil); state.Plan != nil || why == "" || err != nil {
		t.Fatal("lower budget ignored")
	}
	h.schedule.policy.Projects[job.Project] = policy
	done := work()
	if done.ID != job.ID || done.Task.Status != "review" || len(done.Task.Results) != 3 || done.Task.Results[2].Role != outcomeRole || !strings.Contains(done.Task.Code, "safe default") || h.schedule.jobs[done.ID].Status != "completed" {
		t.Fatal("review", h.schedule.jobs[done.ID].Reason)
	}
	refresh()
	if s.Tasks[3].Status != "review" || pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("agent bypassed human review")
	}
	s.Path = directory(t)
	edit(Action{Op: "accept", TaskID: s.Tasks[3].ID, DraftRevision: s.Tasks[3].revision()})
	next := pullFixture(t, h, k, workPoll{Free: true}).Offer
	if next == nil || next.Action.TaskID != s.Tasks[4].ID || s.Plan.feature(id).Confirmed {
		t.Fatal("dependency release")
	}
	fake(t, os.Getenv("PATH"), "codex", strings.Replace(actor, " *'Recommend a development workflow'", ` *'Output: draft'*) result='{"text":"Which browser?","ok":false,"human":true}';;
 *'Recommend a development workflow'`, 1))
	question := executeOffer(t.Context(), options{Dir: directory(t)}, next, func(workReport) {})
	if question.Task == nil || !question.Task.Escalated || question.Task.Code != "" {
		t.Fatal("question lost", question.Outcome)
	}
	pullFixture(t, h, k, workPoll{Active: []workReport{question}})
	refresh()
	if !s.Tasks[4].Escalated || h.schedule.jobs[question.ID].Reworks != 0 {
		t.Fatal("automatic answer")
	}
	answer := Action{Op: "resolveBlock", TaskID: s.Tasks[4].ID, FeatureID: id, Text: "Use Chromium"}
	edit(answer)
	if s.Tasks[4].Escalated || s.Tasks[4].Status != "rejected" || s.Tasks[4].Decision != responseText(answer.Text) {
		t.Fatal("missing response")
	}
	apiCheck(t, h, "action", h.admin, fill(answer), 409)
}

func TestDeliveryDecisions(t *testing.T) {
	f := Feature{ID: "scope", Revision: 1, FeatureDraft: FeatureDraft{Title: "Pricing", Criteria: "Two prices", Priority: "P1"}}
	s := State{Phase: "active", SupportsPlanning: true, SupportsDecisions: true, Plan: &Plan{ID: "one", Kind: "connected", ResourceKeys: []string{"github:1", "gitlab:2"}, Features: []Feature{f}}, Current: Project{ID: "one"}}
	p := Proposal{Owner: "product-owner", Architect: "architect", Rounds: 1, Outcome: "One source of truth", Design: "Separate components", Basis: planBasis(s.Plan, nil, &f), Items: []PlannedItem{{Title: "Define query", Criteria: "Two currencies", Priority: "P1", Approach: "Implement API", Repository: "github:1"}, {Title: "Display result", Criteria: "Label both currencies", Priority: "P2", Approach: "Render UI", Repository: "gitlab:2", After: []int{1}}}}
	for _, change := range []func(*Proposal){
		func(x *Proposal) { x.Items[1].After = []int{2} }, func(x *Proposal) { x.Items[0].After = []int{2} }, func(x *Proposal) { x.Items[1].After = []int{1, 1} }, func(x *Proposal) { x.Items[0].Repository = "github:99" }, func(x *Proposal) { x.Architect = x.Owner }, func(x *Proposal) { x.Items[0].Title = x.Items[1].Title }, func(x *Proposal) { x.Rounds = 3 }, func(x *Proposal) { x.Basis = digest("stale") }, func(x *Proposal) { x.Items[0].Output = "deploy" },
	} {
		n := copyJSON(p)
		change(&n)
		if n.valid(s.Plan, s.Tasks, &f) {
			t.Fatal("invalid plan accepted")
		}
	}
	p.ID = p.fingerprint()
	s.Plan.Features[0].Proposal = &p
	a := Action{Op: "decidePlan", Choice: "adopt", PlanID: "one", FeatureID: "scope", Manifest: p.ID}
	old := board{Plan: copyJSON(s.Plan)}
	if err := decidePlan(&s, a); err != nil {
		t.Fatal(err)
	}
	change := recordChange{Operation: a.Op, PlanDecision: a.Choice, ProposalID: p.ID, Actor: localAdmin, FeatureID: "scope"}
	next := board{Plan: s.Plan, Tasks: s.Tasks}
	if !old.permitsDelivery(next, change, false) {
		t.Fatal("incorrect decision")
	}
	next.Tasks[0].Title = "Other"
	if old.permitsDelivery(next, change, false) {
		t.Fatal("modified proposal committed")
	}
	change.Actor.Role = memberRole
	next.Tasks[0].Title = p.Items[0].Title
	if old.permitsDelivery(next, change, false) {
		t.Fatal("member adopted plan")
	}
	for i := range s.Tasks {
		s.Tasks[i].Workspace = &Workspace{CheckoutRequest: CheckoutRequest{Repository: p.Items[i].Repository}}
	}
	f = s.Plan.Features[0]
	f.Changes = []ChangeRef{{"github:1", "main", 1}, {"gitlab:2", "release", 9}}
	f.FinalChanges = []string{f.Changes[0].key()}
	f.Links = map[string][]string{f.Changes[0].key(): {s.Tasks[0].ID}}
	if missing := f.missingFinals(s.Tasks); len(missing) != 1 || missing[0] != "gitlab:2" {
		t.Fatal("missing final repository")
	}
	f.FinalChanges = append(f.FinalChanges, f.Changes[1].key())
	if len(f.missingFinals(s.Tasks)) != 1 {
		t.Fatal("unrelated final request")
	}
	f.Links[f.Changes[1].key()] = []string{s.Tasks[1].ID}
	if len(f.missingFinals(s.Tasks)) != 0 || f.ready(s.Tasks) {
		t.Fatal("local output cannot finish")
	}
}

func TestDeliveryAcrossRepositories(t *testing.T) {
	r := statusFixture(t)
	d := verifiedFixture().FeatureDraft
	d.TaskIDs = []string{"api", "ui"}
	d.Changes = []ChangeRef{{"github:1", "main", 1}, {"gitlab:2", "stable", 2}}
	d.FinalChanges = []string{d.Changes[0].key(), d.Changes[1].key()}
	d.Links = map[string][]string{d.FinalChanges[0]: {"api"}, d.FinalChanges[1]: {"ui"}}
	must(t, r, Action{Op: "acceptance", Choice: "separate"})
	r.state.Tasks = []Task{approvedTask("api"), approvedTask("ui")}
	must(t, r, Action{Op: "saveFeature", Choice: "managed", Draft: &d, Sources: []Source{{Key: "github:1"}, {Key: "gitlab:2"}}})
	f := &r.state.Plan.Features[0]
	for i := range r.state.Tasks {
		task := &r.state.Tasks[i]
		repo := d.Changes[i].Repository
		task.Brief = &WorkBrief{Feature: f.ID, Repository: repo, Approach: "Cover the API and client"}
		task.Workspace.Repository = repo
		task.ApprovedRevision = task.revision()
		task.Check.Revision = task.ApprovedRevision
	}
	a := Action{FeatureID: f.ID, Op: "reviewHeads", Heads: []string{sampleProof().Head, sampleProof().Head}}
	delete(f.Links, d.FinalChanges[1])
	if command(r, a) == nil {
		t.Fatal("unlinked final authorized")
	}
	f.Links[d.FinalChanges[1]] = []string{"ui"}
	must(t, r, a)
	a.Op, a.Manifest = "authorizeMerge", f.Review.Manifest
	must(t, r, a)
	complete := Action{Op: "confirmFeature", FeatureID: f.ID}
	for i, task := range r.state.Tasks {
		if command(r, complete) == nil {
			t.Fatal("premature completion", i)
		}
		proof := sampleProof()
		check := Action{Op: "checkMerge", FeatureID: f.ID, ChangeIndex: i, Merge: proof}
		check.Comparison = map[string]Comparison{task.ID: {task.ApprovedRevision, proof.Head, proof.Commit, "different"}}
		must(t, r, check)
		if command(r, complete) == nil {
			t.Fatal("accepted different files")
		}
		check.Comparison = map[string]Comparison{task.ID: {task.ApprovedRevision, proof.Head, proof.Commit, "match"}}
		must(t, r, check)
	}
	must(t, r, complete)
	if !f.Confirmed || f.Decision.AcceptedAt == nil {
		t.Fatal("missing final acceptance")
	}
}

func TestDeliveryBudgets(t *testing.T) {
	task := Task{Brief: &WorkBrief{Feature: "scope"}, Status: "blocked", Decision: "Missing data", Results: []Result{{Text: "Missing data"}}}
	rule := projectRule{Mode: "autonomous", ReworkLimit: 2}
	job := dispatchJob{jobSummary: jobSummary{Status: "running", ReworkLimit: 1, Attempts: []dispatchAttempt{{}}}}
	for _, mode := range []string{"manual", "supervised"} {
		if ok, _ := job.revise(&task, projectRule{Mode: mode, ReworkLimit: 2}); ok {
			t.Fatal(mode)
		}
	}
	task.Escalated = true
	if ok, _ := job.revise(&task, rule); ok {
		t.Fatal("bypassed person")
	}
	task.Escalated = false
	if ok, _ := job.revise(&task, rule); !ok {
		t.Fatal("expected revision")
	}
	if ok, _ := job.revise(&task, rule); ok {
		t.Fatal("budget raised")
	}
	job.ReworkLimit = 2
	if ok, _ := job.revise(&task, rule); ok {
		t.Fatal("repeated work")
	}
	p := defaultScheduling()
	p.Projects["one"] = projectRule{Mode: "autonomous", ReworkLimit: 4}
	if p.valid() {
		t.Fatal("invalid limit")
	}
}
