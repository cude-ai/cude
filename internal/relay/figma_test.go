package relay

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func figmaHub(t *testing.T) (*hub, *integrationStore) {
	t.Helper()
	h := integrationFixture(t)
	b := h.integrations
	x := connection{Auth: credentials{"demo-access", "demo-refresh", time.Now().Add(time.Hour)}, Config: b.settings["figma"].fingerprint(), selection: selection{Checked: time.Now().UTC()}}
	if err := b.put("figma", x, true); err != nil {
		t.Fatal(err)
	}
	return h, b
}

func TestFigmaFileBoundary(t *testing.T) {
	h, b := figmaHub(t)
	const key = "FileExample01"
	count := 0
	b.client.Transport = providerTransport(func(r *http.Request) string {
		count++
		if r.Method != "GET" || r.URL.String() != "https://api.figma.com/v1/files/"+key+"/meta" || r.Header.Get("Authorization") != "Bearer demo-access" {
			t.Fatal("Unapproved request")
		}
		return `{"file":{"name":"Checkout","folder_name":"Mobile","url":"sensitive-link","last_touched_by":{"email":"sensitive@example.org"}}}`
	})
	q := integrationRequest{Op: "addFile", Provider: "figma", Version: b.data.Version}
	for _, bad := range []string{"", "..", "https://figma.com/design/Key", "../users", "key%2Fmeta", "key?x=y", "secret#fragment", strings.Repeat("a", 129)} {
		q.FileKey = bad
		apiCheck(t, h, "integrations", h.admin, q, 409)
	}
	if count != 0 {
		t.Fatal("Invalid keys reached the network")
	}
	q.FileKey = key
	apiCheck(t, h, "integrations", h.admin, q, 200)
	q.Version = b.data.Version
	apiCheck(t, h, "integrations", h.admin, q, 409)
	if count != 1 || len(b.sources()) > 0 {
		t.Fatal("Duplicate or automatic access")
	}
	id := b.data.Connections["figma"].Resources[0].ID
	apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "grant", Provider: "figma", Version: b.data.Version, Selected: []string{id}}, 200)
	sources := forProject(b.sources(), []string{"figma:" + id})
	if len(sources) != 1 || sources[0].Group != "Mobile" || sources[0].Name != "Checkout" || strings.Contains(encoded(sources), key) || strings.Contains(encoded(b.view()), "sensitive") {
		t.Fatal("Agent data exceeded the grant")
	}
	plan := integrationPlan(sources)
	if plan.Evidence.Cloud || plan.Evidence.Multi || plan.Workflow.ID != "standard" {
		t.Fatal("Design counted as cloud or repository")
	}
	restored := newHub(h.dir)
	if restored.integrations.data.Connections["figma"].FigmaKeys[id] != key {
		t.Fatal("File key not retained in encrypted hub data")
	}
	apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "removeFile", Provider: "figma", ResourceID: id, Version: b.data.Version}, 200)
	if len(b.sources()) != 0 || len(b.data.Connections["figma"].FigmaKeys) != 0 {
		t.Fatal("Removal left project access")
	}
	q.Version = b.data.Version
	apiCheck(t, h, "integrations", h.admin, q, 200)
	if b.data.Connections["figma"].Resources[0].ID == id {
		t.Fatal("Re-adding a file restored old project references")
	}
}

func TestFigmaRefresh(t *testing.T) {
	h, b := figmaHub(t)
	x := b.data.Connections["figma"]
	x.FigmaKeys = map[string]string{"opaque": "FileExample01"}
	x.Resources = []Resource{{"opaque", "Drafts", "Original"}}
	x.Selected = []string{"opaque"}
	x.Auth.Until = time.Now().Add(-time.Minute)
	b.client.Transport = providerTransport(func(r *http.Request) string {
		if r.Method == "POST" {
			user, secret, ok := r.BasicAuth()
			if !ok || user != "demo-id" || secret != "demo-private" || r.URL.String() != "https://api.figma.com/v1/oauth/refresh" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ParseForm() != nil || len(r.Form) != 1 || r.Form.Get("refresh_token") != "demo-refresh" {
				t.Fatal("Incorrect refresh flow")
			}
			return `{"access_token":"new-access","expires_in":3600}`
		}
		if r.Header.Get("Authorization") != "Bearer new-access" || r.URL.Path != "/v1/files/FileExample01/meta" {
			t.Fatal("Stale token or incorrect API")
		}
		return `{"file":{"name":"Renamed","project_name":"Drafts"}}`
	})
	if err := b.syncResources(context.Background(), "figma", x, false); err != nil {
		t.Fatal(err)
	}
	saved := b.data.Connections["figma"]
	if saved.Auth.Refresh != "demo-refresh" || len(b.sources()) > 0 || saved.Resources[0].Name != "Renamed" || saved.Resources[0].Group != "Drafts" {
		t.Fatal("Token not retained or changed file shared")
	}
	apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "grant", Provider: "figma", Version: b.data.Version, Selected: []string{"opaque"}}, 200)
	for _, code := range []int{403, 404, 429} {
		b.client.Transport = figmaFailure(code)
		res := apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "refresh", Provider: "figma", Version: b.data.Version}, 409)
		if strings.Contains(res.Body.String(), "private-error") || len(b.sources()) != 0 || !b.data.Connections["figma"].Failed {
			t.Fatal("Failed refresh must suspend access")
		}
	}
	apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "removeFile", Provider: "figma", Version: b.data.Version, ResourceID: "opaque"}, 200)
	apiCheck(t, h, "integrations", h.admin, integrationRequest{Op: "refresh", Provider: "figma", Version: b.data.Version}, 200)
}

type figmaFailure int

func (code figmaFailure) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(code), Header: http.Header{}, Body: io.NopCloser(strings.NewReader("private-error")), Request: r}, nil
}
