package relay

import (
	"errors"
	"slices"
	"strings"
	"unicode"
)

type subscriptionOwner struct{ ID, Name string }

func (h *hub) subscriptionOwners() []subscriptionOwner {
	out := []subscriptionOwner{{localAdmin.ID, localAdmin.Name}}
	if h.access == nil {
		return out
	}
	h.access.mu.Lock()
	defer h.access.mu.Unlock()
	for _, u := range h.access.data.Users {
		if !u.Disabled {
			out = append(out, subscriptionOwner{u.ID, u.Name})
		}
	}
	return out
}

func (p schedulingPolicy) connection(runner, engine string) (string, connectionRule) {
	for name, c := range p.Connections {
		if c.Provider == engine && slices.Contains(c.Runners, runner) {
			return name, c
		}
	}
	return "", connectionRule{}
}

func (p schedulingPolicy) permitsSession(person, runner, engine, required string) bool {
	name, c := p.connection(runner, engine)
	if name == "" {
		return required == "" && !p.Unlinked[runner+"/"+engine]
	}
	return !c.Disabled && (c.SharedWith == "" || !p.Connections[c.SharedWith].Disabled) && (required == "" || name == required) && (c.Owner == "" || c.Owner == person)
}

func (p schedulingPolicy) permitsDirect(person string, s State, a Action) bool {
	permits := func(engine string) bool { return p.permitsSession(person, s.ID, engine, "") }
	if a.Op == "recommend" {
		m, ok := s.model(a.ModelID)
		return ok && permits(m.Engine)
	}
	if a.Op == "verify" || cliAction(a.Op) {
		return permits(a.Choice)
	}
	for _, run := range a.Runs {
		for _, m := range run.Profiles {
			if !permits(m.Engine) {
				return false
			}
		}
	}
	return true
}

func validPoolName(k string) bool {
	return validText(k, 80) && strings.TrimSpace(k) == k && strings.IndexFunc(k, unicode.IsControl) < 0 && !strings.ContainsAny(k, "/,") && !slices.Contains([]string{"new", "__proto__", "prototype", "constructor"}, k)
}

// Membership is an organization-local declaration, never an identity inferred
// from a provider token. Removing a binding must not open it to every member.
func (h *hub) prepareBindings(old schedulingPolicy, p *schedulingPolicy) error {
	p.Unlinked = map[string]bool{}
	for key := range old.Unlinked {
		p.Unlinked[key] = true
	}
	for _, c := range old.Connections {
		for _, id := range c.Runners {
			p.Unlinked[id+"/"+c.Provider] = true
		}
	}
	owners := h.subscriptionOwners()
	for name, c := range p.Connections {
		prev := old.Connections[name]
		if c.Owner != "" && c.Owner != prev.Owner && !slices.ContainsFunc(owners, func(o subscriptionOwner) bool { return o.ID == c.Owner }) {
			return errors.New("Choose an active subscription owner in this organization.")
		}
		for _, id := range c.Runners {
			if h.machines[id] == nil && !slices.Contains(prev.Runners, id) {
				return errors.New("Choose a registered Runner in this organization.")
			}
			delete(p.Unlinked, id+"/"+c.Provider)
		}
	}
	if !p.valid() {
		return errors.New("Check subscription names, Runner assignments and model routes.")
	}
	return nil
}

func (p schedulingPolicy) validRoute(rule agentRule) bool {
	if len(rule.Subscriptions) == 0 {
		return true
	}
	if len(rule.Subscriptions) != len(rule.Models) {
		return false
	}
	for _, name := range rule.Subscriptions {
		if _, ok := p.Connections[name]; name != "" && !ok {
			return false
		}
	}
	return true
}
