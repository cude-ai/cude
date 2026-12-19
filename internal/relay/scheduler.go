package relay

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"
)

type reservations struct {
	used, agents, groups map[string]int
	cooled               map[string]time.Time
	last                 map[string]time.Time
	running              []dispatchJob
	logins               map[string]bool
}

func (q *scheduler) reservations() reservations {
	r := reservations{map[string]int{}, map[string]int{}, map[string]int{}, map[string]time.Time{}, map[string]time.Time{}, nil, map[string]bool{}}
	for _, j := range q.jobs {
		for key, at := range j.LoginBlocks {
			r.logins[key+"/"+at] = true
		}
		for key, until := range j.Cooldown {
			if until.After(r.cooled[key]) {
				r.cooled[key] = until
			}
		}
		if len(j.Attempts) == 0 {
			continue
		}
		a := j.Attempts[len(j.Attempts)-1]
		if a.Start.After(r.last[j.Project]) {
			r.last[j.Project] = a.Start
		}
		if !j.active() {
			continue
		}
		r.running = append(r.running, j)
		r.used[j.Runner]++
		for _, id := range a.Agents {
			r.agents[id]++
		}
		for _, id := range a.Groups {
			r.groups[id]++
		}
	}
	return r
}
func (p schedulingPolicy) group(machine, provider string) (string, int) {
	if name, c := p.connection(machine, provider); name != "" {
		if c.SharedWith != "" {
			return c.SharedWith, p.Connections[c.SharedWith].Limit
		}
		return name, c.Limit
	}
	return machine + "/" + provider, 0
}
func intersects(a, b []string) bool {
	for _, v := range a {
		if slices.Contains(b, v) {
			return true
		}
	}
	return false
}
func enough(all, needed []string) bool {
	for _, v := range needed {
		if !slices.Contains(all, v) {
			return false
		}
	}
	return true
}
func runnerMatches(id string, rr runnerRule, selection, target string) bool {
	switch selection {
	case "pinned":
		return id == target
	case "group":
		return slices.Contains(rr.Groups, target)
	}
	return true
}
func jobConflict(a, b dispatchJob) bool {
	if a.Kind != "task" || b.Kind != "task" {
		return false
	}
	if a.Project == b.Project && a.Task == b.Task {
		return true
	}
	x, y := a.Action.Checkout, b.Action.Checkout
	if x == nil || y == nil {
		return a.Project == b.Project && x == nil && y == nil && a.Binding == "module" && b.Binding == "module"
	}
	if x.Repository != y.Repository {
		return false
	}
	if slices.ContainsFunc(x.Paths, func(path string) bool {
		return slices.ContainsFunc(y.Paths, func(other string) bool { return strings.EqualFold(path, other) })
	}) {
		return true
	}
	special := func(paths []string) bool {
		for _, p := range paths {
			p = strings.ToLower(p)
			if strings.Contains(p, "migration") || strings.HasSuffix(p, ".lock") || strings.HasSuffix(p, "-lock.json") || strings.HasSuffix(p, "-lock.yaml") || strings.HasSuffix(p, "go.sum") {
				return true
			}
		}
		return false
	}
	return special(x.Paths) && special(y.Paths)
}
func (j dispatchJob) rank(now time.Time) int {
	if j.Kind == "askTask" {
		return -2
	}
	if j.Priority == "P0" {
		return -1
	}
	p := map[string]int{"P1": 0, "P2": 1, "P3": 2}[j.Priority]
	return max(0, p-int(now.Sub(j.Created)/(10*time.Minute)))
}
func orderJobs(rows []dispatchJob, r reservations, now time.Time) {
	slices.SortFunc(rows, func(a, b dispatchJob) int {
		if n := cmp.Compare(a.rank(now), b.rank(now)); n != 0 {
			return n
		}
		if n := r.last[a.Project].Compare(r.last[b.Project]); n != 0 {
			return n
		}
		if n := a.Created.Compare(b.Created); n != 0 {
			return n
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

type placement struct {
	id                     string
	score                  int
	runs                   AgentRuns
	agents, groups, models []string
}

func uniqueAppend(list []string, id string) []string {
	if !slices.Contains(list, id) {
		return append(list, id)
	}
	return list
}
func (h *hub) place(j dispatchJob, s State, r reservations, now time.Time) (placement, string) {
	q := h.schedule
	p := q.policy
	pr := p.Projects[j.Project]
	if j.Actor.Method == "OIDC" && !h.access.current(j.Actor) {
		return placement{}, "The initiating user no longer has organization access"
	}
	_, team := h.catalog.teamFor(j.Action.Machine, j.Project)
	best := placement{}
	reason := "No eligible Runner"
	roles := requiredRoles(s, j.Action)
	if j.Planning.complete() {
		roles = []string{designRole}
	}
	for id, m := range h.machines {
		rr := p.Runners[id]
		w := m.State
		if !w.SupportsWorkItems && s.Plan != nil && slices.ContainsFunc(s.Plan.Features, func(f Feature) bool { return f.Work != nil }) {
			reason = "Waiting for a 0.28 Runner"
			continue
		}
		if (j.Kind == "planTasks" && j.Feature != "" || j.Kind == "task" && jobTask(s.Tasks, j.Task) != nil && jobTask(s.Tasks, j.Task).Brief != nil) && !w.SupportsPlanning {
			reason = "Waiting for a 0.23 Runner"
			continue
		}
		if j.Avoid[id].After(now) || rr.Drain || w.Slots < 1 || w.Slots > 64 || now.Sub(m.seen) > 12*time.Second || m.RecordProblem != "" || m.fetch != "" || len(rr.Projects) > 0 && !slices.Contains(rr.Projects, j.Project) || !runnerMatches(id, rr, pr.Selection, pr.Target) || !enough(w.Capabilities, pr.Requires) {
			continue
		}
		if w.Busy != "" || m.next != nil || r.used[id] >= w.Slots {
			if reason == "No eligible Runner" {
				reason = "Waiting for capacity"
			}
			continue
		}
		if j.Kind == "runChecks" || j.Kind == "scanProfile" || j.Action.Checkout != nil {
			if !slices.Contains(w.Capabilities, "auto-clone") && slices.ContainsFunc(j.Action.Sources, func(src Source) bool { return !slices.Contains(w.Capabilities, src.Key) }) {
				continue
			}
		}
		candidate := placement{id: id, runs: AgentRuns{}, score: 100 * r.used[id] / w.Slots}
		if j.Action.Checkout != nil && slices.Contains(w.Capabilities, j.Action.Checkout.Repository) {
			candidate.score -= 20
		}
		if id == j.Action.Machine {
			candidate.score -= 3
		}
		if pr.Selection == "preferred" && id == pr.Target {
			candidate.score -= 200
		}
		good := true
		for _, role := range roles {
			agent := team.Members[role]
			if role == outcomeRole {
				agent = team.Members["Product Owner"]
			}
			if role == technicalRole {
				agent = team.Members[reviewRole]
			}
			if agent == "" {
				switch role {
				case designRole:
					agent = "architect"
				case outcomeRole:
					agent = "product-owner"
				case technicalRole:
					agent = "reviewer"
				case qaRole:
					agent = "qa-agent"
				case reviewRole:
					agent = "reviewer"
				case "Product Owner":
					agent = "product-owner"
				default:
					agent = s.Plan.step(role).AgentID
				}
			}
			n, spec := h.catalog.find(agent)
			ar := p.Agents[agent]
			if n < 0 || !runnerMatches(id, rr, ar.Selection, ar.Target) || !enough(w.Capabilities, ar.Requires) {
				good = false
				break
			}
			if ar.Limit > 0 && r.agents[agent] >= ar.Limit {
				good = false
				reason = "Agent session limit"
				break
			}
			if ar.Selection == "preferred" && ar.Target == id {
				candidate.score -= 150
			}
			_, assignment := h.catalog.assignment(id, agent)
			profiles := assignment.Profiles
			if len(ar.Models) > 0 {
				profiles = nil
				for _, mid := range ar.Models {
					model, ok := w.model(mid)
					if !ok {
						model = Model{ID: mid}
					}
					profiles = append(profiles, model)
				}
			} else if len(profiles) == 0 {
				// A configured project team may use the same exact profiles on another eligible host.
				_, assigned := h.catalog.assignment(j.Action.Machine, agent)
				profiles = assigned.Profiles
			}
			var chosen Model
			group := ""
			cost := int(^uint(0) >> 1)
			for index, model := range profiles {
				if index > 0 && ar.Strategy == "fixed" {
					break
				}
				if w.recentRejection(model.ID, now) || r.logins[id+"/"+model.Engine+"/"+w.Auth[model.Engine].At] || checkProfiles(w, []Model{model}) != nil {
					continue
				}
				required := ""
				if index < len(ar.Subscriptions) {
					required = ar.Subscriptions[index]
				}
				if !p.permitsSession(j.Actor.ID, id, model.Engine, required) {
					continue
				}
				g, limit := p.group(id, model.Engine)
				if limit > 0 && r.groups[g] >= limit || r.cooled[g].After(now) || r.cooled[modelCooldown(g, model.ID)].After(now) || r.cooled[cliCooldown(id, model.Engine)].After(now) {
					continue
				}
				v := index * 1000
				if ar.Strategy == "balanced" {
					v = r.groups[g]*100 + index
				}
				if v < cost {
					chosen = model
					cost = v
					group = g
				}
			}
			if group == "" {
				good = false
				reason = "Waiting for a configured model or subscription"
				break
			}
			candidate.score += cost
			candidate.runs[role] = AgentRun{spec, []Model{chosen}}
			candidate.agents = uniqueAppend(candidate.agents, agent)
			candidate.groups = uniqueAppend(candidate.groups, group)
			candidate.models = uniqueAppend(candidate.models, chosen.ID)
		}
		if !good {
			continue
		}
		if j.Kind == "planTasks" && j.Feature != "" && (j.Planning.complete() && candidate.runs[designRole].Spec.ID == j.Planning.Owner || !j.Planning.complete() && len(candidate.agents) != 2) {
			reason = "Choose distinct Product Owner and Architect agents"
			continue
		}
		if j.Kind == "task" {
			if t := jobTask(s.Tasks, j.Task); t != nil && t.Brief != nil && !reviewersSeparate(s.Plan, *t, candidate.runs) {
				reason = "Choose separate authors, reviewers and Product Owner in Team"
				continue
			}
		}
		if j.Kind == "runChecks" {
			a := j.Action
			a.Runs = candidate.runs
			if !s.independent(a) {
				reason = "Independent reviewer required"
				continue
			}
		}
		if best.id == "" || candidate.score < best.score || candidate.score == best.score && candidate.id < best.id {
			best = candidate
		}
	}
	return best, reason
}

func (h *hub) ready(ctx context.Context, j dispatchJob, sources []Source) (State, string, error) {
	if j.active() && j.Actor.Method == "OIDC" && !h.access.current(j.Actor) {
		return State{}, "Initiating access was revoked during execution", nil
	}
	m := h.machines[j.Action.Machine]
	q := h.schedule
	if rule := q.policy.Projects[j.Project]; !j.active() && j.Reworks > 0 && (rule.Mode != "autonomous" || rule.ReworkLimit < j.Reworks) {
		return State{}, "Automatic rework is no longer authorized by project settings", nil
	}
	if m == nil {
		return State{}, "Project registration revoked", nil
	}
	b, err := q.latest(ctx, m, j.Project)
	if err != nil {
		return State{}, "", err
	}
	if b.Project.Archived || b.Project.Canceled || j.Scope != jobScope(b, j.Action) {
		return State{}, "Project or task inputs changed", nil
	}
	for _, src := range j.Action.Sources {
		if !slices.Contains(sources, src) {
			return State{}, "Repository access changed", nil
		}
	}
	s := j.snapshot(b, m)
	if f := s.Plan.taskOwner(j.Task); j.Kind == "task" && f != nil {
		if reason := s.Plan.workWait(*f, false); reason != "" {
			return s, reason, nil
		}
	}
	if j.Kind == "task" && (s.validateDependencies(j.Action) != nil || len(j.Dependencies) > 0 && q.gatePending(j.Action, s)) {
		return s, "Waiting for approved prerequisites", nil
	}
	return s, "", nil
}
func (h *hub) claim(ctx context.Context, id string, sources []Source, now time.Time) (*jobOffer, error) {
	q := h.schedule
	if q.policy.Paused {
		return nil, nil
	}
	r := q.reservations()
	if r.used[id] >= h.machines[id].State.Slots || q.policy.Runners[id].Drain {
		return nil, nil
	}
	var rows []dispatchJob
	for _, j := range q.jobs {
		if !j.active() && !j.terminal() && j.Status != "held" && !j.RetryAt.After(now) {
			rows = append(rows, j)
		}
	}
	orderJobs(rows, r, now)
	for _, j := range rows {
		if !h.access.workGrant(j.Actor, j.ClientID) {
			j.finish("failed", "MCP token expired or revoked before assignment. Review and retry.")
			if err := q.save(ctx, j); err != nil {
				return nil, err
			}
			continue
		}
		s, reason, e := h.ready(ctx, j, sources)
		if e != nil {
			return nil, e
		}
		status := "waiting"
		if s.Plan == nil {
			status = "stale"
		}
		if reason == "" && slices.ContainsFunc(r.running, func(other dispatchJob) bool { return jobConflict(j, other) }) {
			reason = "Overlapping files or ordered migration"
		}
		if reason == "" {
			target, why := h.place(j, s, r, now)
			if target.id == "" {
				reason = why
			} else if target.id != id {
				continue
			} else {
				worker := h.machines[id].State
				a := j.Action
				a.Machine = id
				a.Version = worker.Version
				a.Runs = target.runs
				j.Roles = make(map[string]string, len(target.runs))
				if j.Planning.complete() {
					j.Roles["Product Owner"] = j.Planning.Owner
				}
				j.Assigned = map[string]Model{}
				j.AuthAt = map[string]string{}
				for key, run := range target.runs {
					j.Roles[key] = run.Spec.ID
					profile := run.Profiles[0]
					j.Assigned[profile.ID] = profile
					j.AuthAt[profile.Engine] = worker.Auth[profile.Engine].At
				}
				env := q.policy.Projects[j.Project]
				j.Hooks = j.Kind == "task" && (j.Action.Checkout != nil || env.Setup != "" || env.Cleanup != "")
				// The first lease transfers responsibility to the accepted Hub job.
				j.ClientID = ""
				j.Runner = id
				j.Lease = token(24)
				j.Until = now.Add(90 * time.Second)
				j.Progress = now
				j.Attempts = append(slices.Clone(j.Attempts), dispatchAttempt{Runner: id, Name: worker.Name, Start: now, Agents: target.agents, Models: target.models, Groups: target.groups, Result: "running"})
				j.set("running", "Assigned to "+worker.Name)
				if e := q.save(ctx, j); e != nil {
					return nil, e
				}
				// Never ship another machine's events, directory, credentials or control grants.
				worker.Projects = []Project{s.Current}
				worker.Current = s.Current
				worker.Plan = s.Plan
				worker.Tasks = s.Tasks
				worker.Phase = "active"
				worker.Ideas = s.Ideas
				worker.Events = nil
				worker.Path = ""
				worker.RecordPermit = ""
				return &jobOffer{Planning: j.Planning, RevisionInput: j.RevisionInput, ID: j.ID, Lease: j.Lease, State: worker, Action: a, Minutes: q.policy.Minutes[j.Kind], Environment: q.policy.Projects[j.Project], Days: q.policy.Days}, nil
			}
		}
		if j.Status != status || j.Reason != reason {
			j.set(status, reason)
			if e := q.save(ctx, j); e != nil {
				return nil, e
			}
		}
	}
	return nil, nil
}
