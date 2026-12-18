package relay

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProviderMonitoring(t *testing.T) {
	h, s, _, _ := scheduleFixture(t)
	q := h.schedule
	q.policy.Connections["ChatGPT"] = connectionRule{Provider: "codex", Owner: "local", Runners: []string{s.ID}, Limit: 1}
	var view subscriptionView
	response := apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "providers"}, 200).Body.Bytes()
	if json.Unmarshal(response, &view) != nil || view.Policy == nil || len(view.Owners) == 0 || len(view.Connections) != 1 {
		t.Fatal("missing administrative view")
	}
	approveFixture(t, h, s)
	for key, j := range q.jobs {
		j.Runner = s.ID
		j.Assigned = map[string]Model{"profile": {ID: "profile", Engine: "codex"}}
		j.Attempts = []dispatchAttempt{{}}
		j.Action.Text = "secret text"
		j.LoginBlocks = map[string]string{s.ID + "/codex": s.Auth["codex"].At}
		if j.recordModels(q.policy, workReport{Verified: []string{"forged"}}, time.Now()) || !j.recordModels(q.policy, workReport{Verified: []string{"profile"}}, time.Now()) {
			t.Fatal("unassigned evidence")
		}
		q.jobs[key] = j
		break
	}
	if q.reservations().effectiveAuth(s)["codex"].Value != "login" || s.Auth["codex"].Value != "ok" {
		t.Fatal("incorrect session status")
	}
	owner := h.subscriptionsView(localAdmin)
	if owner.Events[s.ID+"/profile"].Result != "ok" || owner.Connections[0].LastSuccess == nil {
		t.Fatal("owner missing activity")
	}
	member := h.subscriptionsView(Actor{ID: "member", Role: memberRole})
	if member.Policy != nil || len(member.Owners) > 0 || member.Connections[0].Allowed || !slices.Contains(member.Denied, s.ID+"/codex") || len(member.Events) != 0 || member.Connections[0].LastSuccess != nil || strings.Contains(encoded(member), "secret text") {
		t.Fatal("unsafe or incomplete status")
	}
}
