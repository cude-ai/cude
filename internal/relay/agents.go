package relay

import (
	"cude.ai/platform/packages/contracts"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type AgentSpec struct {
	ID, Name, Purpose, Instructions, Output string
	Skills, Tools, Knowledge                string
	Role                                    string `json:",omitempty"` // Only populated on migrated records.
	Revision                                uint64
}
type Assignment struct {
	AgentID, Machine, MachineName string
	Profiles                      []Model
}
type AgentCatalog struct {
	Workflows       []Workflow
	WorkflowHistory []Workflow `json:",omitempty"`
	Teams           []Team
	History         []AgentSpec
	Version         uint64
	Agents          []AgentSpec
	Assignments     []Assignment
}
type AgentChange struct {
	Workflow             Workflow
	Project              string
	Members              map[string]string
	Op, AgentID, Machine string
	Version              uint64
	Spec                 AgentSpec
	Profiles             []Model
}

// Each command carries a frozen copy of just the profiles and specs it needs.
type AgentRun struct {
	Spec     AgentSpec
	Profiles []Model
}
type AgentRuns map[string]AgentRun

var versionConflict = errors.New("The catalog changed. Reopen this editor to use the latest version.")

func defaultCatalog() AgentCatalog {
	var c AgentCatalog
	c.Version = 1
	c.Workflows = templates()
	c.Assignments = []Assignment{}
	if err := json.Unmarshal(contracts.DefaultSpecs, &c.Agents); err != nil {
		panic(err)
	}
	return c
}

func (h *hub) loadCatalog() error {
	h.catalog = defaultCatalog()
	bytes, err := os.ReadFile(filepath.Join(h.dir, "agent-catalog.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var saved AgentCatalog
	if err != nil || json.Unmarshal(bytes, &saved) != nil || saved.Version == 0 || len(saved.Agents) == 0 {
		return errors.New("Cannot read agent-catalog.json. Restore the catalog before starting the hub.")
	}
	saved.upgrade()
	h.catalog = saved
	return nil
}

func (c AgentCatalog) find(id string) (int, AgentSpec) {
	for i, spec := range c.Agents {
		if spec.ID == id {
			return i, spec
		}
	}
	return -1, AgentSpec{}
}
func validText(v string, limit int) bool {
	return v != "" && utf8.RuneCountInString(v) <= limit && !strings.ContainsRune(v, 0)
}
func (c *AgentCatalog) saveSpec(a AgentChange) error {
	spec := a.Spec
	spec.Name = strings.TrimSpace(spec.Name)
	spec.Purpose = strings.TrimSpace(spec.Purpose)
	spec.Instructions = strings.TrimSpace(spec.Instructions)
	spec.Output = strings.TrimSpace(spec.Output)
	if !validText(spec.Name, 64) || strings.ContainsAny(spec.Name, "\n\r\t") || !validText(spec.Purpose, 240) || !validText(spec.Instructions, 4000) || !validText(spec.Output, 600) {
		return errors.New("Complete all spec fields within their length limits.")
	}
	if spec.Role != "" && a.Op == "create" {
		return errors.New("Agent specs no longer accept a workflow role.")
	}
	for _, v := range []string{spec.Skills, spec.Tools, spec.Knowledge} {
		if len(v) > 0 && !validText(v, 2000) {
			return errors.New("Agent guidance exceeds the field limit.")
		}
	}
	for _, other := range c.Agents {
		if other.ID != a.AgentID && strings.EqualFold(other.Name, spec.Name) {
			return errors.New("This agent name is already in use.")
		}
	}
	if a.Op == "create" && a.AgentID == "" {
		spec.ID = token(12)
		spec.Revision = 1
		c.Agents = append(c.Agents, spec)
		return nil
	}
	i, previous := c.find(a.AgentID)
	if a.Op != "update" || i < 0 || (spec.Role != "" && previous.Role != spec.Role) || previous.ID != spec.ID || spec.Revision != previous.Revision {
		return versionConflict
	}
	spec.Role = previous.Role
	c.History = append(c.History, previous)
	spec.Revision = previous.Revision + 1
	c.Agents[i] = spec
	return nil
}

func checkProfiles(s State, profiles []Model) error {
	if len(profiles) < 1 || len(profiles) > 3 {
		return errors.New("Select a primary model and up to two fallbacks.")
	}
	seen := map[string]bool{}
	for _, profile := range profiles {
		local, ok := s.model(profile.ID)
		if !ok || local != profile || seen[local.ID] {
			return errors.New("A model is missing, changed or duplicated. Review the model order.")
		}
		seen[local.ID] = true
		available := false
		for _, e := range s.Engines {
			if e.Key == local.Engine && e.Installed && s.Auth[e.Key].Value == "ok" {
				available = true
			}
		}
		if !available {
			return fmt.Errorf("Verify %s on %s before using this model.", local.Engine, s.Name)
		}
	}
	return nil
}

// Mutations hold the hub lock. Publish only after the atomic file replacement succeeds.
func (h *hub) changeAgent(a AgentChange) error {
	if a.Version != h.catalog.Version {
		return versionConflict
	}
	c := h.catalog
	c.Agents = append([]AgentSpec{}, c.Agents...)
	c.Assignments = append([]Assignment{}, c.Assignments...)
	c.Teams = append([]Team{}, c.Teams...)
	c.History = append([]AgentSpec{}, c.History...)
	c.Workflows = append([]Workflow(nil), c.Workflows...)
	c.WorkflowHistory = append([]Workflow(nil), c.WorkflowHistory...)
	switch a.Op {
	case "workflow":
		if err := c.saveWorkflow(a.Workflow); err != nil {
			return err
		}
	case "team":
		if err := c.saveTeam(h.machines[a.Machine], a); err != nil {
			return err
		}
	case "create", "update":
		if err := c.saveSpec(a); err != nil {
			return err
		}
	case "assign", "configure", "unassign":
		index, spec := c.find(a.AgentID)
		if index < 0 {
			return errors.New("Unknown agent.")
		}
		i, existing := c.assignment(a.Machine, spec.ID)
		m := h.machines[a.Machine]
		if a.Op != "unassign" && (m == nil || time.Since(m.seen) >= 12*time.Second || !m.State.SupportsAgents) {
			return errors.New("Connect the machine with the current CLI before assigning models.")
		}
		if m != nil && (m.next != nil || m.State.Busy != "") {
			return errors.New("Wait for the current machine operation to finish.")
		}
		if a.Op == "assign" {
			if i >= 0 {
				return errors.New("This agent is already assigned to this machine.")
			}
			if len(a.Profiles) > 0 {
				return errors.New("Assign the agent before choosing models.")
			}
			c.Assignments = append(c.Assignments, Assignment{spec.ID, a.Machine, m.State.Name, []Model{}})
		} else {
			if i < 0 || existing.Spec.ID != spec.ID {
				return errors.New("This assignment no longer exists.")
			}
			if a.Op == "unassign" {
				c.Assignments = append(c.Assignments[:i], c.Assignments[i+1:]...)
			} else {
				if err := checkProfiles(m.State, a.Profiles); err != nil {
					return err
				}
				c.Assignments[i].Profiles = append([]Model{}, a.Profiles...)
				c.Assignments[i].MachineName = m.State.Name
			}
		}
	default:
		return errors.New("Unknown agent operation.")
	}
	c.Version++
	if err := writePrivate(filepath.Join(h.dir, "agent-catalog.json"), []byte(encoded(c))); err != nil {
		return errors.New("Could not save the catalog. Check the hub data directory.")
	}
	h.catalog = c
	return nil
}

func requiredRoles(s State, a Action) []string {
	switch a.Op {
	case "askTask":
		return []string{a.Recipient}
	case "runChecks":
		q, _ := s.checkScope(a.TaskID, a.FeatureID)
		return q.roles()
	case "scanProfile":
		if a.Profile != nil && a.Profile.WithQA {
			return []string{qaRole}
		}
	case "planTasks":
		if a.FeatureID != "" {
			return []string{"Product Owner", designRole}
		}
		return []string{"Product Owner"}
	case "task":
		if s.Plan != nil {
			for _, t := range s.Tasks {
				if t.ID != a.TaskID {
					continue
				}
				keys := s.Plan.taskSteps(t)
				if t.Status == "waiting" && len(t.Results) <= len(keys) {
					return keys[len(t.Results):]
				}
				return keys
			}
		}
	}
	return nil
}

func (c AgentCatalog) prepare(s State, a *Action) error {
	if a.Op == "route" || a.Runs != nil {
		return errors.New("Use the global agent catalog to configure models.")
	}
	if err := s.validateProjectAction(*a); err != nil {
		return err
	}
	if featureAction(a.Op) {
		return s.validateFeature(*a)
	}
	if err := c.prepareFlow(s, a); err != nil {
		return err
	}
	if a.Op == "askTask" {
		if _, err := conversationTask(&s, *a); err != nil {
			return err
		}
	}
	roles := requiredRoles(s, *a)
	if len(roles) == 0 {
		return nil
	}
	if !s.SupportsAgents {
		return errors.New("Update the runner CLI to use global agents.")
	}
	if a.CatalogVersion != c.Version {
		return versionConflict
	}
	a.Runs = AgentRuns{}
	for _, role := range roles {
		i, run, err := c.resolve(s, role)
		if err != nil {
			return err
		}
		if i < 0 {
			return fmt.Errorf("Choose an assigned agent for %s on %s.", stepTitle(s, role), s.Name)
		}
		if len(run.Profiles) == 0 {
			return fmt.Errorf("Configure models for %s on %s first.", run.Spec.Name, s.Name)
		}
		if err := checkProfiles(s, run.Profiles); err != nil {
			return err
		}
		a.Runs[role] = run
	}
	if a.Op == "runChecks" && !s.independent(*a) {
		return errIndependent
	}
	if a.Op != "install" {
		a.Choice = ""
	}
	return nil
}
