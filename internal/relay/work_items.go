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
	Exception, After, Heads                                   string `json:",omitempty"`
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
	for _, v := range []string{b.Version, b.Environment, b.Reference, b.Steps, b.Expected, b.Actual, b.Evidence, b.Cause, b.Fix, b.Regression, b.Exception, b.After, b.Heads} {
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

var errLink = errors.New("Select unique work items in this project. A blocking link needs an open target without a merge decision.")
var errWorkCycle = errors.New("These work items and tasks would wait on each other.")

// Completion waits on owned tasks and blocking children. Starting a task
// waits on explicit prerequisites only. Informational links add no edges.
func (p *Plan) workGraph(tasks []Task) error {
	edges := map[string][]string{}
	for _, t := range tasks {
		for _, dep := range t.DependsOn {
			edges["t/"+t.ID] = append(edges["t/"+t.ID], "t/"+dep)
		}
	}
	for _, f := range p.Features {
		id := "w/" + f.ID
		for _, tid := range f.TaskIDs {
			edges[id] = append(edges[id], "t/"+tid)
		}
		w := f.Work
		if w == nil {
			continue
		}
		target := p.feature(w.Related)
		if w.Related != "" && (target == nil || w.Related == f.ID) || len(w.DependsOn) > 30 {
			return errLink
		}
		if w.Blocking {
			if target == nil || !f.Confirmed && (target.Confirmed || target.Decision != nil) {
				return errLink
			}
			edges["w/"+w.Related] = append(edges["w/"+w.Related], id)
		}
		for i, key := range w.DependsOn {
			dep := p.feature(key)
			if dep == nil || key == f.ID || slices.Contains(w.DependsOn[:i], key) || !dep.Confirmed && (f.Confirmed || f.Decision != nil) {
				return errLink
			}
			edges[id] = append(edges[id], "w/"+key)
			for _, tid := range f.TaskIDs {
				edges["t/"+tid] = append(edges["t/"+tid], "w/"+key)
			}
		}
	}
	seen := map[string]uint8{}
	var visit func(string) bool
	visit = func(key string) bool {
		if seen[key] != 0 {
			return seen[key] == 2
		}
		seen[key] = 1
		for _, dep := range edges[key] {
			if !visit(dep) {
				return false
			}
		}
		seen[key] = 2
		return true
	}
	for key := range edges {
		if !visit(key) {
			return errWorkCycle
		}
	}
	return nil
}

func (p *Plan) workWait(f Feature, completion bool) string {
	if gap := f.triageGap(); gap != "" {
		return gap
	}
	if f.Work != nil {
		for _, id := range f.Work.DependsOn {
			if dep := p.feature(id); dep != nil && !dep.Confirmed {
				return "Complete the prerequisite: " + dep.Title
			}
		}
	}
	if completion {
		for _, other := range p.Features {
			if w := other.Work; w != nil && w.Blocking && w.Related == f.ID && !other.Confirmed {
				return "Resolve the blocking work item: " + other.Title
			}
		}
	}
	return ""
}

func (p *Plan) taskOwner(id string) *Feature {
	if p != nil {
		for i, f := range p.Features {
			if slices.Contains(f.TaskIDs, id) {
				return &p.Features[i]
			}
		}
	}
	return nil
}

func (f Feature) triageGap() string {
	if f.kind() != "bug" {
		return ""
	}
	b := f.Work.Bug
	if b == nil || b.Reproduction == "reported" {
		return "Triage this report and record reproduction or alternative evidence."
	}
	switch b.Reproduction {
	case "needs-info":
		return "More information is needed before starting this fix."
	case "reproduced":
		if b.Steps == "" || b.Actual == "" || b.Expected == "" {
			return "Record steps, observed behavior and expected behavior."
		}
	case "evidence":
		if b.Evidence == "" || b.Actual == "" || b.Expected == "" {
			return "Explain the alternative evidence, observed behavior and expected behavior."
		}
	default:
		return "Check the reproduction status."
	}
	if b.Cause == "" || b.Fix == "" {
		return "Record the root cause and fix plan before development."
	}
	return ""
}

func (f Feature) planningGuide() string {
	switch f.kind() {
	case "bug":
		return "Triage the observed versus expected behavior. Request missing evidence with human. Never claim to have reproduced a report. When supported, include cause and fix in the design JSON. Isolate the root cause, minimize the change and require a regression test that fails before and passes after. Keep minor local fixes in one task. Include impact analysis for critical and blocker issues."
	case "improvement":
		return "Identify the existing behavior, the measurable improvement and compatibility checks."
	case "technical-debt":
		return "Record the maintenance risk, constrain the refactor and verify behavior is preserved."
	case "research":
		return "Produce a report or document with sources, alternatives, experiment results and a recommendation. Plan no implementation. Include the document in a reviewed repository change."
	default:
		return "Define observable acceptance criteria and cover edge cases."
	}
}

func (f Feature) withDiagnosis(p Proposal) Feature {
	if f.kind() == "bug" && f.Work.Bug != nil {
		w, b := *f.Work, *f.Work.Bug
		if p.Cause != "" {
			b.Cause = p.Cause
		}
		if p.Fix != "" {
			b.Fix = p.Fix
		}
		w.Bug = &b
		f.Work = &w
	}
	return f
}

func (f Feature) localFix() bool {
	if f.kind() != "bug" || f.Work.Bug == nil || len(f.TaskIDs) != 1 || f.Priority == "P0" || f.Priority == "P1" || f.Work.Blocking {
		return false
	}
	return f.Work.Bug.Severity == "minor" || f.Work.Bug.Severity == "trivial"
}
