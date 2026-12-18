package relay

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

func projectChange(op string) bool {
	switch op {
	case "cancelProject", "reopenProject", "archiveProject", "restoreProject":
		return true
	}
	return false
}

func (s State) registeredProject(id string) *Project {
	if id != "" {
		for i, p := range s.Projects {
			if p.ID == id {
				return &s.Projects[i]
			}
		}
	}
	return nil
}

func (s State) readOnlyProject() bool {
	if s.Phase != "active" {
		return false
	}
	p := s.registeredProject(s.Current.ID)
	return p != nil && (p.Canceled || p.Archived)
}

// Apply the same restrictions to a submitted command and to its execution.
func (s State) validateProjectAction(a Action) error {
	if a.Op == "resolveBlock" {
		return s.resolveBlock(a)
	}
	if a.Op == "task" || a.Op == "edit" {
		if t := jobTask(s.Tasks, a.TaskID); t != nil && t.Brief != nil {
			if t.Escalated {
				return needsAnswer
			}
			if a.Op == "edit" && a.Output != t.Output {
				return invalidProposal
			}
			if a.Op == "task" && t.Brief.Repository != "" && a.Checkout != nil && a.Checkout.Repository != t.Brief.Repository {
				return invalidCheckout
			}
		}
	}
	if a.Op == "runChecks" {
		if !s.SupportsChecks || !s.SupportsIntegrations || s.Phase != "active" || s.Plan == nil || s.Plan.ID != a.PlanID || s.Current.ID != a.PlanID || s.readOnlyProject() || a.Profile != nil || a.Checkout != nil || a.Note != nil || a.DependsOn != nil || a.Output != "" {
			return versionConflict
		}
		_, err := s.checkScope(a.TaskID, a.FeatureID)
		return err
	}
	if a.Op == "accept" && !s.gateAllows(a.TaskID, "") {
		return errQuality
	}
	if profileAction(a.Op) || a.Profile != nil {
		return s.validateProfile(a)
	}
	if a.Op == "knowledge" || a.Note != nil {
		if a.Op != "knowledge" || a.Note == nil || !s.SupportsKnowledge || s.Phase != "active" || s.Plan == nil || s.Plan.ID != a.PlanID || s.Current.ID != a.PlanID || s.readOnlyProject() {
			return versionConflict
		}
		_, err := s.proposeKnowledge(*a.Note)
		return err
	}
	if err := s.validateDependencies(a); err != nil {
		return err
	}
	if gitSetting(a.Op) && (!s.SupportsGitPlan || !s.SupportsRecords || s.Phase != "active" || s.Plan == nil || a.PlanID == "" || a.PlanID != s.Current.ID || a.PlanID != s.Plan.ID || !validGitSetting(a.Op, a.Choice)) {
		return versionConflict
	}
	if a.Op == "acceptance" && (!s.SupportsDecisions || s.Phase != "active" || s.Plan == nil || a.PlanID != s.Current.ID || a.PlanID != s.Plan.ID || (a.Choice != "combined" && a.Choice != "separate")) {
		return versionConflict
	}
	if a.Op == "reject" && s.SupportsDecisions {
		if s.Plan == nil || s.Plan.ID != a.PlanID || s.Current.ID != a.PlanID {
			return versionConflict
		}
		found := false
		for _, t := range s.Tasks {
			if t.ID == a.TaskID && t.matchesReview(a.DraftRevision) {
				found = true
			}
		}
		if !found {
			return versionConflict
		}
	}
	if a.Output != "" && (!s.SupportsEvaluation || (a.Op != "add" && a.Op != "edit") || (a.Output != "document" && a.Output != "report")) {
		return versionConflict
	}
	if a.Op == "verification" && (!s.SupportsEvaluation || s.Phase != "active" || s.Plan == nil || s.Plan.ID != a.PlanID || s.Current.ID != a.PlanID || policy(a.Choice) != a.Choice) {
		return versionConflict
	}
	if a.Op == "edit" && a.Output != "" && s.Plan != nil {
		for _, f := range s.Plan.Features {
			for _, ids := range f.Links {
				for _, id := range ids {
					if id == a.TaskID {
						return errors.New("Remove this task from its linked changes before switching to a document or report.")
					}
				}
			}
		}
	}
	if a.Op == "task" || a.Op == "accept" {
		for _, t := range s.Tasks {
			if t.ID != a.TaskID {
				continue
			}
			if a.Op == "task" && t.Status == "waiting" && (t.Workspace != nil) != (a.Checkout != nil) {
				return movedCheckout
			}
			if a.Op == "task" && t.Output != "" && a.Checkout != nil {
				return invalidCheckout
			}
			if a.Op == "accept" && t.Output == "report" && a.Choice != "verified" {
				return errors.New("Confirm the report inputs, results and absence of blocking failures.")
			}
			if a.Op == "accept" && !s.SupportsEvaluation && t.Workspace == nil && a.DraftRevision == "" {
				continue
			}
			if a.Op == "accept" && (!t.matchesReview(a.DraftRevision) || t.Workspace != nil && !s.SupportsWorkspaces) {
				return versionConflict
			}
		}
	}
	if projectChange(a.Op) {
		if !s.SupportsProjectStatus {
			return errors.New("Update Cude Runner to manage project status.")
		}
		p := s.registeredProject(a.PlanID)
		if p == nil || !repoSegment.MatchString(a.PlanID) {
			return errors.New("Select a registered project on this machine.")
		}
		stats := p.Stats
		if s.Phase == "active" && p.ID == s.Current.ID {
			stats = summarizeProject(s.Plan, s.Tasks, "")
		}
		return p.canChange(a.Op, stats)
	}
	if s.readOnlyProject() && !cliAction(a.Op) {
		switch a.Op {
		case "new", "open", "verify", "refresh":
		default:
			return errors.New("This project is read only. Restore or reopen it in Projects first.")
		}
	}
	return nil
}

func (p Project) canChange(op string, stats *ProjectStats) error {
	if stats == nil {
		return errors.New("Project data is unavailable. Reconnect and open the project first.")
	}
	if stats.Running != 0 {
		return errors.New("Stop the current job before changing project status.")
	}
	complete := stats.VerifiedScope && stats.Total > 0 && stats.Completed == stats.Total && stats.FeatureCount > 0 && stats.CompletedFeatures == stats.FeatureCount
	switch op {
	case "archiveProject":
		if !p.Archived && (p.Canceled || complete) {
			return nil
		}
	case "restoreProject":
		if p.Archived {
			return nil
		}
	case "cancelProject":
		if !p.Archived && !p.Canceled && !complete {
			return nil
		}
	case "reopenProject":
		if !p.Archived && p.Canceled {
			return nil
		}
	}
	return errors.New("This action is unavailable for the current project status. Check the latest list.")
}

// The runner index owns status independently of the task records. Verify an
// inactive board in place so changing its status never switches active boards.
func (r *runner) changeProject(a Action) error {
	s := &r.state
	p := s.registeredProject(a.PlanID)
	if p == nil || !repoSegment.MatchString(p.ID) {
		return versionConflict
	}
	var stats *ProjectStats
	if s.Phase == "active" && s.Current.ID == a.PlanID {
		if s.Plan == nil || s.Plan.ID != p.ID {
			return versionConflict
		}
		stats = summarizeProject(s.Plan, s.Tasks, "")
	} else {
		var b board
		raw, err := os.ReadFile(filepath.Join(r.o.Dir, "projects", p.ID, "board.json"))
		if err != nil || json.Unmarshal(raw, &b) != nil || b.Plan == nil || b.Project.ID != p.ID || b.Plan.ID != p.ID {
			return errors.New("Cannot verify the saved project. Check its board on the runner.")
		}
		stats = summarizeProject(b.Plan, b.Tasks, "")
	}
	if err := p.canChange(a.Op, stats); err != nil {
		return err
	}
	var message string
	switch a.Op {
	case "archiveProject":
		p.Archived = true
		message = "Project archived"
	case "restoreProject":
		p.Archived = false
		message = "Project restored"
	case "cancelProject":
		p.Canceled = true
		message = "Project canceled"
	case "reopenProject":
		p.Canceled = false
		message = "Project reopened"
	}
	if s.Current.ID == p.ID {
		s.Current.Archived, s.Current.Canceled = p.Archived, p.Canceled
	}
	r.message(message + " · " + p.Name)
	s.Events[0].ProjectID = p.ID
	stats.Updated = s.Events[0].At
	p.Stats = stats
	return nil
}
