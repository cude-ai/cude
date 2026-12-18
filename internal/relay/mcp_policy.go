package relay

import (
	"context"
	"slices"
	"time"
)

func requestClient(ctx context.Context) string {
	p, _ := ctx.Value(mcpIdentityKey{}).(mcpPrincipal)
	return p.id
}

func (a *accessStore) liveGrant(p mcpPrincipal) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.id == "" || !a.currentLocked(p.actor) {
		return false
	}
	for _, g := range a.data.MCP {
		if g.ID == p.id && g.Owner == p.actor.ID && time.Now().Before(g.Expires) {
			if g.Scope == "manage" && !p.actor.mayConfigure() {
				return false
			}
			if p.scope == "" {
				return g.Scope == "work" || g.Scope == "manage"
			}
			return g.Scope == p.scope
		}
	}
	return false
}
func (a *accessStore) workGrant(actor Actor, clientID string) bool {
	return clientID == "" || a.liveGrant(mcpPrincipal{actor: actor, id: clientID})
}

// The transport advertises a scope-specific set of tools. Independently
// constrain the typed payload at the shared browser/MCP dispatch boundary.
func (p mcpPrincipal) allows(route string, payload any) bool {
	manage := p.scope == "manage" && p.actor.mayConfigure()
	write := manage || p.scope == "work"
	if !write && p.scope != "read" {
		return false
	}
	switch route {
	case "records", "metrics":
		return true
	case "agents":
		_, ok := payload.(AgentChange)
		return ok && manage
	case "action":
		a, ok := payload.(Action)
		return ok && write && p.actor.permitsAction(a.Op) && (slices.Contains(workOps, a.Op) || manage && slices.Contains(manageOps, a.Op))
	case "jobs":
		q, ok := payload.(scheduleRequest)
		if !ok || q.Policy != nil {
			return false
		}
		switch q.Op {
		case "", "list":
			return true
		case "start", "retry", "cancel", "priority", "read":
			return write
		case "pause", "resume", "enable", "drain":
			return manage
		}
	}
	return false
}
