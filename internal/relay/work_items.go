package relay

import (
	"errors"
	"slices"
	"strings"
)

// WorkSpec is optional on format 2 boards. A missing spec is an original
// feature. Never materialize defaults in a signed scope or its history.
type WorkSpec struct {
	Kind      string
	Related   string     `json:",omitempty"`
	Blocking  bool       `json:",omitempty"`
	DependsOn []string   `json:",omitempty"`
	Bug       *BugReport `json:",omitempty"`
}

type BugReport struct {
	Severity, Reproduction                                    string
	Version, Environment, Repository, Reference               string `json:",omitempty"`
	Steps, Expected, Actual, Evidence, Cause, Fix, Regression string `json:",omitempty"`
}

func (d FeatureDraft) kind() string {
	if d.Work == nil {
		return "feature"
	}
	return d.Work.Kind
}

var errWork = errors.New("Check the work item type, priority, bug details and repository.")

func (d FeatureDraft) normalized() FeatureDraft {
	d.Title = strings.TrimSpace(d.Title)
	d.Criteria = strings.TrimSpace(d.Criteria)
	if d.Work == nil {
		return d
	}
	if d.Priority == "" {
		d.Priority = "P2"
	}
	if d.kind() == "bug" {
		w := *d.Work
		b := BugReport{}
		if w.Bug != nil {
			b = *w.Bug
		}
		if b.Severity == "" {
			b.Severity = "major"
		}
		if b.Reproduction == "" {
			b.Reproduction = "reported"
		}
		if d.Criteria == "" {
			d.Criteria = strings.TrimSpace(b.Expected)
		}
		if d.Criteria == "" {
			d.Criteria = "Resolve and verify: " + d.Title
		}
		w.Bug = &b
		d.Work = &w
	}
	return d
}

func (d FeatureDraft) validWork(p *Plan) bool {
	w := d.Work
	if w == nil {
		return true
	}
	if !validPriority(d.Priority) && !(d.Priority == "P0" && w.Kind == "bug") {
		return false
	}
	if !planText(d.Title, 120) || !planText(d.Criteria, 1600) || strings.ContainsAny(d.Title, "\r\n\t") {
		return false
	}
	if w.Kind != "bug" {
		return w.Bug == nil && slices.Contains([]string{"feature", "improvement", "technical-debt", "research"}, w.Kind)
	}
	b := w.Bug
	if b == nil || !slices.Contains([]string{"blocker", "critical", "major", "minor", "trivial"}, b.Severity) ||
		!slices.Contains([]string{"reported", "needs-info", "reproduced", "evidence"}, b.Reproduction) {
		return false
	}
	if b.Repository != "" && (!repositoryID.MatchString(b.Repository) || p.Kind == "connected" && !slices.Contains(p.ResourceKeys, b.Repository)) {
		return false
	}
	for _, v := range []string{b.Version, b.Environment, b.Reference, b.Steps, b.Expected, b.Actual, b.Evidence, b.Cause, b.Fix, b.Regression} {
		if v != "" && (!validText(v, 1000) || strings.TrimSpace(v) == "") {
			return false
		}
	}
	return true
}

func (s State) checkItem(f *Feature, d FeatureDraft, sources []Source) error {
	if f != nil && (f.kind() != d.kind() || f.Work != nil && d.Work == nil) {
		return errors.New("Keep the original work item type. Reload before editing.")
	}
	if d.Work == nil {
		return nil
	}
	if !s.SupportsWorkItems {
		return errors.New("Upgrade the Runner to 0.28 to edit work items.")
	}
	if !d.validWork(s.Plan) {
		return errWork
	}
	if b := d.Work.Bug; b != nil && b.Repository != "" && !slices.ContainsFunc(sources, func(src Source) bool { return src.Key == b.Repository }) {
		return invalidChange
	}
	return nil
}
