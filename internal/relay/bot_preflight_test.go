package relay

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type botTransport func(*http.Request) *http.Response

func (f botTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func botResponse(code int, data any) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(encoded(data)))}
}

const labTestSecret = "synthetic-project-token"
const appTestSecret = "temporary-installation-token"

type botFixture struct {
	status                 func(*http.Request) *http.Response
	destinations           int
	h                      *hub
	cfg                    botConfig
	args                   gitPreflightInput
	key                    *rsa.PrivateKey
	failure                string
	calls, issued, revoked int
}

func mockBot(t *testing.T, provider string) *botFixture {
	t.Helper()
	h, s, _, _, _, _ := mockPlanProvider(t, provider)
	rev := s.Tasks[0].ApprovedRevision
	p, _, e := s.gitCandidate("first", "one", 1, rev)
	if e != nil {
		t.Fatal(e)
	}
	f := &botFixture{h: h, cfg: botConfig{botIdentity: botIdentity{botScope: botScope{"runner", "first", provider + ":1"}, Branch: "main"}}, args: gitPreflightInput{taskInput: taskInput{boardInput: boardInput{machineInput{"runner"}, "first"}, Task: "one"}, Version: 1, Revision: rev, Fingerprint: p.Fingerprint}}
	if provider == "github" {
		f.key, e = rsa.GenerateKey(rand.Reader, 2048)
		if e != nil {
			t.Fatal(e)
		}
		f.cfg.AppID, f.cfg.InstallationID, f.cfg.OwnerID = 7, 12, 8
		f.cfg.Secret = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(f.key)}))
	} else {
		f.cfg.UserID, f.cfg.TokenID, f.cfg.Secret = 21, 22, labTestSecret
	}
	c := h.integrations.client
	source := c.Transport
	c.Transport = botTransport(func(r *http.Request) *http.Response {
		if r.Header.Get("Authorization") == "Bearer demo-access" {
			res, err := source.RoundTrip(r)
			if err != nil {
				t.Fatal(err)
			}
			return res
		}
		f.calls++
		if r.URL.Scheme != "https" || r.URL.User != nil || r.Header.Get("Cookie") != "" {
			t.Fatal("untrusted request")
		}
		if provider == "github" {
			return f.github(t, r)
		}
		return f.gitlab(t, r)
	})
	t.Cleanup(func() { h.bots.drop(func(botScope) bool { return true }) })
	return f
}
func (f *botFixture) verifyAssertion(t *testing.T, v string) {
	t.Helper()
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		t.Fatal("missing assertion")
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Iss      string
		Exp, Iat int64
	}
	now := time.Now().Unix()
	if err != nil || json.Unmarshal(data, &claims) != nil || claims.Iss != "7" || claims.Iat > now || claims.Exp < now || claims.Exp > now+600 {
		t.Fatal("invalid assertions")
	}
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || rsa.VerifyPKCS1v15(&f.key.PublicKey, crypto.SHA256, hash[:], sig) != nil {
		t.Fatal("invalid signature")
	}
}
func (f *botFixture) github(t *testing.T, r *http.Request) *http.Response {
	if r.URL.Host != "api.github.com" || r.Header.Get("PRIVATE-TOKEN") != "" {
		t.Fatal("wrong github host or principal")
	}
	auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if strings.HasPrefix(r.URL.Path, "/app/") {
		f.verifyAssertion(t, auth)
	} else if auth != appTestSecret {
		t.Fatal("unexpected installation token")
	}
	perms := fields{"contents": "read", "metadata": "read"}
	if f.status != nil {
		if f.failure != "missing install permission" {
			perms["pull_requests"] = "read"
		}
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/repos/") {
			if res := f.status(r); res != nil {
				return res
			}
		}
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /app/installations/12":
		data := fields{"id": 12, "app_id": 7, "account": fields{"id": 8}, "suspended_at": nil, "repository_selection": "selected", "permissions": perms}
		switch f.failure {
		case "wrong app":
			data["app_id"] = 11
		case "suspended":
			data["suspended_at"] = "yesterday"
		case "all repositories":
			data["repository_selection"] = "all"
		case "write permission":
			perms["contents"] = "write"
		}
		return botResponse(200, data)
	case "POST /app/installations/12/access_tokens":
		var req fields
		want := `{"permissions":{"contents":"read"},"repository_ids":[1]}`
		if f.status != nil {
			want = `{"permissions":{"contents":"read","pull_requests":"read"},"repository_ids":[1]}`
		}
		if f.failure == "missing token permission" {
			delete(perms, "pull_requests")
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || encoded(req) != want {
			t.Fatal("not restricted to one read-only repository")
		}
		f.issued++
		until := time.Now().UTC().Add(time.Hour)
		if f.failure == "expired" {
			until = time.Now().Add(-time.Minute)
		}
		if f.failure == "token permissions" {
			perms["actions"] = "write"
		}
		if f.failure == "revoked binding" {
			if err := f.h.removeBot(f.cfg.botScope); err != nil {
				t.Fatal(err)
			}
		}
		return botResponse(201, fields{"token": appTestSecret, "expires_at": until, "permissions": perms})
	case "DELETE /installation/token":
		f.revoked++
		if f.failure == "revoke failure" {
			return botResponse(403, fields{"message": appTestSecret})
		}
		return botResponse(204, nil)
	case "GET /installation/repositories":
		repo := fields{"id": 1, "full_name": "sandbox/repo", "owner": fields{"id": 8, "login": "sandbox"}, "archived": false, "disabled": false}
		if f.failure == "wrong repo" {
			repo["id"] = 7
		}
		if f.failure == "transfer" {
			repo["owner"] = fields{"id": 11, "login": "sandbox"}
		}
		return botResponse(200, fields{"total_count": 1, "repositories": []fields{repo}})
	case "GET /repos/sandbox/repo/rules/branches/main":
		rules := []fields{{"type": "pull_request", "parameters": fields{"required_approving_review_count": 1, "dismiss_stale_reviews_on_push": true, "require_last_push_approval": f.failure != "self review"}}}
		if f.failure != "force push" {
			rules = append(rules, fields{"type": "non_fast_forward"})
		}
		return botResponse(200, rules)
	}
	return f.branch(t, r, "/repos/sandbox/repo/branches/")
}
func (f *botFixture) gitlab(t *testing.T, r *http.Request) *http.Response {
	if r.URL.Host != "gitlab.com" || r.Method != "GET" || r.Header.Get("PRIVATE-TOKEN") != labTestSecret || r.Header.Get("Authorization") != "" {
		t.Fatal("unexpected gitlab request or credentials")
	}
	if f.status != nil {
		if res := f.status(r); res != nil {
			return res
		}
	}
	switch r.URL.RequestURI() {
	case "/api/v4/personal_access_tokens/self":
		token := fields{"id": 22, "user_id": 21, "active": true, "revoked": false, "scopes": []string{"read_api"}, "expires_at": time.Now().UTC().AddDate(0, 0, 5).Format("2006-01-02")}
		switch f.failure {
		case "expired":
			token["expires_at"] = "2000-01-01"
		case "rotated":
			token["id"] = 4
		case "token permissions":
			token["scopes"] = []string{"read_api", "write_repository"}
		case "remote error":
			return botResponse(401, fields{"message": labTestSecret})
		case "redirect":
			res := botResponse(302, nil)
			res.Header.Set("Location", "https://wrong.example/test")
			return res
		}
		return botResponse(200, token)
	case "/api/v4/user":
		return botResponse(200, fields{"id": 21, "state": "active", "bot": f.failure != "human", "username": "project_1_bot_a"})
	case "/api/v4/projects/1":
		level := 20
		if f.failure == "maintainer" {
			level = 40
		}
		return botResponse(200, fields{"id": 1, "archived": false, "permissions": fields{"project_access": fields{"access_level": level}, "group_access": nil}})
	case "/api/v4/projects/1/protected_branches?per_page=100":
		rules := []fields{{"name": "main", "allow_force_push": f.failure == "force push", "push_access_levels": []fields{{"access_level": 0}}}}
		if f.failure == "overlap" {
			rules = append(rules, fields{"name": "m*", "allow_force_push": false, "push_access_levels": []fields{{"access_level": 30}}})
		}
		res := botResponse(200, rules)
		if f.failure == "partial" {
			res.Header.Set("X-Next-Page", "2")
		}
		return res
	case "/api/v4/projects/1/approvals":
		return botResponse(200, fields{"merge_requests_author_approval": f.failure == "self review", "reset_approvals_on_push": true, "disable_overriding_approvers_per_merge_request": true, "merge_requests_disable_committers_approval": true})
	case "/api/v4/projects/1/approval_rules?per_page=100":
		return botResponse(200, []fields{{"rule_type": "regular", "approvals_required": 1, "applies_to_all_protected_branches": f.failure != "missing reviews"}})
	}
	return f.branch(t, r, "/api/v4/projects/1/repository/branches/")
}
func (f *botFixture) branch(t *testing.T, r *http.Request, prefix string) *http.Response {
	if r.Method != "GET" || !strings.HasPrefix(r.URL.Path, prefix) {
		t.Fatal("unexpected repository operation")
	}
	name := strings.TrimPrefix(r.URL.Path, prefix)
	sha := strings.Repeat("a", 40)
	if name != "main" {
		if !strings.HasPrefix(name, "cude/") {
			t.Fatal("unexpected branch")
		}
		if f.failure == "stale grant" {
			f.h.integrations.generation.Add(1)
		}
		if f.failure == "rate limit" {
			return botResponse(429, nil)
		}
		if f.failure == "diverged feature" && strings.Contains(name, "/feature/") {
			sha = strings.Repeat("c", 40)
		} else if f.failure != "collision" {
			return botResponse(404, nil)
		}
	} else if f.destinations++; f.failure == "moved" || f.failure == "moved late" && f.destinations%2 == 0 {
		sha = strings.Repeat("b", 40)
	}
	return botResponse(200, fields{"name": name, "commit": fields{"sha": sha, "id": sha}, "protected": f.failure != "unprotected", "can_push": false})
}

func TestBotPreflight(t *testing.T) {
	for _, provider := range []string{"github", "gitlab"} {
		t.Run(provider, func(t *testing.T) {
			f := mockBot(t, provider)
			h := f.h
			if _, err := h.setBot(f.cfg); err != nil {
				t.Fatal(err)
			}
			check := func(q gitPreflightInput) (any, error) { return h.gitPreflight(t.Context(), q, localAdmin, "") }
			stale := f.args
			stale.Fingerprint = digest("stale")
			if _, e := check(stale); e == nil || f.calls != 0 {
				t.Fatal("stale plan reached provider")
			}
			out, e := check(f.args)
			if e != nil {
				t.Fatal(e)
			}
			report := out.(botReport)
			if report.WritesEnabled || report.Source != "not-found" || report.ReviewCount != 1 || report.Fingerprint != f.args.Fingerprint {
				t.Fatal("incomplete evidence")
			}
			failures := []string{"expired", "token permissions", "force push", "self review", "unprotected", "collision", "rate limit", "moved", "moved late", "stale grant"}
			if provider == "github" {
				failures = append(failures, "suspended", "wrong app", "all repositories", "write permission", "transfer", "wrong repo", "revoke failure", "revoked binding")
			} else {
				failures = append(failures, "rotated", "human", "maintainer", "overlap", "missing reviews", "partial", "remote error", "redirect")
			}
			for _, failure := range failures {
				f.destinations = 0
				f.failure = failure
				v, err := check(f.args)
				if v != nil || err == nil || strings.Contains(err.Error(), appTestSecret) || strings.Contains(err.Error(), labTestSecret) {
					t.Fatal("unsafe or leaking result for", failure)
				}
				if failure == "revoke failure" && err != errBotRevoke {
					t.Fatal("cleanup failure suppressed")
				}
			}
			if provider == "github" && (f.issued == 0 || f.issued != f.revoked) {
				t.Fatal("token cleanup missing")
			}
			if strings.Contains(encoded(h.access.recent()), "token") {
				t.Fatal("credential in activity")
			}
		})
	}
}

func TestBotContainerSocket(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("The bundled Hub container runs on Linux.")
	}
	f := mockBot(t, "gitlab")
	h := f.h
	dir, e := os.MkdirTemp("", "cude-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "control.sock")
	srv, e := h.startBotControl(path)
	if e != nil {
		t.Fatal(e)
	}
	defer srv.Close()
	if info, e := os.Stat(path); e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("socket permissions")
	}
	run := func(op, input string, ok bool) string {
		var buf bytes.Buffer
		err := runBotControl(path, op, strings.NewReader(input), &buf)
		if (err == nil) != ok || strings.Contains(buf.String(), labTestSecret) || err != nil && strings.Contains(err.Error(), labTestSecret) {
			t.Fatal("control result", op, err)
		}
		return buf.String()
	}

	run("list", "", true)
	run("set", encoded(f.cfg), true)
	run("check", encoded(f.args), true)
	setupStatus(t, f, false)
	run("status", encoded(gitStatusInput{f.args, statusTestHead}), true)
	run("remove", encoded(f.cfg.botScope), true)
	run("set", strings.Repeat("x", botInputLimit+5), false)
}

func TestBotControlAndMCP(t *testing.T) {
	f := mockBot(t, "gitlab")
	h := f.h
	run := func(op, input string, ok bool) string {
		v, err := h.botCommand(t.Context(), op, strings.NewReader(input))
		if (err == nil) != ok || strings.Contains(encoded(v), labTestSecret) || err != nil && strings.Contains(err.Error(), labTestSecret) {
			t.Fatal("bot command", op, err)
		}
		return encoded(v) + "\n"
	}
	bad := f.cfg
	bad.Repository = "gitlab:2"
	run("set", encoded(bad), false)
	run("set", encoded(f.cfg)+"{}", false)
	run("set", encoded(f.cfg), true)
	if !strings.Contains(run("list", "", true), `"tokenId":22`) {
		t.Fatal("binding not listed")
	}
	if !strings.Contains(run("check", encoded(f.args), true), "gitlab-project-bot:21") {
		t.Fatal("check failed")
	}
	handler := h.handler()
	for _, scope := range []string{"read", "work", "manage"} {
		access := mintMCP(t, h, scope)
		listed := rpc(t, handler, access.Secret, "", "tools/list", fields{}, 200)
		if strings.Contains(listed, "cude_git_preflight") != (scope == "manage") || strings.Contains(listed, "bot_control") {
			t.Fatal("wrong tools exposed")
		}
		body := rpc(t, handler, access.Secret, "", "tools/call", fields{"name": "cude_git_preflight", "arguments": f.args}, 200)
		if strings.Contains(body, labTestSecret) || strings.Contains(body, "structuredContent") != (scope == "manage") {
			t.Fatal("unsafe tool response", scope)
		}
	}
	if !strings.Contains(encoded(h.access.recent()), "MCP · ") || strings.Contains(encoded(h.access.recent()), labTestSecret) {
		t.Fatal("missing audit or leaked token")
	}
	current, e := h.bots.acquire(f.cfg.botScope, "main")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = h.bots.acquire(f.cfg.botScope, "main"); e != botBusy {
		t.Fatal("second check admitted")
	}
	run("set", encoded(f.cfg), true)
	if h.bots.current(current) {
		t.Fatal("old credential remained active")
	}
	run("remove", encoded(f.cfg.botScope), true)
	run("check", encoded(f.args), false)
	if run("list", "", true) != "[]\n" {
		t.Fatal("removal failed")
	}
	run("set", encoded(f.cfg), true)
	if e = h.integrations.put("gitlab", connection{}, true); e != nil || len(h.bots.list()) != 0 {
		t.Fatal("grant revocation")
	}
}

func TestBotSharedTarget(t *testing.T) {
	f := mockBot(t, "gitlab")
	h := f.h
	m := h.machines["runner"]
	m.State.Plan.Branching = "feature"
	m.State.Plan.Features = []Feature{{ID: "scope", Revision: 1, FeatureDraft: FeatureDraft{TaskIDs: []string{"one"}}}}
	p, _, e := m.State.gitCandidate("first", "one", f.args.Version, f.args.Revision)
	if e != nil {
		t.Fatal(e)
	}
	f.args.Fingerprint = p.Fingerprint
	if _, e = h.setBot(f.cfg); e != nil {
		t.Fatal(e)
	}
	out, e := h.gitPreflight(t.Context(), f.args, localAdmin, "")
	if e != nil || out.(botReport).Intermediate != "not-found" {
		t.Fatal("missing feature target", e)
	}
	f.failure = "diverged feature"
	if _, e = h.gitPreflight(t.Context(), f.args, localAdmin, ""); e != errBotCollision {
		t.Fatal("feature branch conflict missed")
	}
	calls := f.calls
	h.bots.bindings[f.cfg.botScope].status.Expires = time.Now().Add(-time.Minute)
	if _, e = h.gitPreflight(t.Context(), f.args, localAdmin, ""); e != botUnavailable || f.calls != calls {
		t.Fatal("expired binding reached provider")
	}
}
