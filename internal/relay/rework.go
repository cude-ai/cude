package relay

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var needsAnswer = errors.New("An administrator must answer the open question in Work Items first.")

func responseText(text string) string { return "Administrator response: " + strings.TrimSpace(text) }

func (s State) resolveBlock(a Action) error {
	if !s.SupportsPlanning || s.Plan == nil || s.Phase != "active" || a.PlanID != s.Plan.ID || s.Current.ID != a.PlanID || s.readOnlyProject() || !planText(a.Text, 1200) {
		return versionConflict
	}
	t := jobTask(s.Tasks, a.TaskID)
	if t == nil || !t.Escalated || t.Status != "blocked" || t.Brief == nil || t.Brief.Feature != a.FeatureID {
		return versionConflict
	}
	return nil
}

// Validate author separation across a resumed attempt as well as a fresh one.
func reviewersSeparate(p *Plan, t Task, runs AgentRuns) bool {
	writers := map[string]bool{}
	reviewers := map[string]bool{}
	for i, key := range p.taskSteps(t) {
		agent := runs[key].Spec.ID
		if t.Status == "waiting" && i < len(t.Results) {
			agent = t.Results[i].AgentID
		}
		if agent == "" {
			return false
		}
		switch p.step(key).Kind {
		case "draft":
			writers[agent] = true
		case "review":
			if key == outcomeRole && reviewers[agent] {
				return false
			}
			reviewers[agent] = true
		}
	}
	for id := range writers {
		if reviewers[id] {
			return false
		}
	}
	return true
}

func (j *dispatchJob) revise(t *Task, rule projectRule) (bool, string) {
	if t.Escalated {
		return false, "Administrator input required in Work Items"
	}
	if t.Brief == nil || rule.Mode != "autonomous" || j.ReworkLimit == 0 {
		return false, "Review requires changes"
	}
	if j.Reworks >= min(j.ReworkLimit, rule.ReworkLimit, maxRework) {
		return false, "Rework budget exhausted. Review the feedback."
	}
	if len(t.Results) == 0 || strings.TrimSpace(t.Decision) == "" {
		return false, "Feedback unavailable. Review the draft."
	}
	if j.Checkpoint != nil && j.Checkpoint.Code == t.Code && j.Checkpoint.Decision == t.Decision {
		return false, "No progress. Review the repeated feedback."
	}
	j.Reworks++
	j.Checkpoint = t
	j.RevisionInput = nil
	j.finish("queued", fmt.Sprintf("Rework %d of %d", j.Reworks, j.ReworkLimit))
	last := &j.Attempts[len(j.Attempts)-1]
	last.Result = "changes requested"
	return true, j.Reason
}

// Evidence from another task or a different draft cannot direct a new attempt.
func (p *Plan) taskFeedback(t Task, a Action) fields {
	if t.Status != "rejected" && t.Status != "blocked" {
		return nil
	}
	feedback := fields{"decision": t.Decision}
	if t.Workspace != nil || a.Checkout != nil {
		if t.Workspace == nil || a.Checkout == nil || a.Snapshot == nil || t.Workspace.Commit != a.Snapshot.Commit || encoded(t.Workspace.CheckoutRequest) != encoded(*a.Checkout) {
			return feedback
		}
	}
	feedback["previous_candidate"] = t.Code
	for _, check := range p.Verifications {
		if check.Task != t.ID || check.Revisions[t.ID] != t.revision() {
			continue
		}
		if !allows(check.Status) {
			feedback["gate_reason"] = check.Reason
			for _, repo := range check.Repositories {
				if t.Workspace != nil && repo.Repository == t.Workspace.Repository {
					feedback["review"] = repo.Review
					feedback["qa"] = repo.QA
				}
			}
		}
		break
	}
	return feedback
}

// Link the approved files of each planned code task to a final target.
// An unrelated merge in the same repository cannot establish completion.
// Keep the acceptance rules of previously approved, manually scoped features.
func (f Feature) missingFinals(tasks []Task) []string {
	var missing []string
	for _, t := range tasks {
		if t.Brief == nil || t.Output != "" || !slices.Contains(f.TaskIDs, t.ID) {
			continue
		}
		repo := t.Brief.Repository
		if t.Workspace != nil && repo == "" {
			repo = t.Workspace.Repository
		}
		if repo == "" {
			continue
		}
		if !slices.ContainsFunc(f.Changes, func(c ChangeRef) bool {
			return c.Repository == repo && slices.Contains(f.FinalChanges, c.key()) && slices.Contains(f.Links[c.key()], t.ID)
		}) {
			missing = uniqueAppend(missing, repo)
		}
	}
	return missing
}
