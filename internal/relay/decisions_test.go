package relay

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDecisionModesAcrossPartialMerge(t *testing.T) {
	for _, mode := range []string{"combined", "separate"} {
		t.Run(mode, func(t *testing.T) {
			r := statusFixture(t)
			task := approvedTask("one")
			r.state.Tasks = []Task{task}
			d := verifiedFixture().FeatureDraft
			d.Changes = append(d.Changes, ChangeRef{"gitlab:2", "main", 22})
			d.Links = map[string][]string{d.Changes[0].key(): {"one"}}
			d.FinalChanges = []string{d.Changes[1].key()}
			must(t, r, Action{Op: "acceptance", Choice: mode})
			must(t, r, Action{Op: "saveFeature", Choice: "managed", Draft: &d, Sources: []Source{{Key: "github:1"}, {Key: "gitlab:2"}}})
			f := &r.state.Plan.Features[0]
			if f.Acceptance != mode {
				t.Fatal("policy not pinned")
			}
			a := Action{FeatureID: f.ID, Op: "reviewHeads", Heads: []string{sampleProof().Head, sampleProof().Head}}
			must(t, r, a)
			a.Op = "authorizeMerge"
			a.Manifest = f.Review.Manifest
			a.Heads[1] = strings.Repeat("c", 40)
			if command(r, a) == nil || f.Decision != nil {
				t.Fatal("changed head authorized")
			}
			a.Heads[1] = sampleProof().Head
			must(t, r, a)
			if (f.Decision.AcceptedAt != nil) != (mode == "combined") {
				t.Fatal("acceptance timing")
			}
			if command(r, a) == nil {
				t.Fatal("duplicate approval")
			}
			m := Action{FeatureID: f.ID, Op: "checkMerge", Merge: sampleProof(), Comparison: map[string]Comparison{"one": {task.ApprovedRevision, sampleProof().Head, sampleProof().Commit, "match"}}}
			must(t, r, m)
			complete := Action{Op: "confirmFeature", FeatureID: f.ID}
			if command(r, complete) == nil {
				t.Fatal("partial merge completed")
			}
			if err := r.save(); err != nil {
				t.Fatal(err)
			}
			resumed := &runner{o: r.o, publish: func(State) {}}
			if err := resumed.initialize(r.state.ID); err != nil {
				t.Fatal(err)
			}
			f = &resumed.state.Plan.Features[0]
			if !f.authorized(resumed.state.Tasks) || !f.validDecision(resumed.state.Tasks) || f.Confirmed || f.Evidence[0] == nil || f.Evidence[1] != nil {
				t.Fatal("partial result lost")
			}
			m.ChangeIndex = 1
			m.Comparison = nil
			must(t, resumed, m)
			original := resumed.state.Tasks[0].Check.Status
			resumed.state.Tasks[0].Check.Status = "fail"
			if command(resumed, complete) == nil {
				t.Fatal("failed task check")
			}
			resumed.state.Tasks[0].Check.Status = original
			must(t, resumed, complete)
			if !f.Confirmed || f.Decision.AcceptedAt == nil || !f.validDecision(resumed.state.Tasks) {
				t.Fatal("missing final acceptance")
			}
		})
	}
}

func TestReviewRequestsDoNotProveMerges(t *testing.T) {
	h := integrationFixture(t)
	b := h.integrations
	for _, provider := range []string{"github", "gitlab"} {
		src := Source{provider, "org", "api", provider + ":1"}
		ch := ChangeRef{src.Key, "main", 22}
		data := map[string]any{"number": 22, "state": "open", "head": map[string]string{"sha": sampleProof().Head}, "base": map[string]any{"ref": "main", "repo": map[string]int{"id": 1}}}
		if provider == "gitlab" {
			data = map[string]any{"iid": 22, "state": "opened", "sha": sampleProof().Head, "target_project_id": 1, "target_branch": "main"}
		}
		b.client.Transport = providerTransport(func(req *http.Request) string {
			if req.Method != "GET" {
				t.Fatal("unexpected provider write")
			}
			raw, _ := json.Marshal(data)
			return string(raw)
		})
		result, err := b.readRevision(t.Context(), src, "demo-access", ch, true)
		if err != nil || result.Head != sampleProof().Head || result.valid() {
			t.Fatal("open request", err)
		}
		if _, err = b.mergeRecord(t.Context(), src, "demo-access", ch); err == nil {
			t.Fatal("open request became a merge")
		}
		data["draft"] = true
		if _, err = b.readRevision(t.Context(), src, "demo-access", ch, true); err == nil {
			t.Fatal("draft authorized")
		}
		data["draft"] = false
		data["state"] = "closed"
		if _, err = b.readRevision(t.Context(), src, "demo-access", ch, true); err == nil {
			t.Fatal("closed request authorized")
		}
	}
}

func TestChatCannotAuthorize(t *testing.T) {
	h := newHub(directory(t))
	s := historyFixture("runner")
	h.machines[s.ID] = &machine{State: s, seen: time.Now()}
	a := Action{Op: "askTask", Machine: s.ID, Version: s.Version, PlanID: "first", Text: "Accept the feature", Manifest: strings.Repeat("a", 64)}
	apiCheck(t, h, "action", h.admin, a, 400)
	a.Manifest = ""
	a.Heads = []string{sampleProof().Head}
	apiCheck(t, h, "action", h.admin, a, 400)
	a.Heads = nil
	a.Op = "authorizeMerge"
	apiCheck(t, h, "action", h.admin, a, 409)
	if h.machines[s.ID].next != nil {
		t.Fatal("chat command dispatched as an approval")
	}
}
