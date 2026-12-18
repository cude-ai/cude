package relay

import (
	"errors"
	"strings"
	"testing"
)

func TestProviderClassification(t *testing.T) {
	for _, tc := range []struct {
		raw, kind string
		delay     int
	}{
		{"invalid_grant expired token", "login-required", 0},
		{"HTTP 401 and status 429", "login-required", 0},
		{"status: 429 Retry-After: 65", "quota", 65},
		{"RESOURCE_EXHAUSTED try again in 9 minutes", "quota", 540},
		{"model_not_found", "model-unavailable", 0},
		{"HTTP 503 Retry-After: 2000ms", "provider-busy", 2},
		{"overloaded_error retry in 80h", "provider-busy", 86400},
		{"unexpected text", "invalid-response", 0},
	} {
		e := classified([]byte(tc.raw+" PRIVATE_MARKER"), invalidReply)
		var hint retryFault
		errors.As(e, &hint)
		if executionOutcome(t.Context(), e) != tc.kind || hint.seconds != tc.delay || strings.Contains(e.Error(), "PRIVATE_MARKER") {
			t.Fatal(tc, e, hint.seconds)
		}
	}
	_, err := openCodeText([]byte(`{"type":"error","error":{"code":"model_not_found"}}`))
	if !errors.Is(err, modelUnavailable) {
		t.Fatal(err)
	}
}

func TestProviderLoginIsolation(t *testing.T) {
	h, s, key, dsn := scheduleFixture(t)
	alt := copyJSON(s)
	other := token(32)
	if e := h.register(digest(other)); e != nil {
		t.Fatal(e)
	}
	alt.ID = digest(other)[:16]
	alt.Current, alt.Plan, alt.Projects, alt.Tasks, alt.Phase = Project{}, nil, nil, nil, "choose"
	apiCheck(t, h, "poll", other, alt, 200)
	p := copyJSON(h.schedule.policy)
	p.Connections["shared"] = connectionRule{Provider: "codex", Runners: []string{s.ID, alt.ID}, Limit: 1}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Version: p.Version, Policy: &p}, 200)
	approveFixture(t, h, s)
	first := pullFixture(t, h, key, workPoll{Free: true}).Offer
	if first == nil {
		t.Fatal("no initial offer")
	}
	pullFixture(t, h, key, workPoll{Active: []workReport{{ID: first.ID, Lease: first.Lease, Outcome: "login-required", Provider: "codex", Model: "codex"}}})
	if pullFixture(t, h, key, workPoll{Free: true}).Offer != nil {
		t.Fatal("retried stale credentials")
	}
	restored := newHub(h.dir)
	if err := openRecords(t.Context(), restored, dsn); err != nil {
		t.Fatal(err)
	}
	defer restored.records.db.Close()
	usage := restored.schedule.reservations()
	if !usage.logins[s.ID+"/codex/"] || len(usage.cooled) != 0 {
		t.Fatal("login isolation lost after restart")
	}
	if next := pullFixture(t, h, other, workPoll{Free: true}).Offer; next == nil {
		t.Fatal("another Runner must remain eligible")
	}
	s.auth("codex", "ok")
	if usage.logins[s.ID+"/codex/"+s.Auth["codex"].At] {
		t.Fatal("fresh verification blocked")
	}
}
