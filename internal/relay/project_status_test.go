package relay

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func statusFixture(t *testing.T) *runner {
	t.Helper()
	r := fixture(t)
	s := &r.state
	s.Projects = []Project{{ID: "first", Name: "Service"}, {ID: "second", Name: "Service"}}
	s.Phase = "active"
	for _, i := range []int{1, 0} {
		s.Current = s.Projects[i]
		s.Plan = &Plan{ID: s.Current.ID, Roles: []string{"Developer"}}
		s.Path = filepath.Join(r.o.Dir, "projects", s.Current.ID)
		if err := os.MkdirAll(s.Path, 0700); err != nil {
			t.Fatal(err)
		}
		s.Tasks = []Task{{ID: "one", Title: "Check input", Status: "accepted", Code: "export default 1", File: "approved.mjs", Conversation: []TaskTurn{{Question: "How?", Answer: "Test the limit."}}}}
		if i == 1 {
			s.Plan.Features = []Feature{verifiedFixture()}
		}
		if i == 0 {
			s.Tasks = append(s.Tasks, Task{ID: "two", Status: "review", Code: "draft"})
		}
		if err := r.saveBoard(); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestProjectCancelReadOnlyAndReopen(t *testing.T) {
	r := statusFixture(t)
	s := &r.state
	before := encoded(s.Tasks)
	if command(r, Action{Op: "archiveProject"}) == nil {
		t.Fatal("Archived incomplete work")
	}
	must(t, r, Action{Op: "cancelProject"})
	if !s.readOnlyProject() || !s.Projects[0].Canceled {
		t.Fatal("Missing cancellation")
	}
	for _, op := range []string{"add", "edit", "task", "askTask", "planTasks", "idea", "dismiss", "accept", "reject", "setWorkflow", "cancelProject", "restoreProject"} {
		a := Action{Op: op, TaskID: "two", PlanID: "first", Text: "Add a test", Priority: "P1"}
		if command(r, a) == nil {
			t.Fatalf("%s changed a canceled project", op)
		}
		catalog := defaultCatalog()
		if catalog.prepare(*s, &a) == nil {
			t.Fatalf("Hub admitted %s", op)
		}
	}
	catalog := defaultCatalog()
	if catalog.saveTeam(&machine{State: *s, seen: time.Now()}, AgentChange{Machine: s.ID, Project: "first", Members: map[string]string{}}) == nil {
		t.Fatal("Edited canceled team")
	}
	must(t, r, Action{Op: "archiveProject"})
	if !s.Projects[0].Archived || command(r, Action{Op: "reopenProject"}) == nil {
		t.Fatal("Archived project is writable")
	}
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	restored := &runner{o: r.o, publish: func(State) {}}
	if err := restored.initialize(s.ID); err != nil {
		t.Fatal(err)
	}
	if !restored.state.readOnlyProject() || !restored.state.Projects[0].Archived {
		t.Fatal("Status did not survive restart")
	}
	must(t, restored, Action{Op: "restoreProject"})
	if !restored.state.readOnlyProject() || restored.state.Projects[0].Archived {
		t.Fatal("Restore silently restarted work")
	}
	must(t, restored, Action{Op: "reopenProject"})
	if restored.state.readOnlyProject() || before != encoded(restored.state.Tasks) {
		t.Fatal("Changed draft, review or conversation")
	}
	must(t, restored, Action{Op: "reject", TaskID: "two", DraftRevision: restored.state.Tasks[1].revision(), Text: "Include tests"})
}
func TestProjectArchiveInactiveAndRestore(t *testing.T) {
	r := statusFixture(t)
	s := &r.state
	before := encoded(s.Tasks)
	if command(r, Action{Op: "cancelProject", PlanID: "second"}) == nil {
		t.Fatal("Canceled a completed project")
	}
	must(t, r, Action{Op: "archiveProject", PlanID: "second"})
	if !s.Projects[1].Archived || s.Projects[0].Archived || s.Current.ID != "first" || s.Events[0].ProjectID != "second" || encoded(s.Tasks) != before {
		t.Fatal("Wrong project changed")
	}
	must(t, r, Action{Op: "open", PlanID: "second"})
	if !s.readOnlyProject() || command(r, Action{Op: "add", Text: "New task", Priority: "P1"}) == nil {
		t.Fatal("Archived project writable")
	}
	must(t, r, Action{Op: "restoreProject", PlanID: "second"})
	if s.readOnlyProject() || s.Tasks[0].Status != "accepted" || len(s.Tasks[0].Conversation) != 1 {
		t.Fatal("Lost prior result")
	}
	must(t, r, Action{Op: "add", Text: "New task", Priority: "P1"})
	must(t, r, Action{Op: "open", PlanID: "first"})
	if before != encoded(s.Tasks) {
		t.Fatal("Changed neighboring project")
	}
}
func TestProjectStatusChecksAndScopedStop(t *testing.T) {
	r := statusFixture(t)
	s := &r.state
	s.Tasks = nil
	if command(r, Action{Op: "archiveProject"}) == nil {
		t.Fatal("Archived zero tasks as complete")
	}
	s.Tasks = []Task{{ID: "two", Status: "running"}}
	if command(r, Action{Op: "cancelProject"}) == nil {
		t.Fatal("Canceled while running")
	}
	s.Tasks = nil
	must(t, r, Action{Op: "cancelProject"})
	must(t, r, Action{Op: "reopenProject"})
	for _, id := range []string{"", "missing", "../second"} {
		if s.validateProjectAction(Action{Op: "archiveProject", PlanID: id}) == nil {
			t.Fatal("Invalid project")
		}
	}
	if err := os.Remove(filepath.Join(r.o.Dir, "projects", "second", "board.json")); err != nil {
		t.Fatal(err)
	}
	if command(r, Action{Op: "archiveProject", PlanID: "second"}) == nil {
		t.Fatal("Missing board")
	}
	h := testWorkspace(t)
	m := &machine{State: *s, seen: time.Now()}
	h.machines[s.ID] = m
	a := Action{Machine: s.ID, PlanID: "first", Version: s.Version, Op: "cancelProject"}
	m.State.SupportsProjectStatus = false
	apiCheck(t, h, "action", h.admin, a, 409)
	m.State.SupportsProjectStatus = true
	m.State.Busy = "Reviewing"
	m.State.BusyProjectID = "first"
	apiCheck(t, h, "action", h.admin, a, 409)
	a.Op = "stopProjectJob"
	a.PlanID = "second"
	apiCheck(t, h, "action", h.admin, a, 409)
	if m.cancel {
		t.Fatal("Stopped unrelated job")
	}
	a.PlanID = "first"
	apiCheck(t, h, "action", h.admin, a, 200)
	if !m.cancel || m.State.Projects[0].Canceled {
		t.Fatal("Job and project cancellation must be separate")
	}
}
