package relay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrganizationProjectIndex(t *testing.T) {
	r := fixture(t)
	s := &r.state
	first := Project{ID: "first", Name: "API"}
	second := Project{ID: "second", Name: "API"}
	s.Projects = []Project{first, second}
	s.Current = first
	s.Plan = &Plan{ID: first.ID, Roles: []string{"Developer", "Reviewer"}}
	s.Phase = "active"
	s.Path = filepath.Join(r.o.Dir, "projects", first.ID)
	if err := os.MkdirAll(s.Path, 0700); err != nil {
		t.Fatal(err)
	}
	s.Tasks = []Task{{Status: "review", Code: "secret-draft"}, {Status: "accepted"}, {Status: "blocked"}, {Status: "running"}}
	r.message("Ready for review")
	if err := r.saveBoard(); err != nil {
		t.Fatal(err)
	}
	stats := s.Projects[0].Stats
	if stats == nil || stats.Total != 4 || stats.Completed != 0 || stats.Approved != 1 || stats.Review != 1 || stats.Attention != 1 || stats.Running != 1 || stats.Updated == "" || len(stats.Roles) != 3 {
		t.Fatal("Incorrect project summary")
	}
	if s.Projects[1].Stats != nil || strings.Contains(encoded(s.Projects), "secret-draft") {
		t.Fatal("Inactive board leakage")
	}
	s.Current = second
	s.Plan = &Plan{ID: second.ID, Roles: []string{"Developer", "Reviewer"}}
	s.Tasks = nil
	r.message("Opened")
	s.updateProjectIndex()
	if s.Projects[0].Stats != stats || s.Projects[1].Stats.Total != 0 || s.Events[1].ProjectID != "first" || s.Events[0].ProjectID != "second" {
		t.Fatal("Expected distinct projects and event sources")
	}
	r.message("Machine connected")
	if s.Events[0].ProjectID != "" {
		t.Fatal("A machine connection was attributed to a project")
	}
	s.Projects[0].Stats = nil
	r.restoreProjectIndex()
	if s.Projects[0].Stats == nil || s.Projects[0].Stats.Total != 4 {
		t.Fatal("Index restoration failed")
	}
}
func TestUnavailableBoardStatsStayUnknown(t *testing.T) {
	r := fixture(t)
	r.state.Projects = []Project{{ID: "missing"}, {ID: "../unexpected"}}
	r.restoreProjectIndex()
	for _, p := range r.state.Projects {
		if p.Stats != nil {
			t.Fatal("Missing boards cannot report zero tasks")
		}
	}
}
