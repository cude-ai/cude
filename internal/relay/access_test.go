package relay

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (a *accessStore) admit(cfg loginConfig, id, email, name string) string {
	return a.admitLogin(loginAttempt{Epoch: a.loginEpoch, Config: cfg, Expires: time.Now().Add(time.Minute)}, id, email, name)
}
func sessionCall(h *hub, path, raw, id, origin string, data any) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", h.access.origin+"/api/"+path, strings.NewReader(encoded(data)))
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	r.Header.Set("X-Cude-Request", "workspace")
	r.Header.Set("X-Cude-User", id)
	r.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	h.handler().ServeHTTP(w, r)
	return w
}
func TestOIDCAuthorization(t *testing.T) { exerciseOIDC(t, false) }
func TestHostedSingleSignOn(t *testing.T) {
	if os.Getenv("CUDE_TEST_SSO_BROWSER") != "1" {
		t.Skip("Set CUDE_TEST_SSO_BROWSER to exercise the browser")
	}
	exerciseOIDC(t, true)
}
func exerciseOIDC(t *testing.T, browser bool) {
	t.Setenv("CUDE_PUBLIC_URL", "")
	h := newHub(directory(t))
	a := h.access
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	var issuer, secondCallback string
	validCallback := func(uri string) bool {
		return uri == a.redirect() || (secondCallback != "" && uri == secondCallback)
	}
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/authorize":
			q := r.URL.Query()
			if !validCallback(q.Get("redirect_uri")) {
				w.WriteHeader(400)
				return
			}
			code := "ok:" + q.Get("nonce") + ":" + q.Get("code_challenge")
			http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"state": {q.Get("state")}, "code": {code}}.Encode(), 303)
		case "/keys":
			json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kty": "RSA", "alg": "RS256", "kid": "one", "use": "sig", "n": b64(key.N.Bytes()), "e": "AQAB"}}})
		case "/token":
			user, password, _ := r.BasicAuth()
			parts := strings.Split(r.FormValue("code"), ":")
			challenge := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if len(parts) != 3 || parts[2] != b64(challenge[:]) || user != "client" || password != "fixture-value" || !validCallback(r.FormValue("redirect_uri")) {
				w.WriteHeader(400)
				return
			}
			claims := map[string]any{"iss": issuer, "sub": "alice", "name": "Alice Example", "aud": "client", "nonce": parts[1], "email": "alice@example.org", "email_verified": true, "iat": time.Now().Unix(), "exp": time.Now().Unix() + 300}
			switch parts[0] {
			case "bad-hash":
				claims["at_hash"] = "mismatch"
			case "ok":
				hash := sha256.Sum256([]byte("synthetic"))
				claims["at_hash"] = b64(hash[:16])
			case "party":
				claims["azp"] = "other"
			case "nonce":
				claims["nonce"] = "wrong"
			case "email":
				claims["email_verified"] = false
			case "audience":
				claims["aud"] = "another"
			case "expired":
				claims["exp"] = time.Now().Unix() - 10
			case "issuer":
				claims["iss"] = "https://other.invalid"
			case "other":
				claims["sub"] = "other"
			}
			signed := b64([]byte(`{"alg":"RS256","kid":"one"}`)) + "." + b64([]byte(encoded(claims)))
			sum := sha256.Sum256([]byte(signed))
			sig, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
			if e != nil {
				t.Error(e)
				return
			}
			if parts[0] == "signature" {
				sig[0] ^= 1
			}
			json.NewEncoder(w).Encode(map[string]any{"id_token": signed + "." + b64(sig), "access_token": "synthetic", "token_type": "Bearer"})
		default:
			w.WriteHeader(404)
		}
	}))
	defer provider.Close()
	issuer = provider.URL
	a.client.Transport = provider.Client().Transport
	if browser {
		if err := h.openOrganizations(t.Context()); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(h.handler())
		defer server.Close()
		a.configure(server.URL)
		second := createOrg(t, h, "Southwind")
		second.hub.access.client.Transport = provider.Client().Transport
		secondCallback = second.hub.access.redirect()
		settings := second.prefix() + "/api/settings"
		organizationCall(t, h, settings, h.admin, accessRequest{Op: "save", Panel: "sso", Version: 1, Issuer: issuer, ClientID: "client", Secret: "fixture-value", Enabled: true}, 200)
		organizationCall(t, h, settings, h.admin, accessRequest{Op: "invite", Panel: "invitations", Version: 2, Email: "alice@example.org", Role: memberRole}, 200)
		fp := sha256.Sum256(provider.Certificate().RawSubjectPublicKeyInfo)
		cmd := exec.Command("node", "../../scripts/test-oidc-browser.cjs")
		cmd.Stdin = strings.NewReader(encoded(map[string]string{"root": server.URL, "other": second.prefix(), "admin": h.admin, "issuer": issuer, "fingerprint": base64.StdEncoding.EncodeToString(fp[:])}))
		if output, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("browser check failed: %s", output)
		} else {
			t.Log(string(output))
		}
		return
	}
	a.configure("https://hub.example")
	save := accessRequest{Op: "save", Panel: "sso", Version: 1, Issuer: issuer, ClientID: "client", Secret: "fixture-value", Enabled: true}
	response := apiCheck(t, h, "settings", h.admin, save, 200)
	if strings.Contains(response.Body.String(), "fixture-value") {
		t.Fatal("secret in response")
	}
	flow := func(test string) string {
		t.Helper()
		start := httptest.NewRecorder()
		h.handler().ServeHTTP(start, httptest.NewRequest("GET", a.origin+"/auth/oidc/login", nil))
		u, _ := url.Parse(start.Header().Get("Location"))
		q := u.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("redirect_uri") != a.redirect() {
			t.Fatal("authorization parameters")
		}
		cb := a.redirect() + "?" + url.Values{"state": {q.Get("state")}, "code": {test + ":" + q.Get("nonce") + ":" + q.Get("code_challenge")}}.Encode()
		invoke := func(cookie bool) string {
			r := httptest.NewRequest("GET", cb, nil)
			if cookie {
				r.AddCookie(start.Result().Cookies()[0])
			}
			w := httptest.NewRecorder()
			h.handler().ServeHTTP(w, r)
			if w.Code != 303 || strings.Contains(w.Header().Get("Location"), "code=") {
				t.Fatal("invalid callback response")
			}
			for _, c := range w.Result().Cookies() {
				if c.Name == sessionCookie {
					if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
						t.Fatal("cookie flags")
					}
					return c.Value
				}
			}
			return ""
		}
		if invoke(false) != "" {
			t.Fatal("unbound flow")
		}
		raw := invoke(true)
		if invoke(true) != "" {
			t.Fatal("replay")
		}
		return raw
	}
	if flow("ok") != "" {
		t.Fatal("uninvited access")
	}
	invite := accessRequest{Op: "invite", Panel: "invitations", Version: 2, Email: "ALICE@example.org", Role: memberRole}
	apiCheck(t, h, "settings", h.admin, invite, 200)
	for _, bad := range []string{"bad-hash", "party", "nonce", "email", "audience", "expired", "issuer", "signature"} {
		if flow(bad) != "" || a.data.Invitations[0].Status != "Pending" {
			t.Fatalf("invalid %s accepted", bad)
		}
	}
	raw := flow("ok")
	if raw == "" || len(a.data.Users) != 1 || a.data.Invitations[0].Status != "Accepted" {
		t.Fatal("admission")
	}
	if flow("other") != "" {
		t.Fatal("subject substitution")
	}
	id := a.data.Users[0].ID
	if sessionCall(h, "workspace", raw, id, "https://other.invalid", nil).Code != 401 || sessionCall(h, "settings", raw, id, a.origin, invite).Code != 403 || sessionCall(h, "code", raw, "different", a.origin, nil).Code != 401 {
		t.Fatal("session boundary")
	}
	out := sessionCall(h, "workspace", raw, id, a.origin, nil)
	if out.Code != 200 || !strings.Contains(out.Body.String(), "Alice Example") || strings.Contains(out.Body.String(), save.Secret) {
		t.Fatal("workspace viewer")
	}
	if sessionCall(h, "logout", raw, id, a.origin, nil).Code != 200 || sessionCall(h, "workspace", raw, id, a.origin, nil).Code != 401 {
		t.Fatal("logout")
	}
	raw = flow("ok")
	apiCheck(t, h, "settings", h.admin, accessRequest{Panel: "users", Op: "disable", ID: id, Version: a.data.Version}, 200)
	if raw == "" || sessionCall(h, "workspace", raw, id, a.origin, nil).Code != 401 || flow("ok") != "" {
		t.Fatal("suspension")
	}
	apiCheck(t, h, "settings", h.admin, accessRequest{Panel: "users", Op: "enable", ID: id, Version: a.data.Version}, 200)
	if flow("ok") == "" {
		t.Fatal("restored account")
	}
	b, e := os.ReadFile(filepath.Join(h.dir, "identity.bin"))
	if e != nil || strings.Contains(string(b), save.Secret) || strings.Contains(string(b), invite.Email) {
		t.Fatal("identity storage")
	}
	h2 := newHub(h.dir)
	if h2.catalogErr != nil || h2.access.data.Config.Secret != save.Secret || len(h2.access.data.Users) != 1 || len(h2.access.sessions) != 0 {
		t.Fatal("restart")
	}
	save.Secret = ""
	save.Version = a.data.Version
	save.Enabled = false
	apiCheck(t, h, "settings", h.admin, save, 200)
	if len(a.sessions) != 0 || a.data.Config.Secret != "fixture-value" {
		t.Fatal("disable and secret retention")
	}
}
func TestInvitationAndActivityBoundaries(t *testing.T) {
	h := newHub(directory(t))
	a := h.access
	cfg := loginConfig{Enabled: true}
	a.data.Config = cfg
	invite := accessRequest{Op: "invite", Panel: "invitations", Email: "dev@example.org", Role: adminRole, Version: 1}
	apiCheck(t, h, "settings", h.admin, invite, 200)
	apiCheck(t, h, "settings", h.admin, invite, 409)
	invite.Version++
	apiCheck(t, h, "settings", h.admin, invite, 409)
	v := a.data.Invitations[0]
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "revoke", Panel: "invitations", Version: a.data.Version, ID: v.ID}, 200)
	if a.admit(cfg, "id", v.Email, "Dev") != "" {
		t.Fatal("revoked")
	}
	invite.Version = a.data.Version
	apiCheck(t, h, "settings", h.admin, invite, 200)
	a.data.Invitations[0].Expires = time.Now().Add(-time.Hour)
	if a.admit(cfg, "id", v.Email, "Dev") != "" {
		t.Fatal("expired")
	}
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "renew", Panel: "invitations", Version: a.data.Version, ID: a.data.Invitations[0].ID}, 200)
	raw := a.admit(cfg, "id", v.Email, "Dev")
	if raw == "" {
		t.Fatal("renewal")
	}
	key := token(32)
	hash := digest(key)
	if err := h.register(hash); err != nil {
		t.Fatal(err)
	}
	s := State{ID: hash[:16], Version: 1, SupportsWorkflows: true}
	apiCheck(t, h, "poll", key, s, 200)
	act := Action{Machine: s.ID, Op: "ready", Choice: "api", Version: 1, AuditRef: "forged"}
	if sessionCall(h, "action", raw, "id", a.origin, act).Code != 400 {
		t.Fatal("forged actor")
	}
	act.AuditRef = ""
	if sessionCall(h, "action", raw, "id", a.origin, act).Code != 200 {
		t.Fatal("dispatch")
	}
	var reply response
	w := apiCheck(t, h, "poll", key, s, 200)
	if json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Command == nil || reply.Command.AuditRef == "" || strings.Contains(w.Body.String(), v.Email) {
		t.Fatal("runner attribution")
	}
	r := runner{state: s, auditRef: reply.Command.AuditRef}
	r.message("Action finished")
	r.state.Events = append(r.state.Events, Event{Text: "Historical", Actor: &localAdmin})
	apiCheck(t, h, "poll", key, r.state, 200)
	var list []machine
	result := apiCheck(t, h, "list", h.admin, nil, 200)
	if json.Unmarshal(result.Body.Bytes(), &list) != nil || len(list) != 1 {
		t.Fatal("machine view")
	}
	events := list[0].State.Events
	if events[0].Actor == nil || events[0].Actor.Email != v.Email || events[1].Actor != nil || events[0].AuditRef != "" {
		t.Fatal("event actor resolution")
	}
	if a.readEvents("another-machine", r.state.Events)[0].Actor != nil {
		t.Fatal("cross-machine replay")
	}
	if newHub(h.dir).access.readEvents(s.ID, r.state.Events)[0].Actor == nil {
		t.Fatal("lost activity after restart")
	}
	if sessionCall(h, "settings", raw, "id", a.origin, accessRequest{Panel: "users", Op: "disable", ID: "id", Version: a.data.Version}).Code != 409 {
		t.Fatal("self suspension")
	}
}

func TestAccessRecoveryAndExpiry(t *testing.T) {
	h := newHub(directory(t))
	a := h.access
	a.configure("https://team.example")
	if validIssuer("http://id.example") || validIssuer("https://user@id.example") || validIssuer("https://id.example?key=value") || validOrigin("http://public.example") {
		t.Fatal("unsafe issuer or origin")
	}
	cfg := loginConfig{Enabled: true, Issuer: "https://identity.example", ClientID: "app", Secret: "retained"}
	a.data.Config = cfg
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "invite", Panel: "invitations", Version: 1, Email: "member@example.org", Role: memberRole}, 200)
	raw := a.admit(cfg, "one", "member@example.org", "User")
	if raw == "" {
		t.Fatal("no session")
	}
	if sessionCall(h, "action", raw, "one", a.origin, Action{Op: "verification", Choice: "strict"}).Code != http.StatusForbidden {
		t.Fatal("member could configure verification")
	}
	a.sessions[digest(raw)] = browserSession{ID: "one", Until: time.Now().Add(-time.Minute)}
	if sessionCall(h, "workspace", raw, "one", a.origin, nil).Code != 401 {
		t.Fatal("expired session accepted")
	}
	raw = a.admit(cfg, "one", "member@example.org", "User")
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "role", Panel: "users", ID: "one", Version: a.data.Version, Role: adminRole}, 200)
	if sessionCall(h, "workspace", raw, "one", a.origin, nil).Code != 401 {
		t.Fatal("stale role")
	}
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "save", Panel: "sso", Version: a.data.Version, Issuer: cfg.Issuer, ClientID: "replacement"}, 409)
	if a.data.Config != cfg {
		t.Fatal("reused a secret after a client change")
	}
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "save", Panel: "sso", Version: a.data.Version, Issuer: "https://different.example", ClientID: "replacement", Secret: "synthetic"}, 409)
	if os.WriteFile(filepath.Join(h.dir, "identity.bin"), []byte("damaged"), 0600) != nil || newHub(h.dir).catalogErr == nil {
		t.Fatal("identity data corruption ignored")
	}
}
