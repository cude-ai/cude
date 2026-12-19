package relay

import (
	"cude.ai/platform/packages/contracts"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Step struct{ ID, Name, Kind, AgentID, When string }
type Workflow struct {
	ID, Name string
	Revision uint64
	Steps    []Step
}

var flowKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}$`)

func templates() []Workflow {
	var flows []Workflow
	if err := json.Unmarshal(contracts.WorkflowTemplates, &flows); err != nil {
		panic(err)
	}
	return flows
}
func (c AgentCatalog) workflow(id string, revision uint64) *Workflow {
	for _, pool := range [][]Workflow{c.Workflows, c.WorkflowHistory} {
		for _, w := range pool {
			if w.ID == id && w.Revision == revision {
				return &w
			}
		}
	}
	return nil
}
func (w Workflow) validate() error {
	if !validText(strings.TrimSpace(w.Name), 80) || strings.ContainsAny(w.Name, "\r\n\t") || len(w.Steps) < 1 || len(w.Steps) > 16 {
		return errors.New("Enter a workflow name and add 1 to 16 steps.")
	}
	ids := map[string]bool{}
	draft := false
	for _, s := range w.Steps {
		if !flowKey.MatchString(s.ID) || ids[s.ID] || !flowKey.MatchString(s.AgentID) || !validText(strings.TrimSpace(s.Name), 80) || strings.ContainsAny(s.Name, "\r\n\t") {
			return errors.New("Every step needs a unique ID, a name and an agent.")
		}
		ids[s.ID] = true
		switch s.When {
		case "always", "P1", "P2", "P3":
		default:
			return errors.New("Invalid step condition.")
		}
		switch s.Kind {
		case "draft":
			if s.When == "always" {
				draft = true
			}
		case "analysis":
		case "review":
			if !draft {
				return errors.New("Add an unconditional draft before the first review.")
			}
		default:
			return errors.New("Unsupported output type.")
		}
	}
	if !draft {
		return errors.New("A development workflow must always produce a draft.")
	}
	return nil
}
func (c *AgentCatalog) saveWorkflow(w Workflow) error {
	w.Name = strings.TrimSpace(w.Name)
	if err := w.validate(); err != nil {
		return err
	}
	for _, step := range w.Steps {
		if i, _ := c.find(step.AgentID); i < 0 {
			return errors.New("Select a current agent for every step.")
		}
	}
	index := -1
	for i, v := range c.Workflows {
		if v.ID == w.ID {
			index = i
			continue
		}
		if strings.EqualFold(w.Name, v.Name) {
			return errors.New("A workflow already has this name.")
		}
	}
	w.Steps = append([]Step(nil), w.Steps...)
	if w.ID == "" && w.Revision == 0 {
		w.ID = token(12)
		w.Revision = 1
		c.Workflows = append(c.Workflows, w)
		return nil
	}
	if index < 0 || c.Workflows[index].Revision != w.Revision {
		return versionConflict
	}
	c.WorkflowHistory = append(c.WorkflowHistory, c.Workflows[index])
	w.Revision++
	c.Workflows[index] = w
	return nil
}

// Namespaced keys keep project overrides local to the selected revision.
func (w Workflow) key(step Step) string { return fmt.Sprintf("%s.%d.%s", w.ID, w.Revision, step.ID) }
func (p *Plan) pin(w Workflow) {
	p.Workflow = &w
	p.Roles = nil
	for _, step := range w.Steps {
		p.Roles = append(p.Roles, w.key(step))
	}
}
func (p *Plan) step(key string) Step {
	if key == technicalRole {
		return Step{key, key, "review", "reviewer", "always"}
	}
	if key == outcomeRole {
		return Step{key, key, "review", "product-owner", "always"}
	}
	if p.Workflow != nil {
		for _, step := range p.Workflow.Steps {
			if p.Workflow.key(step) == key {
				return step
			}
		}
		return Step{}
	}
	// Boards written before versioned workflows retain their original checkpoint keys.
	kind := "analysis"
	if key == "Developer" {
		kind = "draft"
	} else if key == "Reviewer" || key == "Infrastructure Reviewer" {
		kind = "review"
	}
	return Step{key, key, kind, strings.ToLower(strings.ReplaceAll(key, " ", "-")), "always"}
}
func (p *Plan) taskSteps(t Task) []string {
	var keys []string
	for _, key := range p.Roles {
		step := p.step(key)
		if step.When == "always" || step.When == t.Priority {
			keys = append(keys, key)
		}
	}
	if t.Brief != nil {
		reviewed := false
		for _, key := range keys {
			switch p.step(key).Kind {
			case "draft":
				reviewed = false
			case "review":
				reviewed = true
			}
		}
		if !reviewed {
			keys = append(keys, technicalRole)
		}
		// Never remove explicitly configured project steps. A small bug still
		// has a separate technical reviewer and all project quality gates.
		owner := p.taskOwner(t.ID)
		if owner == nil || !owner.localFix() {
			keys = append(keys, outcomeRole)
		}
	}
	return keys
}
func (p *Plan) recommendDefault(extended bool) {
	id := "standard"
	if extended {
		id = "planned"
	}
	for _, w := range templates() {
		if w.ID == id {
			p.pin(w)
			return
		}
	}
}
func (c AgentCatalog) prepareFlow(s State, a *Action) error {
	if a.Workflow != nil {
		return errors.New("Select a saved workflow revision.")
	}
	if a.WorkflowID != "" || a.WorkflowRevision != 0 || a.Op == "setWorkflow" {
		if (a.Op != "install" && a.Op != "setWorkflow") || !s.SupportsWorkflows || a.CatalogVersion != c.Version {
			return versionConflict
		}
		w := c.workflow(a.WorkflowID, a.WorkflowRevision)
		if w == nil || w.validate() != nil {
			return versionConflict
		}
		a.Workflow = w
	}
	if a.Op == "verify" && a.ModelID != "" {
		_, err := s.probeProfile(*a)
		return err
	}
	if a.Op == "recommend" {
		if !s.SupportsWorkflows || s.Phase != "plan" || s.Plan == nil || a.PlanID != s.Plan.ID {
			return versionConflict
		}
		model, ok := s.model(a.ModelID)
		if !ok {
			return errors.New("Select an available model.")
		}
		return checkProfiles(s, []Model{model})
	}
	if a.ModelID != "" {
		return errors.New("Select a model only for a setup recommendation or model check.")
	}
	return nil
}

// Upgrade in memory. Keep the saved file untouched until the next successful catalog mutation.
func (c *AgentCatalog) upgrade() {
	if len(c.Workflows) > 0 {
		if i, _ := c.find("qa-agent"); i < 0 {
			_, seed := defaultCatalog().find("qa-agent")
			for n := 1; slices.ContainsFunc(c.Agents, func(a AgentSpec) bool { return strings.EqualFold(a.Name, seed.Name) }); n++ {
				seed.Name = fmt.Sprintf("QA Agent (starter %d)", n)
			}
			c.Agents = append(c.Agents, seed)
			c.Version++
		}
		return
	}
	c.Workflows = templates()
	retired := map[string]bool{}
	agents := []AgentSpec{}
	for _, a := range c.Agents {
		if (a.ID == "setup" || a.ID == "explore") && a.Revision == 1 {
			retired[a.ID] = true
			continue
		}
		agents = append(agents, a)
	}
	c.Agents = agents
	for _, seed := range defaultCatalog().Agents {
		if i, _ := c.find(seed.ID); i >= 0 {
			continue
		}
		for _, a := range c.Agents {
			if strings.EqualFold(a.Name, seed.Name) {
				seed.Name += " (starter)"
			}
		}
		c.Agents = append(c.Agents, seed)
	}
	assignments := []Assignment{}
	for _, a := range c.Assignments {
		if !retired[a.AgentID] {
			assignments = append(assignments, a)
		}
	}
	c.Assignments = assignments
	var teams []Team
	for _, t := range c.Teams {
		if t.Project != "" {
			teams = append(teams, t)
		}
	}
	c.Teams = teams
	c.Version++
}
