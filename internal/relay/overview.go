package relay

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Keep the project index small. Source, drafts and task details stay in the local board.
type ProjectStats struct {
	Workflow                                     *Workflow `json:",omitempty"`
	Total, Completed, Review, Attention, Running int
	Roles                                        []string
	Updated                                      string
}

func summarizeProject(plan *Plan, tasks []Task, updated string) *ProjectStats {
	if plan == nil {
		return nil
	}
	stats := &ProjectStats{Workflow: plan.Workflow, Total: len(tasks), Roles: append([]string{"Product Owner"}, plan.Roles...), Updated: updated}
	for _, task := range tasks {
		switch task.Status {
		case "accepted":
			stats.Completed++
		case "review":
			stats.Review++
		case "running":
			stats.Running++
		case "waiting", "blocked", "rejected", "error":
			stats.Attention++
		}
	}
	return stats
}

func (s *State) updateProjectIndex() {
	if s.Phase != "active" || s.Plan == nil || s.Current.ID == "" {
		return
	}
	for i, item := range s.Projects {
		if item.ID != s.Current.ID {
			continue
		}
		updated := ""
		if item.Stats != nil {
			updated = item.Stats.Updated
		}
		for _, ev := range s.Events {
			if ev.ProjectID == item.ID {
				updated = ev.At
				break
			}
		}
		s.Projects[i].Stats = summarizeProject(s.Plan, s.Tasks, updated)
		return
	}
}

// Migrate existing entries using only previously registered project IDs.
func (r *runner) restoreProjectIndex() {
	s := &r.state
	for i, p := range s.Projects {
		if p.Stats != nil || p.ID == s.Current.ID || !repoSegment.MatchString(p.ID) {
			continue
		}
		var b board
		raw, err := os.ReadFile(filepath.Join(r.o.Dir, "projects", p.ID, "board.json"))
		if err != nil || json.Unmarshal(raw, &b) != nil || b.Plan == nil || b.Project.ID != p.ID || b.Plan.ID != p.ID {
			continue
		}
		s.Projects[i].Stats = summarizeProject(b.Plan, b.Tasks, "")
	}
	s.updateProjectIndex()
}
