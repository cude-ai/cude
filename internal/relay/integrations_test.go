package relay

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// All exchanges use in-process responses. No network or provider account is required.
type providerTransport func(*http.Request) string

func (f providerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	body := f(r)
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

const exampleGUID = "01234567-89ab-cdef-0123-456789abcdef"

func integrationFixture(t *testing.T) *hub {
	t.Helper()
	for _, p := range providers {
		t.Setenv("CUDE_"+strings.ToUpper(p)+"_CLIENT_ID", "demo-id")
		t.Setenv("CUDE_"+strings.ToUpper(p)+"_CLIENT_SECRET", "demo-private")
	}
	t.Setenv("CUDE_PUBLIC_URL", "https://hub.example")
	t.Setenv("CUDE_INFISICAL_REGION", "eu")
	t.Setenv("CUDE_AZURE_TENANT_ID", exampleGUID)
	t.Setenv("CUDE_CLOUDFLARE_SCOPES", "demo-zone-scope")
	return newHub(directory(t))
}
func apiCheck(t *testing.T, h *hub, path, key string, data any, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("POST", "https://hub.example/api/"+path, strings.NewReader(encoded(data)))
	r.Header.Set("Authorization", "Bearer "+key)
	r.Header.Set("Origin", "https://hub.example")
	w := httptest.NewRecorder()
	h.handler().ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s returned %d, expected %d", path, w.Code, status)
	}
	for _, private := range []string{"demo-private", "demo-access", "demo-refresh", "demo-verifier"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatal("Credential returned by API")
		}
	}
	return w
}
func TestProviderConnections(t *testing.T) {
	for _, p := range providers {
		t.Run(p, func(t *testing.T) {
			h := integrationFixture(t)
			b := h.integrations
			var challenge string
			hits := 0
			b.client.Transport = providerTransport(func(r *http.Request) string {
				hits++
				if r.Method == "POST" {
					if r.URL.String() != b.settings[p].exchange || (p != "figma" && r.Header.Get("Authorization") != "") {
						t.Fatal("Unexpected authentication destination")
					}
					if p == "infisical" {
						data, _ := io.ReadAll(r.Body)
						if r.URL.Host != "eu.infisical.com" || !strings.Contains(string(data), "demo-private") {
							t.Fatal("Missing identity")
						}
						return `{"accessToken":"demo-access","expiresIn":300}`
					}
					_ = r.ParseForm()
					if p == "figma" {
						id, secret, ok := r.BasicAuth()
						if !ok || id != "demo-id" || secret != "demo-private" || r.Form.Has("client_id") || r.URL.String() != "https://api.figma.com/v1/oauth/token" || r.Form.Get("grant_type") != "authorization_code" || len(r.Form) != 4 {
							t.Fatal("Figma token exchange must use client basic authentication and PKCE")
						}
					}
					sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
					if r.Form.Get("code") != "example-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge || r.Form.Get("redirect_uri") != b.settings[p].redirect || ((p == "gitlab" || p == "figma") != (r.Form.Get("client_secret") == "")) {
						t.Fatal("Invalid code exchange")
					}
					return `{"access_token":"demo-access","refresh_token":"demo-refresh","expires_in":3600}`
				}
				if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer demo-access" || !strings.HasPrefix(r.URL.String(), b.settings[p].api+"/") {
					t.Fatal("Resource request must be an authenticated GET")
				}
				switch r.URL.Path {
				case "/v1/files/ExampleKey123/meta":
					return `{"file":{"name":"Checkout","folder_name":"Mobile","thumbnail_url":"private-thumb","creator":{"handle":"private-user"}}}`
				case "/user/installations":
					return `{"installations":[{"id":123}]}`
				case "/user/installations/123/repositories":
					return `{"repositories":[{"id":21,"name":"catalog","owner":{"login":"demo"}}]}`
				case "/api/v4/projects":
					return `[{"id":21,"path":"catalog","namespace":{"full_path":"demo/team"}}]`
				case "/demo/_apis/projects":
					return `{"value":[{"id":"` + exampleGUID + `","name":"catalog"}]}`
				case "/client/v4/zones":
					return `{"success":true,"result":[{"id":"21","name":"catalog.example","account":{"name":"demo","id":"ac1"}}],"result_info":{"total_pages":1}}`
				case "/api/v1/projects":
					return `{"projects":[{"id":"21","name":"catalog","orgId":"demo"}]}`
				default:
					t.Fatalf("Unexpected resource route %s", r.URL.Path)
				}
				return ""
			})
			q := integrationRequest{Op: "connect", Provider: p, Org: "demo", Version: 1}
			apiCheck(t, h, "integrations", "other", q, 403)
			response := apiCheck(t, h, "integrations", h.admin, q, 200)
			if p != "infisical" {
				var view integrationView
				if json.Unmarshal(response.Body.Bytes(), &view) != nil {
					t.Fatal("Bad connection response")
				}
				redirect, _ := url.Parse(view.URL)
				params := redirect.Query()
				if p == "figma" && (redirect.Scheme != "https" || redirect.Host != "www.figma.com" || redirect.Path != "/oauth" || params.Get("scope") != "file_metadata:read" || params.Get("redirect_uri") != "https://hub.example/oauth/figma/callback") {
					t.Fatal("Unexpected Figma authorization request")
				}
				challenge = params.Get("code_challenge")
				if params.Get("code_challenge_method") != "S256" || challenge == "" || params.Get("scope") != b.settings[p].scope || params.Get("state") == "" || params.Get("client_id") != "demo-id" {
					t.Fatal("Missing PKCE or scope")
				}
				cookie := response.Result().Cookies()[0]
				if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
					t.Fatal("Unsafe callback cookie")
				}
				callback := func(state string, useCookie bool) int {
					req := httptest.NewRequest("GET", b.settings[p].redirect+"?code=example-code&state="+state, nil)
					if useCookie {
						req.AddCookie(cookie)
					}
					w := httptest.NewRecorder()
					h.handler().ServeHTTP(w, req)
					if w.Code == http.StatusSeeOther {
						location, err := w.Result().Location()
						if err != nil || location.Query().Get("page") != "integrations" || location.Query().Get("panel") != "development" || location.Query().Get("provider") != p || location.Query().Get("result") != "choose" {
							t.Fatal("OAuth must return to the correct development integration")
						}
					}
					return w.Code
				}
				if callback("invalid", true) != 400 || callback(params.Get("state"), false) != 400 || hits != 0 || callback(params.Get("state"), true) != 303 || callback(params.Get("state"), true) != 400 {
					t.Fatal("Invalid callback or replay accepted")
				}
			}
			if p == "figma" {
				if hits != 1 || len(b.data.Connections[p].Resources) != 0 || len(b.sources()) != 0 {
					t.Fatal("Sign-in must not list or grant files")
				}
				result := apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "addFile", Provider: p, Version: b.data.Version, FileKey: "ExampleKey123"}, 200)
				if strings.Contains(result.Body.String(), "ExampleKey123") || strings.Contains(result.Body.String(), "private-") || !strings.Contains(result.Body.String(), "Checkout") {
					t.Fatal("Unexpected Figma resource data")
				}
			}
			x := b.data.Connections[p]
			if len(x.Resources) != 1 || len(b.sources()) != 0 || x.Auth.Access != "demo-access" {
				t.Fatal("Connection must start without agent access")
			}
			apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "list"}, 200)
			q.Op = "grant"
			q.Version = b.data.Version
			q.Selected = []string{"unknown"}
			apiCheck(t, h, "integrations", h.admin, q, 409)
			q.Selected = []string{x.Resources[0].ID}
			apiCheck(t, h, "integrations", h.admin, q, 200)
			apiCheck(t, h, "integrations", h.admin, q, 409)
			if len(b.sources()) != 1 || strings.Contains(encoded(b.sources()), "demo-access") {
				t.Fatal("Unexpected agent context")
			}
			restored := newHub(h.dir)
			if restored.catalogErr != nil || len(restored.integrations.sources()) != 1 {
				t.Fatal("Failed to restore encrypted store")
			}
			raw, err := os.ReadFile(filepath.Join(h.dir, "integrations.bin"))
			if err != nil || strings.Contains(string(raw), "demo-access") {
				t.Fatal("Unprotected token")
			}
			q.Op = "disconnect"
			q.Version = b.data.Version
			apiCheck(t, h, "integrations", h.admin, q, 200)
			if len(b.sources()) != 0 || len(b.data.Connections) != 0 {
				t.Fatal("Grant persisted after disconnect")
			}
		})
	}
}
func TestResourceAPIsOnlyRead(t *testing.T) {
	h := integrationFixture(t)
	b := h.integrations
	b.client.Transport = providerTransport(func(*http.Request) string { t.Fatal("Unexpected remote operation"); return "" })
	for _, p := range providers {
		if _, e := b.call(context.Background(), b.settings[p].api+"/resource", "demo-access", "application/json", "{}", nil); e == nil {
			t.Fatal("Resource write allowed")
		}
		apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "start", Provider: p, Version: b.data.Version}, 409)
	}
	apiCheck(t, h, "dispatch", h.admin, map[string]string{}, 404)
	apiCheck(t, h, "action", h.admin, Action{Op: "pipeline"}, 400)
	apiCheck(t, h, "action", h.admin, Action{Op: "connected", Sources: []Source{{Name: "injected"}}}, 400)
	apiCheck(t, h, "integrations", h.admin, map[string]any{"Op": "grant", "Run": true}, 400)
}
func TestIntegrationStalenessRotationAndTamper(t *testing.T) {
	h := integrationFixture(t)
	b := h.integrations
	x := connection{Config: b.settings["gitlab"].fingerprint(), Auth: credentials{"demo-access", "demo-refresh", time.Now().Add(-time.Hour)}, selection: selection{Resources: []Resource{{"1", "demo", "old"}}, Selected: []string{"1"}, Checked: time.Now().Add(-25 * time.Hour)}}
	if b.put("gitlab", x, true) != nil || len(b.sources()) != 0 {
		t.Fatal("Stale metadata available")
	}
	b.client.Transport = providerTransport(func(r *http.Request) string {
		if r.Method == "POST" {
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "demo-refresh" {
				t.Fatal("Missing token rotation")
			}
			return `{"access_token":"replacement","refresh_token":"rotated","expires_in":3600}`
		}
		if r.Header.Get("Authorization") != "Bearer replacement" {
			t.Fatal("Old token reused")
		}
		return `[{"id":1,"path":"renamed","namespace":{"full_path":"demo"}},{"id":2,"path":"new","namespace":{"full_path":"demo"}}]`
	})
	if b.syncResources(context.Background(), "gitlab", x, false) != nil || len(b.sources()) != 0 || b.data.Connections["gitlab"].Auth.Refresh != "rotated" {
		t.Fatal("A renamed or new resource was shared automatically")
	}
	if os.WriteFile(filepath.Join(h.dir, "integrations.bin"), []byte("corrupt"), 0600) != nil || newHub(h.dir).catalogErr == nil {
		t.Fatal("Corrupt storage accepted")
	}
}
func TestConnectedProjectUsesOnlyApprovedMetadata(t *testing.T) {
	h := integrationFixture(t)
	b := h.integrations
	resources := []Resource{{"1", "demo", "api"}, {"2", "demo", "web"}, {"3", "demo", "private"}}
	x := connection{Config: b.settings["gitlab"].fingerprint(), Auth: credentials{Access: "demo-access"}, selection: selection{Resources: resources, Selected: []string{"1", "2"}, Checked: time.Now()}}
	if b.put("gitlab", x, true) != nil {
		t.Fatal("Store failed")
	}
	r := fixture(t)
	m := &machine{State: r.state, seen: time.Now()}
	h.machines[m.State.ID] = m
	action := Action{Machine: m.State.ID, Version: m.State.Version, Op: "connected", ResourceKeys: []string{"gitlab:3"}}
	apiCheck(t, h, "action", h.admin, action, 409)
	action.ResourceKeys = []string{"gitlab:1"}
	apiCheck(t, h, "action", h.admin, action, 200)
	if m.next == nil || len(m.next.Sources) != 1 || m.next.Sources[0].Name != "api" || strings.Contains(encoded(m.next), "demo-access") {
		t.Fatal("Incorrect project metadata")
	}
	if err := r.apply(context.Background(), *m.next); err != nil {
		t.Fatal(err)
	}
	if r.state.Plan.Kind != "connected" || len(r.state.Plan.Evidence.Tools) != 0 || len(r.state.Plan.Roles) != 2 {
		t.Fatal("Connected setup must skip CLI exploration")
	}
	m.State = r.state
	m.next = nil
	action = Action{Op: "install", CatalogVersion: h.catalog.Version, Machine: m.State.ID, Version: m.State.Version, PlanID: r.state.Plan.ID, Text: "Example", Steps: []string{"Developer"}}
	apiCheck(t, h, "action", h.admin, action, 400)
	action.Steps = nil
	action.WorkflowID = "planned"
	action.WorkflowRevision = 1
	apiCheck(t, h, "action", h.admin, action, 200)
	if e := r.apply(context.Background(), *m.next); e != nil {
		t.Fatal(e)
	}
	if r.state.Phase != "active" || len(r.state.Plan.Roles) != 3 || r.state.Plan.Workflow.ID != "planned" {
		t.Fatal("Configured development steps were lost")
	}
	if _, err := os.Stat(filepath.Join(r.state.Path, "index.mjs")); !os.IsNotExist(err) {
		t.Fatal("External checkout or template created")
	}
	if err := b.put("gitlab", connection{}, true); err != nil || len(forProject(b.sources(), r.state.Plan.ResourceKeys)) != 0 {
		t.Fatal("Revoked data remained visible")
	}
}

func TestDevelopmentStagesUseProjectMetadata(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	checked := strings.Replace(actor, `prompt=$(/bin/cat)`, `prompt=$(/bin/cat)
test -z "${CUDE_GITHUB_CLIENT_SECRET:-}" || exit 4
case "$prompt" in *'connected_resources'*'catalog-api'*) :;; *) exit 5;; esac
case "$prompt" in *'demo-access'*|*'hidden-project'*) exit 7;; esac`, 1)
	fake(t, bin, "codex", checked)
	t.Setenv("CUDE_GITHUB_CLIENT_SECRET", "demo-private")
	t.Setenv("PATH", bin)
	all := []Source{{"github", "sample", "catalog-api", "github:1"}, {"github", "sample", "hidden-project", "github:2"}, {"cloudflare", "sample", "demo.example", "cloudflare:1"}}
	rows := forProject(all, []string{"github:1", "cloudflare:1"})
	must(t, r, Action{Op: "connected", Sources: rows})
	must(t, r, Action{Op: "install", Text: "Catalog", Sources: rows})
	must(t, r, Action{Op: "planTasks", Choice: "codex", Text: "Add search", Sources: rows})
	must(t, r, Action{Op: "idea", Choice: "0"})
	must(t, r, Action{Op: "task", TaskID: r.state.Tasks[0].ID, Choice: "codex", Sources: rows})
	task := r.state.Tasks[0]
	if task.Status != "review" || task.File != "" || len(task.Results) != 3 || r.sources != nil {
		t.Fatal("Expected a complete local draft awaiting human review")
	}
	for i, step := range r.state.Plan.Roles {
		if task.Results[i].Role != r.state.Plan.step(step).Name {
			t.Fatal("Incorrect development order")
		}
	}
	clean(t, r)
}

func TestRemovalBeforeDelivery(t *testing.T) {
	h := integrationFixture(t)
	secret := token(32)
	hash := digest(secret)
	if h.register(hash) != nil {
		t.Fatal("Could not register runner")
	}
	s := State{ID: hash[:16], Name: "test", Platform: "demo", SupportsIntegrations: true, SupportsWorkflows: true, Phase: "choose", Version: 1}
	apiCheck(t, h, "poll", secret, s, 200)
	b := h.integrations
	x := connection{Config: b.settings["gitlab"].fingerprint(), Auth: credentials{Access: "demo-access"}, selection: selection{Resources: []Resource{{"1", "demo", "private-name"}}, Selected: []string{"1"}, Checked: time.Now()}}
	if b.put("gitlab", x, true) != nil {
		t.Fatal("Store failed")
	}
	apiCheck(t, h, "action", h.admin, Action{Machine: s.ID, Op: "connected", Version: s.Version, ResourceKeys: []string{"gitlab:1"}}, 200)
	apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "disconnect", Version: b.data.Version, Provider: "gitlab"}, 200)
	res := apiCheck(t, h, "poll", secret, s, 200)
	if strings.Contains(res.Body.String(), "private-name") {
		t.Fatal("Revoked context delivered to runner")
	}
}

func TestIntegrationBrandFiles(t *testing.T) {
	handler := integrationFixture(t).handler()
	for _, file := range []string{"github.svg", "github-dark.svg", "gitlab.svg", "azure.svg", "cloudflare.svg", "figma.svg", "infisical.svg", "infisical-dark.svg", "claude.svg", "openai.svg", "openai-dark.svg", "gemini.png", "opencode.svg", "opencode-dark.svg"} {
		req := httptest.NewRequest(http.MethodGet, "/brands/"+file, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		mime := "image/svg+xml"
		if strings.HasSuffix(file, ".png") {
			mime = "image/png"
		}
		if w.Code != http.StatusOK || w.Body.Len() == 0 || !strings.HasPrefix(w.Header().Get("Content-Type"), mime) {
			t.Errorf("Invalid embedded brand file %s (status %d, type %s)", file, w.Code, w.Header().Get("Content-Type"))
		}
	}
}
