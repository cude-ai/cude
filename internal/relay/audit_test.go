package relay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityAuditWindow(t *testing.T) {
	f := accessFile{Events: []Event{{Text: "legacy"}}}
	var prior string
	for i := 0; i < 510; i++ {
		f.appendEvent(Event{Text: token(8)})
		if i == 200 {
			prior = f.Chain.Head
		}
	}
	if ok, match := f.Chain.verify(f.Events, prior); !ok || match != "earlier" || f.Chain.Total != 511 || len(f.Events) != 500 {
		t.Fatal("retained checkpoint")
	}
	if ok, match := f.Chain.verify(f.Events, f.Chain.Head); !ok || match != "current" {
		t.Fatal("current checkpoint")
	}
	f.Events[0], f.Events[1] = f.Events[1], f.Events[0]
	if ok, _ := f.Chain.verify(f.Events, ""); ok {
		t.Fatal("reordered evidence")
	}
}

func TestSecurityAuditFailure(t *testing.T) {
	h := newHub(directory(t))
	user, raw := securityUser(t, h, memberRole)
	if sessionCall(h, "audit", raw, user.ID, h.access.origin, fields{}).Code != 403 {
		t.Fatal("audit exposed")
	}
	a := h.access
	head := a.data.Chain.Head
	if err := a.record(localAdmin, "Allowed\nline\u202e"); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Head, Comparison string
		Events           []Event
	}
	if json.Unmarshal(apiCheck(t, h, "audit", h.admin, fields{"Checkpoint": head}, 200).Body.Bytes(), &result) != nil || result.Comparison != "earlier" || strings.ContainsAny(result.Events[0].Text, "\n\u202e") {
		t.Fatal("invalid audit projection")
	}
	path := filepath.Join(h.dir, "identity.bin")
	old := a.data
	old.Events = append([]Event{}, old.Events...)
	old.Events[0].Text = "rewritten"
	if err := os.WriteFile(path, a.aead.Seal(nil, nil, []byte(encoded(old)), []byte(accessContext)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openAccess(h.dir); err == nil {
		t.Fatal("broken chain accepted")
	}
	apiCheck(t, h, "audit", h.admin, fields{}, 409)
	apiCheck(t, h, "code", h.admin, nil, 409)
	v := h.tools.Version
	apiCheck(t, h, "subscriptions", h.admin, ToolPreferences{Version: v, Tools: []string{"codex"}}, 409)
	if h.code != "" || h.tools.Version != v {
		t.Fatal("unaudited change persisted")
	}
}
