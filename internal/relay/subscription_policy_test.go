package relay

import (
	"testing"
	"time"
)

func TestProviderSubscriptionAccess(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	p := copyJSON(h.schedule.policy)
	id := s.ID
	save := func(code int) {
		t.Helper()
		apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Version: p.Version, Policy: &p}, code)
		if code == 200 {
			p = copyJSON(h.schedule.policy)
		}
	}
	p.Connections["ChatGPT Pro"] = connectionRule{Provider: "codex", Runners: []string{"other-org"}, Owner: "local", Limit: 1}
	save(409)
	p.Connections["ChatGPT Pro"] = connectionRule{Provider: "codex", Runners: []string{id}, Owner: "outside"}
	save(409)
	p.Connections["ChatGPT Pro"] = connectionRule{Provider: "codex", Runners: []string{id}, Owner: "local", Limit: 1}
	p.Connections["Editor"] = connectionRule{Provider: "opencode", Runners: []string{id}, Owner: "local", SharedWith: "ChatGPT Pro"}
	p.Agents["developer"] = agentRule{Models: []string{"codex"}, Subscriptions: []string{"ChatGPT Pro"}}
	save(200)
	if group, limit := p.group(id, "opencode"); group != "ChatGPT Pro" || limit != 1 {
		t.Fatal("cross-client quota")
	}
	if p.permitsDirect("other", s, Action{Op: "verify", Choice: "codex"}) || p.permitsSession("local", id, "codex", "Editor") {
		t.Fatal("wrong owner or subscription")
	}
	approveFixture(t, h, s)
	for _, job := range h.schedule.jobs {
		job.Actor = Actor{ID: "other"}
		if candidate, _ := h.place(job, s, h.schedule.reservations(), time.Now()); candidate.id != "" {
			t.Fatal("used another person's session")
		}
	}
	p.Connections = map[string]connectionRule{}
	save(409)
	p.Agents["developer"] = agentRule{Models: []string{"codex"}}
	save(200)
	if p.permitsSession("other", id, "codex", "") || pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("unlink enabled shared access")
	}
	p.Unlinked = nil
	save(200)
	if !p.Unlinked[id+"/codex"] {
		t.Fatal("client cleared removed session")
	}
	p.Connections["Team"] = connectionRule{Provider: "codex", Runners: []string{id}}
	save(200)
	if pullFixture(t, h, k, workPoll{Free: true}).Offer == nil {
		t.Fatal("relink failed")
	}
}
