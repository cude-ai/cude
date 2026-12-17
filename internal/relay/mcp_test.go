package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func mintMCP(t *testing.T, h *hub, scope string) mcpAccessView {
	t.Helper()
	var v mcpAccessView
	if json.Unmarshal(apiCheck(t, h, "mcp-access", h.admin, fields{"Op": "create", "Name": "test editor", "Scope": scope, "Days": 1}, 200).Body.Bytes(), &v) != nil || v.Secret == "" {
		t.Fatal("issuance failed")
	}
	return v
}
func rpc(t *testing.T, h http.Handler, key, origin, method string, params fields, status int) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7341/mcp", strings.NewReader(encoded(fields{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if method != "initialize" {
		req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s returned %d (want %d)", method, w.Code, status)
	}
	return w.Body.String()
}
func TestMCPTransport(t *testing.T) {
	dir := directory(t)
	h := newHub(dir)
	handler := h.handler()
	read := mintMCP(t, h, "read")
	work := mintMCP(t, h, "work")
	manage := mintMCP(t, h, "manage")
	rpc(t, handler, h.admin, "", "tools/list", fields{}, 401)
	rpc(t, handler, work.Secret, "https://wrong.example", "tools/list", fields{}, 403)
	apiCheck(t, h, "workspace", work.Secret, nil, 403)
	for _, key := range []string{read.Secret, work.Secret, manage.Secret} {
		init := rpc(t, handler, key, "", "initialize", fields{"protocolVersion": "2025-11-25", "capabilities": fields{}, "clientInfo": fields{"name": "test", "version": "1"}}, 200)
		if !strings.Contains(init, "serverInfo") {
			t.Fatal("initialize failed", init)
		}
		list := rpc(t, handler, key, "", "tools/list", fields{}, 200)
		if !strings.Contains(list, "cude_machines") || strings.Contains(list, "cude_add_task") != (key != read.Secret) || strings.Contains(list, "cude_save_agent") != (key == manage.Secret) || strings.Contains(list, "authorizeMerge") {
			t.Fatal("unexpected tools", len(list))
		}
	}
	state := historyFixture("runner")
	state.Tasks[0].Code = "PRIVATE_DRAFT"
	state.RecordPermit = "PRIVATE_PERMIT"
	state.Path = "PRIVATE_PATH"
	h.machines[state.ID] = &machine{State: state, seen: time.Now()}
	call := func(key, tool string, args fields) string {
		return rpc(t, handler, key, "", "tools/call", fields{"name": "cude_" + tool, "arguments": args}, 200)
	}
	for _, name := range []string{"tasks", "features", "team", "knowledge", "verification", "approvals"} {
		data := call(read.Secret, name, fields{"machine": "runner", "project": "first"})
		if !strings.Contains(data, "structuredContent") || strings.Contains(data, "PRIVATE_") {
			t.Fatal(name, " invalid read", data[:min(280, len(data))])
		}
	}
	input := fields{"machine": "runner", "project": "first", "version": 1, "title": "Add pagination", "priority": "P2", "criteria": "Test the cursor"}
	call(read.Secret, "add_task", input)
	if h.machines["runner"].next != nil {
		t.Fatal("read token wrote")
	}
	input["version"] = 2
	call(work.Secret, "add_task", input)
	if h.machines["runner"].next != nil {
		t.Fatal("stale write")
	}
	input["version"] = 1
	input["project"] = "other"
	call(work.Secret, "add_task", input)
	if h.machines["runner"].next != nil {
		t.Fatal("wrong project")
	}
	input["project"] = "first"
	data := call(work.Secret, "add_task", input)
	next := h.machines["runner"].next
	if next == nil || next.Op != "add" || next.Text != "Add pagination" || next.AuditRef == "" || !strings.Contains(data, "accepted") {
		t.Fatal("command rejected", data[:min(350, len(data))])
	}
	if !strings.Contains(encoded(h.access.recent()), "MCP · "+work.Keys[1].ID) {
		t.Fatal("missing audit")
	}
	listing := apiCheck(t, h, "mcp-access", h.admin, fields{"Op": "list"}, 200).Body.String()
	raw, _ := os.ReadFile(filepath.Join(dir, "identity.bin"))
	if strings.Contains(listing, work.Secret) || strings.Contains(listing, digest(work.Secret)) || strings.Contains(string(raw), work.Secret) {
		t.Fatal("secret leaked")
	}
	restored := newHub(dir)
	if _, ok := restored.access.mcpActor("Bearer " + work.Secret); !ok {
		t.Fatal("lost access after restart")
	}
	apiCheck(t, restored, "mcp-access", restored.admin, fields{"Op": "revoke", "ID": work.Keys[1].ID}, 200)
	rpc(t, restored.handler(), work.Secret, "", "tools/list", fields{}, 401)
	restored.access.data.MCP[0].Expires = time.Now().Add(-time.Hour)
	rpc(t, restored.handler(), read.Secret, "", "tools/list", fields{}, 401)
}

type mcpTestTransport struct{ key string }

func (t mcpTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+t.key)
	return http.DefaultTransport.RoundTrip(r)
}
func TestMCPMemberSession(t *testing.T) {
	h := newHub(directory(t))
	a := h.access
	cfg := loginConfig{Enabled: true, Issuer: "https://identity.example", ClientID: "app", Secret: "retained"}
	a.data.Config = cfg
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "invite", Panel: "invitations", Version: 1, Email: "member@example.org", Role: memberRole}, 200)
	local := mintMCP(t, h, "read")
	raw := a.admit(cfg, "one", "member@example.org", "Member")
	member := func(op, scope, id string) *httptest.ResponseRecorder {
		return sessionCall(h, "mcp-access", raw, "one", a.origin, fields{"Op": op, "Name": "Example", "Scope": scope, "Days": 7, "ID": id})
	}
	if member("create", "manage", "").Code != 403 || member("revoke", "", local.Keys[0].ID).Code != 404 {
		t.Fatal("unauthorized management")
	}
	var grant mcpAccessView
	if json.Unmarshal(member("create", "work", "").Body.Bytes(), &grant) != nil || len(grant.Keys) != 1 || grant.Keys[0].Owner != "one" {
		t.Fatal("member grant isolation")
	}
	state := historyFixture("runner")
	h.machines[state.ID] = &machine{State: state, seen: time.Now()}
	srv := httptest.NewServer(h.handler())
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: mcpTestTransport{grant.Secret}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) < 25 {
		t.Fatal("missing tools", err)
	}
	for _, name := range []string{"machines", "agents", "integrations", "activities"} {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cude_" + name, Arguments: fields{}})
		if err != nil || res.IsError || res.StructuredContent == nil {
			t.Fatal("read failed", name, err)
		}
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cude_add_task", Arguments: fields{"machine": "runner", "project": "first", "version": 1, "title": "Read-only audit", "criteria": "Test", "priority": "P1"}})
	if err != nil || res.IsError {
		t.Fatal("write failed", err)
	}
	events := a.recent()
	if len(events) == 0 || events[0].Actor == nil || events[0].Actor.ID != "one" || events[0].Actor.Method != "OIDC" || !strings.Contains(events[0].Text, grant.Keys[0].ID) {
		t.Fatal("wrong audit identity")
	}
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "disable", Panel: "users", ID: "one", Version: a.data.Version}, 200)
	if _, err := session.ListTools(ctx, nil); err == nil {
		t.Fatal("access after suspension")
	}
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "enable", Panel: "users", ID: "one", Version: a.data.Version}, 200)
	rpc(t, h.handler(), grant.Secret, "", "tools/list", fields{}, 401)
	rpc(t, h.handler(), local.Secret, "", "tools/list", fields{}, 200)
}
