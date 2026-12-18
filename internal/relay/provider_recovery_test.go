package relay

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestProviderRecoveryBounds(t *testing.T) {
	start := time.Now()
	j := dispatchJob{jobSummary: jobSummary{Kind: "task", Status: "running", Runner: "r", Attempts: []dispatchAttempt{{}}}}
	for i, tc := range []struct {
		kind, key string
		seconds   int
		wait      time.Duration
	}{
		{"quota", "Team", 0, 5 * time.Minute},
		{"provider-busy", "cli/r/codex", 90, 90 * time.Second},
		{"model-unavailable", "model/Team/m", 0, 30 * time.Minute},
		{"quota", "Team", 9999999, 24 * time.Hour},
	} {
		j.Status = "running"
		j.Attempts = append(j.Attempts, dispatchAttempt{})
		j.providerWait(workReport{Provider: "codex", Model: "m", Outcome: tc.kind, RetrySeconds: tc.seconds}, "Team", start)
		if !j.Cooldown[tc.key].Equal(start.Add(tc.wait)) || (j.Status == "failed") != (i == 3) {
			t.Fatal(i, j.Cooldown, j.Status)
		}
	}
}
func TestProviderScheduledFallback(t *testing.T) {
	h, s, key, _ := scheduleFixture(t)
	bin := os.Getenv("PATH")
	fake(t, bin, "claude", actor)
	fake(t, bin, "codex", strings.Replace(actor, "prompt=$(/bin/cat)", `echo "HTTP 429 Retry-After: 127" >&2; exit 1`, 1))
	s.Engines = runtimes()
	s.auth("claude", "ok")
	apiCheck(t, h, "poll", key, s, 200)
	p := copyJSON(h.schedule.policy)
	p.Agents["developer"] = agentRule{Models: []string{"codex", "claude"}, Strategy: "priority"}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Version: p.Version, Policy: &p}, 200)
	apiCheck(t, h, "action", h.admin, Action{Op: "task", Machine: s.ID, Version: s.Version, PlanID: "first", TaskID: "first", CatalogVersion: h.catalog.Version}, 200)
	attempt := func() workReport {
		t.Helper()
		offer := pullFixture(t, h, key, workPoll{Free: true}).Offer
		if offer == nil {
			t.Fatal("missing offer", h.jobsView(localAdmin, false).Jobs)
		}
		v := executeOffer(t.Context(), options{Dir: directory(t)}, offer, func(workReport) {})
		pullFixture(t, h, key, workPoll{Active: []workReport{v, v}})
		return v
	}
	first := attempt()
	j := h.schedule.jobs[first.ID]
	if first.Outcome != "quota" || first.RetrySeconds != 127 || j.Status != "waiting" || j.Checkpoint == nil || j.ProviderRecoveries != 1 || !j.Attempts[0].ReportedDelay {
		t.Fatal(first.Outcome, first.RetrySeconds, j.Status, j.Reason)
	}
	next := attempt()
	j = h.schedule.jobs[next.ID]
	if next.ID != first.ID || next.Provider != "claude" || j.Status != "completed" || len(j.Attempts) != 2 || j.Attempts[0].Fault != "quota" {
		t.Fatal(next.Outcome, j.Status, j.Reason)
	}
}
