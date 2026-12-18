package relay

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestSecurityExplicitWorkspace(t *testing.T) {
	h := orgHub(t, directory(t))
	other := createOrg(t, h, "Second")
	headers := http.Header{"Authorization": {"Bearer " + h.admin}, "X-Cude-Organization": {other.ID}}
	if securityRequest(t, h, "/api/code", nil, headers).Code != 400 || h.code != "" {
		t.Fatal("request reached wrong workspace")
	}
	if securityRequest(t, h, other.prefix()+"/api/code", nil, headers).Code != 200 || other.hub.code == "" || h.code != "" {
		t.Fatal("target workspace")
	}
	headers.Add("Authorization", "Bearer "+h.admin)
	if securityRequest(t, h, other.prefix()+"/api/code", nil, headers).Code != 400 {
		t.Fatal("ambiguous bearer")
	}
	_, raw := securityUser(t, h, memberRole)
	headers = http.Header{"X-Cude-Request": {"workspace"}, "Origin": {h.access.origin}, "Cookie": {sessionCookie + "=" + raw + "; " + sessionCookie + "=other"}}
	if securityRequest(t, h, "/api/workspace", nil, headers).Code != 401 {
		t.Fatal("ambiguous session")
	}
}

func TestSecurityWorkspaceKeyIsolation(t *testing.T) {
	dir := directory(t)
	h := orgHub(t, dir)
	other := createOrg(t, h, "Second")
	path := filepath.Join(other.hub.dir, "identity.key")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := openAccess(other.hub.dir); err == nil {
		t.Fatal("public key file accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "identity.key"), path); err != nil {
		t.Skip("links unavailable on this host")
	}
	if _, err := privateCipher(path, true); err == nil {
		t.Fatal("linked key accepted")
	}
	if newHub(dir).openOrganizations(t.Context()) == nil {
		t.Fatal("cross-organization key alias")
	}
}
