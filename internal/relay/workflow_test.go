package relay

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func directory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"projects", "jobs", "registry"} {
		if e := os.Mkdir(filepath.Join(dir, d), 0700); e != nil {
			t.Fatal(e)
		}
	}
	return dir
}
func fixture(t *testing.T) *runner {
	home := t.TempDir()
	t.Setenv("GEMINI_CLI_HOME", home)
	if err := os.Mkdir(filepath.Join(home, ".gemini"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".gemini", "settings.json"), []byte(`{"security":{"auth":{"selectedType":"oauth-personal"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	o := options{Dir: directory(t), Name: "demo", GitLabHost: "gitlab.com", Project: t.TempDir()}
	r := &runner{o: o, publish: func(State) {}}
	if e := r.initialize("machine"); e != nil {
		t.Fatal(e)
	}
	return r
}
func runFor(role string, ids ...string) AgentRun {
	var run AgentRun
	for _, spec := range defaultCatalog().Agents {
		if spec.Name == role || spec.ID == role {
			run.Spec = spec
		}
	}
	for _, id := range ids {
		profile, ok := (State{Models: defaults()}).model(id)
		if !ok {
			panic(id)
		}
		run.Profiles = append(run.Profiles, profile)
	}
	return run
}
func command(r *runner, a Action) error {
	if a.Runs == nil {
		a.Runs = AgentRuns{}
	}
	for _, role := range requiredRoles(r.state, a) {
		if _, ok := a.Runs[role]; !ok && a.Choice != "" {
			id := role
			if role != "Product Owner" && r.state.Plan != nil {
				id = r.state.Plan.step(role).AgentID
			}
			a.Runs[role] = runFor(id, a.Choice)
		}
	}
	a.Machine = r.state.ID
	a.Version = r.state.Version
	if a.PlanID == "" && r.state.Plan != nil {
		a.PlanID = r.state.Plan.ID
	}
	e := r.apply(context.Background(), a)
	r.state.Busy = ""
	r.state.Version++
	if e == nil {
		e = r.saveBoard()
	}
	return e
}
func must(t *testing.T, r *runner, a Action) {
	t.Helper()
	if err := command(r, a); err != nil {
		t.Fatalf("%s: %v", a.Op, err)
	}
}
func clean(t *testing.T, r *runner) {
	t.Helper()
	entries, e := os.ReadDir(filepath.Join(r.o.Dir, "jobs"))
	if e != nil || len(entries) != 0 {
		t.Fatal("temporary jobs retained", entries, e)
	}
}
func fake(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nset -eu\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
}

const actor = `case "$1" in
 login) echo "Logged in using ChatGPT" >&2; exit 0;;
 auth) case "$0" in *opencode) echo 'OpenAI oauth';; *) echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0;; esac; exit 0;;
esac
test -z "${CUDE_GITLAB_READ_TOKEN:-}" || exit 3
prompt=$(/bin/cat)
case "$prompt" in
 *'Recommend a development workflow'*)
 case "$prompt" in *'private-repo'*|*'secret-value'*) exit 7;; esac
 result='{"template":"planned","reason":"Requires platform review."}';;
 *'Draft task suggestions using'*) result='{"items":[{"title":"Search","criteria":"Query filters item list","priority":"P2"},{"title":"Search","criteria":"Duplicate","priority":"P1"},{"title":"Bad","criteria":"Unusable","priority":"BAD"}]}';;
 *'Output: draft'*) result='{"code":"export const ready = true;","text":"Added export","ok":true}';;
 *'Output: review'*) result='{"code":"","text":"Consider testing","ok":true}';;
 *) result='{"code":"","text":"Plan","ok":true}';;
esac
case "$0" in
 *opencode) test "$OPENCODE_PERMISSION" = '{"*":"deny"}'
  printf '{"type":"text","part":{"text":"%s"}}\n' "$(printf %s "$result" | /usr/bin/sed 's/"/\\"/g')";;
 *gemini) printf '{"response":"%s"}' "$(printf %s "$result" | /usr/bin/sed 's/"/\\"/g')";;
 *) printf %s "$result";;
esac
`

func TestExploreAllProviders(t *testing.T) {
	for _, engine := range []string{"codex", "claude", "gemini", "opencode"} {
		t.Run(engine, func(t *testing.T) {
			r := fixture(t)
			bin := t.TempDir()
			fake(t, bin, engine, actor)
			fake(t, bin, "glab", `test "$1" = "api"
 test "$5" = "GET"
 test "$6" = "projects/team%2Fprivate-repo"
 test "$GITLAB_TOKEN" = "dedicated"
 printf '%s' '{"path_with_namespace":"team/private-repo","default_branch":"main","description":"secret-value"}'`)
			t.Setenv("CUDE_GITLAB_READ_TOKEN", "dedicated")
			t.Setenv("PATH", bin)
			r.o.GitLab = "team/private-repo"
			os.MkdirAll(filepath.Join(r.o.Project, "apps/a"), 0700)
			os.MkdirAll(filepath.Join(r.o.Project, "apps/b"), 0700)
			for _, f := range []string{"main.tf", "terraform.tfstate", ".env", "wrangler.toml", ".gitlab-ci.yml"} {
				os.WriteFile(filepath.Join(r.o.Project, f), []byte("secret-value"), 0600)
			}
			must(t, r, Action{Op: "explore"})
			r.state.Engines = runtimes()
			r.state.auth(engine, "ok")
			must(t, r, Action{Op: "recommend", ModelID: engine})
			clean(t, r)
			p := r.state.Plan
			if len(p.Roles) != 3 || strings.Contains(encoded(p), "secret-value") || !p.Evidence.CI || !strings.Contains(encoded(p), "private-repo · main") {
				t.Fatalf("bad plan %s", encoded(p))
			}
			entries, _ := os.ReadDir(filepath.Join(r.o.Dir, "projects"))
			if len(entries) != 0 {
				t.Fatal("installed before approval")
			}
			if command(r, Action{Op: "install", PlanID: "old", Text: "bad"}) == nil {
				t.Fatal("stale approval accepted")
			}
			must(t, r, Action{Op: "install", Text: "Pilot"})
			if strings.Contains(encoded(p.Roles), "Explore") {
				t.Fatal("temporary role persisted")
			}
			clean(t, r)
		})
	}
}
func TestAdviceFailurePreservesLocalSetup(t *testing.T) {
	for _, script := range []string{"exit 1", "echo invalid", "echo '{\"template\":\"shell\"}'"} {
		r := fixture(t)
		bin := t.TempDir()
		t.Setenv("PATH", bin)
		fake(t, bin, "codex", script)
		r.state.Engines = runtimes()
		must(t, r, Action{Op: "explore"})
		before := encoded(r.state.Plan)
		if command(r, Action{Op: "recommend", ModelID: "codex"}) == nil {
			t.Fatal("unverified model accepted")
		}
		r.state.auth("codex", "ok")
		if command(r, Action{Op: "recommend", ModelID: "codex"}) == nil || encoded(r.state.Plan) != before {
			t.Fatal("failed advice changed setup")
		}
		clean(t, r)
	}
}
func TestCancellation(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	fake(t, bin, "claude", `if test "$1" = auth; then echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0; fi; /bin/sleep 15`)
	ctx, stop := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer stop()
	r.runs = AgentRuns{"step": runFor("Developer", "claude")}
	before := time.Now()
	err := r.invoke(ctx, "step", func(ctx context.Context, s session) error { return s.ask(ctx, "Test cancellation", &struct{}{}) })
	if err == nil || time.Since(before) > 4*time.Second {
		t.Fatal("failed to cancel child")
	}
	clean(t, r)
}
func TestReadyBoardAndReview(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	must(t, r, Action{Op: "ready", Choice: "api"})
	must(t, r, Action{Op: "install", Text: "Alpha", Criteria: "Local API"})
	first := r.state.Plan.ID
	must(t, r, Action{Op: "add", Text: "Add status", Criteria: "Returns 200", Priority: "P1"})
	must(t, r, Action{Op: "add", Text: "Follow up", Priority: "P3"})
	id := r.state.Tasks[0].ID
	must(t, r, Action{Op: "new"})
	must(t, r, Action{Op: "ready", Choice: "worker"})
	must(t, r, Action{Op: "install", Text: "Beta"})
	if len(r.state.Tasks) != 0 {
		t.Fatal("board isolation failed")
	}
	clean(t, r)
	must(t, r, Action{Op: "open", PlanID: first})
	if r.state.Current.Name != "Alpha" || len(r.state.Tasks) != 2 || r.state.Tasks[0].Criteria != "Returns 200" {
		t.Fatal("wrong project")
	}
	fake(t, bin, "codex", actor)
	t.Setenv("PATH", bin)
	must(t, r, Action{Op: "task", TaskID: id, Choice: "codex"})
	if command(r, Action{Op: "task", TaskID: r.state.Tasks[1].ID, Choice: "codex"}) == nil {
		t.Fatal("parallel task accepted")
	}
	must(t, r, Action{Op: "reject", TaskID: id, DraftRevision: r.state.Tasks[0].revision(), Text: "Try a named export"})
	must(t, r, Action{Op: "task", TaskID: id, Choice: "codex"})
	if command(r,Action{Op:"accept",TaskID:id})==nil {t.Fatal("missing standalone revision accepted")}
 must(t, r, Action{Op: "accept", TaskID: id, DraftRevision:r.state.Tasks[0].revision()})
	task := r.state.Tasks[0]
	if task.Status != "accepted" || len(task.Results) != 2 {
		t.Fatal("review missing")
	}
	b, err := os.ReadFile(filepath.Join(r.state.Path, task.File))
	if err != nil || string(b) != "export const ready = true;" {
		t.Fatal("draft not stored", err)
	}
	src, _ := os.ReadFile(filepath.Join(r.state.Path, "index.mjs"))
	if string(src) != apiCode {
		t.Fatal("template overwritten")
	}
	if err = r.save(); err != nil {
		t.Fatal(err)
	}
	next := runner{o: r.o}
	if err = next.initialize("machine"); err != nil || next.state.Tasks[0].Status != "accepted" {
		t.Fatal("not persisted", err)
	}
	clean(t, r)
}
func TestSetupFailure(t *testing.T) {
	r := fixture(t)
	t.Setenv("PATH", t.TempDir())
	must(t, r, Action{Op: "ready", Choice: "api"})
	if command(r, Action{Op: "install", Text: "Demo"}) == nil || r.state.Phase != "plan" {
		t.Fatal("installed without runtime")
	}
	clean(t, r)
}
func TestProviderValidation(t *testing.T) {
	for _, s := range []string{"owner/../test", "-x/y", "o/../", "abcd//a", "foo/a?x", "foo/a;b", "foo/$token"} {
		if validRepo(s, false) {
			t.Error(s)
		}
	}
	for _, u := range []string{"http://example.org", "https://a@b", "http://127.0.0.1:8080/other", "file:///tmp/"} {
		if validURL(u) {
			t.Error(u)
		}
	}
	t.Setenv("CUDE_GITHUB_READ_TOKEN", "demo")
	f := provider(options{GitHub: "org/app", GitLabHost: "gitlab.com"}, true, func(name string, args []string, k, v string) ([]byte, error) {
		if name != "gh" || strings.Join(args, " ") != "api --hostname github.com --method GET repos/org/app" || k != "GH_TOKEN" || v != "demo" {
			t.Fatal("provider invocation")
		}
		return []byte(`{"full_name":"org/app","default_branch":"main","temp_clone_token":"private"}`), nil
	})
	if f.Status != "read" || strings.Contains(encoded(f), "private") {
		t.Fatal(f)
	}
}
func TestPairingAndCommand(t *testing.T) {
	dir := directory(t)
	h := newHub(dir)
	ts := httptest.NewServer(h.handler())
	defer ts.Close()
	send := func(endpoint, key string, in, out any) error {
		return post(context.Background(), ts.URL, endpoint, key, in, out)
	}
	var code string
	var ok bool
	if send("code", "wrong", nil, &code) == nil {
		t.Fatal("unauthenticated dashboard")
	}
	if e := send("code", h.admin, nil, &code); e != nil {
		t.Fatal(e)
	}
	k := token(32)
	payload := map[string]string{"Key": k}
	if send("pair", code, payload, &ok) != nil || !ok {
		t.Fatal("pairing failed")
	}
	if send("pair", code, payload, &ok) == nil {
		t.Fatal("code replay accepted")
	}
	s := State{ID: digest(k)[:16], Version: 1, SupportsWorkflows: true}
	var reply response
	if e := send("poll", k, s, &reply); e != nil {
		t.Fatal(e)
	}
	a := Action{Machine: s.ID, Op: "ready", Choice: "api", Version: 1}
	if e := send("action", h.admin, a, &ok); e != nil {
		t.Fatal(e)
	}
	if send("poll", k, s, &reply) != nil || reply.Command == nil || reply.Command.Op != "ready" {
		t.Fatal("command delivery")
	}
	s.Version++
	if send("poll", k, s, &reply) != nil || reply.Command != nil {
		t.Fatal("command replay")
	}
	var list []machine
	if send("list", h.admin, nil, &list) != nil || len(list) != 1 || !list[0].Online {
		t.Fatal("missing machine")
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), k) || strings.Contains(string(raw), h.admin) {
		t.Fatal("credential leaked")
	}
}

func TestCloudAndAzure(t *testing.T) {
	o := options{Azure: "org/team/app", Worker: "sample", Account: strings.Repeat("a", 32)}
	t.Setenv("CUDE_CF_READ_TOKEN", "cf-demo")
	t.Setenv("CUDE_AZURE_READ_TOKEN", "azure-demo")
	calls := 0
	probe := func(name string, args []string, k, v string) ([]byte, error) {
		calls++
		switch name {
		case "wrangler":
			if strings.Join(args, " ") != "deployments list --name sample --json" || k != "CLOUDFLARE_API_TOKEN" || v != "cf-demo" {
				t.Fatal("worker arguments")
			}
			return []byte(`[{"annotation":"private"}]`), nil
		case "az":
			if strings.Join(args, " ") != "repos show --organization https://dev.azure.com/org --project team --repository app --detect false --output json" || k != "AZURE_DEVOPS_EXT_PAT" || v != "azure-demo" {
				t.Fatal("azure arguments")
			}
			return []byte(`{"name":"app","project":{"name":"team"},"defaultBranch":"refs/heads/main","description":"private"}`), nil
		}
		t.Fatal("unrecognized CLI")
		return nil, nil
	}
	s := inspect(o, probe)
	if calls != 2 || !s.Cloud || strings.Contains(encoded(s), "private") || !strings.Contains(encoded(s), "org/team/app · main") {
		t.Fatal(s)
	}
	o.Worker = "../secret"
	if validTargets(o) {
		t.Fatal("unsafe Worker name")
	}
}

func TestPlanningNeedsApproval(t *testing.T) {
	r := fixture(t)
	r.state.Plan = templatePlan("api")
	r.state.Phase = "active"
	r.state.Path = t.TempDir()
	bin := t.TempDir()
	fake(t, bin, "claude", actor)
	t.Setenv("PATH", bin)
	must(t, r, Action{Op: "planTasks", Choice: "claude", Text: "Search by name"})
	if len(r.state.Tasks) != 0 || len(r.state.Ideas) != 1 {
		t.Fatal("unreviewed or duplicate task")
	}
	must(t, r, Action{Op: "idea", Choice: "0"})
	if len(r.state.Tasks) != 1 || r.state.Tasks[0].Status != "backlog" || len(r.state.Ideas) > 0 {
		t.Fatal("wrong task state")
	}
	if command(r, Action{Op: "idea", Choice: "0"}) == nil {
		t.Fatal("idea replay")
	}
	clean(t, r)
}

func TestHubRunnerRoundTrip(t *testing.T) {
	bin := t.TempDir()
	if err := os.Symlink(lookup("node"), filepath.Join(bin, "node")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	dir := directory(t)
	h := newHub(dir)
	ts := httptest.NewServer(h.handler())
	defer ts.Close()
	key := token(32)
	if err := h.register(digest(key)); err != nil {
		t.Fatal(err)
	}
	o := options{Dir: directory(t), Name: "runner", ShareExecutions: true, Hub: ts.URL, GitLabHost: "gitlab.com"}
	r := &runner{o: o}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.loop(ctx, key) }()
	waitFor := func(phase string) State {
		t.Helper()
		until := time.Now().Add(6 * time.Second)
		for time.Now().Before(until) {
			var list []machine
			if err := post(ctx, ts.URL, "list", h.admin, nil, &list); err != nil {
				t.Fatal(err)
			}
			if len(list) > 0 && list[0].State.Phase == phase && list[0].State.Busy == "" && !list[0].Pending {
				return list[0].State
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatal("phase not reached", phase)
		return State{}
	}
	submit := func(s State, a Action) {
		t.Helper()
		a.Version = s.Version
		a.Machine = s.ID
		a.CatalogVersion = 1
		if s.Plan != nil {
			a.PlanID = s.Plan.ID
		}
		var ok bool
		if err := post(ctx, ts.URL, "action", h.admin, a, &ok); err != nil || !ok {
			t.Fatal("command failed", err)
		}
	}
	s := waitFor("choose")
	submit(s, Action{Op: "ready", Choice: "api"})
	p := waitFor("plan")
	submit(p, Action{Op: "install", Text: "Pilot"})
	active := waitFor("active")
	if active.Current.Name != "Pilot" || active.Path == "" {
		t.Fatal("setup failed")
	}
	x := sampleExecution(t, o.Dir, active.ID, active.Current.ID)
	var page executionPage
	if err := post(ctx, ts.URL, "executions", h.admin, executionQuery{Machine: active.ID, Project: active.Current.ID, Run: x.ID}, &page); err != nil || len(page.Runs) != 1 || page.Runs[0].ID != x.ID {
		t.Fatal("end-to-end execution read", err)
	}
	if os.Getenv("CUDE_TEST_EXECUTION_BROWSER") == "1" {
		checkExecutionBrowser(t, o.Dir, ts.URL, h.admin, active.ID, active.Current.ID, x.ID)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestModelPriorityQuotaAndAuth(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "claude", `if test "$1" = auth; then echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0; fi
 case "$*" in *"--model claude-fable-5-2 --effort high"*) echo 'rate_limit_error' >&2; exit 1;; *) exit 1;; esac`)
	fake(t, bin, "codex", `if test "$1" = login; then echo "Logged in using ChatGPT"; exit 0; fi
 case "$*" in *"--model gpt-5.5"*'model_reasoning_effort="high"'*) echo 'HTTP 429' >&2; exit 1;; *) exit 1;; esac`)
	fake(t, bin, "gemini", `case "$*" in *"--model gemini-3.5-flash"*) :;; *) exit 1;; esac
`+actor)
	t.Setenv("PATH", bin)
	r.state.Plan = templatePlan("api")
	r.state.Phase = "active"
	r.state.Path = t.TempDir()
	must(t, r, Action{Op: "refresh"})
	if r.state.Auth["gemini"].Value != "unknown" || r.state.Auth["codex"].Value != "ok" || r.state.Auth["claude"].Value != "ok" {
		t.Fatal(r.state.Auth)
	}
	must(t, r, Action{Op: "planTasks", Text: "Make search faster", Runs: AgentRuns{"Product Owner": runFor("Product Owner", "fable52-high", "gpt55-high", "gemini35-flash")}})
	if len(r.state.Ideas) != 1 || r.state.Checked["fable52-high"].Value != "quota" || r.state.Checked["gpt55-high"].Value != "quota" || r.state.Checked["gemini35-flash"].Value != "ok" {
		t.Fatal(r.state.Events)
	}
	clean(t, r)
}
func TestAuthFailureNeverSwitchesProvider(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "claude", "exit 1")
	fake(t, bin, "codex", actor)
	t.Setenv("PATH", bin)
	r.state.Engines = runtimes()
	r.runs = AgentRuns{"step": runFor("Developer", "claude", "codex")}
	if r.invoke(context.Background(), "step", func(ctx context.Context, s session) error { return s.ask(ctx, "Test authentication", &struct{}{}) }) == nil || r.state.Checked["codex"].Value != "" || r.state.Auth["claude"].Value != "login" {
		t.Fatal("authentication leaked to fallback")
	}
	clean(t, r)
}
func TestResumeOnlyIncompleteRole(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "codex", actor)
	fake(t, bin, "claude", `if test "$1" = auth; then echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0; fi; echo 'usage_limit_reached' >&2; exit 1`)
	t.Setenv("PATH", bin)
	r.state.Engines = runtimes()
	r.state.Plan = templatePlan("api")
	r.state.Phase = "active"
	r.state.Path = t.TempDir()
	must(t, r, Action{Op: "add", Text: "Define readiness", Priority: "P1"})
	id := r.state.Tasks[0].ID
	if command(r, Action{Op: "task", TaskID: id, Choice: "codex", Runs: AgentRuns{r.state.Plan.Roles[1]: runFor("Reviewer", "claude")}}) == nil || r.state.Tasks[0].Status != "waiting" || len(r.state.Tasks[0].Results) != 1 {
		t.Fatal("bad checkpoint")
	}
	must(t, r, Action{Op: "task", TaskID: id, Choice: "codex"})
	if len(r.state.Tasks[0].Results) != 2 || r.state.Tasks[0].Status != "review" {
		t.Fatal("resume failed")
	}
	clean(t, r)
}
func TestManualSwitch(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "claude", `if test "$1" = auth; then echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0; fi; /bin/sleep 15`)
	fake(t, bin, "codex", actor)
	t.Setenv("PATH", bin)
	r.state.Engines = runtimes()
	r.jump = make(chan string, 2)
	r.publish = func(s State) {
		if s.Next != "" {
			select {
			case r.jump <- s.Attempt:
			default:
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	r.runs = AgentRuns{"step": runFor("Developer", "claude", "codex")}
	var engine string
	err := r.invoke(ctx, "step", func(sub context.Context, s session) error {
		engine = s.profile.ID
		return s.ask(sub, "Test manual switching", &map[string]any{})
	})
	if err != nil || engine != "codex" {
		t.Fatal("switch failed", err)
	}
	clean(t, r)
}

func TestGeminiAuthStatus(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "gemini", `echo "Authentication required" >&2; exit 1`)
	t.Setenv("PATH", bin)
	if err := r.probeAuth(context.Background(), ""); err != nil || r.state.Auth["gemini"].Value != "unknown" {
		t.Fatal("unverified session must be unknown")
	}
	if err := r.probeAuth(context.Background(), "gemini"); err == nil || r.state.Auth["gemini"].Value != "login" {
		t.Fatal("failed sign-in not reported")
	}
	fake(t, bin, "gemini", `echo '{"response":"{\"ready\":true}"}'`)
	if err := r.probeAuth(context.Background(), "gemini"); err != nil || r.state.Auth["gemini"].Value != "ok" {
		t.Fatal("verification failed", err)
	}
	clean(t, r)
}
