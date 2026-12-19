package relay

import (
	"context"
	"errors"
	"slices"
	"time"
)

const reviewRole = "Independent Reviewer"

var errQuality = errors.New("Resolve the current quality gates in Check runs before continuing.")
var errScope = errors.New("Select a repository draft or feature with saved checks, matching branch, inputs and base commit. Refresh reviewed heads for feature checks.")
var errIndependent = errors.New("Assign separate QA and reviewer agents, independent of the draft author.")

type QualityGate struct {
	Task, Feature, Title, Status, Reason, Run string
	Runnable                                  bool
}
type VerificationRun struct {
	ID, Machine, Project, Task, Feature, Title, Binding, Environment, Status, Reason string
	Started, Finished                                                                time.Time
	Revisions                                                                        map[string]string
	Repositories                                                                     []RepositoryCheck
}
type RepositoryCheck struct {
	Repository, Base, Tree, Fingerprint string
	Heads                               []string
	Revision                            uint64
	Baseline, Steps                     []StepResult
	QA                                  *QAResult
	Review                              *CodeReview
	Status, Reason                      string
}
type checkGroup struct {
	repo    string
	profile CheckProfile
	tasks   []Task
	heads   []string
}
type checkScope struct {
	title, key string
	groups     []checkGroup
	revisions  map[string]string
}

func (q checkScope) roles() []string {
	var roles []string
	for _, g := range q.groups {
		if g.profile.Policy.RequireQA && !slices.Contains(roles, qaRole) {
			roles = append(roles, qaRole)
		}
		if g.profile.Policy.RequireReview && !slices.Contains(roles, reviewRole) {
			roles = append(roles, reviewRole)
		}
	}
	return roles
}
func (q checkScope) granted(sources []Source) bool {
	if len(sources) != len(q.groups) {
		return false
	}
	for _, g := range q.groups {
		if len(forProject(sources, []string{g.repo})) != 1 {
			return false
		}
	}
	return true
}
func (s State) independent(a Action) bool {
	q, e := s.checkScope(a.TaskID, a.FeatureID)
	if e != nil {
		return false
	}
	used := map[string]bool{}
	for _, role := range q.roles() {
		agent := a.Runs[role].Spec.ID
		if agent == "" || used[agent] {
			return false
		}
		used[agent] = true
		for _, g := range q.groups {
			for _, t := range g.tasks {
				keys := s.Plan.taskSteps(t)
				for i, result := range t.Results {
					if result.AgentID == agent && (i >= len(keys) || s.Plan.step(keys[i]).Kind == "draft") {
						return false
					}
				}
			}
		}
	}
	return true
}

func (s State) checkScope(task, feature string) (checkScope, error) {
	q := checkScope{revisions: map[string]string{}}
	if s.Plan == nil || (task == "") == (feature == "") {
		return q, errScope
	}
	binding := []any{s.Plan.ID, task, feature}
	ids := []string{task}
	f := s.Plan.feature(feature)
	if feature != "" {
		if f == nil || f.Confirmed || len(f.TaskIDs) == 0 {
			return q, errScope
		}
		q.title = f.Title
		ids = f.TaskIDs
		binding = append(binding, f.Revision, f.FeatureDraft, f.Review)
	} else {
		for _, owner := range s.Plan.Features {
			if slices.Contains(owner.TaskIDs, task) {
				if owner.Confirmed {
					return q, errScope
				}
				binding = append(binding, owner.ID, owner.Title, owner.Criteria)
				if owner.Work != nil {
					binding = append(binding, owner.Work)
				}
			}
		}
	}
	for _, id := range ids {
		i := slices.IndexFunc(s.Tasks, func(t Task) bool { return t.ID == id })
		if i < 0 {
			return q, errScope
		}
		t := s.Tasks[i]
		if task != "" {
			q.title = t.Title
		}
		if t.Code == "" || t.Status != "review" && t.Status != "accepted" || feature != "" && !dependencyReady(t) {
			return q, errScope
		}
		_, refs := s.Plan.contextFor(id)
		deps := dependencyInputs(t, s.Tasks)
		if !sameInputs(refs, t.Inputs) || len(deps) != len(t.DependsOn) {
			return q, errScope
		}
		q.revisions[id] = t.revision()
		binding = append(binding, t.ID, t.Title, t.Criteria, t.revision(), refs, deps)
		if t.Output != "" && feature != "" {
			continue
		}
		w := t.Workspace
		if w == nil || w.Revision != t.revision() || t.Check == nil || t.Check.Revision != w.Revision || !validPaths(w.Paths) {
			return q, errScope
		}
		profile := s.Plan.Profiles[w.Repository]
		if !profile.Policy.valid() || w.Commit != profile.Commit || w.Branch != profile.Branch || !profile.valid(w.Repository) || s.Plan.Kind == "connected" && !slices.Contains(s.Plan.ResourceKeys, w.Repository) {
			return q, errScope
		}
		n := slices.IndexFunc(q.groups, func(g checkGroup) bool { return g.repo == w.Repository })
		if n < 0 {
			n = len(q.groups)
			q.groups = append(q.groups, checkGroup{repo: w.Repository, profile: profile})
			binding = append(binding, w.Repository, profile)
		}
		q.groups[n].tasks = append(q.groups[n].tasks, t)
	}
	if len(q.groups) == 0 {
		return q, errScope
	}
	if f != nil {
		if f.Acceptance != "" && !f.reviewMatches(s.Tasks) {
			return q, errScope
		}
		for i, ch := range f.Changes {
			n := slices.IndexFunc(q.groups, func(g checkGroup) bool { return g.repo == ch.Repository })
			if n < 0 {
				return q, errScope
			}
			if !slices.Contains(f.FinalChanges, ch.key()) && len(f.Changes) > 1 {
				continue
			}
			var head string
			if f.Review != nil && i < len(f.Review.Heads) {
				head = f.Review.Heads[i]
			} else if i < len(f.Evidence) && f.Evidence[i].valid() {
				head = f.Evidence[i].Head
			}
			if !revisionID.MatchString(head) || ch.Branch != q.groups[n].profile.Branch {
				return q, errScope
			}
			q.groups[n].heads = append(q.groups[n].heads, head)
			binding = append(binding, head)
		}
		for _, g := range q.groups {
			if len(g.heads) == 0 {
				return q, errScope
			}
		}
	}
	q.key = digest(encoded(binding))
	return q, nil
}

func (s State) managedCheck(task, feature string) bool {
	if s.Plan == nil {
		return false
	}
	ids := []string{task}
	if feature != "" {
		f := s.Plan.feature(feature)
		if f == nil || f.Confirmed {
			return false
		}
		ids = f.TaskIDs
		for _, ch := range f.Changes {
			if s.Plan.Profiles[ch.Repository].Policy != nil {
				return true
			}
		}
	} else {
		for _, f := range s.Plan.Features {
			if f.Confirmed && slices.Contains(f.TaskIDs, task) {
				return false
			}
		}
	}
	for _, t := range s.Tasks {
		if t.Workspace != nil && slices.Contains(ids, t.ID) && s.Plan.Profiles[t.Workspace.Repository].Policy != nil {
			return true
		}
	}
	return false
}
func (s State) gate(task, feature, title string) QualityGate {
	q, e := s.checkScope(task, feature)
	g := QualityGate{Task: task, Feature: feature, Title: title, Status: "pending", Reason: "Run the saved checks.", Runnable: e == nil}
	if e != nil {
		g.Status = "unavailable"
		g.Reason = e.Error()
	}
	for _, v := range s.Plan.Verifications {
		if v.Task != task || v.Feature != feature {
			continue
		}
		g.Run = v.ID
		if e != nil || v.Binding != q.key || s.ID == v.Machine && s.CheckEnvironment != "" && s.CheckEnvironment != v.Environment || !q.validResult(v) {
			g.Status = "stale"
			g.Reason = "Inputs changed. Refresh the profile or reviewed heads and rerun checks."
		} else {
			g.Status, g.Reason = v.Status, v.Reason
		}
		break
	}
	return g
}
func allows(status string) bool { return status == "passed" || status == "warning" }
func (s State) gateAllows(task, feature string) bool {
	return !s.managedCheck(task, feature) || allows(s.gate(task, feature, "").Status)
}
func (s State) hasProjectCheck(t Task) bool {
	if t.Workspace == nil || !s.managedCheck(t.ID, "") || !s.gateAllows(t.ID, "") {
		return false
	}
	policy := s.Plan.Profiles[t.Workspace.Repository].Policy
	return slices.ContainsFunc(policy.Steps, func(step CheckStep) bool { return step.Required && step.Name != "Dependencies" })
}
func (s State) featureQuality(f Feature) bool {
	for _, id := range f.TaskIDs {
		if !s.gateAllows(id, "") {
			return false
		}
	}
	return s.gateAllows("", f.ID)
}
func (s State) qualityOverview() []QualityGate {
	var gates []QualityGate
	for _, t := range s.Tasks {
		if s.managedCheck(t.ID, "") {
			gates = append(gates, s.gate(t.ID, "", t.Title))
		}
	}
	for _, f := range s.Plan.Features {
		if s.managedCheck("", f.ID) {
			gates = append(gates, s.gate("", f.ID, f.Title))
		}
	}
	return gates
}

func (h *hub) prepareChecks(parent context.Context, a *Action) error {
	h.mu.Lock()
	m := h.machines[a.Machine]
	if m == nil || m.State.Version != a.Version || m.next != nil || m.State.Busy != "" || time.Since(m.seen) >= 12*time.Second {
		h.mu.Unlock()
		return versionConflict
	}
	s := m.State
	probe := *a
	e := s.validateProjectAction(*a)
	if h.schedule == nil || s.Slots == 0 {
		e = h.catalog.prepare(s, &probe)
	}
	h.mu.Unlock()
	if e != nil {
		return e
	}
	q, e := s.checkScope(a.TaskID, a.FeatureID)
	if e != nil {
		return e
	}
	keys := []string{}
	for _, g := range q.groups {
		keys = append(keys, g.repo)
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	_, e = h.integrations.repositoryAccess(ctx, s.Plan, keys, a)
	a.checkoutFingerprint = q.key
	return e
}

func (p *Plan) validCheckHistory() bool {
	if len(p.Verifications) == 0 {
		return true
	}
	if len(p.Verifications) > 64 || len(encoded(p.Verifications)) > 2<<20 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range p.Verifications {
		if !executionFile.MatchString(v.ID+".json") || seen[v.ID] || v.Project != p.ID || !hashPattern.MatchString(v.Binding) || v.Started.IsZero() || v.Finished.Before(v.Started) || !slices.Contains([]string{"passed", "failed", "warning", "unavailable", "canceled", "timed-out", "interrupted"}, v.Status) {
			return false
		}
		seen[v.ID] = true
	}
	return true
}
func (p *Plan) prependCheck(v VerificationRun) {
	runs := append([]VerificationRun{v}, p.Verifications...)
	// Drop old attempts before dropping any subject's most recent result.
	for len(runs) > 64 || len(encoded(runs)) > 2<<20 {
		seen := map[string]bool{}
		remove := len(runs) - 1
		for i, item := range runs {
			k := item.Task + "/" + item.Feature
			if seen[k] {
				remove = i
			}
			seen[k] = true
		}
		runs = slices.Delete(runs, remove, remove+1)
	}
	p.Verifications = runs
}
func (b board) permitsChecks(next board, c recordChange, machine string) bool {
	if c.Operation != "runChecks" {
		return encoded(b.Plan.Verifications) == encoded(next.Plan.Verifications)
	}
	if len(next.Plan.Verifications) == 0 {
		return false
	}
	v := next.Plan.Verifications[0]
	if v.Binding != c.CheckKey || v.Machine != machine || v.Task != c.TaskID || v.Feature != c.FeatureID {
		return false
	}
	s := State{ID: machine, Plan: b.Plan, Tasks: b.Tasks}
	q, e := s.checkScope(c.TaskID, c.FeatureID)
	if e != nil || q.key != v.Binding || encoded(v.Revisions) != encoded(q.revisions) || !q.validResult(v) {
		return false
	}
	p := *b.Plan
	p.recordCheck(v, b.Tasks)
	b.Plan = &p
	return encoded(b) == encoded(next)
}
