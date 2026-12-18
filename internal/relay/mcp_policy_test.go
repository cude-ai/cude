package relay

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestSecurityMCPRotation(t *testing.T) {
	h := newHub(directory(t))
	user, raw := securityUser(t, h, memberRole)
	prior := mintMCP(t, h, "work")
	key := prior.Keys[0]
	if sessionCall(h, "mcp-access", raw, user.ID, h.access.origin, fields{"Op": "rotate", "ID": key.ID}).Code != 404 {
		t.Fatal("different owner")
	}
	op := fields{"Op": "rotate", "ID": key.ID}
	apiCheck(t, h, "mcp-access", h.admin, fields{"Op": "rotate", "ID": key.ID, "Days": 30}, 400)
	p, ok := h.access.mcpActor("Bearer " + prior.Secret)
	if !ok || !h.access.liveGrant(p) {
		t.Fatal("missing original")
	}
	ctx := context.WithValue(t.Context(), mcpIdentityKey{}, p)
	tools := mcpTools{h: h, scope: "work"}
	for _, v := range []struct {
		path  string
		input any
	}{{"agents", AgentChange{}}, {"jobs", scheduleRequest{Op: "pause"}}, {"action", Action{Op: "authorizeMerge"}}, {"action", Action{Op: "installCLI"}}, {"action", Action{Op: "confirmFeature"}}} {
		if p.allows(v.path, v.input) {
			t.Fatal("scope overreach", v.path)
		}
	}
	var next mcpAccessView
	if json.Unmarshal(apiCheck(t, h, "mcp-access", h.admin, op, 200).Body.Bytes(), &next) != nil || len(next.Keys) != 1 || next.Keys[0].ID == key.ID || next.Keys[0].Scope != key.Scope || !next.Keys[0].Expires.Equal(key.Expires) || next.Secret == prior.Secret || next.Secret == "" {
		t.Fatal("rotation changed terms")
	}
	apiCheck(t, h, "mcp-access", h.admin, op, 404)
	if h.access.liveGrant(p) {
		t.Fatal("old principal survived")
	}
	if _, err := tools.dispatch(ctx, "action", Action{Op: "add"}); err == nil {
		t.Fatal("stale dispatch")
	}
	restored := newHub(h.dir)
	rpc(t, restored.handler(), prior.Secret, "", "tools/list", fields{}, 401)
	rpc(t, restored.handler(), next.Secret, "", "tools/list", fields{}, 200)
	audit := encoded(h.access.recent())
	if strings.Contains(audit, next.Secret) || strings.Contains(audit, prior.Secret) || !strings.Contains(audit, "Rotated MCP") {
		t.Fatal("unsafe history")
	}
}

func TestSecurityMCPQueuedAuthorization(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	grant := mintMCP(t, h, "work")
	p, _ := h.access.mcpActor("Bearer " + grant.Secret)
	ctx := context.WithValue(t.Context(), mcpIdentityKey{}, p)
	tools := mcpTools{h: h, scope: "work"}
	_, err := tools.dispatch(ctx, "action", Action{Op: "task", Machine: s.ID, Version: s.Version, PlanID: "first", TaskID: "first", CatalogVersion: h.catalog.Version})
	if err != nil || len(h.schedule.jobs) != 1 {
		t.Fatal("dispatch", err)
	}
	apiCheck(t, h, "mcp-access", h.admin, fields{"Op": "revoke", "ID": p.id}, 200)
	if pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("revoked client assigned")
	}
	for _, job := range h.schedule.jobs {
		if job.Status != "failed" || job.ClientID != p.id {
			t.Fatal("missing cancellation receipt")
		}
	}
}
