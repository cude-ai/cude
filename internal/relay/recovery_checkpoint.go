package relay

import (
	"slices"
	"strings"
)

type productScope struct {
	Outcome string
	Items   []Idea
}
type planningCheckpoint struct {
	Round           int
	Owner, Feedback string
	Scope           *productScope
}

func (c *planningCheckpoint) complete() bool { return c != nil && c.Scope != nil }

func (c *planningCheckpoint) valid(j dispatchJob, s State) bool {
	if c == nil {
		return true
	}
	if j.Kind != "planTasks" || j.Feature == "" || c.Round < 1 || c.Round > 2 || c.Owner != j.Roles["Product Owner"] || c.Owner == "" || c.Round == 1 && c.Feedback != "" || c.Round == 2 && !planText(c.Feedback, 800) {
		return false
	}
	if j.Planning.complete() {
		return encoded(j.Planning) == encoded(c)
	}
	if j.Planning != nil && (j.Planning.Round != c.Round || j.Planning.Feedback != c.Feedback) {
		return false
	}
	if !c.complete() {
		return c.Round == 2
	}
	if !planText(c.Scope.Outcome, 1200) || len(c.Scope.Items) < 1 || len(c.Scope.Items) > min(6, 30-len(s.Tasks)) {
		return false
	}
	for _, item := range c.Scope.Items {
		if !planText(item.Title, 180) || !planText(item.Criteria, 1600) || !validPriority(item.Priority) {
			return false
		}
	}
	return true
}

func (c *planningCheckpoint) matches(p *Proposal) bool {
	if c == nil {
		return true
	}
	if c.Round != p.Rounds || c.Owner != p.Owner {
		return false
	}
	if !c.complete() {
		return true
	}
	if p.Outcome != c.Scope.Outcome {
		return false
	}
	if p.Question != "" {
		return len(p.Items) == 0
	}
	if len(c.Scope.Items) != len(p.Items) {
		return false
	}
	for i, item := range c.Scope.Items {
		next := p.Items[i]
		if strings.TrimSpace(item.Title) != next.Title || strings.TrimSpace(item.Criteria) != next.Criteria || item.Priority != next.Priority {
			return false
		}
	}
	return true
}

// Results from completed roles are immutable. If the remaining roles are
// reviewers only, they may not substitute another draft or local check.
func validContinuation(p *Plan, orig, next *Task, j dispatchJob) bool {
	steps := p.taskSteps(*next)
	start := 0
	if orig.Status == "waiting" {
		start = len(orig.Results)
		if start > len(next.Results) || !slices.Equal(orig.Results, next.Results[:start]) {
			return false
		}
	}
	if len(next.Results) > len(steps) {
		return false
	}
	draft := false
	for i := start; i < len(next.Results); i++ {
		result := next.Results[i]
		step := p.step(steps[i])
		if result.Role != step.Name || j.Roles[steps[i]] != result.AgentID || !flowKey.MatchString(result.AgentID) || !planText(result.Text, 3200) {
			return false
		}
		if step.Kind == "draft" {
			draft = true
		}
	}
	if !draft {
		if orig.Status == "waiting" {
			return next.Code == orig.Code && encoded(next.Check) == encoded(orig.Check) && encoded(next.Workspace) == encoded(orig.Workspace)
		}
		return next.Code == "" && next.Check == nil
	}
	if next.Status == "waiting" {
		return next.Code != "" && next.Check != nil && next.Check.Revision == next.revision()
	}
	return true
}
