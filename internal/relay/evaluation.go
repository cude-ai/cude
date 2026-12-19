package relay

import (
	"fmt"
	"slices"
	"strings"
)

// These are comparison results only. The existing acceptance and archive
// predicates remain authoritative until the board migration.
type Evaluation struct {
	WorkBlocks        map[string]string `json:",omitempty"`
	Rows              []TaskEvaluation
	Scopes            []ScopeEvaluation
	ReadyScopes       int
	Verified, Current int
}
type ScopeEvaluation struct {
	FeatureID string
	Reasons   []string
}
type TaskEvaluation struct {
	TaskID, FeatureID, Policy, Current, Result, Check string
	Required, Merged, Matched                         int
	Reasons                                           []string
}
type Comparison struct {
	Revision, Head, Commit, Result string
}

func (c ChangeRef) key() string { return fmt.Sprintf("%s/%d", c.Repository, c.Number) }

func policy(mode string) string {
	switch mode {
	case "strict", "autonomous":
		return mode
	}
	return "hybrid"
}

func prepareEvaluation(m *machine) {
	s := &m.State
	s.Evaluation = nil
	s.Quality = nil
	if !s.SupportsEvaluation || s.Phase != "active" || s.Plan == nil || s.Plan.ID != s.Current.ID {
		return
	}
	// Never annotate the cached Runner snapshot or the on-disk board.
	s.Tasks = slices.Clone(s.Tasks)
	for i, t := range s.Tasks {
		s.Tasks[i].DependencyReady = dependencyReady(t) && s.gateAllows(t.ID, "")
		if t.Status == "review" {
			s.Tasks[i].DraftRevision = t.revision()
		}
	}
	if m.Online {
		s.Evaluation = evaluate(s.Plan, s.Tasks)
		s.Quality = s.qualityOverview()
		s.Evaluation.WorkBlocks = map[string]string{}
		for _, f := range s.Plan.Features {
			if f.Confirmed {
				continue
			}
			reason := s.Plan.workWait(f, true)
			if reason == "" && f.kind() == "bug" && (f.Review != nil || f.Acceptance == "") && !s.regressionOK(f) {
				reason = errRegression.Error()
			}
			if reason != "" {
				s.Evaluation.WorkBlocks[f.ID] = reason
			}
		}
	}
}

func evaluate(plan *Plan, tasks []Task) *Evaluation {
	e := &Evaluation{Rows: []TaskEvaluation{}, Scopes: []ScopeEvaluation{}}
	passed := map[string]bool{}
	owners := map[string]*Feature{}
	for i := range plan.Features {
		f := &plan.Features[i]
		for _, id := range f.TaskIDs {
			owners[id] = f
		}
	}
	for _, t := range tasks {
		row := evaluateTask(t, owners[t.ID], policy(plan.Verification))
		if f := owners[t.ID]; f != nil && f.Confirmed && f.ready(tasks) && t.Status == "accepted" {
			row.Current = "Completed"
		}
		if row.Result == "Ready" {
			e.Verified++
			passed[t.ID] = true
		}
		if row.Current == "Completed" {
			e.Current++
		}
		e.Rows = append(e.Rows, row)
	}
	for _, f := range plan.Features {
		item := ScopeEvaluation{FeatureID: f.ID}
		if reason := plan.workWait(f, true); reason != "" {
			item.Reasons = append(item.Reasons, reason)
		}
		if f.Proposal != nil {
			item.Reasons = append(item.Reasons, "Resolve the pending plan in Work Items.")
		}
		if strings.TrimSpace(f.Criteria) == "" {
			item.Reasons = append(item.Reasons, "Define the work item acceptance criteria.")
		}
		if len(f.TaskIDs) == 0 {
			item.Reasons = append(item.Reasons, "Add the required tasks.")
		}
		if slices.ContainsFunc(f.TaskIDs, func(id string) bool { return !passed[id] }) {
			item.Reasons = append(item.Reasons, "Resolve outstanding task checks.")
		}
		hasFinal := false
		for i, c := range f.Changes {
			final := slices.Contains(f.FinalChanges, c.key())
			hasFinal = hasFinal || final
			if !final && len(f.Links[c.key()]) == 0 {
				item.Reasons = append(item.Reasons, fmt.Sprintf("Assign %s #%d to a task or mark it as final.", c.Repository, c.Number))
			}
			if i >= len(f.Evidence) || !f.Evidence[i].valid() {
				item.Reasons = append(item.Reasons, fmt.Sprintf("Verify %s #%d into %s.", c.Repository, c.Number, c.Branch))
			}
		}
		for _, repo := range f.missingFinals(tasks) {
			item.Reasons = append(item.Reasons, "Link every planned code task in "+repo+" to a final target.")
		}
		if !hasFinal {
			item.Reasons = append(item.Reasons, "Identify the final change for this work item.")
		}
		if len(item.Reasons) == 0 {
			e.ReadyScopes++
		}
		e.Scopes = append(e.Scopes, item)
	}
	return e
}

func evaluateTask(t Task, f *Feature, mode string) TaskEvaluation {
	r := TaskEvaluation{TaskID: t.ID, Policy: mode, Current: t.Status, Check: "Not run", Result: "Ready"}
	issue := func(state, reason string) {
		if slices.Contains(r.Reasons, reason) {
			return
		}
		if r.Result == "Ready" || (state == "Blocked" && r.Result != "Blocked") || (state == "Unavailable" && r.Result == "Waiting") {
			r.Result = state
			r.Reasons = append([]string{reason}, r.Reasons...)
		} else {
			r.Reasons = append(r.Reasons, reason)
		}
	}
	if f != nil {
		r.FeatureID = f.ID
		if f.Verification != "" {
			r.Policy = policy(f.Verification)
		}
	}
	if t.Status == "accepted" {
		r.Current = "Approved locally"
	} else if t.Status == "blocked" || t.Status == "error" || t.Status == "rejected" {
		issue("Blocked", "Resolve the task feedback and run it again.")
	} else if t.Status == "review" {
		issue("Waiting", "Review the draft and its local checks.")
	} else {
		issue("Waiting", "Finish the draft and local review.")
	}
	if strings.TrimSpace(t.Criteria) == "" {
		issue("Waiting", "Define acceptance criteria.")
	}
	rev := t.revision()
	if t.Status == "accepted" && (t.Code == "" || t.ApprovedRevision != rev) {
		issue("Unavailable", "No current revision-bound approval.")
	}
	if t.Output != "" && t.Output != "document" && t.Output != "report" {
		issue("Unavailable", "Update Cude to review this output type.")
	}
	if t.Check != nil {
		r.Check = t.Check.Label
		switch {
		case t.Check.Revision != rev:
			r.Check = "Stale"
			issue("Unavailable", "Repeat checks on the latest draft.")
		case t.Check.Status == "fail":
			issue("Blocked", "Fix the failed local check.")
		case t.Check.Status != "pass":
			issue("Unavailable", "Local verification is unavailable for this draft.")
		}
	} else if t.Status == "review" || t.Status == "accepted" {
		issue("Unavailable", "No recorded check for this draft.")
	}
	if t.Output == "document" || t.Output == "report" {
		return r
	}
	if f != nil {
		for i, ch := range f.Changes {
			key := ch.key()
			if !slices.Contains(f.Links[key], t.ID) {
				continue
			}
			r.Required++
			if i >= len(f.Evidence) || !f.Evidence[i].valid() {
				issue("Waiting", "Verify the linked merges in Features.")
				continue
			}
			r.Merged++
			obs := f.Comparisons[key][t.ID]
			if t.Workspace == nil {
				issue("Unavailable", "Run a repository task to compare approved files.")
			} else if t.Workspace.Repository != ch.Repository {
				issue("Unavailable", "A separate repository draft is required for this change.")
			} else if obs.Head != f.Evidence[i].Head || obs.Commit != f.Evidence[i].Commit || obs.Revision != rev || (obs.Result != "match" && obs.Result != "different") {
				issue("Unavailable", "Verify the approved files at the merge commit.")
			} else if obs.Result != "match" {
				switch r.Policy {
				case "strict":
					issue("Blocked", "The merged files differ. Reconcile the patch and verify again.")
				case "autonomous":
					issue("Waiting", "Reviewer Agent evidence is required for the differing files.")
				default:
					issue("Waiting", "Review the differences and escalate unresolved changes to a person.")
				}
			} else {
				r.Matched++
			}
		}
	}
	if r.Required == 0 {
		issue("Waiting", "Link the task to a change in the feature scope.")
	}
	return r
}
