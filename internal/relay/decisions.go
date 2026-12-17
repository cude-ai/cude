package relay

import (
	"slices"
	"time"
)

type ReviewSet struct {
	Heads    []string
	Manifest string
}

type FeatureDecision struct {
	Manifest          string
	MergeAuthorizedAt time.Time
	AcceptedAt        *time.Time
}

func acceptanceMode(mode string) string {
	if mode == "separate" {
		return mode
	}
	return "combined"
}

func (f Feature) canReview(tasks []Task) bool {
	if f.Acceptance == "" || f.Confirmed || len(f.TaskIDs) == 0 || len(f.Changes) == 0 || len(f.Changes) != len(f.Evidence) {
		return false
	}
	for _, id := range f.TaskIDs {
		if !slices.ContainsFunc(tasks, func(t Task) bool { return t.ID == id && dependencyReady(t) }) {
			return false
		}
	}
	return true
}

// Separate immutable review inputs from merge observations. An unchanged head
// stays approved after one of several repositories lands.
func (f Feature) reviewSet(tasks []Task, heads []string) *ReviewSet {
	if len(heads) == 0 || len(heads) != len(f.Changes) || len(f.Evidence) != len(heads) {
		return nil
	}
	for i, head := range heads {
		if !revisionID.MatchString(head) || (f.Evidence[i] != nil && f.Evidence[i].Head != head) {
			return nil
		}
	}
	outputs := map[string]string{}
	for _, task := range tasks {
		if slices.Contains(f.TaskIDs, task.ID) && dependencyReady(task) {
			outputs[task.ID] = task.ApprovedRevision
		}
	}
	if len(outputs) != len(f.TaskIDs) {
		return nil
	}
	return &ReviewSet{Heads: slices.Clone(heads), Manifest: digest(encoded([]any{f.ID, f.Revision, f.FeatureDraft, f.Verification, f.Acceptance, outputs, heads}))}
}
func (f Feature) reviewMatches(tasks []Task) bool {
	if f.Review == nil {
		return false
	}
	expected := f.reviewSet(tasks, f.Review.Heads)
	return expected != nil && expected.Manifest == f.Review.Manifest
}
func (f Feature) authorized(tasks []Task) bool {
	return f.reviewMatches(tasks) && f.Decision != nil && f.Decision.Manifest == f.Review.Manifest && !f.Decision.MergeAuthorizedAt.IsZero() && (f.Acceptance != "combined" || f.Decision.AcceptedAt != nil)
}
func (f Feature) validDecision(tasks []Task) bool {
	if f.Acceptance == "" {
		return f.Decision == nil && f.Review == nil
	}
	if acceptanceMode(f.Acceptance) != f.Acceptance || (f.Review != nil && !f.reviewMatches(tasks)) {
		return false
	}
	if f.Confirmed && evaluate(&Plan{Features: []Feature{f}}, tasks).ReadyScopes != 1 {
		return false
	}
	if f.Decision == nil {
		return !f.Confirmed
	}
	if !f.authorized(tasks) {
		return false
	}
	if f.Acceptance == "separate" && f.Confirmed != (f.Decision.AcceptedAt != nil) {
		return false
	}
	return true
}
