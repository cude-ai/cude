package relay

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkflowRevisionsAndValidation(t *testing.T) {
	h := testWorkspace(t)
	w := Workflow{Name: "UX process", Steps: []Step{
		{"design", "Design", "analysis", "architect", "P1"},
		{"edit", "Write code", "draft", "developer", "always"},
		{"check", "Review", "review", "reviewer", "always"},
	}}
	for _, s := range []Step{
		{"edit", "Repeated", "analysis", "developer", "P2"},
		{"x", "Missing", "review", "invalid", "always"},
		{"x", "Command", "shell", "developer", "always"},
		{"x", "Bad condition", "analysis", "developer", "sometimes"},
	} {
		invalid := w
		invalid.Steps = append(append([]Step{}, w.Steps...), s)
		assertRejected(t, h, AgentChange{Op: "workflow", Workflow: invalid})
	}
	assertRejected(t, h, AgentChange{Op: "workflow", Workflow: Workflow{Name: "Missing output", Steps: w.Steps[:1]}})
	applyChange(t, h, AgentChange{Op: "workflow", Workflow: w})
	saved := h.catalog.Workflows[len(h.catalog.Workflows)-1]
	if saved.ID == "" || saved.Revision != 1 {
		t.Fatal("Expected a new workflow ID and revision")
	}
	newer := saved
	newer.Name = "UX process v2"
	newer.Steps = append([]Step{}, saved.Steps...)
	newer.Steps[0].Name = "UX review"
	applyChange(t, h, AgentChange{Op: "workflow", Workflow: newer})
	assertRejected(t, h, AgentChange{Op: "workflow", Workflow: saved})
	c := newHub(h.dir).catalog
	if encoded(c.workflow(saved.ID, 1)) != encoded(saved) || c.workflow(saved.ID, 2).Steps[0].Name != "UX review" {
		t.Fatal("Historical workflow changed")
	}
	a := Action{Op: "install", WorkflowID: saved.ID, WorkflowRevision: 1, CatalogVersion: c.Version}
	if err := c.prepare(h.machines["east"].State, &a); err != nil || a.Workflow.Steps[0].Name != "Design" || len(a.Runs) > 0 {
		t.Fatal("Pinned installation failed", err)
	}
	if c.prepare(h.machines["east"].State, &a) == nil {
		t.Fatal("Caller supplied a full workflow")
	}
	a.Workflow = nil
	a.WorkflowRevision = 999
	if c.prepare(h.machines["east"].State, &a) == nil {
		t.Fatal("Unknown revision accepted")
	}
}

func TestAgentCanHandleMultipleConditionalSteps(t *testing.T) {
	h := testWorkspace(t)
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "codex", actor)
	t.Setenv("PATH", bin)
	r.state.Engines = runtimes()
	r.state.auth("codex", "ok")
	m := &machine{State: r.state, seen: time.Now()}
	h.machines[r.state.ID] = m
	spec := AgentSpec{Name: "Accessibility engineer", Purpose: "Maintain usable forms.", Instructions: "Check keyboard flow.", Skills: "Forms", Knowledge: "Project conventions", Output: "A draft or review report."}
	applyChange(t, h, AgentChange{Op: "create", Spec: spec})
	agent := h.catalog.Agents[len(h.catalog.Agents)-1]
	if agent.Role != "" || strings.Contains(encoded(agent), `"Role"`) {
		t.Fatal("Created a fixed role")
	}
	applyChange(t, h, AgentChange{Op: "assign", Machine: r.state.ID, AgentID: agent.ID})
	applyChange(t, h, AgentChange{Op: "configure", Machine: r.state.ID, AgentID: agent.ID, Profiles: runFor("developer", "codex").Profiles})
	w := Workflow{Name: "Form task", Steps: []Step{
		{"first", "Design", "analysis", agent.ID, "P1"},
		{"next", "Build", "draft", agent.ID, "always"},
		{"last", "Confirm", "review", agent.ID, "always"},
	}}
	applyChange(t, h, AgentChange{Op: "workflow", Workflow: w})
	w = h.catalog.Workflows[len(h.catalog.Workflows)-1]
	must(t, r, Action{Op: "explore"})
	must(t, r, Action{Op: "install", Workflow: &w, Text: "Example"})
	must(t, r, Action{Op: "add", Text: "Add a search filter", Priority: "P2"})
	task := &r.state.Tasks[0]
	if len(r.state.Plan.taskSteps(Task{Priority: "P1"})) != 3 {
		t.Fatal("Priority condition lost")
	}
	a := Action{Op: "task", TaskID: task.ID, CatalogVersion: h.catalog.Version}
	if err := h.catalog.prepare(r.state, &a); err != nil || len(a.Runs) != 2 {
		t.Fatal("Assignments missing", err)
	}
	must(t, r, a)
	if task.Status != "review" || task.Code == "" || len(task.Results) != 2 || task.Results[0].Role != "Build" || task.Results[1].AgentID != agent.ID {
		t.Fatal("Unexpected task", task)
	}
	if command(r, Action{Op: "setWorkflow", Workflow: &h.catalog.Workflows[0]}) == nil {
		t.Fatal("Replaced a pending workflow")
	}
	clean(t, r)
}

func TestLegacyWorkflowMigration(t *testing.T) {
	dir := directory(t)
	old := AgentCatalog{Version: 8, Agents: []AgentSpec{
		{ID: "setup", Name: "Setup Agent", Revision: 1}, {ID: "explore", Name: "Explore Agent", Revision: 1},
		{ID: "custom", Name: "App maker", Role: "Developer", Revision: 2},
	}, Assignments: []Assignment{{AgentID: "custom", Machine: "machine"}, {AgentID: "setup", Machine: "machine"}},
		Teams: []Team{{Machine: "machine", Members: map[string]string{"Setup Agent": "setup"}}, {Project: "p", Machine: "machine", Members: map[string]string{"Developer": "custom"}}}}
	data := encoded(old)
	path := filepath.Join(dir, "agent-catalog.json")
	if err := writePrivate(path, []byte(data)); err != nil {
		t.Fatal(err)
	}
	h := newHub(dir)
	if h.catalogErr != nil || len(h.catalog.Workflows) != 3 || len(h.catalog.Assignments) != 1 || len(h.catalog.Teams) != 1 || h.catalog.Version != 9 {
		t.Fatal("Catalog migration failed")
	}
	for _, id := range []string{"setup", "explore"} {
		if i, _ := h.catalog.find(id); i >= 0 {
			t.Fatal("Unexpected setup dependency")
		}
	}
	s := State{Phase: "active", ID: "machine", Current: Project{ID: "p"}, Plan: &Plan{ID: "p", Roles: []string{"Developer", "Reviewer"}}}
	if _, run, err := h.catalog.resolve(s, "Developer"); err != nil || run.Spec.ID != "custom" {
		t.Fatal("Lost legacy step selection")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != data {
		t.Fatal("Loading modified the prior catalog")
	}
}

func TestModelAdviceRequiresVerifiedLocalProfile(t *testing.T) {
	h := testWorkspace(t)
	s := h.machines["east"].State
	s.Phase = "plan"
	s.Plan = templatePlan("api")
	a := Action{Op: "recommend", ModelID: "codex", PlanID: s.Plan.ID}
	if err := h.catalog.prepare(s, &a); err != nil || len(a.Runs) > 0 {
		t.Fatal("Unexpected agent required for runner advice", err)
	}
	delete(s.Auth, "codex")
	if h.catalog.prepare(s, &a) == nil {
		t.Fatal("Unverified model accepted")
	}
	a.Op = "install"
	if h.catalog.prepare(s, &a) == nil {
		t.Fatal("An install command could make an implicit model call")
	}
	r := fixture(t)
	r.state.Phase = "plan"
	r.state.Plan = templatePlan("api")
	if err := r.recommend(context.Background(), "unavailable"); err == nil {
		t.Fatal("Model must also be verified on runner")
	}
}
