package relay

import (
	"errors"
	"fmt"
	"time"
)

// Project overrides are keyed by workflow revision and step.
type Team struct {
	Machine, Project string
	Members          map[string]string
	Revision         uint64
}

func teamScope(s State) (string, []string) {
	if s.Phase == "active" && s.Plan != nil && s.Current.ID != "" {
		roles := append([]string{"Product Owner"}, s.Plan.Roles...)
		if s.SupportsPlanning {
			roles = append(roles, designRole)
		}
		if s.SupportsProfiles {
			roles = append(roles, qaRole)
			if s.SupportsChecks {
				roles = append(roles, reviewRole)
			}
		}
		return s.Current.ID, roles
	}
	return "", nil
}

func (c AgentCatalog) teamFor(machine, project string) (int, Team) {
	for i, t := range c.Teams {
		if t.Machine == machine && t.Project == project {
			return i, t
		}
	}
	return -1, Team{}
}

func (c AgentCatalog) assignment(machine, id string) (int, AgentRun) {
	for i, a := range c.Assignments {
		if a.Machine == machine && a.AgentID == id {
			_, spec := c.find(id)
			return i, AgentRun{spec, a.Profiles}
		}
	}
	return -1, AgentRun{}
}

func (c AgentCatalog) resolve(s State, role string) (int, AgentRun, error) {
	project, _ := teamScope(s)
	_, t := c.teamFor(s.ID, project)
	id := t.Members[role]
	if id == "" {
		if role == designRole {
			id = "architect"
		} else if role == qaRole {
			id = "qa-agent"
		} else if role == reviewRole {
			id = "reviewer"
		} else if role == "Product Owner" {
			id = "product-owner"
		} else if s.Plan != nil {
			id = s.Plan.step(role).AgentID
		}
		if s.Plan != nil && s.Plan.Workflow == nil {
			// Older projects could select a sole matching assignment implicitly.
			match := ""
			for _, a := range c.Assignments {
				_, spec := c.find(a.AgentID)
				if a.Machine != s.ID || spec.Role != role {
					continue
				}
				if match != "" {
					return -1, AgentRun{}, fmt.Errorf("Choose an agent for %s in Team.", role)
				}
				match = a.AgentID
			}
			if match != "" {
				id = match
			}
		}
	}
	i, run := c.assignment(s.ID, id)
	if i < 0 && t.Members[role] != "" {
		return -1, AgentRun{}, fmt.Errorf("The agent for %s is no longer assigned. Update the team.", stepTitle(s, role))
	}
	return i, run, nil
}

func stepTitle(s State, key string) string {
	if key == designRole {
		return "Feature architecture"
	}
	if key == reviewRole {
		return "Independent review"
	}
	if key == qaRole {
		return "Verification planning"
	}
	if key == "Product Owner" {
		return "Task suggestions"
	}
	if s.Plan != nil {
		return s.Plan.step(key).Name
	}
	return key
}

func (c *AgentCatalog) saveTeam(m *machine, change AgentChange) error {
	if m == nil || !m.State.SupportsAgents || m.State.ID != change.Machine || time.Since(m.seen) >= 12*time.Second || m.next != nil || m.State.Busy != "" || m.cancel {
		return errors.New("Connect an idle runner before editing the team.")
	}
	if m.State.readOnlyProject() {
		return errors.New("Restore or reopen this project before editing the team.")
	}
	project, roles := teamScope(m.State)
	if project == "" || project != change.Project || change.Members == nil {
		return versionConflict
	}
	if project != "" && m.State.Plan.ID != project {
		return versionConflict
	}
	allowed := map[string]bool{}
	for _, role := range roles {
		allowed[role] = true
	}
	i, old := c.teamFor(change.Machine, project)
	team := Team{Machine: change.Machine, Project: project, Revision: old.Revision + 1, Members: map[string]string{}}
	for role, id := range change.Members {
		n, b := c.assignment(change.Machine, id)
		if !allowed[role] || n < 0 || id == "" || b.Spec.ID == "" {
			return errors.New("Select an assigned agent for this step on the project machine.")
		}
		if old.Members[role] != id {
			if err := checkProfiles(m.State, b.Profiles); err != nil {
				return err
			}
		}
		team.Members[role] = id
	}
	if i < 0 {
		c.Teams = append(c.Teams, team)
	} else {
		c.Teams[i] = team
	}
	return nil
}
