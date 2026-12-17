package relay

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerificationReports(t *testing.T) {
	for _, raw := range []string{
		`<testsuites><testsuite name="api"><testcase name="ok" time="0.5"/><testcase name="broken"><failure/></testcase></testsuite></testsuites>`,
		`{"testResults":[{"name":"module","assertionResults":[{"fullName":"ok","status":"passed","duration":500},{"fullName":"broken","status":"failed"}]}]}`,
		"{\"Action\":\"pass\",\"Package\":\"api\",\"Test\":\"ok\"}\n{\"Action\":\"fail\",\"Package\":\"api\",\"Test\":\"broken\"}",
		`{"suites":[{"title":"suite","specs":[{"title":"ok","tests":[{"results":[{"status":"passed"}]}]},{"title":"broken","tests":[{"results":[{"status":"failed"}]}]}]}]}`,
	} {
		r, e := parseTests([]byte(raw))
		if e != nil {
			t.Fatal(e, raw)
		}
		summary := summarizeTests(r, r)
		if summary.ExistingFailures != 1 || summary.Passed != 1 || summary.Failed != 1 {
			t.Fatal(summary)
		}
	}
	for _, raw := range []string{"", "{}", "<testsuite/>", `<testsuite><testcase name="x"/><testcase name="x"/></testsuite>`} {
		if _, e := parseTests([]byte(raw)); e == nil {
			t.Fatal("invalid report", raw)
		}
	}
	for _, raw := range []string{"LF:4\nLH:3\nend_of_record", "DA:1,0\nDA:2,2\nDA:3,2\nDA:4,1", `<coverage line-rate="0.75"/>`} {
		rate, e := parseCoverage([]byte(raw))
		if e != nil || *rate != 75 {
			t.Fatal(raw)
		}
	}
	for _, raw := range []string{"LF:1\nLH:2", "LF:0\nLH:0", `<coverage/>`, `<coverage line-rate="NaN"/>`} {
		if _, e := parseCoverage([]byte(raw)); e == nil {
			t.Fatal(raw)
		}
	}
	b, _ := parseTests([]byte(`<testsuite><testcase name="old"><failure/></testcase><testcase name="gone"/></testsuite>`))
	c, _ := parseTests([]byte(`<testsuite><testcase name="old"/><testcase name="new"><failure/></testcase></testsuite>`))
	d := summarizeTests(c, b)
	if d.Fixed != 1 || d.Added != 1 || d.Removed != 1 || d.NewFailures != 1 {
		t.Fatal(d)
	}
}

func checkFixture(t *testing.T) (*runner, Action, func(...string) string) {
	t.Helper()
	r := fixture(t)
	must(t, r, Action{Op: "ready", Choice: "api"})
	must(t, r, Action{Op: "install", Text: "Sample"})
	file := SourceFile{"app/main.ts", "old\n"}
	repo, git := inventoryRepo(t, []SourceFile{file, {"app/fixture.txt", "fixture\n"}})
	base := git("rev-parse", "HEAD")
	r.o.WorktreeRepos = map[string]string{"github:1": repo}
	task := Task{ID: "first", Status: "review", Title: "Update response", Criteria: "Return new", Workspace: &Workspace{CheckoutRequest: CheckoutRequest{Repository: "github:1", Branch: "main", Paths: []string{file.Path}}, Commit: base}}
	if e := task.stagePatch(t.Context(), t.TempDir(), &SourceSnapshot{Commit: base, Files: []SourceFile{file}}, []SourceFile{{file.Path, "new\n"}}); e != nil {
		t.Fatal(e)
	}
	r.state.Tasks = []Task{task}
	step := CheckStep{"Unit", "app", "sh", []string{"-c", `test "$(cat fixture.txt)" = fixture && test "$(cat main.ts)" = new && printf 'LOCAL_%s_VALUE' ONLY`}, true}
	r.state.Plan.Profiles = map[string]CheckProfile{"github:1": {Branch: "main", Commit: base, Revision: 1, Fingerprint: digest("profile"), Policy: &CheckPolicy{Regression: "all-pass", Steps: []CheckStep{step}}}}
	return r, Action{Op: "runChecks", TaskID: task.ID, Sources: sampleCheckout().Sources}, git
}

func TestVerificationLifecycle(t *testing.T) {
	r, a, git := checkFixture(t)
	accept := Action{Op: "accept", TaskID: a.TaskID, DraftRevision: r.state.Tasks[0].revision()}
	if command(r, accept) != errQuality {
		t.Fatal("pending evidence did not block")
	}
	repo := r.o.WorktreeRepos["github:1"]
	if e := writePrivate(filepath.Join(repo, "app/main.ts"), []byte("dirty")); e != nil {
		t.Fatal(e)
	}
	before := git("status", "--porcelain")
	old := board{Plan: r.state.Plan, Tasks: r.state.Tasks}
	must(t, r, a)
	clean(t, r)
	s := r.state
	v := s.Plan.Verifications[0]
	if v.Status != "passed" || len(v.Repositories) != 1 || git("status", "--porcelain") != before || strings.Contains(encoded(s), "LOCAL_ONLY_VALUE") {
		t.Fatalf("invalid result %+v", v)
	}
	data, e := os.ReadFile(filepath.Join(r.o.Dir, "verification", v.ID, v.Repositories[0].Steps[0].Log, "stdout"))
	if e != nil || string(data) != "LOCAL_ONLY_VALUE" {
		t.Fatal(e)
	}
	next := board{Plan: s.Plan, Tasks: s.Tasks}
	grant := recordChange{Operation: "runChecks", TaskID: a.TaskID, CheckKey: v.Binding}
	if !old.permitsChecks(next, grant, s.ID) || old.permitsChecks(next, recordChange{Operation: "edit"}, s.ID) {
		t.Fatal("bad history binding")
	}
	next.Project.Name = "changed"
	if old.permitsChecks(next, grant, s.ID) {
		t.Fatal("unrelated modification accepted")
	}
	must(t, r, accept)
	if !dependencyReady(r.state.Tasks[0]) {
		t.Fatal("unavailable syntax was not replaced")
	}
	p := s.Plan.Profiles["github:1"]
	p.Revision++
	s.Plan.Profiles["github:1"] = p
	if s.gateAllows(a.TaskID, "") || s.qualityOverview()[0].Status != "stale" {
		t.Fatal("stale policy")
	}
	p.Policy.Steps[0].Args = []string{"-c", "exit 5"}
	must(t, r, a)
	if r.state.Plan.Verifications[0].Status != "failed" || len(r.state.Plan.Verifications) != 2 {
		t.Fatal("failed retry")
	}
	p.Policy.Steps[0].Command = "missing-cude-test-program"
	must(t, r, a)
	if r.state.Plan.Verifications[0].Status != "unavailable" {
		t.Fatal("missing tool")
	}
	p.Policy.Steps[0] = CheckStep{"Mutate", "app", "sh", []string{"-c", "echo changed > main.ts"}, true}
	must(t, r, a)
	if r.state.Plan.Verifications[0].Status != "unavailable" {
		t.Fatal("mutated draft passed")
	}
}

func TestVerificationBaseline(t *testing.T) {
	r, a, _ := checkFixture(t)
	p := r.state.Plan.Profiles["github:1"].Policy
	drop := 2
	p.MaximumDrop = &drop
	p.MinimumCoverage = 75
	p.Regression = "no-new-regressions"
	step := &p.Steps[0]
	step.Args = []string{"-c", `echo '<testsuite><testcase name="one"><failure/></testcase></testsuite>' > "$CUDE_TEST_REPORT"
 echo 'LF:100' > "$CUDE_COVERAGE_REPORT"; echo 'LH:80' >> "$CUDE_COVERAGE_REPORT"; exit 1`}
	must(t, r, a)
	v := r.state.Plan.Verifications[0]
	if v.Status != "warning" || v.Repositories[0].Steps[0].Tests.ExistingFailures != 1 {
		t.Fatalf("%+v", v)
	}
	step.Args[1] = strings.Replace(step.Args[1], "echo 'LH:80'", `if grep -q new main.ts; then echo LH:77; else echo LH:80; fi`, 1)
	must(t, r, a)
	if r.state.Plan.Verifications[0].Status != "failed" {
		t.Fatal("coverage drop ignored")
	}
	p.MaximumDrop = nil
	p.MinimumCoverage = 0
	step.Args[1] = `if grep -q old main.ts; then exit 2; fi`
	must(t, r, a)
	if r.state.Plan.Verifications[0].Status != "unavailable" {
		t.Fatal("missing baseline passed")
	}
}

func TestVerificationAgents(t *testing.T) {
	r, a, _ := checkFixture(t)
	policy := r.state.Plan.Profiles["github:1"].Policy
	policy.RequireQA = true
	policy.RequireReview = true
	dir := t.TempDir()
	fake(t, dir, "codex", `if test "$1" = login; then echo 'Logged in using ChatGPT'; exit 0; fi
prompt=$(/bin/cat)
case "$prompt" in
 *LOCAL_ONLY_VALUE*) exit 7;;
 *"Plan independent acceptance"*) echo '{"plan":"Check fixture","commands":[{"Name":"QA smoke","Directory":"app","Command":"sh","Args":["-c","echo smoke > smoke.test && test -s smoke.test"]}]}' ;;
 *"Assess each acceptance"*"QA smoke"*) echo '{"verdict":"verified","assessment":"Smoke check passed."}' ;;
 *"Perform an independent code review"*"Smoke check passed"*) echo '{"verdict":"approved","summary":"Review complete.","findings":[{"severity":"high","category":"quality","file":"app/main.ts","line":1,"description":"Missing error handling","recommendation":"Handle errors"}]}' ;;
 *) exit 5;; esac`)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	r.state.Engines = runtimes()
	a.Runs = AgentRuns{qaRole: runFor("qa-agent", "codex"), reviewRole: runFor("reviewer", "codex")}
	must(t, r, a)
	v := r.state.Plan.Verifications[0]
	if v.Status != "failed" || !strings.Contains(v.Reason, "blocking") || len(v.Repositories[0].Steps) != 2 {
		t.Fatalf("%+v", v)
	}
	a.Runs[reviewRole] = a.Runs[qaRole]
	if r.state.independent(a) {
		t.Fatal("reviewer also performed QA")
	}
	clean(t, r)
}
func TestVerificationTimeout(t *testing.T) {
	r, a, _ := checkFixture(t)
	r.state.Plan.Profiles["github:1"].Policy.Steps[0].Args = []string{"-c", "sleep 60"}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if r.verifyChanges(ctx, a) == nil || r.state.Plan.Verifications[0].Status != "timed-out" || r.state.Checking {
		t.Fatal("deadline lost")
	}
	clean(t, r)
}

func TestVerificationFeatureHeads(t *testing.T) {
	r, a, git := checkFixture(t)
	// Simulate the externally prepared request head without writing via Cude.
	repo := r.o.WorktreeRepos["github:1"]
	if e := writePrivate(filepath.Join(repo, "app/main.ts"), []byte("new\n")); e != nil {
		t.Fatal(e)
	}
	git("commit", "-am", "first")
	head := git("rev-parse", "HEAD")
	repo2, git2 := inventoryRepo(t, []SourceFile{{"app/main.ts", "old\n"}, {"app/fixture.txt", "fixture\n"}})
	base2 := git2("rev-parse", "HEAD")
	if e := writePrivate(filepath.Join(repo2, "app/main.ts"), []byte("new\n")); e != nil {
		t.Fatal(e)
	}
	git2("commit", "-am", "second")
	head2 := git2("rev-parse", "HEAD")
	r.o.WorktreeRepos["gitlab:2"] = repo2
	p := r.state.Plan.Profiles["github:1"]
	p.Commit = base2
	r.state.Plan.Profiles["gitlab:2"] = p
	second := r.state.Tasks[0]
	second.ID = "second"
	w := *second.Workspace
	second.Workspace = &w
	w.Repository, w.Commit = "gitlab:2", base2
	w.Revision = second.revision()
	c := *second.Check
	c.Revision = w.Revision
	second.Check = &c
	r.state.Tasks = append(r.state.Tasks, second)
	f := Feature{ID: "scope", Revision: 1, Acceptance: "combined", FeatureDraft: FeatureDraft{Title: "Updates", Criteria: "Return new in both services", TaskIDs: []string{"first", "second"}, Changes: []ChangeRef{{"github:1", "main", 1}, {"gitlab:2", "main", 2}}, FinalChanges: []string{"github:1/1", "gitlab:2/2"}}, Evidence: make([]*MergeEvidence, 2)}
	r.state.Plan.Features = []Feature{f}
	a.Sources = append(a.Sources, Source{Key: "gitlab:2", Provider: "gitlab"})
	for i, task := range r.state.Tasks {
		must(t, r, Action{Op: "runChecks", TaskID: task.ID, Sources: a.Sources[i : i+1]})
		must(t, r, Action{Op: "accept", TaskID: task.ID, DraftRevision: task.revision()})
	}
	f.Review = f.reviewSet(r.state.Tasks, []string{head, head2})
	r.state.Plan.Features[0] = f
	a.TaskID = ""
	a.FeatureID = f.ID
	if r.state.featureQuality(f) {
		t.Fatal("task evidence replaced feature evidence")
	}
	must(t, r, a)
	v := r.state.Plan.Verifications[0]
	if !r.state.featureQuality(f) || len(v.Repositories) != 2 || v.Status != "passed" || f.Confirmed {
		t.Fatalf("combined check failed %+v", v)
	}
	auth := Action{Op: "authorizeMerge", FeatureID: f.ID, PlanID: r.state.Plan.ID, Manifest: f.Review.Manifest}
	if e := r.state.validateFeature(auth); e != nil {
		t.Fatal(e)
	}
	f.Review = f.reviewSet(r.state.Tasks, []string{head, base2})
	r.state.Plan.Features[0] = f
	if r.state.gate("", f.ID, "").Status != "stale" || r.state.validateFeature(auth) != errQuality {
		t.Fatal("moved head reused stale evidence")
	}
	must(t, r, a)
	if r.state.Plan.Verifications[0].Status != "unavailable" {
		t.Fatal("mismatched second tree passed")
	}
	clean(t, r)
}

func TestVerificationMCPRoundTrip(t *testing.T) {
	r, _, _ := checkFixture(t)
	h := integrationFixture(t)
	b := h.integrations
	if err := b.put("github", connection{Config: b.settings["github"].fingerprint(), Auth: credentials{Access: "test-grant"}, selection: selection{Resources: []Resource{{"1", "org", "api"}}, Selected: []string{"1"}, Checked: time.Now()}}, true); err != nil {
		t.Fatal(err)
	}
	key := token(32)
	if err := h.register(digest(key)); err != nil {
		t.Fatal(err)
	}
	r.state.ID = digest(key)[:16]
	poll := func() *Action {
		var res response
		if e := json.Unmarshal(apiCheck(t, h, "poll", key, r.state, 200).Body.Bytes(), &res); e != nil {
			t.Fatal(e)
		}
		return res.Command
	}
	poll()
	read, work := mintMCP(t, h, "read"), mintMCP(t, h, "work")
	handler := h.handler()
	call := func(secret, name string, args fields) string {
		args["machine"], args["project"] = r.state.ID, r.state.Current.ID
		return rpc(t, handler, secret, "", "tools/call", fields{"name": "cude_" + name, "arguments": args}, 200)
	}
	args := fields{"version": r.state.Version, "task": "first", "catalogVersion": h.catalog.Version}
	call(read.Secret, "run_verification", args)
	if poll() != nil {
		t.Fatal("read token ran checks")
	}
	result := call(work.Secret, "run_verification", args)
	cmd := poll()
	if cmd == nil || cmd.Op != "runChecks" {
		t.Fatal("not scheduled", result)
	}
	must(t, r, *cmd)
	poll()
	v := r.state.Plan.Verifications[0]
	for _, name := range []string{"verification_result", "test_results", "review_findings", "quality_gates", "verification_runs"} {
		q := fields{}
		if name != "quality_gates" && name != "verification_runs" {
			q["run"] = v.ID
		}
		result = call(read.Secret, name, q)
		if !strings.Contains(result, "structuredContent") || strings.Contains(result, "LOCAL_ONLY_VALUE") {
			t.Fatal(name, result)
		}
	}
	result = call(work.Secret, "retry_verification", fields{"version": r.state.Version, "run": v.ID, "catalogVersion": h.catalog.Version})
	if poll() == nil {
		t.Fatal("retry missing", result)
	}
}

func TestVerificationHistory(t *testing.T) {
	dsn := isolatedRecords(t)
	r, a, _ := checkFixture(t)
	h := newHub(directory(t))
	if err := openRecords(t.Context(), h, dsn); err != nil {
		t.Fatal(err)
	}
	defer h.records.db.Close()
	m := &machine{State: r.state}
	commit := func() error {
		s := r.state
		return h.records.commitBoard(t.Context(), m, s, board{Plan: s.Plan, Tasks: s.Tasks, Project: s.Current})
	}
	if err := commit(); err != nil {
		t.Fatal(err)
	}
	q, _ := r.state.checkScope(a.TaskID, "")
	a.checkoutFingerprint = q.key
	a.PlanID = r.state.Plan.ID
	if err := h.records.authorize(t.Context(), m, &a, localAdmin); err != nil {
		t.Fatal(err)
	}
	must(t, r, a)
	r.state.RecordPermit = a.RecordPermit
	v := &r.state.Plan.Verifications[0]
	v.Repositories[0].Steps[0].Exit = 1
	if err := commit(); err != recordConflict {
		t.Fatal("inconsistent evidence accepted", err)
	}
	v.Repositories[0].Steps[0].Exit = 0
	if err := commit(); err != nil {
		t.Fatal(err)
	}
	if m.heads[a.PlanID].Revision != 2 {
		t.Fatal("missing verification revision")
	}
}

func TestVerificationRecoveryAndOutputBounds(t *testing.T) {
	r, a, _ := checkFixture(t)
	p := r.state.Plan.Profiles["github:1"].Policy
	p.Steps[0].Args = []string{"-c", "head -c 1100000 /dev/zero"}
	must(t, r, a)
	v := r.state.Plan.Verifications[0]
	step := v.Repositories[0].Steps[0]
	file, err := os.Stat(filepath.Join(r.o.Dir, "verification", v.ID, step.Log, "stdout"))
	if err != nil || file.Size() != 1<<20 || !step.Truncated || v.Status != "passed" {
		t.Fatal("unbounded output", step, err)
	}
	if !r.state.gateAllows(a.TaskID, "") {
		t.Fatal("valid pass rejected")
	}
	r.state.CheckEnvironment = digest("changed")
	if r.state.gateAllows(a.TaskID, "") {
		t.Fatal("environment change ignored")
	}
	// A new attempt had started and saved its marker before a forced shutdown.
	v.ID = v.ID[:20] + token(12)
	v.Repositories = nil
	r.state.PendingCheck = &v
	r.state.Busy = "Verifying"
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	restored := runner{o: r.o}
	if err := restored.initialize(r.state.ID); err != nil {
		t.Fatal(err)
	}
	s := restored.state
	if s.PendingCheck != nil || s.Plan.Verifications[0].Status != "interrupted" || s.gateAllows(a.TaskID, "") {
		t.Fatal("stale pass after restart")
	}
}

func TestVerificationCancelAndOptional(t *testing.T) {
	r, a, _ := checkFixture(t)
	p := r.state.Plan.Profiles["github:1"].Policy
	p.Steps = append(p.Steps, CheckStep{"Extra", ".", "sh", []string{"-c", "exit 5"}, false})
	must(t, r, a)
	if r.state.Plan.Verifications[0].Status != "warning" || !r.state.gateAllows(a.TaskID, "") {
		t.Fatal("optional check blocked approval")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.publish = func(s State) {
		if strings.Contains(s.Busy, "candidate") {
			cancel()
		}
	}
	if r.verifyChanges(ctx, a) == nil || r.state.Plan.Verifications[0].Status != "canceled" || r.state.gateAllows(a.TaskID, "") {
		t.Fatal("cancellation lost")
	}
	clean(t, r)
}

func TestVerificationDiscoveryOrder(t *testing.T) {
	repo, git := inventoryRepo(t, []SourceFile{{"package.json", `{"scripts":{"test":"go test ./...","build":"npm run build --workspace ui"}}`}, {"ui/package.json", `{"scripts":{"build":"tsc"}}`}, {"package-lock.json", "{}"}, {"go.mod", "module sample\n"}})
	base := git("rev-parse", "HEAD")
	x := execution{dir: t.TempDir()}
	g, e := x.borrowObjects(t.Context(), repo, base)
	if e != nil {
		t.Fatal(e)
	}
	p, e := discoverProfile(g, "main", base)
	if e != nil || len(p.Suggested) != 5 || p.Suggested[0].Name != "Dependencies" || p.Suggested[1].Name != "build" {
		t.Fatal("unexpected order or duplicate wrapper", e, p.Suggested)
	}
}
