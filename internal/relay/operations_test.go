package relay

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestOperationalScope(t *testing.T) {
	h := orgHub(t, directory(t))
	other := createOrg(t, h, "Private company")
	user, raw := securityUser(t, h, memberRole)
	if sessionCall(h, "operations", raw, user.ID, h.access.origin, fields{}).Code != 403 {
		t.Fatal("member saw organization diagnostics")
	}
	apiCheck(t, h, "operations", h.admin, fields{"Other": true}, 400)
	apiCheck(t, h, "operations", h.admin, nil, 400)
	h.machines["private-name"] = &machine{State: State{Name: "sensitive-host"}, seen: time.Now()}
	response := apiCheck(t, h, "operations", h.admin, fields{}, 200)
	var view operationalSnapshot
	if json.Unmarshal(response.Body.Bytes(), &view) != nil || view.Online != 1 || view.Scheduling {
		t.Fatal("missing local diagnostics")
	}
	for _, disallowed := range []string{"private-name", "sensitive-host", "Private company", h.admin, h.dir, user.Email} {
		if disallowed != "" && strings.Contains(response.Body.String(), disallowed) {
			t.Fatal("sensitive field in report")
		}
	}
	response = organizationCall(t, h, other.prefix()+"/api/operations", h.admin, fields{}, 200)
	if json.Unmarshal(response.Body.Bytes(), &view) != nil || view.Registered != 0 {
		t.Fatal("cross-organization capacity")
	}
}

func TestOperationalSnapshot(t *testing.T) {
	h := newHub(directory(t))
	now := time.Now().UTC()
	q := &scheduler{policy: defaultScheduling(), jobs: map[string]dispatchJob{}}
	h.schedule = q
	for _, id := range []string{"available", "stale", "draining", "sync"} {
		h.machines[id] = &machine{State: State{Slots: 3}, seen: now}
	}
	h.machines["stale"].seen = now.Add(-12 * time.Second)
	h.machines["sync"].RecordProblem = "secret sync details"
	q.policy.Runners["draining"] = runnerRule{Drain: true}
	for i := 1; i <= 20; i++ {
		q.jobs[fmt.Sprint(i)] = dispatchJob{jobSummary: jobSummary{
			Created: now.Add(-time.Duration(i) * time.Second), Status: "completed", Updated: now,
			Attempts: []dispatchAttempt{{Start: now}},
		}}
	}
	q.jobs["old"] = dispatchJob{jobSummary: jobSummary{Status: "failed", Updated: now.Add(-2 * time.Hour)}}
	q.jobs["offline"] = dispatchJob{jobSummary: jobSummary{Status: "running", Runner: "stale"}, Until: now}
	q.jobs["busy"] = dispatchJob{jobSummary: jobSummary{Status: "stopping", Runner: "available"}, Until: now.Add(time.Second)}
	q.jobs["wait"] = dispatchJob{jobSummary: jobSummary{Status: "waiting", Created: now.Add(-5 * time.Minute)}}
	q.jobs["retry"] = dispatchJob{jobSummary: jobSummary{Status: "waiting"}, RetryAt: now.Add(time.Minute)}
	q.jobs["blocked"] = dispatchJob{jobSummary: jobSummary{Status: "waiting", Reason: "Waiting for approved prerequisites"}}
	s := serviceHealth{Database: "ready", Identity: true, Registry: true}
	v := h.operationalView(s, now)
	if v.Available != 2 || v.Reserved != 1 || v.Online != 3 || v.Slots != 9 || v.Stranded != 1 || v.Expired != 1 || v.Active != 2 {
		t.Fatal(v)
	}
	if v.WaitP95Seconds != 19 || v.Completed != 20 || v.Samples != 20 || v.Failed != 0 || v.Waiting != 1 || v.Retrying != 1 || v.Prerequisites != 1 || v.OldestSeconds != 300 {
		t.Fatal(v)
	}
	if strings.Join(v.Findings, ",") != "expired,stranded,sync,offline,backlog" || q.jobs["offline"].Status != "running" {
		t.Fatal("incorrect findings or mutated job", v)
	}
	q.policy.Paused = true
	if h.operationalView(s, now).Available != 0 {
		t.Fatal("paused slots available")
	}
	q.policy.Paused = false
	s.Database = "unavailable"
	if h.operationalView(s, now).Available != 0 {
		t.Fatal("slots available during storage failure")
	}
}
