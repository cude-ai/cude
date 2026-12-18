package relay

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type diagnosticsTransport func(*http.Request) (*http.Response, error)

func (f diagnosticsTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDiagnosticsLoopback(t *testing.T) {
	h := orgHub(t, directory(t))
	other := createOrg(t, h, "Private company")
	var out bytes.Buffer
	calls := 0
	tr := diagnosticsTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "127.0.0.1:7341" || req.URL.Path != other.prefix()+"/api/operations" {
			t.Fatal("incorrect destination")
		}
		rec := httptest.NewRecorder()
		if calls == 1 {
			http.Redirect(rec, req, "https://example.org", 307)
		} else {
			h.handler().ServeHTTP(rec, req)
		}
		return rec.Result(), nil
	})
	if err := readHubDiagnostics(other.ID, h.admin, tr, &out); err == nil || out.Len() != 0 || calls != 1 {
		t.Fatal("redirect")
	}
	if err := readHubDiagnostics(other.ID, h.admin, tr, &out); err != nil || !strings.Contains(out.String(), version) || strings.Contains(out.String(), h.admin) {
		t.Fatal("loopback read")
	}
	if hubDiagnostics("../other", io.Discard) == nil {
		t.Fatal("accepted invalid organization")
	}
}
