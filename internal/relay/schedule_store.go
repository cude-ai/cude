package relay

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// All scheduler mutations are serialized by the single Hub's mutex. PostgreSQL
// compare-and-swap is the final fence. Nothing is published before commit.
type scheduler struct {
	store     *recordStore
	jobs      map[string]dispatchJob
	policy    schedulingPolicy
	inbox     map[string]inboxState
	cache     map[string]cachedBoard
	lastSweep time.Time
}
type cachedBoard struct {
	revision int64
	value    board
}
type runnerRule struct {
	Groups, Projects []string
	Drain            bool
}
type projectRule struct {
	ReworkLimit             int `json:",omitempty"`
	Mode, Selection, Target string
	Requires                []string
	Setup, Cleanup          string
}
type agentRule struct {
	Subscriptions     []string `json:",omitempty"`
	Strategy          string
	Limit             int
	Models            []string
	Selection, Target string
	Requires          []string
}
type connectionRule struct {
	Owner, SharedWith string `json:",omitempty"`
	Disabled          bool   `json:",omitempty"`
	Provider          string
	Runners           []string
	Limit             int
}
type schedulingPolicy struct {
	Unlinked    map[string]bool `json:",omitempty"`
	Version     int64
	Paused      bool
	Runners     map[string]runnerRule
	Projects    map[string]projectRule
	Agents      map[string]agentRule
	Connections map[string]connectionRule
	Minutes     map[string]int
	Days        map[string]int
}

func defaultScheduling() schedulingPolicy {
	return schedulingPolicy{Runners: map[string]runnerRule{}, Projects: map[string]projectRule{}, Agents: map[string]agentRule{}, Connections: map[string]connectionRule{},
		Minutes: map[string]int{"task": 60, "askTask": 10, "planTasks": 30, "runChecks": 60, "scanProfile": 15},
		Days:    map[string]int{"jobs": 180, "attempts": 90, "logs": 14, "failed": 7, "cache": 30}}
}

type inboxState struct {
	Version int64
	Read    map[string]string
	Muted   []string
}
type dispatchAttempt struct {
	Events                          []modelEvent `json:",omitempty"`
	ReportedDelay                   bool         `json:",omitempty"`
	Provider, Fault, Profile        string       `json:",omitempty"`
	RetryUntil                      *time.Time   `json:",omitempty"`
	Runner, Name, Result, Execution string
	Models, Agents, Groups          []string
	Start, End                      time.Time
}
type jobSummary struct {
	ProviderRecoveries                                                                     int `json:",omitempty"`
	Reworks, ReworkLimit                                                                   int `json:",omitempty"`
	ID, Project, ProjectName, Feature, Title, Task, Kind, Priority, Status, Reason, Runner string
	Version                                                                                int64
	PlanVersion                                                                            uint64
	Dependencies                                                                           []string
	Attempts                                                                               []dispatchAttempt
	Created, Updated, Progress                                                             time.Time
}
type dispatchJob struct {
	ClientID      string              `json:",omitempty"`
	Planning      *planningCheckpoint `json:",omitempty"`
	RevisionInput *Task               `json:",omitempty"`
	jobSummary
	LoginBlocks                  map[string]string `json:",omitempty"`
	Assigned                     map[string]Model  `json:",omitempty"`
	AuthAt                       map[string]string `json:",omitempty"`
	Roles                        map[string]string `json:",omitempty"`
	Action                       Action
	Actor                        Actor
	Scope, Binding, Lease, Stage string
	Avoid                        map[string]time.Time
	Until, RetryAt               time.Time
	Checkpoint                   *Task
	Cooldown                     map[string]time.Time
	Failures                     int
	Hooks                        bool
}

func (j dispatchJob) terminal() bool {
	return slices.Contains([]string{"completed", "failed", "canceled", "stale"}, j.Status)
}
func (j dispatchJob) active() bool { return j.Status == "running" || j.Status == "stopping" }
func (j *dispatchJob) set(status, reason string) {
	j.Status = status
	j.Reason = reason
	j.Updated = time.Now().UTC()
}
func (j *dispatchJob) finish(status, reason string) {
	if j.active() {
		j.Attempts = slices.Clone(j.Attempts)
		a := &j.Attempts[len(j.Attempts)-1]
		a.End = time.Now().UTC()
		a.Result = status
	}
	j.Lease = ""
	j.Until = time.Time{}
	j.set(status, reason)
}
func copyJSON[T any](v T) T {
	var out T
	if err := json.Unmarshal([]byte(encoded(v)), &out); err != nil {
		panic(err)
	}
	return out
}
func (h *hub) loadSchedule(ctx context.Context, s *recordStore) error {
	q := &scheduler{store: s, jobs: map[string]dispatchJob{}, policy: defaultScheduling(), inbox: map[string]inboxState{}, cache: map[string]cachedBoard{}}
	rows, err := s.db.QueryContext(ctx, "SELECT id,version,payload FROM cude_dispatch WHERE organization=$1", s.org)
	if err != nil {
		return recordUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var v int64
		var raw []byte
		if rows.Scan(&id, &v, &raw) != nil {
			return recordUnavailable
		}
		head := recordHead{ID: id, Revision: v}
		switch {
		case id == "policy":
			if s.read(head, "dispatch", raw, &q.policy) != nil || q.policy.Version != v {
				return recordUnavailable
			}
		case strings.HasPrefix(id, "user/"):
			var prefs inboxState
			if s.read(head, "dispatch", raw, &prefs) != nil || prefs.Version != v {
				return recordUnavailable
			}
			q.inbox[id] = prefs
		default:
			var j dispatchJob
			if s.read(head, "dispatch", raw, &j) != nil || j.Version != v || j.ID != id {
				return recordUnavailable
			}
			q.jobs[id] = j
		}
	}
	if rows.Err() != nil {
		return recordUnavailable
	}
	h.schedule = q
	return nil
}

type dispatchSQL interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (q *scheduler) put(ctx context.Context, tx dispatchSQL, id string, version int64, value any) error {
	s := q.store
	raw := s.seal(recordHead{ID: id, Revision: version}, "dispatch", value)
	var res sql.Result
	var err error
	if version == 1 {
		res, err = tx.ExecContext(ctx, "INSERT INTO cude_dispatch(organization,id,version,payload) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", s.org, id, version, raw)
	} else {
		res, err = tx.ExecContext(ctx, "UPDATE cude_dispatch SET version=$3,payload=$4 WHERE organization=$1 AND id=$2 AND version=$3::bigint-1", s.org, id, version, raw)
	}
	if err != nil {
		return recordUnavailable
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return versionConflict
	}
	return nil
}
func (q *scheduler) save(ctx context.Context, jobs ...dispatchJob) error {
	if len(jobs) == 0 {
		return nil
	}
	tx, err := q.store.db.BeginTx(ctx, nil)
	if err != nil {
		return recordUnavailable
	}
	defer tx.Rollback()
	for i := range jobs {
		j := &jobs[i]
		j.Version++
		if err = q.put(ctx, tx, j.ID, j.Version, *j); err != nil {
			return err
		}
	}
	if tx.Commit() != nil {
		return recordUnavailable
	}
	for _, j := range jobs {
		q.jobs[j.ID] = j
	}
	return nil
}
func (q *scheduler) latest(ctx context.Context, m *machine, id string) (board, error) {
	if m == nil {
		return board{}, recordInvalid
	}
	head := m.heads[id]
	if head.Revision == 0 {
		return board{}, recordInvalid
	}
	if c := q.cache[id]; c.revision == head.Revision {
		return c.value, nil
	}
	rec, e := q.store.snapshotFrom(ctx, q.store.db, head)
	if e != nil {
		return board{}, e
	}
	q.cache[id] = cachedBoard{head.Revision, rec.Board}
	return rec.Board, nil
}

// Only advance a byte-for-byte known predecessor through job-only revisions.
// Unknown local edits and unrelated control actions still raise conflicts.
func (s *recordStore) catchUp(ctx context.Context, m *machine, st State) (*board, error) {
	if st.Slots < 1 || st.Busy != "" || st.Phase != "active" || st.Plan == nil {
		return nil, nil
	}
	head := m.heads[st.Current.ID]
	if head.Revision < 2 {
		return nil, nil
	}
	p := st.registeredProject(st.Current.ID)
	if p == nil {
		return nil, nil
	}
	sum := digest(encoded(canonicalBoard(board{st.LegacyRoutes, st.Ideas, st.Plan, st.Tasks, st.Current}, *p)))
	if sum == head.Checksum {
		return nil, nil
	}
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cude_revisions r WHERE organization=$1 AND project=$2 AND checksum=$3 AND revision<$4 AND NOT EXISTS
 (SELECT 1 FROM cude_revisions n WHERE n.organization=r.organization AND n.project=r.project AND n.revision>r.revision AND NOT n.scheduled))`, s.org, head.ID, sum, head.Revision).Scan(&ok)
	if err != nil {
		return nil, recordUnavailable
	}
	if !ok {
		return nil, nil
	}
	rec, e := s.snapshotFrom(ctx, s.db, head)
	return &rec.Board, e
}
func jobTask(tasks []Task, id string) *Task {
	for i := range tasks {
		if tasks[i].ID == id {
			return &tasks[i]
		}
	}
	return nil
}
func queueOperation(op string) bool {
	return slices.Contains([]string{"task", "planTasks", "askTask", "runChecks", "scanProfile", "approvePlan"}, op)
}
func (j dispatchJob) snapshot(b board, m *machine) State {
	s := m.State
	s.Current = b.Project
	s.Plan = b.Plan
	s.Tasks = b.Tasks
	s.Ideas = b.Ideas
	s.Phase = "active"
	s.Projects = []Project{b.Project}
	if j.Checkpoint != nil {
		s.Tasks = slices.Clone(b.Tasks)
		if t := jobTask(s.Tasks, j.Task); t != nil {
			*t = *j.Checkpoint
		}
	}
	return s
}

// Hash only effective task inputs. Independent sibling completions, messages
// and additions to other feature scopes must not invalidate live work.
func jobScope(b board, a Action) string {
	p := b.Plan
	parts := []any{b.Project, p.Kind, p.ResourceKeys, p.Workflow}
	switch a.Op {
	case "scanProfile":
		parts = append(parts, p.Profiles[a.Profile.Repository])
	case "runChecks":
		q, err := (State{ID: a.Machine, Plan: p, Tasks: b.Tasks}).checkScope(a.TaskID, a.FeatureID)
		if err != nil {
			return ""
		}
		parts = append(parts, q.key)
	case "planTasks":
		if a.FeatureID != "" {
			f := p.feature(a.FeatureID)
			if f == nil || f.Confirmed || f.Review != nil || f.Decision != nil {
				return ""
			}
			parts = append(parts, planBasis(p, b.Tasks, f), f.Proposal, a.Text)
			break
		}
		parts = append(parts, b.Ideas)
		for _, t := range b.Tasks {
			parts = append(parts, t.Title)
		}
	default:
		t := jobTask(b.Tasks, a.TaskID)
		if t == nil {
			return ""
		}
		if a.Op == "askTask" {
			parts = append(parts, t)
			break
		}
		if t.Brief != nil {
			parts = append(parts, t.Brief, t.Priority, t.Escalated)
		}
		_, refs := p.contextFor(t.ID)
		parts = append(parts, t.ID, t.Title, t.Criteria, t.Output, t.Status, t.Decision, t.DependsOn, t.Code, refs)
		for _, f := range p.Features {
			if slices.Contains(f.TaskIDs, t.ID) {
				parts = append(parts, f.ID, f.Title, f.Criteria, f.Confirmed)
				if f.Work != nil {
					parts = append(parts, f.Work, f.Priority, f.Revision)
				}
			}
		}
		seen := map[string]bool{}
		var walk func([]string)
		walk = func(ids []string) {
			for _, id := range ids {
				if seen[id] {
					continue
				}
				seen[id] = true
				if parent := jobTask(b.Tasks, id); parent != nil {
					_, pins := p.contextFor(id)
					parts = append(parts, id, parent.Title, parent.Criteria, parent.Output, parent.DependsOn, pins)
					walk(parent.DependsOn)
				}
			}
		}
		walk(t.DependsOn)
	}
	return digest(encoded(parts))
}
func (h *hub) enqueue(ctx context.Context, m *machine, a Action, actor Actor) error {
	q := h.schedule
	s := m.State
	if a.Runs != nil || a.WorkflowID != "" || a.WorkflowRevision != 0 || a.ModelID != "" || a.CatalogVersion != h.catalog.Version || s.Current.ID != a.PlanID || s.Phase != "active" || s.Plan == nil || s.readOnlyProject() {
		return versionConflict
	}
	b, e := q.latest(ctx, m, a.PlanID)
	if e != nil {
		return e
	}
	if digest(encoded(canonicalBoard(board{s.LegacyRoutes, s.Ideas, s.Plan, s.Tasks, s.Current}, s.Current))) != m.heads[a.PlanID].Checksum {
		return versionConflict
	}
	if a.Op == "askTask" {
		if _, e := conversationTask(&s, a); e != nil {
			return e
		}
	}
	if a.Op == "planTasks" && a.FeatureID != "" {
		f := b.Plan.feature(a.FeatureID)
		if f == nil || f.Proposal != nil && (actor.Role != adminRole || !planText(a.Text, 1200)) || f.Confirmed || f.Review != nil || f.Decision != nil || len(b.Tasks) >= 30 || a.TaskID != "" || len(a.Text) > 1200 || !s.SupportsPlanning {
			return invalidProposal
		}
		a.Sources = slices.DeleteFunc(slices.Clone(a.Sources), func(src Source) bool {
			return !repositoryID.MatchString(src.Key) || !slices.Contains(b.Plan.ResourceKeys, src.Key)
		})
	} else if a.Op == "planTasks" && (len(s.Ideas) > 0 || len(strings.TrimSpace(a.Text)) < 3 || len(a.Text) > 1500) {
		return versionConflict
	}
	if a.Op != "approvePlan" {
		if e := s.validateProjectAction(a); e != nil {
			return e
		}
	}
	actions := []Action{a}
	if a.Op == "approvePlan" {
		f := s.Plan.feature(a.FeatureID)
		if f == nil || f.Confirmed || f.Revision != a.PlanRevision || f.Proposal != nil || actor.Role != adminRole || len(f.TaskIDs) == 0 {
			return versionConflict
		}
		if gap := f.triageGap(); gap != "" {
			return errors.New(gap)
		}
		actions = nil
		for _, id := range f.TaskIDs {
			t := jobTask(b.Tasks, id)
			if t == nil || t.Status != "backlog" {
				continue
			}
			act := Action{Op: "task", Machine: s.ID, PlanID: a.PlanID, TaskID: id, FeatureID: f.ID, Sources: a.Sources, CatalogVersion: a.CatalogVersion}
			if prepared, ok := a.prepared[id]; ok {
				if prepared.grantGeneration != h.integrations.generation.Load() || !h.grantCurrent(s, &prepared) {
					return versionConflict
				}
				act = prepared
			}
			actions = append(actions, act)
		}
	}
	var jobs []dispatchJob
	for _, act := range actions {
		now := time.Now().UTC()
		j := dispatchJob{ClientID: requestClient(ctx), jobSummary: jobSummary{ID: token(12), Project: a.PlanID, ProjectName: b.Project.Name, Title: b.Project.Name, Task: act.TaskID, Feature: act.FeatureID, Kind: act.Op, Priority: "P2", Created: now}, Action: act, Actor: actor}

		j.Scope = jobScope(b, act)
		if j.Scope == "" {
			return versionConflict
		}
		j.set("queued", "Ready for assignment")
		if act.Op == "planTasks" && act.FeatureID != "" {
			f := b.Plan.feature(act.FeatureID)
			j.Title = "Plan · " + f.Title
			j.PlanVersion = f.Revision
			if f.Work != nil {
				j.Priority = f.Priority
			}
			j.Priority = f.Priority
		}
		if t := jobTask(b.Tasks, j.Task); t != nil {
			j.Title = t.Title
			j.Priority = t.Priority
			j.Dependencies = t.DependsOn
			if j.Kind == "task" {
				if t.Brief != nil {
					if t.Escalated {
						return needsAnswer
					}
					rule := q.policy.Projects[a.PlanID]
					if rule.Mode == "autonomous" {
						j.ReworkLimit = rule.ReworkLimit
					}
					if act.Checkout != nil && t.Brief.Repository != "" && act.Checkout.Repository != t.Brief.Repository {
						return invalidCheckout
					}
				}
				if t.Output == "" && act.Checkout == nil {
					j.Binding = "module"
				}
				if t.Status == "accepted" || t.Status == "review" || t.Status == "running" {
					return versionConflict
				}
				for _, f := range s.Plan.Features {
					if slices.Contains(f.TaskIDs, t.ID) {
						j.Feature = f.ID
						j.PlanVersion = f.Revision
					}
				}
				if a.Op == "approvePlan" && q.policy.Projects[a.PlanID].Mode == "manual" {
					j.set("held", "Manual start")
				}
				if j.Status != "held" && s.validateDependencies(act) != nil {
					j.set("waiting", "Waiting for approved prerequisites")
				}
				if b.Plan.Kind == "connected" && act.Checkout == nil && t.Output == "" {
					j.set("held", "Select repository files on the task")
				}
			}
		} else if j.Kind == "task" {
			return versionConflict
		}
		if j.Kind == "askTask" {
			j.Priority = "P1"
		}
		duplicate := false
		for _, old := range q.jobs {
			if old.Project != j.Project || old.Kind != j.Kind || old.Task != j.Task || old.terminal() {
				continue
			}
			if (old.Kind == "runChecks" || old.Kind == "planTasks") && old.Feature != j.Feature {
				continue
			}
			if old.Kind == "scanProfile" && old.Action.Profile.Repository != act.Profile.Repository {
				continue
			}
			if !old.active() && old.Scope != j.Scope {
				old.finish("stale", "Project or task inputs changed")
				jobs = append(jobs, old)
				continue
			}
			if old.Status == "held" && act.Checkout != nil && old.Scope == j.Scope {
				old.set("canceled", "Replaced by scoped checkout")
				jobs = append(jobs, old)
				continue
			}
			if a.Op == "approvePlan" {
				duplicate = true
				break
			}
			return errors.New("This work is already in Jobs.")
		}
		if !duplicate {
			jobs = append(jobs, j)
		}
	}
	if len(jobs) == 0 {
		return errors.New("No new tasks to schedule for this revision. Check Jobs.")
	}
	return q.save(ctx, jobs...)
}

// Resolve all sources before accepting a plan. Recheck the board and sharing
// generation under the Hub lock before inserting any job.
func (h *hub) preparePlanFiles(ctx context.Context, a *Action) error {
	h.mu.Lock()
	m := h.machines[a.Machine]
	if m == nil || m.State.Plan == nil || h.schedule == nil || m.State.Slots < 1 || m.State.Version != a.Version || len(a.PlanFiles) > 30 {
		h.mu.Unlock()
		return versionConflict
	}
	f := m.State.Plan.feature(a.FeatureID)
	if f == nil || f.Confirmed || f.Revision != a.PlanRevision {
		h.mu.Unlock()
		return versionConflict
	}
	for id := range a.PlanFiles {
		t := jobTask(m.State.Tasks, id)
		if t == nil || t.Status != "backlog" || t.Output != "" || !slices.Contains(f.TaskIDs, id) {
			h.mu.Unlock()
			return versionConflict
		}
	}
	h.mu.Unlock()
	a.prepared = map[string]Action{}
	for id, c := range a.PlanFiles {
		act := Action{Op: "task", Machine: a.Machine, PlanID: a.PlanID, Version: a.Version, CatalogVersion: a.CatalogVersion, TaskID: id, Checkout: &c}
		if e := h.prepareCheckout(ctx, &act); e != nil {
			return e
		}
		a.prepared[id] = act
	}
	return nil
}

// While verification is outstanding or interrupted, a previous passing run
// cannot authorize an acceptance or release a downstream dependency.
func (q *scheduler) gatePending(a Action, s State) bool {
	var ids []string
	switch a.Op {
	case "accept":
		ids = []string{a.TaskID}
		if t := jobTask(s.Tasks, a.TaskID); t != nil {
			ids = append(ids, t.DependsOn...)
		}
	case "authorizeMerge", "confirmFeature":
		if f := s.Plan.feature(a.FeatureID); f != nil {
			ids = f.TaskIDs
		}
	case "task":
		if t := jobTask(s.Tasks, a.TaskID); t != nil {
			ids = t.DependsOn
		}
	default:
		return false
	}
	last := map[string]dispatchJob{}
	for _, j := range q.jobs {
		if j.Project != a.PlanID || j.Kind != "runChecks" || !(j.Task != "" && slices.Contains(ids, j.Task) || j.Task == "" && j.Feature != "" && j.Feature == a.FeatureID) {
			continue
		}
		k := j.Task + "/" + j.Feature
		if j.Created.After(last[k].Created) {
			last[k] = j
		}
	}
	for _, j := range last {
		if j.Status != "completed" && s.managedCheck(j.Task, j.Feature) {
			return true
		}
	}
	return false
}
