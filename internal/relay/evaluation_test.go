package relay

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// In 0.13 the legacy path still owns acceptance, even when the new result differs.
func TestLegacyCompletionBaseline(t *testing.T) {
	f := verifiedFixture()
	tasks := []Task{{ID: "one", Status: "accepted"}, {ID: "two", Status: "accepted"}}
	f.TaskIDs = append(f.TaskIDs, "two")
	p := &Plan{ID: "first", Features: []Feature{f}}
	if !f.ready(tasks) || summarizeProject(p, tasks, "").Completed != 2 {
		t.Fatal("confirmed legacy scope no longer counts both tasks")
	}
	p.Features[0].Confirmed = false
	if stats := summarizeProject(p, tasks, ""); stats.Approved != 2 || stats.Completed != 0 {
		t.Fatal("local approvals changed legacy totals")
	}
	f.Changes = append(f.Changes, ChangeRef{"gitlab:1", "stable", 22})
	f.Evidence = append(f.Evidence, nil)
	if f.ready(tasks) {
		t.Fatal("partial scope was ready")
	}
}

func approvedTask(id string) Task {
	t := Task{ID: id, Title: "Check input", Criteria: "Reject blanks", Code: "export const ok=true", Status: "accepted"}
	t.Workspace = &Workspace{CheckoutRequest: CheckoutRequest{Repository: "github:1"}}
	t.ApprovedRevision = t.revision()
	t.Check = &LocalCheck{Revision: t.ApprovedRevision, Status: "pass", Label: "Syntax passed"}
	return t
}

func TestEvaluationIsIndependentAndReadOnly(t *testing.T) {
	f := verifiedFixture()
	f.TaskIDs = []string{"one", "two"}
	f.Links = map[string][]string{"github:1/22": {"one", "two"}}
	tasks := []Task{approvedTask("one"), approvedTask("two")}
	f.Comparisons = map[string]map[string]Comparison{"github:1/22": {}}
	for _, task := range tasks {
		f.Comparisons["github:1/22"][task.ID] = Comparison{task.ApprovedRevision, sampleProof().Head, sampleProof().Commit, "match"}
	}
	tasks[1].Check.Status = "fail"
	p := &Plan{Features: []Feature{f}}
	before := encoded([]any{p, tasks})
	e := evaluate(p, tasks)
	if e.Current != 2 || e.Verified != 1 || e.Rows[0].Result != "Ready" || e.Rows[1].Result != "Blocked" {
		t.Fatalf("shared request %#v", e)
	}
	if encoded(e) != encoded(evaluate(p, tasks)) || encoded([]any{p, tasks}) != before {
		t.Fatal("mutation or non-determinism")
	}
	f.Changes = append(f.Changes, ChangeRef{"gitlab:1", "stable", 22})
	f.Links["gitlab:1/22"] = []string{"one"}
	row := evaluateTask(tasks[0], &f, "hybrid")
	if row.Required != 2 || row.Merged != 1 || row.Result != "Waiting" {
		t.Fatal("partial merge", row)
	}
	f.Evidence = append(f.Evidence, sampleProof())
	if evaluateTask(tasks[0], &f, "hybrid").Result != "Unavailable" {
		t.Fatal("different repository inherited coverage")
	}
	// Even a same-number merge from a different repository cannot prove the patch.
	f.Changes[1].Repository = "github:1"
	f.Changes[1].Number = 23
	f.Links["github:1/23"] = f.Links["gitlab:1/22"]
	delete(f.Links, "gitlab:1/22")
	f.Comparisons["github:1/23"] = map[string]Comparison{"one": {tasks[0].revision(), sampleProof().Head, sampleProof().Commit, "different"}}
	for _, policy := range []string{"hybrid", "strict", "autonomous"} {
		f.Verification = policy
		res := evaluateTask(tasks[0], &f, "hybrid")
		if res.Policy != policy || res.Result == "Ready" || res.Matched != 1 || (policy == "strict") != (res.Result == "Blocked") {
			t.Fatal(res)
		}
	}
	f.Comparisons["github:1/23"]["one"] = Comparison{tasks[0].revision(), sampleProof().Head, sampleProof().Commit, "match"}
	if evaluateTask(tasks[0], &f, "strict").Result != "Ready" {
		t.Fatal("verified changes not counted")
	}
	tasks[0].Code += " "
	if evaluateTask(tasks[0], &f, "hybrid").Result != "Unavailable" {
		t.Fatal("stale revision counted")
	}
	legacy := verifiedFixture()
	if evaluateTask(approvedTask("one"), &legacy, "hybrid").Required != 0 {
		t.Fatal("inferred legacy coverage")
	}
}

func TestScopeLinksAndPolicy(t *testing.T) {
	r := statusFixture(t)
	d := verifiedFixture().FeatureDraft
	a := Action{Op: "saveFeature", Draft: &d, Sources: []Source{{Key: "github:1"}}}
	for _, links := range []map[string][]string{
		{"github:1/22": {"two"}}, {"github:1/23": {"one"}}, {"github:1/22": {"one", "one"}}, {"github:1/22": {}},
	} {
		d.Links = links
		if command(r, a) == nil {
			t.Fatal("invalid links accepted")
		}
	}
	for _, ids := range [][]string{{"github:1/99"}, {"github:1/22", "github:1/22"}} {
		d.FinalChanges = ids
		d.Links = nil
		if command(r, a) == nil {
			t.Fatal("unscoped or duplicate target allowed")
		}
	}
	d.FinalChanges = []string{"github:1/22"}
	d.Links = map[string][]string{"github:1/22": {"one"}}
	if command(r, Action{Op: "verification", Choice: "off"}) == nil {
		t.Fatal("unexpected policy")
	}
	must(t, r, Action{Op: "verification", Choice: "strict"})
	must(t, r, a)
	must(t, r, Action{Op: "verification", Choice: "autonomous"})
	must(t, r, Action{Op: "open", PlanID: "second"})
	if r.state.Plan.Verification != "" {
		t.Fatal("policy crossed projects")
	}
	must(t, r, Action{Op: "open", PlanID: "first"})
	f := r.state.Plan.Features[0]
	if r.state.Plan.Verification != "autonomous" || f.Verification != "strict" || len(f.Links["github:1/22"]) != 1 {
		t.Fatal("scope lost or changed")
	}
	a.FeatureID = f.ID
	must(t, r, a)
	if r.state.Plan.Features[0].Verification != "autonomous" {
		t.Fatal("new scope did not pin project default")
	}
	must(t, r, Action{Op: "cancelProject"})
	if command(r, Action{Op: "verification", Choice: "strict"}) == nil {
		t.Fatal("changed a read-only project")
	}
}

func TestProjectedSnapshotAndReviewBinding(t *testing.T) {
	s := statusFixture(t).state
	h := integrationFixture(t)
	m := &machine{State: s, seen: time.Now()}
	h.machines[s.ID] = m
	resp := apiCheck(t, h, "workspace", h.admin, nil, 200).Body.String()
	rev := s.Tasks[1].revision()
	if !strings.Contains(resp, rev) || !strings.Contains(resp, "Evaluation") || m.State.Evaluation != nil || m.State.Tasks[1].DraftRevision != "" {
		t.Fatal("workspace annotation leaked or missing")
	}
	apiCheck(t, h, "action", h.admin, Action{Op: "checkMerge", Comparison: map[string]Comparison{"one": {Result: "match"}}}, 400)
	stale := Action{Op: "accept", TaskID: "two", DraftRevision: rev}
	s.Tasks[1].Code += " changed"
	if s.validateProjectAction(stale) == nil {
		t.Fatal("stale review")
	}
	m.seen = time.Now().Add(-time.Hour)
	if strings.Contains(apiCheck(t, h, "workspace", h.admin, nil, 200).Body.String(), `"Evaluation":`) {
		t.Fatal("offline counts shown as current")
	}
}

func TestLocalChecksNeverExecuteDraft(t *testing.T) {
	for _, c := range []struct{ name, code, want string }{
		{"main.go", "package main", "pass"}, {"x.go", "package main; func broken(", "fail"},
		{"x.ts", "const a = 1", "unavailable"},
		{"index.mjs", "export const item = ;", "fail"},
		{"index.mjs", "throw new Error('must never run')", "pass"},
	} {
		if strings.HasSuffix(c.name, ".mjs") {
			if _, err := exec.LookPath("node"); err != nil {
				continue
			}
		}
		got := localCheck(t.Context(), Task{Code: c.code}, []SourceFile{{c.name, c.code}})
		if got.Status != c.want || got.Files[c.name] != digest(c.code) {
			t.Errorf("%s %#v", c.name, got)
		}
	}
}

func TestDocumentAndReport(t *testing.T) {
	for _, kind := range []string{"document", "report"} {
		t.Run(kind, func(t *testing.T) {
			r := fixture(t)
			must(t, r, Action{Op: "ready", Choice: "api"})
			must(t, r, Action{Op: "install", Text: "Sample"})
			must(t, r, Action{Op: "add", Text: "Document input", Output: kind, Criteria: "Name inputs", Priority: "P1"})
			task := &r.state.Tasks[0]
			bin := t.TempDir()
			fake(t, bin, "codex", `if [ "$1" = login ]; then echo "Logged in using ChatGPT" >&2; exit 0; fi
prompt=$(/bin/cat)
case "$prompt" in
 *'Output: draft'*'Markdown'*) printf '%s' '{"text":"Decision","code":"# Inputs and outcomes","ok":true}';;
 *'Output: review'*) printf '%s' '{"text":"Reviewed","ok":true}';;
 *) exit 2;;
esac`)
			t.Setenv("PATH", bin)
			must(t, r, Action{Op: "task", TaskID: task.ID, Choice: "codex"})
			if task.Code != "# Inputs and outcomes" || task.Check == nil || task.Check.Status != "pass" {
				t.Fatal("missing deliverable")
			}
			approve := Action{Op: "accept", TaskID: task.ID, DraftRevision: task.revision()}
			if kind == "report" {
				if command(r, approve) == nil {
					t.Fatal("unconfirmed report accepted")
				}
				approve.Choice = "verified"
			}
			must(t, r, approve)
			if filepath.Ext(task.File) != ".md" || evaluateTask(*task, nil, "strict").Result != "Ready" {
				t.Fatal("non-code output required a merge")
			}
			if _, err := os.Stat(filepath.Join(r.state.Path, task.File)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCompareAtMergeCommit(t *testing.T) {
	for _, provider := range []string{"github", "gitlab"} {
		b := integrationFixture(t).integrations
		proof := *sampleProof()
		data := "package input\n"
		src := Source{Provider: provider, Key: provider + ":1"}
		task := approvedTask("one")
		task.Workspace = &Workspace{CheckoutRequest: CheckoutRequest{Repository: src.Key, Paths: []string{"input.go"}}, Changed: []string{"input.go"}}
		task.ApprovedRevision = task.revision()
		task.Check.Revision = task.ApprovedRevision
		task.Check.Files = map[string]string{"input.go": digest(data)}
		tree := strings.Repeat("c", 40)
		blob := fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(data), data))))
		b.client.Transport = providerTransport(func(req *http.Request) string {
			if req.Method != "GET" {
				t.Fatal("non-read request")
			}
			switch req.URL.RequestURI() {
			case "/repositories/1/git/commits/" + proof.Commit:
				return fmt.Sprintf(`{"sha":%q,"tree":{"sha":%q}}`, proof.Commit, tree)
			case "/repositories/1/git/trees/" + tree + "?recursive=1":
				return fmt.Sprintf(`{"sha":%q,"tree":[{"path":"input.go","type":"blob","mode":"100644","sha":%q}]}`, tree, blob)
			case "/repositories/1/git/blobs/" + blob, "/api/v4/projects/1/repository/files/input.go?ref=" + proof.Commit:
				return fmt.Sprintf(`{"file_path":"input.go","commit_id":%q,"sha":%q,"blob_id":%q,"size":%d,"content":%q,"encoding":"base64"}`, proof.Commit, blob, blob, len(data), base64.StdEncoding.EncodeToString([]byte(data)))
			default:
				t.Fatalf("unexpected read %s", req.URL.Path)
			}
			return ""
		})
		generation := b.generation.Load()
		compare := func() string {
			return b.compareFiles(t.Context(), src, "demo-access", generation, ChangeRef{src.Key, "main", 22}, proof, []string{"one"}, []Task{task})["one"].Result
		}
		if compare() != "match" {
			t.Fatal(provider, "missing match")
		}
		task.Check.Files["input.go"] = digest("different")
		if compare() != "different" {
			t.Fatal("content not compared")
		}
		b.generation.Add(1)
		if compare() != "unavailable" {
			t.Fatal("stale access accepted")
		}
	}
}

func TestTaskAndFinalDeliveryBoundaries(t *testing.T) {
	input, err := os.ReadFile("../../packages/contracts/verification-example.json")
	if err != nil {
		t.Fatal(err)
	}
	var want TaskEvaluation
	if err = json.Unmarshal(input, &want); err != nil {
		t.Fatal(err)
	}
	task := approvedTask("1")
	scope := verifiedFixture()
	scope.ID = "health"
	scope.TaskIDs = []string{task.ID}
	scope.Changes[0].Number = 128
	key := scope.Changes[0].key()
	scope.Links = map[string][]string{key: {task.ID}}
	scope.FinalChanges = []string{key}
	scope.Comparisons = map[string]map[string]Comparison{key: {task.ID: {task.revision(), sampleProof().Head, sampleProof().Commit, "match"}}}
	result := func() *Evaluation { return evaluate(&Plan{Features: []Feature{scope}}, []Task{task}) }
	if e := result(); encoded(e.Rows[0]) != encoded(want) || e.ReadyScopes != 1 || e.Verified != 1 {
		t.Fatal(encoded(e))
	}
	scope.Evidence[0].Head = strings.Repeat("c", 40)
	if result().Verified != 0 {
		t.Fatal("comparison survived a different request head")
	}
	scope.Evidence[0] = sampleProof()
	scope.Confirmed = false
	scope.Changes[0].Branch = "feature/api"
	scope.Changes = append(scope.Changes, ChangeRef{"github:1", "main", 130})
	scope.FinalChanges = []string{scope.Changes[1].key()}
	scope.Evidence = append(scope.Evidence, nil)
	if e := result(); e.Verified != 1 || e.Current != 0 || e.ReadyScopes != 0 || len(e.Scopes[0].Reasons) == 0 {
		t.Fatal("lost the independent task result")
	}
	scope.Evidence[1] = sampleProof()
	if e := result(); e.ReadyScopes != 1 || e.Current != 0 {
		t.Fatal("approval inferred from checks")
	}
	scope.FinalChanges = nil
	if result().ReadyScopes != 0 {
		t.Fatal("assumed a final target")
	}
	if localCheck(t.Context(), task, nil).Status == "pass" {
		t.Fatal("no files counted as success")
	}
}
