package relay

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSecurityGrantProjection(t *testing.T) {
	h := integrationFixture(t)
	who, raw := securityUser(t, h, memberRole)
	b := h.integrations
	x := connection{Auth: credentials{Access: "test-access"}, Config: b.settings["gitlab"].fingerprint(), selection: selection{Checked: time.Now(), Resources: []Resource{{ID: "first", Name: "visible"}, {ID: "second", Name: "private"}}, Selected: []string{"first"}}}
	if err := b.put("gitlab", x, true); err != nil {
		t.Fatal(err)
	}
	view := func() string {
		return sessionCall(h, "integrations", raw, who.ID, h.access.origin, fields{"Op": "list"}).Body.String()
	}
	if s := view(); !strings.Contains(s, "visible") || strings.Contains(s, "private") || strings.Contains(s, "test-access") {
		t.Fatal("incorrect member view")
	}
	if !strings.Contains(apiCheck(t, h, "integrations", h.admin, fields{"Op": "list"}, 200).Body.String(), "private") {
		t.Fatal("missing administrator catalog")
	}
	x.Failed = true
	if b.put("gitlab", x, true) != nil || strings.Contains(view(), "visible") {
		t.Fatal("stale grant")
	}
	other := newHub(directory(t))
	for _, name := range []string{"integrations.key", "integrations.bin"} {
		data, err := os.ReadFile(filepath.Join(h.dir, name))
		if err != nil || writePrivate(filepath.Join(other.dir, name), data) != nil {
			t.Fatal("fixture")
		}
	}
	if newHub(other.dir).catalogErr == nil || newHub(h.dir).catalogErr != nil {
		t.Fatal("missing binding to workspace identity")
	}
}

func TestSecurityIntegrationCallback(t *testing.T) {
	h := integrationFixture(t)
	a := h.access
	a.configure("https://hub.example")
	who, raw := securityUser(t, h, adminRole)
	b := h.integrations
	res := sessionCall(h, "integrations", raw, who.ID, a.origin, integrationRequest{Op: "connect", Provider: "github", Version: b.data.Version})
	if res.Code != 200 {
		t.Fatal("connect", res.Code)
	}
	flow := b.pending["github"]
	b.client.Transport = providerTransport(func(r *http.Request) string { t.Fatal("stale callback used the provider"); return "" })
	callback := func(extra string) {
		r := httptest.NewRequest("GET", b.settings["github"].redirect+"?code=example&state="+flow.State+extra, nil)
		r.AddCookie(res.Result().Cookies()[0])
		r.AddCookie(&http.Cookie{Name: a.sessionName(), Value: raw})
		w := httptest.NewRecorder()
		h.handler().ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
	callback("&code=again")
	callback("&error=denied")
	if sessionCall(h, "logout", raw, who.ID, a.origin, nil).Code != 200 {
		t.Fatal("logout")
	}
	callback("")
}

func TestSecurityPersonalInventory(t *testing.T) {
	p := defaultScheduling()
	p.Connections["owner"] = connectionRule{Owner: "user", Provider: "codex", Runners: []string{"runner"}}
	s := State{ID: "runner", Models: defaults(), Auth: map[string]Status{"codex": {Value: "ok"}, "claude": {Value: "ok"}}, Checked: map[string]Status{"gpt55-high": {Value: "ok"}}}
	restricted := p.sessionView(Actor{ID: "other", Role: memberRole}, s, reservations{})
	if len(restricted.Checked) != 0 || len(restricted.Auth) != 1 || restricted.Auth["claude"].Value != "ok" {
		t.Fatal("personal checks visible")
	}
	owner := p.sessionView(Actor{ID: "user", Role: memberRole}, s, reservations{})
	if len(owner.Checked) != 1 || len(owner.Auth) != 2 {
		t.Fatal("inventory mutated")
	}
}
