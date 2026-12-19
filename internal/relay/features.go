package relay

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Only feature drafts come from the browser. Evidence is resolved by the hub.
type ChangeRef struct {
	Repository, Branch string
	Number             int
}

type MergeEvidence struct {
	Head, Commit, MergedAt string
}

type FeatureDraft struct {
	Work                      *WorkSpec           `json:",omitempty"`
	FinalChanges              []string            `json:",omitempty"`
	Links                     map[string][]string `json:",omitempty"`
	Title, Criteria, Priority string
	TaskIDs                   []string
	Changes                   []ChangeRef
}

type Feature struct {
	ReportedBy, FindingID string                           `json:",omitempty"`
	Proposal              *Proposal                        `json:",omitempty"`
	Acceptance            string                           `json:",omitempty"`
	Review                *ReviewSet                       `json:",omitempty"`
	Decision              *FeatureDecision                 `json:",omitempty"`
	Verification          string                           `json:",omitempty"`
	Comparisons           map[string]map[string]Comparison `json:",omitempty"`
	FeatureDraft
	ID        string
	Revision  uint64
	Evidence  []*MergeEvidence
	Confirmed bool
}

var repositoryID = regexp.MustCompile(`^(github|gitlab):[1-9][0-9]{0,18}$`)
var revisionID = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)
var invalidFeature = errors.New("Check the work item title, priority, acceptance criteria and scope.")
var invalidChange = errors.New("Choose a shared repository, target branch and a unique request number.")

const maxChanges = 20

func validChangeRef(ch ChangeRef) bool {
	return ch.Number > 0 && ch.Number <= 2147483647 && validRepositoryBranch(ch.Repository, ch.Branch)
}

func validRepositoryBranch(key, ref string) bool {
	if !repositoryID.MatchString(key) ||
		!validText(ref, 240) || ref == "@" || ref == "HEAD" || strings.HasPrefix(ref, "-") ||
		strings.HasSuffix(ref, ".") || strings.ContainsAny(ref, " ~^:?*[\\") ||
		strings.Contains(ref, "..") || strings.Contains(ref, "@{") ||
		strings.ContainsFunc(ref, func(r rune) bool { return r < 32 || r == 127 }) {
		return false
	}
	for _, part := range strings.Split(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func (e *MergeEvidence) valid() bool {
	if e == nil || !revisionID.MatchString(e.Head) || !revisionID.MatchString(e.Commit) {
		return false
	}
	_, err := time.Parse(time.RFC3339, e.MergedAt)
	return err == nil
}
func (f Feature) ready(tasks []Task) bool {
	if f.triageGap() != "" || f.Proposal != nil || len(f.missingFinals(tasks)) > 0 || len(f.TaskIDs) == 0 || len(f.Changes) == 0 || len(f.Changes) != len(f.Evidence) || strings.TrimSpace(f.Criteria) == "" {
		return false
	}
	for _, id := range f.TaskIDs {
		if !slices.ContainsFunc(tasks, func(t Task) bool { return t.ID == id && t.Status == "accepted" }) {
			return false
		}
	}
	for _, e := range f.Evidence {
		if !e.valid() {
			return false
		}
	}
	return true
}
func (p *Plan) feature(id string) *Feature {
	if p != nil {
		for i := range p.Features {
			if p.Features[i].ID == id {
				return &p.Features[i]
			}
		}
	}
	return nil
}
func featureAction(op string) bool {
	return op == "decidePlan" || op == "reviewHeads" || op == "authorizeMerge" || op == "saveFeature" || op == "checkMerge" || op == "confirmFeature"
}

func (s State) validateFeature(a Action) error {
	if !s.SupportsFeatures || s.Phase != "active" || s.Plan == nil || s.Plan.ID != a.PlanID || s.Current.ID != a.PlanID || s.readOnlyProject() {
		return versionConflict
	}
	f := s.Plan.feature(a.FeatureID)
	if a.FeatureID != "" && (f == nil || f.Confirmed) {
		return versionConflict
	}
	if (a.Op == "authorizeMerge" || a.Op == "confirmFeature") && f != nil {
		if reason := s.Plan.workWait(*f, true); reason != "" {
			return errors.New(reason)
		}
		if !s.regressionOK(*f) {
			return errRegression
		}
		if !s.featureQuality(*f) {
			return errQuality
		}
	}
	if f != nil && f.Proposal != nil && a.Op != "decidePlan" {
		return errors.New("Resolve the pending plan in Work Items first.")
	}
	switch a.Op {
	case "decidePlan":
		if !s.SupportsPlanning || !s.SupportsDecisions {
			return versionConflict
		}
		s.Plan = copyJSON(s.Plan)
		return decidePlan(&s, a)
	case "reviewHeads", "authorizeMerge":
		if !s.SupportsDecisions || f == nil || !f.canReview(s.Tasks) {
			return errors.New("Approve the checked task outputs and specify the required changes before review.")
		}
		if len(f.missingFinals(s.Tasks)) > 0 {
			return errors.New("Link each planned code task to a final target in its repository.")
		}
		if a.Op == "authorizeMerge" && (f.Review == nil || a.Manifest == "" || f.Review.Manifest != a.Manifest || !f.reviewMatches(s.Tasks) || f.Decision != nil) {
			return versionConflict
		}
		return nil
	case "checkMerge":
		if f == nil || a.ChangeIndex < 0 || a.ChangeIndex >= len(f.Changes) {
			return invalidChange
		}
		return nil
	case "confirmFeature":
		if f != nil && f.Acceptance != "" && !f.authorized(s.Tasks) {
			return errors.New("Review and authorize the current revisions in Approvals first.")
		}
		if f != nil && f.Acceptance != "" && evaluate(&Plan{Features: []Feature{*f}}, s.Tasks).ReadyScopes != 1 {
			return errors.New("Resolve the remaining task checks and change mappings in Verification first.")
		}
		if f == nil || !f.ready(s.Tasks) {
			return errors.New("Approve all required tasks and verify every merge before confirming acceptance.")
		}
		return nil
	case "saveFeature":
	default:
		return invalidFeature
	}
	if a.Draft == nil {
		return invalidFeature
	}
	d := a.Draft.normalized()
	if err := s.checkItem(f, d, a.Sources); err != nil {
		return err
	}
	if !validText(strings.TrimSpace(d.Title), 120) || strings.ContainsAny(d.Title, "\r\n\t") || !validText(strings.TrimSpace(d.Criteria), 1600) || d.Work == nil && !validPriority(d.Priority) || len(d.TaskIDs) > 30 || len(d.Changes) > maxChanges || (f == nil && len(s.Plan.Features) >= 100) {
		return invalidFeature
	}
	used := map[string]bool{}
	links := map[string]bool{}
	for _, other := range s.Plan.Features {
		if other.ID == a.FeatureID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(d.Title), other.Title) {
			return errors.New("A work item already has this title.")
		}
		for _, id := range other.TaskIDs {
			used[id] = true
		}
	}
	for _, id := range d.TaskIDs {
		if used[id] || !slices.ContainsFunc(s.Tasks, func(t Task) bool { return t.ID == id }) {
			return errors.New("A required task is unavailable or already belongs to another work item.")
		}
		if t := jobTask(s.Tasks, id); t != nil && d.kind() == "research" && t.Output == "" {
			return errors.New("Choose report or document tasks for research.")
		}
		if t := jobTask(s.Tasks, id); t != nil && t.Brief != nil && t.Brief.Feature != a.FeatureID {
			return invalidFeature
		}
		used[id] = true
	}
	if f != nil {
		for _, id := range f.TaskIDs {
			if t := jobTask(s.Tasks, id); t != nil && t.Brief != nil && !slices.Contains(d.TaskIDs, id) {
				return errors.New("Keep tasks from adopted plans in their original feature.")
			}
		}
	}
	for _, ch := range d.Changes {
		key := ch.key()
		if links[key] || !validChangeRef(ch) || (s.Plan.Kind == "connected" && !slices.Contains(s.Plan.ResourceKeys, ch.Repository)) {
			return invalidChange
		}
		if !slices.ContainsFunc(a.Sources, func(src Source) bool { return src.Key == ch.Repository }) {
			return invalidChange
		}
		links[key] = true
	}
	if (len(d.Links) > 0 || len(d.FinalChanges) > 0) && !s.SupportsEvaluation {
		return versionConflict
	}
	final := map[string]bool{}
	for _, key := range d.FinalChanges {
		if !links[key] || final[key] {
			return invalidChange
		}
		final[key] = true
	}
	for key, ids := range d.Links {
		if !links[key] || len(ids) == 0 || len(ids) > len(d.TaskIDs) {
			return invalidChange
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] || !slices.Contains(d.TaskIDs, id) || !slices.ContainsFunc(s.Tasks, func(t Task) bool { return t.ID == id && t.Output == "" }) {
				return invalidChange
			}
			seen[id] = true
		}
	}
	p := *s.Plan
	p.Features = slices.Clone(p.Features)
	item := Feature{ID: "@new", FeatureDraft: d}
	if f == nil {
		p.Features = append(p.Features, item)
	} else {
		item.ID = f.ID
		*p.feature(f.ID) = item
	}
	return p.workGraph(s.Tasks)
}

func (r *runner) applyFeature(a Action) error {
	s := &r.state
	if err := s.validateFeature(a); err != nil {
		return err
	}
	f := s.Plan.feature(a.FeatureID)
	switch a.Op {
	case "decidePlan":
		if err := decidePlan(s, a); err != nil {
			return err
		}
		r.message("Plan decision · " + a.Choice + " · " + f.Title)
	case "saveFeature":
		if f == nil {
			s.Plan.Features = append(s.Plan.Features, Feature{ID: token(8)})
			f = &s.Plan.Features[len(s.Plan.Features)-1]
		}
		if f.Revision == 0 && a.Draft.Work != nil {
			f.ReportedBy = a.Text
		}
		f.FeatureDraft = a.Draft.normalized()
		f.Review = nil
		f.Decision = nil
		f.Revision++
		f.Verification = policy(s.Plan.Verification)
		if s.SupportsDecisions && a.Choice == "managed" {
			f.Acceptance = acceptanceMode(s.Plan.Acceptance)
			f.Review = nil
			f.Decision = nil
		}
		f.Comparisons = nil
		f.Evidence = make([]*MergeEvidence, len(f.Changes))
		r.message(fmt.Sprintf("Work item saved · %s · v%d", f.Title, f.Revision))
	case "reviewHeads":
		review := f.reviewSet(s.Tasks, a.Heads)
		if review == nil {
			return versionConflict
		}
		if f.Review == nil || f.Review.Manifest != review.Manifest {
			f.Decision = nil
		}
		f.Review = review
		r.message("Revisions checked · " + f.Title)
	case "authorizeMerge":
		if !slices.Equal(a.Heads, f.Review.Heads) {
			return versionConflict
		}
		now := time.Now().UTC()
		f.Decision = &FeatureDecision{Manifest: f.Review.Manifest, MergeAuthorizedAt: now}
		if f.Acceptance == "combined" {
			f.Decision.AcceptedAt = &now
		}
		r.message("Merge authorization recorded · " + f.Title)
	case "checkMerge":
		if !a.Merge.valid() || len(f.Evidence) != len(f.Changes) {
			return invalidChange
		}
		if f.Review != nil && (len(f.Review.Heads) != len(f.Changes) || f.Review.Heads[a.ChangeIndex] != a.Merge.Head) {
			f.Review = nil
			f.Decision = nil
		}
		f.Evidence[a.ChangeIndex] = a.Merge
		ch := f.Changes[a.ChangeIndex]
		if f.Comparisons == nil {
			f.Comparisons = map[string]map[string]Comparison{}
		}
		f.Comparisons[ch.key()] = a.Comparison
		r.message(fmt.Sprintf("Merge verified · %s · %s #%d into %s · %s", f.Title, ch.Repository, ch.Number, ch.Branch, a.Merge.Commit))
	case "confirmFeature":
		if f.Acceptance == "separate" {
			now := time.Now().UTC()
			f.Decision.AcceptedAt = &now
		}
		f.Confirmed = true
		r.message(fmt.Sprintf("Work item completed · %s · v%d", f.Title, f.Revision))
	}
	return nil
}
