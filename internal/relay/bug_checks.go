package relay

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var errRegression = errors.New("Verify the named failing test on the reviewed fix or document why and how the fix was verified at each reviewed head.")

// The ordinary project gate is checked separately. A green build or an
// unrelated repaired test is insufficient evidence of this specific fix.
func (s State) regressionOK(f Feature) bool {
	if f.kind() != "bug" {
		return true
	}
	b := f.Work.Bug
	if b == nil || f.triageGap() != "" || len(f.Changes) == 0 {
		return false
	}
	if b.Exception != "" && b.After != "" {
		for i := range f.Changes {
			head := ""
			if f.Review != nil && i < len(f.Review.Heads) {
				head = f.Review.Heads[i]
			} else if i < len(f.Evidence) && f.Evidence[i].valid() {
				head = f.Evidence[i].Head
			}
			if !revisionID.MatchString(head) || !slices.Contains(strings.Fields(b.Heads), head) {
				return false
			}
		}
		return true
	}
	if b.Regression == "" {
		return false
	}
	gate := s.gate("", f.ID, f.Title)
	if !allows(gate.Status) {
		return false
	}
	for _, v := range s.Plan.Verifications {
		if v.ID != gate.Run {
			continue
		}
		for _, r := range v.Repositories {
			if b.Repository != "" && r.Repository != b.Repository {
				continue
			}
			if r.provesFix(b.Regression) {
				return true
			}
		}
	}
	return false
}

func (r RepositoryCheck) provesFix(name string) bool {
	for i, step := range r.Steps {
		if i >= len(r.Baseline) || !step.Required || step.Tests.Fixed < 1 || step.Format == "" {
			continue
		}
		base := r.Baseline[i]
		if base.Format != step.Format || base.Tests.Failed < 1 || base.ToolHash == "" || base.ToolHash != step.ToolHash || base.CommandHash != step.CommandHash {
			continue
		}
		for _, c := range step.Tests.Cases {
			if c.Name == name && c.Change == "fixed" && c.Status == "passed" {
				return true
			}
		}
	}
	return false
}

// Deterministic reconstruction lets the Hub compare the entire board against
// the permitted check even when a result contains newly discovered defects.
func (p *Plan) recordCheck(v VerificationRun, tasks []Task) {
	p.prependCheck(v)
	if v.Status != "failed" || len(p.Features) >= 100 {
		return
	}
	parent := p.feature(v.Feature)
	if v.Task != "" {
		parent = p.taskOwner(v.Task)
	}
	related := ""
	if parent != nil {
		if parent.kind() == "bug" {
			return
		}
		related = parent.ID
	}
	for _, r := range v.Repositories {
		profile := p.Profiles[r.Repository]
		review := r.Review
		if profile.Policy == nil || !profile.Policy.RequireReview || profile.Fingerprint != r.Fingerprint || r.Status != "failed" || review == nil || !review.valid() {
			continue
		}
		for _, finding := range review.Findings {
			if len(p.Features) >= 100 {
				return
			}
			if finding.Severity != "critical" && finding.Severity != "high" || finding.File == "" || finding.Line <= 0 {
				continue
			}
			summary := strings.Join(strings.Fields(finding.Description), " ")
			fingerprint := digest(encoded([]any{r.Repository, finding.File, finding.Line, strings.ToLower(summary)}))
			id := fingerprint[:16]
			title := "Review " + id[:8] + " · " + string([]rune(summary)[:min(88, len([]rune(summary)))])
			if slices.ContainsFunc(p.Features, func(f Feature) bool {
				return f.ID == id || f.FindingID == fingerprint || strings.EqualFold(f.Title, title)
			}) {
				continue
			}
			severity := "major"
			if finding.Severity == "critical" {
				severity = "critical"
			}
			report := &BugReport{Severity: severity, Reproduction: "reported", Repository: r.Repository, Reference: fmt.Sprintf("%s · %s:%d", v.ID, finding.File, finding.Line), Actual: summary, Evidence: finding.Description}
			draft := FeatureDraft{Title: title, Criteria: finding.Recommendation, Priority: "P1", Work: &WorkSpec{Kind: "bug", Related: related, Bug: report}}
			if !draft.validWork(p) {
				continue
			}
			p.Features = append(slices.Clone(p.Features), Feature{ID: id, Revision: 1, FeatureDraft: draft, ReportedBy: review.Agent, FindingID: fingerprint, Acceptance: acceptanceMode(p.Acceptance), Verification: policy(p.Verification)})
		}
	}
}
