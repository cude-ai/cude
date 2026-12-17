package relay

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestTeamIsolationAndSelection(t *testing.T) {
	h := testWorkspace(t)
	s := &h.machines["east"].State
	s.Phase = "active"
	s.Plan = templatePlan("api")
	s.Current = Project{ID: s.Plan.ID, Name: "First"}
	_, po := h.catalog.find("product-owner")
	extra := po
	extra.Name = "Product Lead"
	applyChange(t, h, AgentChange{Op: "create", Spec: extra})
	extra = h.catalog.Agents[len(h.catalog.Agents)-1]
	for _, a := range []AgentSpec{po, extra} {
		applyChange(t, h, AgentChange{Op: "assign", Machine: s.ID, AgentID: a.ID})
		applyChange(t, h, AgentChange{Op: "configure", Machine: s.ID, AgentID: a.ID, Profiles: runFor("Product Owner", "codex").Profiles})
	}
	run := func(c AgentCatalog, expected string) {
		t.Helper()
		a := Action{Op: "planTasks", CatalogVersion: c.Version}
		err := c.prepare(*s, &a)
		if expected == "" {
			if err == nil {
				t.Fatal("Unresolved team should fail")
			}
			return
		}
		if err != nil || a.Runs["Product Owner"].Spec.ID != expected {
			t.Fatal(err, "Unexpected project selection")
		}
	}
	run(h.catalog, po.ID)
	change := AgentChange{Op: "team", Project: s.Current.ID, Machine: s.ID, Members: map[string]string{"Product Owner": extra.ID}}
	applyChange(t, h, change)
	run(h.catalog, extra.ID)
	run(newHub(h.dir).catalog, extra.ID)
	first := s.Current.ID
	s.Current.ID = "second"
	s.Plan.ID = s.Current.ID
	run(h.catalog, po.ID)
	assertRejected(t, h, change)
	change.Project = s.Current.ID
	change.Members = map[string]string{"Developer": extra.ID}
	assertRejected(t, h, change)
	change.Members = map[string]string{"Product Owner": po.ID}
	applyChange(t, h, change)
	run(h.catalog, po.ID)
	applyChange(t, h, AgentChange{Op: "unassign", Machine: s.ID, AgentID: extra.ID})
	run(h.catalog, po.ID)
	s.Current.ID = first
	s.Plan.ID = first
	run(h.catalog, "")
	s.Current.ID = "second"
	s.Plan.ID = s.Current.ID
	change.Machine = "west"
	assertRejected(t, h, change)
}

func TestRegistryRejoinAndRevoke(t *testing.T) {
	dir := directory(t)
	h := newHub(dir)
	key := token(32)
	hash := digest(key)
	if err := h.register(hash); err != nil {
		t.Fatal(err)
	}
	s := State{ID: hash[:16], Name: "test-runner", Platform: "linux / arm64", Scope: "private project"}
	first := httptest.NewServer(h.handler())
	defer first.Close()
	ctx := context.Background()
	if err := post(ctx, first.URL, "poll", key, s, &response{}); err != nil {
		t.Fatal(err)
	}
	h2 := newHub(dir)
	m := h2.machines[s.ID]
	if h2.catalogErr != nil || m == nil || m.State.Name != s.Name || m.State.Scope == s.Scope || !m.seen.IsZero() {
		t.Fatal("Unexpected restored metadata")
	}
	second := httptest.NewServer(h2.handler())
	defer second.Close()
	payload := map[string]string{"Machine": s.ID}
	var ok bool
	if post(ctx, second.URL, "revoke", key, payload, &ok) == nil {
		t.Fatal("Machine key revoked access")
	}
	if err := post(ctx, second.URL, "revoke", h2.admin, payload, &ok); err != nil || !ok {
		t.Fatal(err)
	}
	if post(ctx, second.URL, "poll", key, s, &response{}) != errRevoked || len(newHub(dir).machines) != 0 {
		t.Fatal("Revoked machine reconnected")
	}
}

func TestRestoreCreatesNewSpecRevision(t *testing.T) {
	h := testWorkspace(t)
	idx, a := h.catalog.find("developer")
	old := a
	a.Purpose = "Updated purpose."
	applyChange(t, h, AgentChange{Op: "update", AgentID: a.ID, Spec: a})
	saved := h.catalog.History[0]
	if saved != old {
		t.Fatal("Original version lost")
	}
	saved.Revision = 2
	applyChange(t, h, AgentChange{Op: "update", AgentID: a.ID, Spec: saved})
	c := newHub(h.dir).catalog
	if len(c.History) != 2 || c.History[0] != old || c.History[1].Purpose != a.Purpose || c.Agents[idx].Revision != 3 || c.Agents[idx].Purpose != old.Purpose {
		t.Fatal("Restore rewrote an existing revision")
	}
}
