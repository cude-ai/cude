package relay

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func sampleProof() *MergeEvidence {
	return &MergeEvidence{strings.Repeat("a", 40), strings.Repeat("b", 40), "2026-12-17T10:12:10Z"}
}
func verifiedFixture() Feature {
	return Feature{FeatureDraft: FeatureDraft{Title: "Input validation", Criteria: "Reject invalid input", Priority: "P1", TaskIDs: []string{"one"}, Changes: []ChangeRef{{"github:1", "main", 22}}}, ID: "feature-one", Revision: 1, Evidence: []*MergeEvidence{sampleProof()}, Confirmed: true}
}
func TestLocalApprovalCannotCompleteProject(t *testing.T) {
	r := statusFixture(t)
	s := &r.state
	s.Tasks = s.Tasks[:1]
	s.updateProjectIndex()
	if s.Projects[0].Stats.Completed != 0 || command(r, Action{Op: "archiveProject"}) == nil {
		t.Fatal("Local approval was counted as a merge")
	}
	d := verifiedFixture().FeatureDraft
	a := Action{Op: "saveFeature", Draft: &d, Sources: []Source{{Key: "github:1"}}}
	must(t, r, a)
	id := s.Plan.Features[0].ID
	if command(r, Action{Op: "confirmFeature", FeatureID: id}) == nil {
		t.Fatal("Accepted without merge evidence")
	}
	must(t, r, Action{Op: "checkMerge", FeatureID: id, Merge: sampleProof()})
	if command(r, Action{Op: "archiveProject"}) == nil {
		t.Fatal("Missing criteria review")
	}
	a.FeatureID = id
	d.Criteria = "Reject empty input"
	must(t, r, a)
	f := s.Plan.feature(id)
	if f.Revision != 2 || f.Evidence[0] != nil {
		t.Fatal("Stale verification reused after edit")
	}
	must(t, r, Action{Op: "checkMerge", FeatureID: id, Merge: sampleProof()})
	must(t, r, Action{Op: "confirmFeature", FeatureID: id})
	if command(r, a) == nil {
		t.Fatal("Modified confirmed feature")
	}
	must(t, r, Action{Op: "open", PlanID: "second"})
	must(t, r, Action{Op: "open", PlanID: "first"})
	if !s.Plan.feature(id).Confirmed {
		t.Fatal("Completion did not persist")
	}
	must(t, r, Action{Op: "archiveProject"})
}
func TestFeatureScopeValidation(t *testing.T) {
	r := statusFixture(t)
	s := &r.state
	s.Plan.Kind = "connected"
	s.Plan.ResourceKeys = []string{"github:1"}
	d := verifiedFixture().FeatureDraft
	a := Action{Op: "saveFeature", Draft: &d, Sources: []Source{{Key: "github:1"}, {Key: "github:2"}}}
	for _, ids := range [][]string{{"one", "one"}, {"unknown"}} {
		d.TaskIDs = ids
		if command(r, a) == nil {
			t.Fatal("Invalid task membership")
		}
	}
	d.TaskIDs = []string{"two"}
	d.Changes[0].Repository = "github:2"
	if command(r, a) == nil {
		t.Fatal("Repository outside project")
	}
	d.Changes[0].Repository = "github:1"
	d.Changes = append(d.Changes, d.Changes[0])
	if command(r, a) == nil {
		t.Fatal("Duplicate change counted twice")
	}
	d.Changes = d.Changes[:1]
	must(t, r, a)
	id := s.Plan.Features[0].ID
	must(t, r, Action{Op: "checkMerge", FeatureID: id, Merge: sampleProof()})
	if command(r, Action{Op: "confirmFeature", FeatureID: id}) == nil {
		t.Fatal("Unapproved task")
	}
	d.Title = "Another feature"
	if command(r, a) == nil {
		t.Fatal("A task was assigned twice")
	}
	must(t, r, Action{Op: "cancelProject"})
	if command(r, Action{Op: "checkMerge", FeatureID: id, Merge: sampleProof()}) == nil {
		t.Fatal("Canceled project writable")
	}
}
func TestFeatureMergeReads(t *testing.T) {
	h := integrationFixture(t)
	b := h.integrations
	for _, p := range []string{"github", "gitlab"} {
		x := connection{Config: b.settings[p].fingerprint(), Auth: credentials{Access: "demo-access"}, selection: selection{Resources: []Resource{{"1", "org", "api"}}, Selected: []string{"1"}, Checked: time.Now()}}
		if err := b.put(p, x, true); err != nil {
			t.Fatal(err)
		}
	}
	r := statusFixture(t)
	s := &r.state
	s.Plan.Kind = "connected"
	s.Plan.ResourceKeys = []string{"github:1", "gitlab:1"}
	d := verifiedFixture().FeatureDraft
	d.Changes = append(d.Changes, ChangeRef{"gitlab:1", "develop", 7})
	must(t, r, Action{Op: "saveFeature", Draft: &d, Sources: b.sources()})
	m := &machine{State: *s, seen: time.Now()}
	h.machines[s.ID] = m
	a := Action{Op: "checkMerge", Machine: s.ID, PlanID: "first", Version: s.Version, FeatureID: s.Plan.Features[0].ID}
	a.Merge = sampleProof()
	apiCheck(t, h, "action", h.admin, a, 400)
	a.Merge = nil
	b.client.Transport = providerTransport(func(req *http.Request) string {
		if req.Method != "GET" || req.Header.Get("Authorization") != "Bearer demo-access" {
			t.Fatal("Unexpected provider operation")
		}
		switch req.URL.Path {
		case "/repos/org/api/pulls/22":
			return `{"number":22,"merged":true,"merged_at":"2026-12-17T10:12:10Z","head":{"sha":"` + sampleProof().Head + `"},"merge_commit_sha":"` + sampleProof().Commit + `","base":{"repo":{"id":1},"ref":"main"}}`
		case "/api/v4/projects/1/merge_requests/7":
			return `{"iid":7,"target_project_id":1,"state":"merged","target_branch":"develop","merged_at":"2026-12-17T10:12:10Z","sha":"` + sampleProof().Head + `","squash_commit_sha":"` + sampleProof().Commit + `"}`
		default:
			t.Fatal(req.URL.Path)
		}
		return ""
	})
	for i := range d.Changes {
		a.ChangeIndex = i
		a.Version = s.Version
		m.State = *s
		apiCheck(t, h, "action", h.admin, a, 200)
		if m.next == nil || !m.next.Merge.valid() || strings.Contains(encoded(m.next), "demo-access") {
			t.Fatal("Invalid proof or credential exposure")
		}
		must(t, r, *m.next)
		m.next = nil
		if i == 0 && command(r, Action{Op: "confirmFeature", FeatureID: a.FeatureID}) == nil {
			t.Fatal("Partial merge accepted")
		}
	}
	confirm := Action{Op: "confirmFeature", Version: s.Version, PlanID: "first", Machine: s.ID, FeatureID: a.FeatureID}
	m.State = *s
	// A grant must still exist when the reviewer confirms, even when both
	// individual checks previously succeeded.
	provider := b.client.Transport.(providerTransport)
	x := b.data.Connections["gitlab"]
	if err := b.put("gitlab", connection{}, true); err != nil {
		t.Fatal(err)
	}
	b.client.Transport = providerTransport(func(*http.Request) string { t.Error("Missing grant must fail before provider reads"); return "{}" })
	apiCheck(t, h, "action", h.admin, confirm, 409)
	if err := b.put("gitlab", x, true); err != nil {
		t.Fatal(err)
	}
	for field, replacement := range map[string]string{sampleProof().Head: strings.Repeat("c", 40), sampleProof().Commit: strings.Repeat("f", 40), sampleProof().MergedAt: "2026-12-17T11:13:10Z"} {
		b.client.Transport = providerTransport(func(req *http.Request) string {
			data := provider(req)
			if req.URL.Path == "/api/v4/projects/1/merge_requests/7" {
				return strings.ReplaceAll(data, field, replacement)
			}
			return data
		})
		apiCheck(t, h, "action", h.admin, confirm, 409)
		if m.next != nil {
			t.Fatal("Changed merge dispatched")
		}
	}
	b.client.Transport = providerTransport(func(req *http.Request) string {
		if req.URL.Path == "/repos/org/api/pulls/22" {
			b.mu.Lock()
			defer b.mu.Unlock()
			if err := b.put("gitlab", connection{}, true); err != nil {
				t.Error(err)
			}
		}
		return provider(req)
	})
	apiCheck(t, h, "action", h.admin, confirm, 409)
	if m.next != nil {
		t.Fatal("Revoked access reused")
	}
	if err := b.put("gitlab", x, true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	cancel()
	canceled := confirm
	if h.checkMerge(ctx, &canceled) != context.DeadlineExceeded {
		t.Fatal("Expired check accepted")
	}
	var calls atomic.Int32
	b.client.Transport = providerTransport(func(req *http.Request) string {
		calls.Add(1)
		return provider(req)
	})
	apiCheck(t, h, "action", h.admin, confirm, 200)
	if calls.Load() != 2 || m.next == nil || len(m.next.Sources) != 2 || strings.Contains(encoded(m.next), "demo-access") {
		t.Fatal("Missing or unsafe final checks")
	}
	originalKeys := s.Plan.ResourceKeys
	s.Plan.ResourceKeys = []string{"github:1"}
	if h.grantCurrent(*s, m.next) {
		t.Fatal("Changed project repository binding dispatched")
	}
	s.Plan.ResourceKeys = originalKeys
	before := s.Plan.Features[0].Revision
	s.Plan.Features[0].Revision++
	if h.grantCurrent(*s, m.next) {
		t.Fatal("Changed feature dispatched")
	}
	s.Plan.Features[0].Revision = before
	if !h.grantCurrent(*s, m.next) {
		t.Fatal("Unchanged feature rejected")
	}
	must(t, r, *m.next)
	m.next = nil
	if s.Projects[0].Stats.Completed != 1 || command(r, Action{Op: "archiveProject"}) == nil {
		t.Fatal("Unassigned tasks must remain open")
	}
}
func TestUnverifiedMergeStates(t *testing.T) {
	h := integrationFixture(t)
	b := h.integrations
	src := Source{"github", "org", "api", "github:1"}
	ch := ChangeRef{src.Key, "main", 22}
	for _, edit := range []string{"closed", "wrong branch", "wrong repo", "wrong number", "missing commit", "invalid timestamp"} {
		data := map[string]any{"merged": true, "number": 22, "head": map[string]string{"sha": sampleProof().Head}, "merge_commit_sha": sampleProof().Commit, "merged_at": sampleProof().MergedAt, "base": map[string]any{"ref": "main", "repo": map[string]int{"id": 1}}}
		switch edit {
		case "closed":
			data["merged"] = false
		case "wrong branch":
			data["base"].(map[string]any)["ref"] = "stage"
		case "wrong repo":
			data["base"].(map[string]any)["repo"] = map[string]int{"id": 2}
		case "wrong number":
			data["number"] = 33
		case "missing commit":
			delete(data, "merge_commit_sha")
		case "invalid timestamp":
			data["merged_at"] = "invalid"
		}
		b.client.Transport = providerTransport(func(*http.Request) string { return encoded(data) })
		if _, err := b.mergeRecord(t.Context(), src, "demo-access", ch); err == nil {
			t.Fatalf("Accepted %s", edit)
		}
	}
}

func TestFeatureRepositoryRefs(t *testing.T) {
	for _, ref := range []string{"main", "release/v2.0", "fix/issue-1", "dev/東京"} {
		if !validChangeRef(ChangeRef{"github:9", ref, 1}) {
			t.Errorf("Rejected branch %q", ref)
		}
	}
	for _, ref := range []string{"", "HEAD", "-b", "@", ".hidden", "@{x}", "x..y", "x\\y", "a/*.js", "a/", "/x", "x//y", "x/.a", "a.lock/b", "x.", "main\x01", "main\x7f", "x:y"} {
		if validChangeRef(ChangeRef{"gitlab:42", ref, 2}) {
			t.Errorf("Accepted invalid branch %q", ref)
		}
	}
}
