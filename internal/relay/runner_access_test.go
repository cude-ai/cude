package relay

import (
	"encoding/json"
	"testing"
)

func TestSecurityRunnerRetirement(t *testing.T) {
	dir := directory(t)
	h := orgHub(t, dir)
	other := createOrg(t, h, "Team two")
	actor, raw := securityUser(t, h, adminRole)
	var code string
	if json.Unmarshal(sessionCall(h, "code", raw, actor.ID, h.access.origin, nil).Body.Bytes(), &code) != nil || code == "" {
		t.Fatal("missing code")
	}
	disable := func() {
		apiCheck(t, h, "settings", h.admin, accessRequest{Op: "signOutAll", Panel: "users", ID: actor.ID, Version: h.access.data.Version}, 200)
	}
	disable()
	k := token(32)
	apiCheck(t, h, "pair", code, fields{"Key": k}, 403)
	pair := func(root *hub, prefix string, key string, expected int) {
		t.Helper()
		if json.Unmarshal(organizationCall(t, root, prefix+"/api/code", root.admin, nil, 200).Body.Bytes(), &code) != nil {
			t.Fatal("missing code")
		}
		organizationCall(t, root, prefix+"/api/pair", code, fields{"Key": key}, expected)
	}
	pair(h, "", k, 200)
	s := State{ID: digest(k)[:16], Version: 1, SupportsWorkflows: true}
	apiCheck(t, h, "poll", k, s, 200)
	raw = h.access.admit(h.access.data.Config, actor.ID, actor.Email, actor.Name)
	if sessionCall(h, "action", raw, actor.ID, h.access.origin, Action{Op: "ready", Machine: s.ID, Version: 1, Choice: "api"}).Code != 200 {
		t.Fatal("dispatch")
	}
	disable()
	var reply response
	if json.Unmarshal(apiCheck(t, h, "poll", k, s, 200).Body.Bytes(), &reply) != nil || reply.Command != nil {
		t.Fatal("stale authorization delivered")
	}
	apiCheck(t, h, "revoke", h.admin, fields{"Machine": s.ID}, 200)
	restored := orgHub(t, dir)
	if restored.register(digest(k)) == nil {
		t.Fatal("retired credential registered locally")
	}
	pair(restored, "", k, 409)
	pair(restored, other.prefix(), k, 409)
	pair(restored, other.prefix(), token(32), 200)
	for _, op := range []string{"work", "poll", "execution-report", "tool-defaults"} {
		apiCheck(t, restored, op, k, fields{}, 403)
	}
}

func TestSecurityRevokeRunningJob(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	who, _ := securityUser(t, h, memberRole)
	approveFixture(t, h, s)
	for id, j := range h.schedule.jobs {
		j.Actor = who
		h.schedule.jobs[id] = j
	}
	offer := pullFixture(t, h, k, workPoll{Free: true}).Offer
	if offer == nil {
		t.Fatal("no offer")
	}
	apiCheck(t, h, "settings", h.admin, accessRequest{Op: "disable", Panel: "users", ID: who.ID, Version: h.access.data.Version}, 200)
	pullFixture(t, h, k, workPoll{Active: []workReport{{ID: offer.ID, Lease: offer.Lease, Outcome: "succeeded"}}})
	if got := h.schedule.jobs[offer.ID]; got.Status != "stale" || got.Reason != "Initiating access was revoked during execution" {
		t.Fatal("expected stale result", got.Status, got.Reason)
	}
}
