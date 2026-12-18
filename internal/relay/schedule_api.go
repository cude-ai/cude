package relay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

type scheduleRequest struct {
	Op, ID, Priority string
	Version          int64
	Policy           *schedulingPolicy
	Muted            []string
}
type runnerCapacity struct {
	ID, Name                       string
	Online, Drain                  bool
	Slots, Used                    int
	Capabilities, Projects, Groups []string
	Auth                           map[string]Status
	LastSeen                       time.Time
}
type jobNotice struct {
	ID, Job, Kind, Title, Reason string
	Read                         bool
	At                           time.Time
}
type poolStatus struct {
	ID, Provider          string
	Limit, Active         int
	Cooldown, LastSuccess time.Time
}
type jobsView struct {
	Owners   []subscriptionOwner `json:",omitempty"`
	Jobs     []jobSummary
	Capacity []runnerCapacity
	Pools    []poolStatus
	Notices  []jobNotice
	Muted    []string
	Policy   *schedulingPolicy
	Paused   bool
	Version  int64
}

func (p schedulingPolicy) valid() bool {
	if p.Runners == nil || p.Projects == nil || p.Agents == nil || p.Connections == nil || len(encoded(p)) > 128<<10 {
		return false
	}
	defaults := defaultScheduling()
	for key := range defaults.Minutes {
		n, ok := p.Minutes[key]
		if !ok || n < 0 || n > 43200 {
			return false
		}
	}
	for key := range defaults.Days {
		n, ok := p.Days[key]
		if !ok || n < 0 || n > 36500 {
			return false
		}
	}
	selection := func(mode, target string) bool {
		return mode == "" || mode == "automatic" || slices.Contains([]string{"pinned", "preferred", "group"}, mode) && validText(target, 100)
	}
	for _, rule := range p.Projects {
		if rule.ReworkLimit < 0 || rule.ReworkLimit > maxRework || !slices.Contains([]string{"", "manual", "supervised", "autonomous"}, rule.Mode) || !selection(rule.Selection, rule.Target) || len(rule.Setup) > 4000 || len(rule.Cleanup) > 4000 {
			return false
		}
	}
	for _, rule := range p.Agents {
		if !p.validRoute(rule) || !slices.Contains([]string{"", "fixed", "priority", "balanced"}, rule.Strategy) || !selection(rule.Selection, rule.Target) || rule.Limit < 0 || rule.Limit > 10000 || len(rule.Models) > 32 {
			return false
		}
	}
	seen := map[string]bool{}
	for name, c := range p.Connections {
		if c.SharedWith != "" {
			root, ok := p.Connections[c.SharedWith]
			if !ok || c.Provider != "opencode" || root.Provider != "codex" || c.Owner != root.Owner || c.Limit != 0 {
				return false
			}
		}
		if !validPoolName(name) || !knownTool(c.Provider) || c.Limit < 0 || c.Limit > 10000 || len(c.Runners) == 0 {
			return false
		}
		for _, id := range c.Runners {
			key := id + "/" + c.Provider
			if seen[key] {
				return false
			}
			seen[key] = true
		}
	}
	return true
}
func (h *hub) jobsView(user Actor, reveal bool) jobsView {
	q := h.schedule
	v := jobsView{Paused: q.policy.Paused, Version: q.policy.Version, Jobs: []jobSummary{}, Notices: []jobNotice{}, Capacity: []runnerCapacity{}, Pools: []poolStatus{}}
	if reveal && user.Role == adminRole {
		v.Policy = &q.policy
		v.Owners = h.subscriptionOwners()
	}
	prefs := q.inbox["user/"+user.ID]
	v.Muted = prefs.Muted
	notify := func(id, job, kind, title, reason string, at time.Time) {
		if !slices.Contains(prefs.Muted, kind) {
			v.Notices = append(v.Notices, jobNotice{id, job, kind, title, reason, prefs.Read[id] == digest(reason+at.String()), at})
		}
	}
	usage := q.reservations()
	pool := map[string]poolStatus{}
	for id, c := range q.policy.Connections {
		if c.SharedWith == "" {
			pool[id] = poolStatus{ID: id, Provider: c.Provider, Limit: c.Limit, Active: usage.groups[id], Cooldown: usage.cooled[id]}
		}
	}
	for id, m := range h.machines {
		rr := q.policy.Runners[id]
		online := time.Since(m.seen) < 12*time.Second
		v.Capacity = append(v.Capacity, runnerCapacity{id, m.State.Name, online, rr.Drain, m.State.Slots, usage.used[id], m.State.Capabilities, rr.Projects, rr.Groups, q.policy.sessionView(user, m.State, usage).Auth, m.seen})
		if !online {
			notify("runner/"+id, "", "offline", m.State.Name, "Runner offline", m.seen)
		}
		for k, auth := range m.State.Auth {
			if auth.Value == "" {
				continue
			}
			if usage.logins[id+"/"+k+"/"+auth.At] && (user.mayConfigure() || q.policy.permitsSession(user.ID, id, k, "")) {
				notify("login/"+id+"/"+k+"/"+auth.At, "", "blocked", m.State.Name, "Sign in to "+k+" and verify the session on this Runner", time.Time{})
			}
			key, limit := q.policy.group(id, k)
			if _, exists := pool[key]; exists {
				continue
			}
			pool[key] = poolStatus{ID: key, Provider: k, Limit: limit, Active: usage.groups[key], Cooldown: usage.cooled[key]}
		}
		if m.State.Plan != nil && m.State.Phase == "active" {
			for _, f := range m.State.Plan.Features {
				if f.Proposal != nil {
					notify("plan/"+f.ID+"/"+f.Proposal.ID, "", "review", f.Title, "Review the proposed plan in Features", time.Time{})
				} else if f.Confirmed {
					notify("feature/"+f.ID, "", "feature", f.Title, "Feature completed", time.Time{})
				} else if f.Review != nil && f.Decision == nil {
					notify("merge/"+f.ID, "", "review", f.Title, "Merge approval required", time.Time{})
				}
			}
		}
	}
	for _, j := range q.jobs {
		v.Jobs = append(v.Jobs, j.jobSummary)
		if j.Status == "failed" || j.Status == "stale" || j.Status == "held" || j.Status == "waiting" && j.Reason != "Waiting for approved prerequisites" {
			notify(j.ID, j.ID, "blocked", j.Title, j.Reason, j.Updated)
		}
		if j.Status == "completed" {
			if j.Kind == "task" {
				if m := h.machines[j.Action.Machine]; m != nil && m.State.Current.ID == j.Project {
					t := jobTask(m.State.Tasks, j.Task)
					if t != nil && t.Status == "review" {
						notify(j.ID, j.ID, "review", j.Title, j.Reason, j.Updated)
					}
				}
			}
			if len(j.Attempts) > 0 {
				for _, id := range j.Attempts[len(j.Attempts)-1].Groups {
					if p, ok := pool[id]; ok && p.LastSuccess.Before(j.Updated) {
						p.LastSuccess = j.Updated
						pool[id] = p
					}
				}
			}
		}
		if j.active() && strings.HasPrefix(j.Reason, "No progress") {
			notify(j.ID, j.ID, "blocked", j.Title, j.Reason, j.Progress)
		}
	}
	for _, p := range pool {
		v.Pools = append(v.Pools, p)
	}
	slices.SortFunc(v.Pools, func(a, b poolStatus) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(v.Capacity, func(a, b runnerCapacity) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(v.Jobs, func(a, b jobSummary) int { return b.Created.Compare(a.Created) })
	slices.SortFunc(v.Notices, func(a, b jobNotice) int { return b.At.Compare(a.At) })
	return v
}
func (h *hub) jobsHTTP(w http.ResponseWriter, r *http.Request, d *json.Decoder, user Actor, audit func(string) bool) {
	out := json.NewEncoder(w)
	var req scheduleRequest
	if d.Decode(&req) != nil {
		w.WriteHeader(400)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	q := h.schedule
	ctx := r.Context()
	if q == nil {
		w.WriteHeader(409)
		out.Encode(fields{"Error": "Jobs requires the PostgreSQL Hub."})
		return
	}
	if e := q.sweep(ctx, time.Now().UTC()); e != nil {
		w.WriteHeader(503)
		return
	}
	if req.Op == "providers" {
		out.Encode(h.subscriptionsView(user))
		return
	}
	admin := slices.Contains([]string{"policy", "pause", "resume", "drain", "enable"}, req.Op)
	if admin && user.Role != adminRole {
		w.WriteHeader(403)
		return
	}
	if req.Op != "" && req.Op != "list" {
		if !slices.Contains([]string{"start", "cancel", "retry", "priority", "read", "unread", "readAll", "mute", "policy", "pause", "resume", "drain", "enable"}, req.Op) || len(req.ID) > 100 || len(req.Muted) > 10 {
			w.WriteHeader(400)
			return
		}
		if !audit("Jobs - " + req.Op + " " + req.ID) {
			return
		}
		if e := h.updateSchedule(ctx, user, req, admin); e != nil {
			w.WriteHeader(409)
			out.Encode(fields{"Error": e.Error()})
			return
		}
	}
	out.Encode(h.jobsView(user, true))
}
func (h *hub) updateSchedule(ctx context.Context, user Actor, req scheduleRequest, admin bool) error {
	q := h.schedule
	if admin {
		p := copyJSON(q.policy)
		if p.Version != req.Version {
			return versionConflict
		}
		switch req.Op {
		case "pause", "resume":
			p.Paused = req.Op == "pause"
		case "enable", "drain":
			if h.machines[req.ID] == nil {
				return versionConflict
			}
			rr := p.Runners[req.ID]
			rr.Drain = req.Op == "drain"
			p.Runners[req.ID] = rr
		case "policy":
			if req.Policy == nil || req.Policy.Version != p.Version || !req.Policy.valid() {
				return errors.New("Check scheduling rules, timeouts and unique subscription memberships.")
			}
			if err := h.prepareBindings(p, req.Policy); err != nil {
				return err
			}
			if encoded(p.Connections) != encoded(req.Policy.Connections) && len(q.reservations().running) > 0 {
				return errors.New("Drain active jobs before moving shared subscriptions.")
			}
			p = *req.Policy
		}
		p.Version++
		if e := q.put(ctx, q.store.db, "policy", p.Version, p); e != nil {
			return e
		}
		q.policy = p
		return nil
	}
	if slices.Contains([]string{"read", "unread", "readAll", "mute"}, req.Op) {
		key := "user/" + user.ID
		p := copyJSON(q.inbox[key])
		if p.Read == nil {
			p.Read = map[string]string{}
		}
		if req.Op == "mute" {
			p.Muted = req.Muted
		} else {
			for _, n := range h.jobsView(user, false).Notices {
				if req.Op == "readAll" || req.ID == n.ID {
					if req.Op == "unread" {
						delete(p.Read, n.ID)
					} else {
						p.Read[n.ID] = digest(n.Reason + n.At.String())
					}
				}
			}
		}
		p.Version++
		if err := q.put(ctx, q.store.db, key, p.Version, p); err != nil {
			return err
		}
		q.inbox[key] = p
		return nil
	}
	j, ok := q.jobs[req.ID]
	if !ok || j.Version != req.Version {
		return versionConflict
	}
	switch req.Op {
	case "start":
		if j.Status != "held" || j.Reason != "Manual start" {
			return versionConflict
		}
		j.Actor = user
		j.ClientID = requestClient(ctx)
		j.set("queued", "Ready for assignment")
	case "cancel":
		if j.terminal() || j.Status == "stopping" {
			return versionConflict
		}
		if j.active() {
			j.set("stopping", "Cancellation requested")
		} else {
			j.finish("canceled", "Canceled by operator")
		}
	case "retry":
		if j.Status != "failed" && j.Status != "canceled" {
			return versionConflict
		}
		for _, x := range q.jobs {
			if x.ID != j.ID && x.Project == j.Project && x.Kind == j.Kind && x.Task == j.Task && !x.terminal() {
				return versionConflict
			}
		}
		b, e := q.latest(ctx, h.machines[j.Action.Machine], j.Project)
		if e != nil || j.Scope != jobScope(b, j.Action) || j.Kind == "task" && b.Plan.Kind == "connected" && j.Action.Checkout == nil && jobTask(b.Tasks, j.Task).Output == "" {
			return versionConflict
		}
		if j.Kind == "planTasks" && j.Feature != "" && user.Role != adminRole {
			if f := b.Plan.feature(j.Feature); f == nil || f.Proposal != nil {
				return versionConflict
			}
		}
		j.Actor = user
		j.ClientID = requestClient(ctx)
		j.Failures = 0
		j.ProviderRecoveries = 0
		j.RetryAt = time.Time{}
		j.set("queued", "Retry requested")
	case "priority":
		if !validPriority(req.Priority) || j.terminal() || j.active() {
			return versionConflict
		}
		j.Priority = req.Priority
	default:
		return versionConflict
	}
	return q.save(ctx, j)
}
