package relay

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func checkProbe(t *testing.T, h *hub, method, path string, code int) {
	t.Helper()
	res := httptest.NewRecorder()
	h.handler().ServeHTTP(res, httptest.NewRequest(method, path, nil))
	body := ""
	if method == "GET" && code == 200 {
		body = "ok\n"
	}
	if res.Code != code || res.Body.String() != body || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s got %d %q", method, path, res.Code, res.Body.String())
	}
}

func TestReadinessIsolation(t *testing.T) {
	dir := directory(t)
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	h := orgHub(t, dir)
	other := createOrg(t, h, "Another")
	for _, path := range []string{"/livez", "/healthz", "/readyz", other.prefix() + "/readyz"} {
		checkProbe(t, h, "GET", path, 200)
		checkProbe(t, h, "HEAD", path, 200)
		checkProbe(t, h, "POST", path, 405)
	}
	if s := h.checkServices(t.Context()); !s.ready() || s.Database != "local" {
		t.Fatal(s)
	}
	path := filepath.Join(h.dir, "identity.key")
	if writePrivate(path, make([]byte, 32)) != nil {
		t.Fatal("replace fixture")
	}
	checkProbe(t, h, "GET", "/readyz", 503)
	checkProbe(t, h, "GET", "/livez", 200)
	checkProbe(t, h, "GET", other.prefix()+"/readyz", 200)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	checkProbe(t, h, "GET", "/readyz", 503)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("probe created key")
	}
}

func TestReadinessDatabase(t *testing.T) {
	h := newHub(directory(t))
	if err := os.Chmod(h.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := openRecords(t.Context(), h, isolatedRecords(t)); err != nil {
		t.Fatal(err)
	}
	defer h.records.db.Close()
	checkProbe(t, h, "GET", "/readyz", 200)
	original := h.records.org
	h.records.org = "wrong"
	checkProbe(t, h, "GET", "/readyz", 503)
	h.records.org = original
	checkProbe(t, h, "GET", "/readyz", 200)
	h.records.db.Close()
	checkProbe(t, h, "GET", "/healthz", 503)
	checkProbe(t, h, "GET", "/readyz", 503)
	checkProbe(t, h, "GET", "/livez", 200)
}
