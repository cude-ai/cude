package relay

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

type changeInput struct {
	boardInput
	Version uint64 `json:"version" jsonschema:"Current Runner version, never infer or increment it"`
}

func (q changeInput) command(op string) Action {
	return Action{Machine: q.Machine, PlanID: q.Project, Version: q.Version, Op: op}
}

type taskChange struct {
	changeInput
	Title     string   `json:"title"`
	Criteria  string   `json:"criteria"`
	Priority  string   `json:"priority" jsonschema:"P1, P2 or P3"`
	DependsOn []string `json:"dependsOn,omitempty" jsonschema:"Required task IDs. Send the full set when editing."`
	Output    string   `json:"output,omitempty" jsonschema:"Omit for code or choose document or report"`
}

func (q taskChange) action(id string) (Action, error) {
	if len(strings.TrimSpace(q.Title)) < 2 || len(strings.TrimSpace(q.Title)) > 180 || len(q.Criteria) > 1600 || !slices.Contains([]string{"P1", "P2", "P3"}, q.Priority) {
		return Action{}, errToolFields
	}
	a := q.command("add")
	if id != "" {
		a.Op = "edit"
		a.TaskID = id
	}
	a.Text, a.Criteria, a.Priority, a.DependsOn, a.Output = q.Title, q.Criteria, q.Priority, q.DependsOn, q.Output
	return a, nil
}

var errToolFields = errors.New("Check the operation, IDs, version and required fields.")
var workOps = []string{"runChecks", "stopChecks", "scanProfile", "open", "add", "edit", "task", "askTask", "planTasks", "idea", "dismiss", "saveFeature", "reviewHeads", "checkMerge", "reject", "setWorkflow", "stopProjectJob", "next", "refresh", "verify"}
var manageOps = []string{"saveProfile", "branching", "mergeAuthority", "new", "ready", "connected", "explore", "back", "recommend", "install", "cancelProject", "reopenProject", "restoreProject", "archiveProject", "knowledge", "verification", "acceptance", "installCLI", "updateCLI"}

func (t mcpTools) submit(ctx context.Context, a Action) (any, error) {
	if a.Machine == "" || !(slices.Contains(workOps, a.Op) || t.scope == "manage" && slices.Contains(manageOps, a.Op)) {
		return nil, errToolFields
	}
	m, e := t.h.mcpMachine(a.Machine)
	if e != nil {
		return nil, e
	}
	s := m.State
	if !m.Online || m.Pending || m.RecordProblem != "" || a.Version != s.Version {
		return nil, versionConflict
	}
	switch a.Op {
	case "ready", "connected", "explore":
		if s.Phase != "choose" || a.PlanID != "" {
			return nil, errToolFields
		}
	case "install", "back", "recommend":
		if s.Phase != "plan" || s.Plan == nil || a.PlanID == "" || s.Plan.ID != a.PlanID {
			return nil, errToolFields
		}
	case "open", "cancelProject", "reopenProject", "restoreProject", "archiveProject":
		if s.registeredProject(a.PlanID) == nil {
			return nil, absent
		}
	case "refresh", "verify", "installCLI", "updateCLI":
	default:
		if a.PlanID == "" || s.Phase != "active" || s.Plan == nil || s.Plan.ID != a.PlanID || s.Current.ID != a.PlanID {
			return nil, absent
		}
		if a.TaskID != "" && !slices.ContainsFunc(s.Tasks, func(task Task) bool { return task.ID == a.TaskID }) {
			return nil, absent
		}
	}
	if a.Op == "next" && (a.Choice == "" || s.Attempt != a.Choice || s.Next == "" || s.Busy == "") {
		return nil, versionConflict
	}
	if a.Op == "dismiss" || a.Op == "idea" {
		i, err := strconv.Atoi(a.Choice)
		if err != nil || i < 0 || i >= len(s.Ideas) {
			return nil, errToolFields
		}
	}
	if _, err := t.dispatch(ctx, "action", a); err != nil {
		return nil, err
	}
	if t.h.schedule != nil && s.Slots > 0 && queueOperation(a.Op) {
		return fields{"queued": true, "project": a.PlanID, "next": "Read cude_jobs for scheduling, attempts and completion."}, nil
	}
	return fields{"accepted": true, "machine": a.Machine, "project": a.PlanID, "submittedVersion": a.Version, "next": "Poll cude_machines for a newer version and check failed, then read the result. Acceptance does not mean completion."}, nil
}

func (t mcpTools) addWork() {
	t.addCheckActions()
	tool(t, "discover_checks", "Scan the shared branch in the mapped local clone. Set revision to zero for the first scan. With QA enabled, send derived tool and check metadata to the assigned model. No proposed project commands are executed.", false, func(ctx context.Context, q struct {
		changeInput
		Repository string `json:"repository"`
		Branch     string `json:"branch"`
		Revision   uint64 `json:"revision"`
		WithQA     bool   `json:"withQA"`
		Catalog    uint64 `json:"catalogVersion"`
	}) (any, error) {
		a := q.command("scanProfile")
		a.Profile = &ProfileRequest{Repository: q.Repository, Branch: q.Branch, Revision: q.Revision, WithQA: q.WithQA}
		a.CatalogVersion = q.Catalog
		return t.submit(ctx, a)
	})
	tool(t, "open_project", "Open a registered board on its Runner. This changes the active project for other users.", false, func(ctx context.Context, q changeInput) (any, error) { return t.submit(ctx, q.command("open")) })
	tool(t, "add_task", "Add a task with its acceptance criteria and prerequisites.", false, func(ctx context.Context, q taskChange) (any, error) {
		a, e := q.action("")
		if e != nil {
			return nil, e
		}
		return t.submit(ctx, a)
	})
	tool(t, "edit_task", "Replace a task definition, including the complete prerequisite list and output type.", false, func(ctx context.Context, q struct {
		taskChange
		Task string `json:"task"`
	}) (any, error) {
		if q.Task == "" {
			return nil, errToolFields
		}
		a, e := q.action(q.Task)
		if e != nil {
			return nil, e
		}
		return t.submit(ctx, a)
	})
	tool(t, "run_task", "Start or resume agents. May share task data and selected repository files with configured models and consume quota. Omit checkout for standalone work.", false, func(ctx context.Context, q struct {
		changeInput
		Task     string           `json:"task"`
		Catalog  uint64           `json:"catalogVersion"`
		Checkout *CheckoutRequest `json:"checkout,omitempty"`
	}) (any, error) {
		if q.Task == "" {
			return nil, errToolFields
		}
		a := q.command("task")
		a.TaskID = q.Task
		a.CatalogVersion = q.Catalog
		a.Checkout = q.Checkout
		return t.submit(ctx, a)
	})
	tool(t, "ask_agent", "Ask one assigned agent about a task. Use a recipient key from cude_team. A model call shares context and consumes quota. Retrieve replies with cude_task.", false, func(ctx context.Context, q struct {
		changeInput
		Task      string `json:"task"`
		Catalog   uint64 `json:"catalogVersion"`
		Recipient string `json:"recipient"`
		Question  string `json:"question"`
		Message   string `json:"messageId" jsonschema:"Unique 12-64 character message ID, letters digits hyphen underscore"`
	}) (any, error) {
		a := q.command("askTask")
		a.TaskID = q.Task
		a.CatalogVersion = q.Catalog
		a.Recipient = q.Recipient
		a.Text = q.Question
		a.MessageID = q.Message
		return t.submit(ctx, a)
	})
	tool(t, "suggest_tasks", "Ask the Product Owner for task suggestions. Uses configured model quota.", false, func(ctx context.Context, q struct {
		changeInput
		Goal    string `json:"goal"`
		Catalog uint64 `json:"catalogVersion"`
	}) (any, error) {
		a := q.command("planTasks")
		a.CatalogVersion = q.Catalog
		a.Text = q.Goal
		return t.submit(ctx, a)
	})
	tool(t, "resolve_suggestion", "Add or dismiss an idea using its zero-based index in cude_tasks.", false, func(ctx context.Context, q struct {
		changeInput
		Index int  `json:"index"`
		Add   bool `json:"add"`
	}) (any, error) {
		a := q.command("dismiss")
		if q.Add {
			a.Op = "idea"
		}
		a.Choice = strconv.Itoa(q.Index)
		return t.submit(ctx, a)
	})
	tool(t, "request_changes", "Return a reviewed draft for revision. Supply the exact draftRevision from cude_task.", false, func(ctx context.Context, q struct {
		changeInput
		Task     string `json:"task"`
		Revision string `json:"draftRevision"`
		Feedback string `json:"feedback"`
	}) (any, error) {
		if q.Task == "" || q.Revision == "" || q.Feedback == "" {
			return nil, errToolFields
		}
		a := q.command("reject")
		a.TaskID = q.Task
		a.DraftRevision = q.Revision
		a.Text = q.Feedback
		return t.submit(ctx, a)
	})
	tool(t, "report_bug", "Report a bug in the current project. Supply a short title, optional impact and what happened. This creates a backlog item without starting work.", false, func(ctx context.Context, q struct {
		changeInput
		Title    string `json:"title"`
		Severity string `json:"severity,omitempty"`
		Actual   string `json:"actual,omitempty"`
		Expected string `json:"expected,omitempty"`
		Related  string `json:"related,omitempty"`
	}) (any, error) {
		a := q.command("saveFeature")
		a.Draft = &FeatureDraft{Title: q.Title, Work: &WorkSpec{Kind: "bug", Related: q.Related, Bug: &BugReport{Severity: q.Severity, Actual: q.Actual, Expected: q.Expected}}}
		return t.submit(ctx, a)
	})
	tool(t, "save_work_item", "Create or replace a scope. Set draft.Work.Kind to feature, bug, improvement, technical-debt or research. Bug intake needs a title. Use item for edits and preserve existing links. Saving resets approvals and merge evidence.", false, func(ctx context.Context, q struct {
		changeInput
		Item  string       `json:"item,omitempty"`
		Draft FeatureDraft `json:"draft"`
	}) (any, error) {
		a := q.command("saveFeature")
		a.FeatureID = q.Item
		a.Draft = &q.Draft
		return t.submit(ctx, a)
	})
	tool(t, "save_feature", "Create a feature or replace the specified scope. Editing invalidates previous decisions. Changes use shared repository IDs and intended branches.", false, func(ctx context.Context, q struct {
		changeInput
		Feature string       `json:"feature,omitempty"`
		Draft   FeatureDraft `json:"draft"`
	}) (any, error) {
		a := q.command("saveFeature")
		a.FeatureID = q.Feature
		a.Draft = &q.Draft
		return t.submit(ctx, a)
	})
	tool(t, "check_requests", "Refresh proposed revisions or verify one merged request by zero-based changeIndex. Never merges or grants approval.", false, func(ctx context.Context, q struct {
		changeInput
		Feature string `json:"feature"`
		Index   *int   `json:"changeIndex,omitempty"`
	}) (any, error) {
		a := q.command("reviewHeads")
		a.FeatureID = q.Feature
		if q.Index != nil {
			a.Op = "checkMerge"
			a.ChangeIndex = *q.Index
		}
		return t.submit(ctx, a)
	})
	tool(t, "set_workflow", "Pin an existing workflow revision from cude_agents to the active project.", false, func(ctx context.Context, q struct {
		changeInput
		Catalog  uint64 `json:"catalogVersion"`
		Workflow string `json:"workflow"`
		Revision uint64 `json:"revision"`
	}) (any, error) {
		a := q.command("setWorkflow")
		a.WorkflowID = q.Workflow
		a.WorkflowRevision = q.Revision
		a.CatalogVersion = q.Catalog
		return t.submit(ctx, a)
	})
	tool(t, "stop_job", "Request cancellation of the active job on the specified project.", false, func(ctx context.Context, q changeInput) (any, error) {
		return t.submit(ctx, q.command("stopProjectJob"))
	})
	tool(t, "next_model", "Switch the current attempt to the next configured model. Use the attempt ID from cude_machines.", false, func(ctx context.Context, q struct {
		changeInput
		Attempt string `json:"attempt"`
	}) (any, error) {
		a := q.command("next")
		a.Choice = q.Attempt
		return t.submit(ctx, a)
	})
	tool(t, "refresh_auth", "Check CLI subscription status on one Runner. Optionally select claude, codex, gemini or opencode.", false, func(ctx context.Context, q struct {
		machineInput
		Version uint64 `json:"version"`
		CLI     string `json:"cli,omitempty"`
	}) (any, error) {
		a := Action{Machine: q.Machine, Version: q.Version, Op: "refresh"}
		if q.CLI != "" {
			if !knownTool(q.CLI) {
				return nil, errToolFields
			}
			a.Op = "verify"
			a.Choice = q.CLI
		}
		return t.submit(ctx, a)
	})
}

func (t mcpTools) addManagement() {
	tool(t, "save_verification_profile", "Admin only. Replace the owner policy of an existing profile. Use all-pass or no-new-regressions, integer coverage 0 to 100 and the full ordered list of steps. Never include secrets.", false, func(ctx context.Context, q struct {
		changeInput
		Repository string      `json:"repository"`
		Branch     string      `json:"branch"`
		Revision   uint64      `json:"revision"`
		Policy     CheckPolicy `json:"policy"`
	}) (any, error) {
		a := q.command("saveProfile")
		a.Profile = &ProfileRequest{Repository: q.Repository, Branch: q.Branch, Revision: q.Revision, Policy: &q.Policy}
		return t.submit(ctx, a)
	})
	tool(t, "git_status", "Inspect a sandbox task branch and its pull or merge request against a current plan and the expectedHead commit from a Runner bundle receipt. Admin only. Never retries, authorizes writes or proves completion.", true, func(ctx context.Context, q gitStatusInput) (any, error) {
		principal, ok := ctx.Value(mcpIdentityKey{}).(mcpPrincipal)
		if !ok || principal.scope != "manage" || principal.actor.Role != adminRole {
			return nil, errToolFields
		}
		return t.h.gitStatus(ctx, q, principal.actor, principal.id)
	})
	tool(t, "git_preflight", "Check the operator-provisioned sandbox bot, protected destination and review rules against a fresh cude_git_plan fingerprint. Admin only. Does not authorize or perform Git writes.", true, func(ctx context.Context, q gitPreflightInput) (any, error) {
		principal, ok := ctx.Value(mcpIdentityKey{}).(mcpPrincipal)
		if !ok || principal.scope != "manage" || principal.actor.Role != adminRole {
			return nil, errToolFields
		}
		return t.h.gitPreflight(ctx, q, principal.actor, principal.id)
	})
	tool(t, "plan_project", "Use new to leave the current board. Then use ready (template api or worker), connected (shared resource keys) or explore. Use back to discard a proposal or recommend with a model ID to request advice.", false, func(ctx context.Context, q struct {
		machineInput
		Version   uint64   `json:"version"`
		Project   string   `json:"project,omitempty"`
		Operation string   `json:"operation"`
		Template  string   `json:"template,omitempty"`
		Resources []string `json:"resources,omitempty"`
		Model     string   `json:"model,omitempty"`
	}) (any, error) {
		if !slices.Contains([]string{"new", "ready", "connected", "explore", "back", "recommend"}, q.Operation) {
			return nil, errToolFields
		}
		return t.submit(ctx, Action{Machine: q.Machine, Version: q.Version, PlanID: q.Project, Op: q.Operation, Choice: q.Template, ResourceKeys: q.Resources, ModelID: q.Model})
	})
	tool(t, "install_project", "Install the selected plan on this Runner after the owner has approved the proposal. Use its plan ID as project.", false, func(ctx context.Context, q struct {
		changeInput
		Name     string `json:"name"`
		Catalog  uint64 `json:"catalogVersion"`
		Workflow string `json:"workflow"`
		Revision uint64 `json:"revision"`
	}) (any, error) {
		a := q.command("install")
		a.Text = q.Name
		a.WorkflowID = q.Workflow
		a.WorkflowRevision = q.Revision
		a.CatalogVersion = q.Catalog
		return t.submit(ctx, a)
	})
	tool(t, "project_status", "Change project lifecycle. Choose cancel, reopen, archive or restore. Archive requires completed features.", false, func(ctx context.Context, q struct {
		changeInput
		Status string `json:"status"`
	}) (any, error) {
		op := map[string]string{"cancel": "cancelProject", "reopen": "reopenProject", "archive": "archiveProject", "restore": "restoreProject"}[q.Status]
		return t.submit(ctx, q.command(op))
	})
	tool(t, "save_reference", "Add or revise a project reference. Supply previous revision and ID or zero and empty ID for creation. Reopens affected work and dependents.", false, func(ctx context.Context, q struct {
		changeInput
		Note Note `json:"note"`
	}) (any, error) {
		a := q.command("knowledge")
		a.Note = &q.Note
		return t.submit(ctx, a)
	})
	tool(t, "project_policy", "Set acceptance to combined or separate, or verification to strict, hybrid or autonomous. Existing scopes retain their policy. For Git planning choose branching (hybrid, task or feature) or mergeAuthority (manual or authorized-bot). Provider writes stay disabled.", false, func(ctx context.Context, q struct {
		changeInput
		Policy string `json:"policy"`
		Value  string `json:"value"`
	}) (any, error) {
		if q.Policy != "acceptance" && q.Policy != "verification" && !validGitSetting(q.Policy, q.Value) {
			return nil, errToolFields
		}
		a := q.command(q.Policy)
		a.Choice = q.Value
		return t.submit(ctx, a)
	})
	tool(t, "manage_cli", "Install or update a supported CLI on a Runner. Interactive subscription login remains on that machine.", false, func(ctx context.Context, q struct {
		machineInput
		Version uint64 `json:"version"`
		CLI     string `json:"cli"`
		Update  bool   `json:"update"`
	}) (any, error) {
		op := "installCLI"
		if q.Update {
			op = "updateCLI"
		}
		return t.submit(ctx, Action{Machine: q.Machine, Version: q.Version, Op: op, Choice: q.CLI})
	})
	tool(t, "save_agent", "Create or update a global agent spec. Use the current catalogVersion and the existing agent ID for updates.", false, func(ctx context.Context, q struct {
		Version uint64    `json:"catalogVersion"`
		Agent   string    `json:"agent,omitempty"`
		Spec    AgentSpec `json:"spec"`
	}) (any, error) {
		op := "create"
		if q.Agent != "" {
			op = "update"
		}
		return t.catalog(ctx, AgentChange{Version: q.Version, Op: op, AgentID: q.Agent, Spec: q.Spec})
	})
	tool(t, "assign_agent", "Assign, configure or unassign a global agent on a machine. Use complete model profiles from cude_models when configuring.", false, func(ctx context.Context, q struct {
		machineInput
		Version   uint64  `json:"catalogVersion"`
		Agent     string  `json:"agent"`
		Operation string  `json:"operation"`
		Profiles  []Model `json:"profiles,omitempty"`
	}) (any, error) {
		if !slices.Contains([]string{"assign", "configure", "unassign"}, q.Operation) {
			return nil, errToolFields
		}
		return t.catalog(ctx, AgentChange{Op: q.Operation, Version: q.Version, Machine: q.Machine, AgentID: q.Agent, Profiles: q.Profiles})
	})
	tool(t, "save_workflow", "Save an ordered workflow. For creation use an empty ID and revision zero.", false, func(ctx context.Context, q struct {
		Version  uint64   `json:"catalogVersion"`
		Workflow Workflow `json:"workflow"`
	}) (any, error) {
		return t.catalog(ctx, AgentChange{Version: q.Version, Op: "workflow", Workflow: q.Workflow})
	})
	tool(t, "set_team", "Replace project team mappings from workflow step keys to agent IDs.", false, func(ctx context.Context, q struct {
		boardInput
		Version uint64            `json:"catalogVersion"`
		Members map[string]string `json:"members"`
	}) (any, error) {
		return t.catalog(ctx, AgentChange{Version: q.Version, Op: "team", Project: q.Project, Machine: q.Machine, Members: q.Members})
	})
}
func (t mcpTools) catalog(ctx context.Context, change AgentChange) (any, error) {
	r, e := t.dispatch(ctx, "agents", change)
	if e != nil {
		return nil, e
	}
	var c AgentCatalog
	if json.Unmarshal(r.Bytes(), &c) != nil {
		return nil, errToolFields
	}
	return fields{"catalogVersion": c.Version, "saved": true}, nil
}
