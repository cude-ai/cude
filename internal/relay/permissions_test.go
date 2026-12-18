package relay

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func securityUser(t *testing.T, h *hub, role string) (Actor, string) {
	t.Helper()
	a := h.access
	a.data.Config = loginConfig{Enabled: true, Issuer: "https://identity.example", ClientID: "app", Secret: "test-only"}
	email := "user@example.org"
	a.data.Invitations = []invitation{{Email: email, Role: role, Status: "Pending", Expires: time.Now().Add(time.Hour)}}
	raw := a.admit(a.data.Config, "user", email, "Taylor")
	if raw == "" {
		t.Fatal("test user not admitted")
	}
	return a.data.Users[0].Actor, raw
}

func TestSecurityMemberBoundaries(t *testing.T) {
	h := newHub(directory(t))
	user, raw := securityUser(t, h, memberRole)
	call := func(path string, data any, expected int) {
		t.Helper()
		if got := sessionCall(h, path, raw, user.ID, h.access.origin, data); got.Code != expected {
			t.Fatalf("%s got %d expected %d", path, got.Code, expected)
		}
	}
	call("workspace", nil, 200)
	call("integrations", fields{"Op": "list"}, 200)
	for _, op := range []string{"connect", "disconnect", "refresh", "grant", "addFile", "removeFile"} {
		call("integrations", fields{"Op": op, "Provider": "github"}, 403)
	}
	for _, op := range []string{"installCLI", "removeCLI", "updateCLI", "confirmFeature", "approvePlan", "mergeAuthority", "saveProfile"} {
		call("action", Action{Op: op}, 403)
	}
	for _, path := range []string{"code", "revoke", "settings", "subscriptions"} {
		call(path, nil, 403)
	}
	call("agents", AgentChange{Op: "update"}, 403)
	if h.code != "" || !user.permitsAction("task") || !user.permitsAction("askTask") || !user.permitsAction("connectCLI") {
		t.Fatal("incorrect role boundary")
	}
}

func securityRequest(t *testing.T, h *hub, path string, payload any, headers http.Header) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, h.access.origin+path, strings.NewReader(encoded(payload)))
	r.Header = headers
	w := httptest.NewRecorder()
	h.handler().ServeHTTP(w, r)
	return w
}
