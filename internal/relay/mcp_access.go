package relay

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The secret is returned once. Only its digest is stored with the encrypted
// identity file. Never serialize a grant directly into a browser response.
type mcpKey struct {
	ID, Name, Owner, Scope string
	Created, Expires       time.Time
}
type mcpGrant struct {
	mcpKey
	Hash string
}
type mcpAccessView struct {
	Keys   []mcpKey
	Secret string `json:",omitempty"`
}
type mcpPrincipal struct {
	actor     Actor
	id, scope string
}

func (a *accessStore) mcpAccess(w http.ResponseWriter, actor Actor, d *json.Decoder) {
	var in struct {
		Op, ID, Name, Scope string
		Days                int
	}
	if d.Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.currentLocked(actor) {
		w.WriteHeader(403)
		return
	}
	now := time.Now().UTC()
	out := mcpAccessView{Keys: []mcpKey{}}
	next := a.data
	var event string
	switch in.Op {
	case "list":
	case "create":
		in.Name = strings.TrimSpace(in.Name)
		if !validText(in.Name, 60) || strings.ContainsAny(in.Name, "\r\n\t") || !slices.Contains([]int{1, 7, 30}, in.Days) || !slices.Contains([]string{"read", "work", "manage"}, in.Scope) {
			w.WriteHeader(400)
			return
		}
		if in.Scope == "manage" && actor.Role != adminRole {
			w.WriteHeader(403)
			return
		}
		next.MCP = slices.DeleteFunc(slices.Clone(next.MCP), func(g mcpGrant) bool { return !now.Before(g.Expires) })
		active := 0
		for _, g := range next.MCP {
			if g.Owner == actor.ID {
				active++
			}
		}
		if active >= 12 || len(next.MCP) >= 500 {
			accessError(w, "Revoke an active MCP token before creating another.")
			return
		}
		k := mcpKey{ID: token(8), Name: in.Name, Owner: actor.ID, Scope: in.Scope, Created: now, Expires: now.AddDate(0, 0, in.Days)}
		out.Secret = "cude_mcp_" + token(32)
		next.MCP = append(next.MCP, mcpGrant{k, digest(out.Secret)})
		event = "Created MCP token · " + k.ID + " · " + k.Scope
	case "rotate":
		if in.Scope != "" || in.Name != "" || in.Days != 0 {
			w.WriteHeader(400)
			return
		}
		next.MCP = slices.Clone(next.MCP)
		for i, g := range next.MCP {
			if g.ID != in.ID || g.Owner != actor.ID || !now.Before(g.Expires) || g.Scope == "manage" && !actor.mayConfigure() {
				continue
			}
			// A replacement is issued once, under a new public ID. Ownership,
			// effective scope and the original deadline cannot be expanded.
			out.Secret = "cude_mcp_" + token(32)
			g.ID, g.Created, g.Hash = token(8), now, digest(out.Secret)
			next.MCP[i] = g
			event = "Rotated MCP token · " + in.ID + " → " + g.ID + " · " + g.Scope
			break
		}
		if event == "" {
			w.WriteHeader(404)
			return
		}
	case "revoke":
		next.MCP = slices.DeleteFunc(slices.Clone(next.MCP), func(g mcpGrant) bool { return g.ID == in.ID && (g.Owner == actor.ID || actor.Role == adminRole) })
		if len(next.MCP) == len(a.data.MCP) {
			w.WriteHeader(404)
			return
		}
		event = "Revoked MCP token · " + in.ID
	default:
		w.WriteHeader(400)
		return
	}
	if event != "" {
		if a.commit(next, actor, event) != nil {
			accessError(w, accessFailure.Error())
			return
		}
	}
	for _, g := range next.MCP {
		if actor.ID == g.Owner || actor.Role == adminRole {
			out.Keys = append(out.Keys, g.mcpKey)
		}
	}
	json.NewEncoder(w).Encode(out)
}
func (a *accessStore) mcpActor(header string) (mcpPrincipal, bool) {
	secret, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || len(secret) != len("cude_mcp_")+64 || !strings.HasPrefix(secret, "cude_mcp_") {
		return mcpPrincipal{}, false
	}
	hash := digest(secret)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, g := range a.data.MCP {
		if !equal(hash, g.Hash) || !time.Now().Before(g.Expires) {
			continue
		}
		if g.Owner == localAdmin.ID {
			return mcpPrincipal{localAdmin, g.ID, g.Scope}, true
		}
		if !a.data.Config.Enabled {
			break
		}
		for _, u := range a.data.Users {
			if u.ID == g.Owner && !u.Disabled && (u.Role == adminRole || g.Scope != "manage") {
				return mcpPrincipal{u.Actor, g.ID, g.Scope}, true
			}
		}
	}
	return mcpPrincipal{}, false
}
