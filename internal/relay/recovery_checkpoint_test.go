package relay

import (
	"os"
	"strings"
	"testing"
)

func TestProviderPlanningResume(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	bin := os.Getenv("PATH")
	script := strings.Replace(actor, " *'Recommend a development workflow'", proposalScript+" *'Recommend a development workflow'", 1)
	fake(t, bin, "codex", strings.Replace(script, `prompt=$(/bin/cat)`, `prompt=$(/bin/cat)
 case "$prompt" in *'Review the product scope'*) echo 'HTTP 429' >&2; exit 1;;esac`, 1))
	fake(t, bin, "claude", strings.Replace(script, "*'Review the product scope'*'architect_feedback'*", "*'Review the product scope'*'Members see a useful guide.'*", 1))
	s.Engines = runtimes()
	s.auth("claude", "ok")
	apiCheck(t, h, "poll", k, s, 200)
	p := copyJSON(h.schedule.policy)
	p.Agents["product-owner"] = agentRule{Models: []string{"codex"}}
	p.Agents["architect"] = agentRule{Models: []string{"codex", "claude"}}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Policy: &p, Version: p.Version}, 200)
	apiCheck(t, h, "action", h.admin, Action{Op: "planTasks", FeatureID: "feature", Machine: s.ID, PlanID: "first", Version: s.Version, CatalogVersion: h.catalog.Version}, 200)
	run := func(resume bool) workReport {
		t.Helper()
		offer := pullFixture(t, h, k, workPoll{Free: true}).Offer
		if offer == nil {
			t.Fatal("missing offer", h.jobsView(localAdmin, false).Jobs)
		}
		if resume && (len(offer.Action.Runs) != 1 || offer.Action.Runs[designRole].Spec.ID != "architect" || !offer.Planning.complete()) {
			t.Fatal("replayed product owner")
		}
		v := executeOffer(t.Context(), options{Dir: directory(t)}, offer, func(workReport) {})
		pullFixture(t, h, k, workPoll{Active: []workReport{v}})
		return v
	}
	first := run(false)
	if first.Outcome != "quota" || !first.Planning.complete() {
		t.Fatal(first.Outcome)
	}
	second := run(true)
	if second.ID != first.ID || second.Outcome != "succeeded" || second.Proposal == nil || h.schedule.jobs[first.ID].Status != "completed" {
		t.Fatal(second.Outcome, h.schedule.jobs[first.ID].Reason)
	}
	if !first.Planning.matches(second.Proposal) {
		t.Fatal("outcome lost")
	}
	second.Proposal.Items[0].Criteria = "Changed without review"
	if first.Planning.matches(second.Proposal) {
		t.Fatal("changed product criteria")
	}
}
func TestProviderPreserveDraft(t *testing.T) {
	p := &Plan{Roles: []string{"Developer", "Reviewer"}}
	prev := Task{ID: "first", Status: "waiting", Results: []Result{{Role: "Developer", AgentID: "developer", Text: "Drafted"}}, Code: "Original"}
	prev.Check = &LocalCheck{Status: "pass", Revision: prev.revision()}
	next := copyJSON(prev)
	next.Results = append(next.Results, Result{Role: "Reviewer", AgentID: "reviewer", Text: "OK"})
	j := dispatchJob{Roles: map[string]string{"Reviewer": "reviewer"}}
	if !validContinuation(p, &prev, &next, j) {
		t.Fatal("valid continuation rejected")
	}
	for _, edit := range []func(*Task){
		func(t *Task) { t.Code = "Other" }, func(t *Task) { t.Check.Status = "fail" }, func(t *Task) { t.Results[0].Text = "Other" }, func(t *Task) { t.Results[1].AgentID = "developer" },
	} {
		c := copyJSON(next)
		edit(&c)
		if validContinuation(p, &prev, &c, j) {
			t.Fatal("substituted checkpoint")
		}
	}
}
