package relay

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// Computed from sealed attempts and Runner inventories. No session contents,
// raw diagnostics, prompts or job inputs cross this boundary.
type modelEvent struct {
	At                                     time.Time
	Runner, Provider, Model, Group, Result string
	Until                                  *time.Time `json:",omitempty"`
	Reported                               bool       `json:",omitempty"`
}
type connectionSummary struct {
	ID, Provider, OwnerName, Group string
	Runners                        []string
	Active, Limit                  int
	Disabled, Allowed, Personal    bool
	Cooldown                       time.Time
	LastSuccess, LastFailure       *modelEvent
}
type subscriptionView struct {
	Policy      *schedulingPolicy   `json:",omitempty"`
	Owners      []subscriptionOwner `json:",omitempty"`
	Connections []connectionSummary
	Events      map[string]modelEvent
	Denied      []string
}

func (r reservations) effectiveAuth(s State) map[string]Status {
	out := maps.Clone(s.Auth)
	for k, a := range out {
		if r.logins[s.ID+"/"+k+"/"+a.At] {
			out[k] = Status{Value: "login", At: a.At}
		}
	}
	return out
}

func (h *hub) subscriptionsView(user Actor) subscriptionView {
	q := h.schedule
	p := q.policy
	usage := q.reservations()
	owners := h.subscriptionOwners()
	view := subscriptionView{Connections: []connectionSummary{}, Events: map[string]modelEvent{}}
	if user.Role == adminRole {
		view.Policy = &q.policy
		view.Owners = owners
	}
	successes, failures := map[string]*modelEvent{}, map[string]*modelEvent{}
	for _, j := range q.jobs {
		for _, attempt := range j.Attempts {
			for _, ev := range attempt.Events {
				if !user.mayConfigure() && !p.permitsSession(user.ID, ev.Runner, ev.Provider, "") {
					continue
				}
				key := ev.Runner + "/" + ev.Model
				if view.Events[key].At.Before(ev.At) {
					view.Events[key] = ev
				}
				index := successes
				if ev.Result != "ok" {
					index = failures
				}
				if index[ev.Group] == nil || index[ev.Group].At.Before(ev.At) {
					index[ev.Group] = &ev
				}
			}
		}
	}
	for id, m := range h.machines {
		for _, e := range m.State.Engines {
			if !p.permitsSession(user.ID, id, e.Key, "") {
				view.Denied = append(view.Denied, id+"/"+e.Key)
			}
		}
	}
	for name, c := range p.Connections {
		if len(c.Runners) == 0 {
			continue
		}
		group, limit := p.group(c.Runners[0], c.Provider)
		row := connectionSummary{ID: name, Provider: c.Provider, Runners: c.Runners, Group: group, OwnerName: "Organization", Active: usage.groups[group], Limit: limit, Disabled: c.Disabled || p.Connections[group].Disabled, Personal: c.Owner != "", Allowed: c.Owner == "" || user.ID == c.Owner, Cooldown: usage.cooled[group], LastSuccess: successes[group], LastFailure: failures[group]}
		if c.Owner != "" {
			row.OwnerName = "Inactive owner"
			for _, o := range owners {
				if o.ID == c.Owner {
					row.OwnerName = o.Name
				}
			}
		}
		view.Connections = append(view.Connections, row)
	}
	slices.SortFunc(view.Connections, func(a, b connectionSummary) int { return strings.Compare(a.ID, b.ID) })
	return view
}

func (j *dispatchJob) recordModels(p schedulingPolicy, v workReport, now time.Time) bool {
	if len(v.Verified) > len(j.Assigned) {
		return false
	}
	a := &j.Attempts[len(j.Attempts)-1]
	for i, id := range v.Verified {
		m, ok := j.Assigned[id]
		if !ok || slices.Contains(v.Verified[:i], id) {
			a.Events = nil
			return false
		}
		group, _ := p.group(j.Runner, m.Engine)
		a.Events = append(a.Events, modelEvent{At: now, Runner: j.Runner, Model: id, Provider: m.Engine, Group: group, Result: "ok"})
	}
	return true
}

// Preserve CLI inventory while withholding another user's personal session
// and per-profile checks. The scheduler always sees the original inventory.
func (p schedulingPolicy) sessionView(person Actor, s State, r reservations) State {
	s.Auth = r.effectiveAuth(s)
	if person.mayConfigure() {
		return s
	}
	s.Checked = maps.Clone(s.Checked)
	for _, c := range p.Connections {
		if c.Owner == "" || c.Owner == person.ID || !slices.Contains(c.Runners, s.ID) {
			continue
		}
		delete(s.Auth, c.Provider)
		for _, m := range s.Models {
			if m.Engine == c.Provider {
				delete(s.Checked, m.ID)
			}
		}
	}
	return s
}
