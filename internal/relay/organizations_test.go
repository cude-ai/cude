package relay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func organizationCall(t *testing.T, root *hub, path, key string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("POST", "https://hub.example"+path, strings.NewReader(encoded(body)))
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	w := httptest.NewRecorder()
	root.handler().ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s status %d, want %d", path, w.Code, status)
	}
	return w
}
func createOrg(t *testing.T, h *hub, name string) *organizationEntry {
	t.Helper()
	w := organizationCall(t, h, "/api/organizations", h.admin, fields{"Op": "create", "Name": name}, 200)
	var v struct{ ID, Path string }
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || !organizationID.MatchString(v.ID) || v.Path != "/o/"+v.ID+"/" {
		t.Fatal("missing organization")
	}
	return h.organizations.lookup(v.ID)
}
func orgHub(t *testing.T, dir string) *hub {
	t.Helper()
	h := newHub(dir)
	if h.catalogErr != nil || h.openOrganizations(t.Context()) != nil {
		t.Fatal("startup failed")
	}
	return h
}
func TestOrganizationsIsolation(t *testing.T) {
	t.Setenv("CUDE_INFISICAL_CLIENT_ID", "fixture")
	t.Setenv("CUDE_INFISICAL_CLIENT_SECRET", "fixture")
	t.Setenv("CUDE_ORGANIZATION_PROVIDERS", "")
	h := orgHub(t, directory(t))
	_, spec := h.catalog.find("developer")
	spec.Name = "Private developer"
	applyChange(t, h, AgentChange{Op: "create", Spec: spec})
	apiCheck(t, h, "organizations", h.admin, fields{"Op": "rename", "Name": "Northwind"}, 200)
	e := createOrg(t, h, "Other")
	b := e.hub
	prefix := e.prefix()
	if h.organizations.lookup(defaultOrganization).Name != "Northwind" || h.orgID == e.ID || len(b.catalog.Agents) != 5 || len(h.catalog.Agents) != 6 {
		t.Fatal("catalog inheritance")
	}
	if b.integrations.settings["infisical"].id != "" || b.integrations.settings["infisical"].secret != "" || !strings.HasSuffix(b.integrations.settings["github"].redirect, prefix+"/oauth/github/callback") {
		t.Fatal("credentials or callback not isolated")
	}
	if !strings.HasSuffix(b.access.redirect(), prefix+"/auth/oidc/callback") {
		t.Fatal("wrong SSO callback")
	}
	if err := b.access.record(localAdmin, "Private organization activity"); err != nil {
		t.Fatal(err)
	}
	w := apiCheck(t, h, "workspace", h.admin, fields{}, 200)
	if strings.Contains(w.Body.String(), "Private organization activity") {
		t.Fatal("activity leak")
	}
	w = organizationCall(t, h, prefix+"/api/workspace", h.admin, fields{}, 200)
	if strings.Contains(w.Body.String(), "Private developer") || !strings.Contains(w.Body.String(), "Private organization activity") {
		t.Fatal("wrong workspace")
	}
	apiCheck(t, h, "organizations", h.admin, fields{"Op": "create", "Name": " other "}, 409)
	apiCheck(t, h, "organizations", h.admin, fields{"Op": "rename", "ID": e.ID, "Name": "Wrong"}, 400)
	organizationCall(t, h, "/o/"+token(12)+"/api/workspace", h.admin, fields{}, 404)
	organizationCall(t, h, "/o/default/api/workspace", h.admin, fields{}, 404)
	organizationCall(t, h, prefix+"/../api/workspace", h.admin, fields{}, 404)
	var key mcpAccessView
	if json.Unmarshal(apiCheck(t, h, "mcp-access", h.admin, fields{"Op": "create", "Scope": "manage", "Days": 1, "Name": "Private MCP"}, 200).Body.Bytes(), &key) != nil || key.Secret == "" {
		t.Fatal("MCP")
	}
	organizationCall(t, h, prefix+"/mcp", key.Secret, fields{}, 401)
	apiCheck(t, h, "organizations", key.Secret, fields{"Op": "create", "Name": "wrong"}, 403)
	var code string
	if json.Unmarshal(apiCheck(t, h, "code", h.admin, fields{}, 200).Body.Bytes(), &code) != nil {
		t.Fatal("code")
	}
	k := token(32)
	organizationCall(t, h, prefix+"/api/pair", code, fields{"Key": k}, 403)
	apiCheck(t, h, "pair", code, fields{"Key": k}, 200)
	organizationCall(t, h, prefix+"/api/tool-defaults", k, fields{}, 403)
	organizationCall(t, h, prefix+"/api/work", k, fields{}, 403)
	organizationCall(t, h, prefix+"/api/poll", k, State{ID: digest(k)[:16]}, 403)
	if json.Unmarshal(organizationCall(t, h, prefix+"/api/code", h.admin, fields{}, 200).Body.Bytes(), &code) != nil {
		t.Fatal("code")
	}
	organizationCall(t, h, prefix+"/api/pair", code, fields{"Key": k}, 409)
	organizationCall(t, h, prefix+"/api/pair", code, fields{"Key": token(32)}, 200)
	t.Setenv("CUDE_ORGANIZATION_PROVIDERS", encoded(fields{e.ID: fields{"CUDE_INFISICAL_CLIENT_ID": "other-app", "CUDE_INFISICAL_CLIENT_SECRET": "different"}}))
	next := orgHub(t, h.dir)
	c := next.organizations.lookup(e.ID).hub
	if next.admin == h.admin || c.admin != next.admin || c.integrations.settings["infisical"].id != "other-app" || next.integrations.settings["infisical"].id != "fixture" {
		t.Fatal("wrong configuration after restart")
	}
	organizationCall(t, next, prefix+"/api/workspace", h.admin, fields{}, 403)
	if err := os.Remove(filepath.Join(c.dir, "identity.key")); err != nil {
		t.Fatal(err)
	}
	if newHub(h.dir).openOrganizations(t.Context()) == nil {
		t.Fatal("missing key bypass")
	}
}
func TestOrganizationsMembership(t *testing.T) {
	h := orgHub(t, directory(t))
	e := createOrg(t, h, "Other")
	outsider := createOrg(t, h, "Unrelated")
	id := digest("same verified issuer and subject")
	admit := func(a *accessStore, subject, role string) string {
		a.data.Config = loginConfig{Enabled: true, Issuer: "https://issuer.example"}
		a.data.Invitations = []invitation{{Role: role, Email: "member@example.org", Status: "Pending", Expires: time.Now().Add(time.Hour)}}
		return a.admit(a.data.Config, subject, "member@example.org", "Member")
	}
	home := admit(h.access, id, adminRole)
	target := admit(e.hub.access, id, memberRole)
	other := admit(outsider.hub.access, digest("different subject"), adminRole)
	if home == "" || target == "" || other == "" {
		t.Fatal("admission")
	}
	call := func(prefix, op, dest string, withTarget bool, status int) string {
		t.Helper()
		path := "/api/organizations"
		if op == "workspace" {
			path = "/api/workspace"
		}
		r := httptest.NewRequest("POST", h.access.origin+prefix+path, strings.NewReader(encoded(fields{"Op": op, "ID": dest, "Name": "Requested"})))
		r.Header.Set("X-Cude-Request", "workspace")
		r.Header.Set("Origin", h.access.origin)
		r.Header.Set("X-Cude-User", id)
		r.AddCookie(&http.Cookie{Name: h.access.sessionName(), Value: home})
		if withTarget {
			r.AddCookie(&http.Cookie{Name: e.hub.access.sessionName(), Value: target})
		}
		w := httptest.NewRecorder()
		h.handler().ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d", prefix, op, w.Code, status)
		}
		return w.Body.String()
	}
	for _, op := range []string{"create", "rename"} {
		call("", op, "", false, 403)
		call(e.prefix(), op, "", true, 403)
	}
	menu := call("", "list", "", false, 200)
	if !strings.Contains(menu, "Other") || strings.Contains(menu, "Unrelated") || strings.Contains(menu, "\"Owner\":true") {
		t.Fatal("membership leak")
	}
	call("", "switch", outsider.ID, false, 403)
	call(e.prefix(), "workspace", "", false, 401)
	if !strings.Contains(call("", "switch", e.ID, false, 200), e.prefix()+"/auth/oidc/login") {
		t.Fatal("target SSO bypass")
	}
	if !strings.Contains(call("", "switch", e.ID, true, 200), e.prefix()+"/\"") {
		t.Fatal("existing session not used")
	}
	var w struct{ Viewer Actor }
	if json.Unmarshal([]byte(call(e.prefix(), "workspace", "", true, 200)), &w) != nil || w.Viewer.Role != memberRole {
		t.Fatal("role inherited")
	}
	e.hub.access.data.Users[0].Disabled = true
	call("", "switch", e.ID, true, 403)
	call(e.prefix(), "workspace", "", true, 401)
	if strings.Contains(call("", "list", "", true, 200), "Other") {
		t.Fatal("disabled membership")
	}
}
func TestOrganizationsPostgres(t *testing.T) {
	h, s, k, dsn := scheduleFixture(t)
	if err := h.openOrganizations(t.Context()); err != nil {
		t.Fatal(err)
	}
	approveFixture(t, h, s)
	e := createOrg(t, h, "New team")
	b := e.hub
	if len(b.schedule.jobs) != 0 || len(b.machines) != 0 || b.records.centralID("first") == h.records.centralID("first") {
		t.Fatal("shared scheduler")
	}
	key := token(32)
	if b.register(digest(key)) != nil {
		t.Fatal("registration")
	}
	s.ID = digest(key)[:16]
	s.Tasks[0].Title = "Other task"
	organizationCall(t, h, e.prefix()+"/api/poll", key, s, 200)
	if b.machines[s.ID].heads["first"].Revision != 1 {
		t.Fatal("independent revision")
	}
	organizationCall(t, h, e.prefix()+"/api/jobs", h.admin, scheduleRequest{Op: "pause"}, 200)
	if !b.schedule.policy.Paused || h.schedule.policy.Paused {
		t.Fatal("policy leak")
	}
	organizationCall(t, h, e.prefix()+"/api/work", k, workPoll{Free: true}, 403)
	if len(organizationCall(t, h, e.prefix()+"/api/jobs", h.admin, scheduleRequest{}, 200).Body.Bytes()) == 0 {
		t.Fatal("jobs")
	}
	next := newHub(h.dir)
	if err := openRecords(t.Context(), next, dsn); err != nil {
		t.Fatal(err)
	}
	defer next.records.db.Close()
	if err := next.openOrganizations(t.Context()); err != nil {
		t.Fatal(err)
	}
	child := next.organizations.lookup(e.ID).hub
	if len(next.schedule.jobs) != 3 || len(child.schedule.jobs) != 0 || !child.schedule.policy.Paused || next.schedule.policy.Paused || child.machines[s.ID].heads["first"].Revision != 1 {
		t.Fatal("wrong records after restart")
	}
}
func TestOrganizationsRunnerScope(t *testing.T) {
	base := "https://hub.example/o/" + token(12)
	if !validHubURL(base) || !validHubURL("http://127.0.0.1:7411") || validHubURL("https://hub.example/other") || validHubURL(base+"/..") || validHubURL(base+"?x=1") {
		t.Fatal("Hub URL")
	}
	dir := directory(t)
	if bindRunnerOrganization(dir, base) != nil || bindRunnerOrganization(dir, base) != nil || bindRunnerOrganization(dir, "https://hub.example") == nil || bindRunnerOrganization(dir, "https://hub.example/o/"+token(12)) == nil {
		t.Fatal("reused Runner directory")
	}
	dir = directory(t)
	if writePrivate(filepath.Join(dir, "projects", "existing"), []byte("existing")) != nil || bindRunnerOrganization(dir, base) == nil {
		t.Fatal("reused projects")
	}
}
