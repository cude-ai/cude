package relay

import (
	"errors"
	"fmt"
	"slices"
)

var invalidDependency = errors.New("Choose unique prerequisites from this project without creating a cycle.")

// A prerequisite releases work after review of its exact local output. Requiring
// the whole feature to merge here would deadlock tasks in the same scope.
func dependencyReady(t Task) bool {
	return t.Status == "accepted" && t.Code != "" && t.ApprovedRevision != "" && t.ApprovedRevision == t.revision() && t.Check != nil && t.Check.Revision == t.ApprovedRevision && t.Check.Status == "pass"
}

func validateGraph(tasks []Task) error {
	edges := map[string][]string{}
	for _, t := range tasks {
		if _, duplicate := edges[t.ID]; duplicate || t.ID == "" || len(t.DependsOn) > 29 {
			return invalidDependency
		}
		edges[t.ID] = t.DependsOn
	}
	visited := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		if visited[id] != 0 {
			return visited[id] == 2
		}
		next, ok := edges[id]
		if !ok {
			return false
		}
		visited[id] = 1
		for i, key := range next {
			if slices.Contains(next[:i], key) || !visit(key) {
				return false
			}
		}
		visited[id] = 2
		return true
	}
	for id := range edges {
		if !visit(id) {
			return invalidDependency
		}
	}
	return nil
}

func (s State) validateDependencies(a Action) error {
	if a.DependsOn != nil && (!s.SupportsDependencies || (a.Op != "add" && a.Op != "edit")) {
		return versionConflict
	}
	if a.Op == "task" || a.Op == "accept" {
		if f := s.Plan.taskOwner(a.TaskID); f != nil {
			if reason := s.Plan.workWait(*f, false); reason != "" {
				return errors.New(reason)
			}
		}
	}
	if a.Op == "add" && len(a.DependsOn) > 0 {
		return validateGraph(append(slices.Clone(s.Tasks), Task{ID: "@new", DependsOn: a.DependsOn}))
	}
	if a.Op != "task" && a.Op != "edit" && a.Op != "accept" {
		return nil
	}
	for i, t := range s.Tasks {
		if t.ID != a.TaskID {
			continue
		}
		if a.Op == "edit" {
			if len(t.DependsOn) > 0 && a.DependsOn == nil {
				return errors.New("Reload the task before editing its prerequisites.")
			}
			if len(a.DependsOn) == 0 {
				return nil
			}
			candidate := slices.Clone(s.Tasks)
			candidate[i].DependsOn = a.DependsOn
			if err := validateGraph(candidate); err != nil {
				return err
			}
			if s.Plan != nil {
				return s.Plan.workGraph(candidate)
			}
			return nil
		}
		if len(t.DependsOn) == 0 {
			return nil
		}
		if err := validateGraph(s.Tasks); err != nil {
			return err
		}
		for _, id := range t.DependsOn {
			for _, parent := range s.Tasks {
				if parent.ID == id && (!dependencyReady(parent) || !s.gateAllows(parent.ID, "")) {
					return fmt.Errorf("Review and pass checks for %q first.", parent.Title)
				}
			}
		}
	}
	return nil
}

func (t Task) inputRevision(parts []any) string {
	if len(t.DependsOn) > 0 {
		parts = append(parts, t.DependsOn)
	}
	if t.Brief != nil {
		parts = append(parts, t.Brief)
	}
	if len(t.Inputs) > 0 {
		parts = append(parts, t.Inputs)
	}
	return digest(encoded(parts))
}

type prerequisite struct{ ID, Title, Revision string }

func dependencyInputs(t Task, tasks []Task) []prerequisite {
	var out []prerequisite
	for _, p := range tasks {
		if slices.Contains(t.DependsOn, p.ID) && dependencyReady(p) {
			out = append(out, prerequisite{p.ID, p.Title, p.ApprovedRevision})
		}
	}
	return out
}
