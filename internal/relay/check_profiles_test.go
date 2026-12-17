package relay

import (
	"context"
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

func inventoryRepo(t *testing.T, files []SourceFile) (string, func(...string) string) {
	t.Helper()
	bin, e := exec.LookPath("git")
	if e != nil {
		t.Skip("requires Git")
	}
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Dir = repo
		cmd.Env = []string{"HOME=" + repo, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid"}
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v %s", args[0], err, raw)
		}
		return strings.TrimSpace(string(raw))
	}
	git("init", "--template=", "--initial-branch=main", ".")
	if e := writeSources(repo, files); e != nil {
		t.Fatal(e)
	}
	git("add", ".")
	git("commit", "-m", "fixture")
	return repo, git
}

func TestProfileDiscovery(t *testing.T) {
	repo, git := inventoryRepo(t, []SourceFile{
		{"package.json", `{"packageManager":"pnpm@9","scripts":{"lint":"touch PRIVATE_VALUE","deploy":"never"}}`},
		{"pnpm-lock.yaml", "lockfileVersion: 9"},
		{"ui/package.json", `{"scripts":{"test:unit":"vitest run","build":"demo","test:e2e":"playwright test"},"dependencies":{"react":"1"},"devDependencies":{"vitest":"2"}}`},
		{"ui/playwright.config.ts", "unused"}, {"ui/vite.config.ts", "unused"}, {"ui/src/api.spec.ts", "unused"},
		{"services/api/go.mod", "module example"}, {"services/api/endpoint_test.go", "unused"},
		{"ml/pyproject.toml", "[project]"}, {"ml/tests/test_sample.py", "unused"},
		{"vendor/package.json", "invalid"}, {"vendor/ignored_test.go", "unused"},
		{"other/package.json", `{"scripts":{"test":"yes"}}`}, {"other/yarn.lock", "test"},
		{"src/opaque.txt", "private"}, {"private.env", "PRIVATE_VALUE"},
	})
	base := git("rev-parse", "HEAD")
	if e := os.Symlink("../package.json", filepath.Join(repo, "src", "package.json")); e != nil {
		t.Fatal(e)
	}
	git("add", "src/package.json")
	git("commit", "-m", "link")
	commit := git("rev-parse", "HEAD")
	if err := writePrivate(filepath.Join(repo, "package.json"), []byte("dirty checkout")); err != nil {
		t.Fatal(err)
	}
	before := git("status", "--porcelain")
	r := fixture(t)
	must(t, r, Action{Op: "ready", Choice: "api"})
	must(t, r, Action{Op: "install", Text: "Sample"})
	r.o.WorktreeRepos = map[string]string{"github:1": repo}
	a := Action{Op: "scanProfile", Profile: &ProfileRequest{Repository: "github:1", Branch: "main", WithQA: true}, Sources: sampleCheckout().Sources, Snapshot: &SourceSnapshot{Commit: commit}, Runs: AgentRuns{qaRole: runFor("qa-agent", "codex")}}
	dir := t.TempDir()
	fake(t, dir, "codex", `if test "$1" = login; then echo 'Logged in using ChatGPT'; exit 0; fi
prompt=$(/bin/cat)
case "$prompt" in *PRIVATE_VALUE*|*deploy-never*|*'dirty checkout'*|*'private.env'*) exit 7;; esac
case "$prompt" in *'testFiles":3'*'Vitest'*) printf '%s' '{"strategy":"Check API errors before browser tests.","additional":[{"Name":"Schema checks","Directory":"services/api","Command":"go","Args":["test","-run","Schema"],"Required":false}]}';; *) exit 5;; esac`)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	r.state.Engines = runtimes()
	must(t, r, a)
	p := r.state.Plan.Profiles["github:1"]
	data := encoded(p)
	for _, expected := range []string{"Python tests", "Go vet", "Race detection", "React", "Playwright", "Vite", "Vitest", `"Command":"pnpm","Args":["run","test:unit"]`, `"Command":"yarn","Args":["run","test"]`, `"Agent":"qa-agent"`, "Schema checks"} {
		if !strings.Contains(data, expected) {
			t.Fatal(expected, data)
		}
	}
	if p.Tests != 3 || p.Revision != 1 || p.Commit != commit || p.Advice.SpecRevision != 1 || strings.Contains(data, "PRIVATE_VALUE") || strings.Contains(data, "deploy") || strings.Contains(data, "src/") || strings.Contains(data, repo) || git("status", "--porcelain") != before {
		t.Fatal("incorrect inventory", data)
	}
	if err := command(r, a); err != versionConflict {
		t.Fatal("stale scan", err)
	}
	policy := &CheckPolicy{Regression: "no-new-regressions", MinimumCoverage: 83, Steps: []CheckStep{{"Custom", "ui", "local-check", []string{"all"}, true}}}
	save := Action{Op: "saveProfile", Profile: &ProfileRequest{Repository: "github:1", Branch: "main", Revision: 1, Policy: policy}, Sources: a.Sources}
	must(t, r, save)
	a.Profile.Revision = 2
	fake(t, dir, "codex", `if test "$1" = login; then echo 'Logged in using ChatGPT'; exit 0; fi
/bin/cat >/dev/null
echo '{"strategy":"Override","additional":[],"policy":{"MinimumCoverage":0}}'`)
	check := encoded(r.state.Plan)
	if err := command(r, a); err == nil || encoded(r.state.Plan) != check {
		t.Fatal("malformed agent output accepted")
	}
	a.Profile.WithQA = false
	a.Runs = nil
	a.Snapshot.Commit = strings.Repeat("a", 40)
	if err := command(r, a); err == nil || encoded(r.state.Plan) != check {
		t.Fatal("missing commit accepted")
	}
	a.Snapshot.Commit = base
	must(t, r, a)
	p = r.state.Plan.Profiles["github:1"]
	if p.Advice != nil || p.Commit != base || p.Revision != 3 || encoded(p.Policy) != encoded(policy) {
		t.Fatal("rescan changed owner settings")
	}
	records := readRuns(t, r)
	if len(records.Runs) != 4 || records.Runs[0].Base != base || records.Runs[0].Repository != "github:1" || len(records.Runs[0].Attempts) != 0 || len(records.Runs[3].Attempts) != 1 {
		t.Fatal("missing execution identity")
	}
	for _, x := range records.Runs {
		if !(executionQuery{Machine: r.state.ID, Project: r.state.Current.ID}).accepts(x) {
			t.Fatal("unreadable inventory record")
		}
	}
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	if err := r.initialize(r.state.ID); err != nil || encoded(r.state.Plan.Profiles["github:1"]) != encoded(p) {
		t.Fatal("lost saved profile", err)
	}
	clean(t, r)
}

func TestProfileDispatch(t *testing.T) {
	for _, provider := range []string{"github", "gitlab"} {
		t.Run(provider, func(t *testing.T) {
			h := integrationFixture(t)
			b := h.integrations
			x := connection{Config: b.settings[provider].fingerprint(), Auth: credentials{Access: "demo-access"}, selection: selection{Resources: []Resource{{"1", "org", "api"}}, Selected: []string{"1"}, Checked: time.Now()}}
			if err := b.put(provider, x, true); err != nil {
				t.Fatal(err)
			}
			key := provider + ":1"
			r := statusFixture(t)
			s := &r.state
			s.Plan.Kind = "connected"
			s.Plan.ResourceKeys = []string{key}
			s.SupportsProfiles = true
			m := &machine{State: *s, seen: time.Now()}
			h.machines[s.ID] = m
			count := 0
			b.client.Transport = providerTransport(func(req *http.Request) string {
				count++
				if req.Method != "GET" || !strings.HasSuffix(req.URL.RequestURI(), "/branches/test%2Fref") {
					t.Fatal("unexpected request")
				}
				return fmt.Sprintf(`{"name":"test/ref","commit":{"sha":%q,"id":%q}}`, strings.Repeat("a", 40), strings.Repeat("b", 40))
			})
			a := Action{Op: "scanProfile", PlanID: s.Plan.ID, Machine: s.ID, Version: s.Version, CatalogVersion: h.catalog.Version, Profile: &ProfileRequest{Repository: provider + ":2", Branch: "test/ref"}}
			apiCheck(t, h, "action", h.admin, a, 409)
			a.Profile.Repository = key
			a.Profile.WithQA = true
			apiCheck(t, h, "action", h.admin, a, 409)
			a.Profile.WithQA = false
			a.Snapshot = sampleCheckout().Snapshot
			apiCheck(t, h, "action", h.admin, a, 400)
			a.Snapshot = nil
			if count != 0 {
				t.Fatal("read before scope check")
			}
			apiCheck(t, h, "action", h.admin, a, 200)
			cmd := m.next
			want := map[string]string{"github": "a", "gitlab": "b"}[provider]
			if count != 1 || cmd == nil || !h.grantCurrent(m.State, cmd) || cmd.Snapshot.Commit != strings.Repeat(want, 40) || strings.Contains(encoded(cmd), "demo-access") {
				t.Fatal("invalid bound scan")
			}
			b.generation.Add(1)
			if h.grantCurrent(m.State, cmd) {
				t.Fatal("revoked grant accepted")
			}
		})
	}
}

func TestProfileHistory(t *testing.T) {
	dsn := isolatedRecords(t)
	h := newHub(directory(t))
	if err := openRecords(t.Context(), h, dsn); err != nil {
		t.Fatal(err)
	}
	defer h.records.db.Close()
	s := historyFixture("runner")
	s.SupportsProfiles, s.SupportsIntegrations = true, true
	m := &machine{State: s}
	b := board{Plan: s.Plan, Project: s.Current, Tasks: s.Tasks}
	ctx := t.Context()
	if err := h.records.commitBoard(ctx, m, s, b); err != nil {
		t.Fatal(err)
	}
	q := &ProfileRequest{Repository: "github:1", Branch: "main"}
	a := Action{Op: "scanProfile", Profile: q, PlanID: "first", Snapshot: sampleCheckout().Snapshot}
	if e := h.records.authorize(ctx, m, &a, localAdmin); e != nil {
		t.Fatal(e)
	}
	s.RecordPermit = a.RecordPermit
	p := CheckProfile{Branch: "main", Commit: a.Snapshot.Commit, Revision: 1, Fingerprint: digest("inventory")}
	s.Plan.Profiles = map[string]CheckProfile{q.Repository: p}
	if e := h.records.commitBoard(ctx, m, s, b); e != nil {
		t.Fatal(e)
	}
	q.Revision = 1
	q.Policy = &CheckPolicy{Regression: "all-pass", MinimumCoverage: 80, Steps: []CheckStep{{"Test", ".", "go", []string{"test", "./..."}, true}}}
	a.Op = "saveProfile"
	a.Snapshot = nil
	if h.records.authorize(ctx, m, &a, Actor{Role: memberRole}) == nil {
		t.Fatal("member changed policy")
	}
	if e := h.records.authorize(ctx, m, &a, localAdmin); e != nil {
		t.Fatal(e)
	}
	s.RecordPermit = a.RecordPermit
	p.Revision++
	p.Policy = q.Policy
	p.Policy.MinimumCoverage = 10
	s.Plan.Profiles[q.Repository] = p
	if e := h.records.commitBoard(ctx, m, s, b); e != recordConflict {
		t.Fatal("tampered command", e)
	}
	p.Policy.MinimumCoverage = 80
	if e := h.records.commitBoard(ctx, m, s, b); e != nil {
		t.Fatal(e)
	}
	q.Revision = 2
	q.Policy = nil
	a.Op = "scanProfile"
	a.Snapshot = sampleCheckout().Snapshot
	if e := h.records.authorize(ctx, m, &a, localAdmin); e != nil {
		t.Fatal(e)
	}
	s.RecordPermit = a.RecordPermit
	p.Revision++
	p.Policy = nil
	s.Plan.Profiles[q.Repository] = p
	if e := h.records.commitBoard(ctx, m, s, b); e != recordConflict {
		t.Fatal("rescan erased policy", e)
	}
	if m.heads["first"].Revision != 3 {
		t.Fatal("wrong history length")
	}
}

func TestProfileCatalogUpgrade(t *testing.T) {
	old := defaultCatalog()
	old.Agents = old.Agents[:4]
	old.Agents = append(old.Agents, AgentSpec{ID: "custom", Name: "QA Agent", Revision: 3})
	old.upgrade()
	if i, agent := old.find("qa-agent"); i < 0 || agent.Name == "QA Agent" || old.Version != 2 {
		t.Fatal("failed upgrade")
	}
	data := encoded(old)
	old.upgrade()
	if encoded(old) != data {
		t.Fatal("catalog changed twice")
	}
}

func TestProfileMCP(t *testing.T) {
	h := newHub(directory(t))
	handler := h.handler()
	for _, scope := range []string{"read", "work", "manage"} {
		key := mintMCP(t, h, scope)
		list := rpc(t, handler, key.Secret, "", "tools/list", fields{}, 200)
		if !strings.Contains(list, "cude_verification_profiles") || strings.Contains(list, "cude_discover_checks") != (scope != "read") || strings.Contains(list, "cude_save_verification_profile") != (scope == "manage") {
			t.Fatal(scope)
		}
	}
}

func TestProfileUnknownAndInvalid(t *testing.T) {
	repo, git := inventoryRepo(t, []SourceFile{{"foo.xyz", "unknown language"}})
	x := &execution{dir: t.TempDir()}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	commit := git("rev-parse", "HEAD")
	g, e := x.borrowObjects(ctx, repo, commit)
	if e != nil {
		t.Fatal(e)
	}
	p, e := discoverProfile(g, "main", commit)
	if e != nil || len(p.steps()) != 0 || p.Tests != 0 {
		t.Fatal("unsupported tools invented checks")
	}
	if e := writePrivate(filepath.Join(repo, "package.json"), []byte("invalid")); e != nil {
		t.Fatal(e)
	}
	git("add", ".")
	git("commit", "-m", "invalid")
	if _, e := discoverProfile(g, "main", git("rev-parse", "HEAD")); e == nil {
		t.Fatal("malformed manifest accepted")
	}
	var settings CheckPolicy
	if json.Unmarshal([]byte(`{"Regression":"all-pass","MinimumCoverage":101,"Steps":[{"Name":"Test","Command":"custom","Directory":"."}]}`), &settings) != nil || settings.valid() {
		t.Fatal("invalid coverage")
	}
	settings.MinimumCoverage = 0
	settings.Steps[0].Directory = "../other"
	if settings.valid() {
		t.Fatal("invalid directory")
	}
}

func TestProfileRoundTrip(t *testing.T) {
	repo, git := inventoryRepo(t, []SourceFile{{"package.json", `{"scripts":{"check:contracts":"UNSHARED_BODY","lint":"example"}}`}})
	commit := git("rev-parse", "HEAD")
	h := integrationFixture(t)
	b := h.integrations
	if err := b.put("github", connection{Config: b.settings["github"].fingerprint(), Auth: credentials{Access: "test-grant"}, selection: selection{Resources: []Resource{{"1", "org", "api"}}, Selected: []string{"1"}, Checked: time.Now()}}, true); err != nil {
		t.Fatal(err)
	}
	b.client.Transport = providerTransport(func(req *http.Request) string {
		if req.Method != "GET" || req.URL.RequestURI() != "/repositories/1/branches/main" {
			t.Fatal("unexpected provider request")
		}
		return fmt.Sprintf(`{"name":"main","commit":{"sha":%q}}`, commit)
	})
	key := token(32)
	if err := h.register(digest(key)); err != nil {
		t.Fatal(err)
	}
	r := fixture(t)
	r.state.ID = digest(key)[:16]
	must(t, r, Action{Op: "connected", Sources: sampleCheckout().Sources})
	must(t, r, Action{Op: "install", Text: "Test project", Sources: sampleCheckout().Sources})
	r.o.WorktreeRepos = map[string]string{"github:1": repo}
	dir := t.TempDir()
	fake(t, dir, "codex", `if test "$1" = login; then echo 'Logged in using ChatGPT'; exit 0; fi
prompt=$(/bin/cat)
case "$prompt" in *UNSHARED_BODY*) exit 7;; *check:contracts*) printf '%s' '{"strategy":"Include contract tests.","additional":[]}';; *) exit 5;; esac`)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	r.state.Auth = map[string]Status{"codex": {Value: "ok"}}
	r.state.Engines = runtimes()
	poll := func() *Action {
		var res response
		if e := json.Unmarshal(apiCheck(t, h, "poll", key, r.state, 200).Body.Bytes(), &res); e != nil {
			t.Fatal(e)
		}
		return res.Command
	}
	poll()
	id, project := r.state.ID, r.state.Current.ID
	applyChange(t, h, AgentChange{Op: "assign", Machine: id, AgentID: "qa-agent"})
	applyChange(t, h, AgentChange{Op: "configure", Machine: id, AgentID: "qa-agent", Profiles: runFor("qa-agent", "codex").Profiles})
	manage := mintMCP(t, h, "manage")
	work := mintMCP(t, h, "work")
	handler := h.handler()
	call := func(secret, name string, args fields) string {
		args["machine"], args["project"] = id, project
		return rpc(t, handler, secret, "", "tools/call", fields{"name": "cude_" + name, "arguments": args}, 200)
	}
	scan := fields{"version": r.state.Version, "repository": "github:1", "branch": "main", "revision": 0, "withQA": true, "catalogVersion": h.catalog.Version}
	result := call(work.Secret, "discover_checks", scan)
	cmd := poll()
	if cmd == nil || cmd.Profile == nil || cmd.Runs[qaRole].Spec.ID != "qa-agent" || !strings.Contains(result, "accepted") {
		t.Fatal("missing QA dispatch", result)
	}
	must(t, r, *cmd)
	poll()
	result = call(work.Secret, "verification_profiles", fields{})
	if !strings.Contains(result, commit) || !strings.Contains(result, "Include contract tests.") || strings.Contains(result, "UNSHARED_BODY") {
		t.Fatal("invalid inventory", result)
	}
	save := fields{"version": r.state.Version, "repository": "github:1", "branch": "main", "revision": 1, "policy": CheckPolicy{Regression: "all-pass", MinimumCoverage: 85, Steps: []CheckStep{{"Contract tests", ".", "npm", []string{"run", "check:contracts"}, true}}}}
	call(work.Secret, "save_verification_profile", save)
	if poll() != nil {
		t.Fatal("work token wrote a policy")
	}
	result = call(manage.Secret, "save_verification_profile", save)
	cmd = poll()
	if cmd == nil || cmd.Op != "saveProfile" {
		t.Fatal("missing owner update", result)
	}
	must(t, r, *cmd)
	poll()
	if p := r.state.Plan.Profiles["github:1"]; p.Revision != 2 || p.Policy == nil || p.Policy.MinimumCoverage != 85 {
		t.Fatal("wrong owner profile", p)
	}
	clean(t, r)
}
