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

func gitFixture(t *testing.T, repo string) (State, *SourceSnapshot) {
	t.Helper()
	s := historyFixture("runner")
	s.SupportsGitPlan, s.SupportsIntegrations, s.SupportsWorkspaces = true, true, true
	s.Plan = &Plan{ID: "first", Kind: "connected", ResourceKeys: []string{repo}}
	src := &SourceSnapshot{Commit: strings.Repeat("a", 40), Files: []SourceFile{{"src/lib.go", "package lib\nconst Size = 2\n"}}}
	task := Task{ID: "one", Title: "Update size", Status: "accepted", Workspace: &Workspace{CheckoutRequest: CheckoutRequest{repo, "main", []string{"src/lib.go"}}, Commit: src.Commit}}
	if e := task.stagePatch(t.Context(), t.TempDir(), src, []SourceFile{{"src/lib.go", "package lib\nconst Size = 3\n"}}); e != nil {
		t.Fatal(e)
	}
	task.ApprovedRevision = task.revision()
	s.Tasks = []Task{task}
	return s, src
}

func TestGitProposalStrategies(t *testing.T) {
	s, _ := gitFixture(t, "github:1")
	a := s.Tasks[0]
	candidate := func() (gitProposal, error) {
		p, _, e := s.gitCandidate("first", "one", 1, a.ApprovedRevision)
		return p, e
	}
	p, e := candidate()
	if e != nil || p.Policy.WritesEnabled || p.Policy.MergeAuthority != "manual" || p.Policy.Branching != "hybrid" || p.Target != "main" {
		t.Fatal(e, p)
	}
	s.Plan.Features = []Feature{{ID: "search", Revision: 2, FeatureDraft: FeatureDraft{TaskIDs: []string{"one", "two"}}}}
	other, _ := gitFixture(t, "gitlab:2")
	other.Tasks[0].ID = "two"
	s.Tasks = append(s.Tasks, other.Tasks[0])
	cross, e := candidate()
	if e != nil || cross.Target != "main" {
		t.Fatal(e, "cross-repo grouping")
	}
	s.Tasks[1].Workspace.Repository = "github:1"
	group, e := candidate()
	if e != nil || group.Target == "main" || group.Final != "main" || !strings.HasSuffix(group.Target, "/feature/search-r2") {
		t.Fatal(e, group)
	}
	s.Plan.Branching = "task"
	direct, e := candidate()
	if e != nil || direct.Target != "main" || direct.Fingerprint == group.Fingerprint {
		t.Fatal(e, direct)
	}
	s.Plan.Branching = "feature"
	s.Tasks = s.Tasks[:1]
	s.Plan.Features[0].TaskIDs = []string{"one"}
	forced, e := candidate()
	if e != nil || forced.Target != group.Target {
		t.Fatal(e, forced)
	}
	s.Plan.Features = nil
	if _, e := candidate(); e == nil {
		t.Fatal("unscoped feature strategy")
	}
	for _, tamper := range []func(*State){
		func(s *State) { s.Tasks[0].Code += " " },
		func(s *State) { s.Tasks[0].Check.Status = "fail" },
		func(s *State) { s.Tasks[0].Status = "review" },
		func(s *State) { s.Tasks[0].Workspace.Branch = "topic" },
		func(s *State) { s.Plan.ResourceKeys = nil },
		func(s *State) { s.Projects[0].Archived = true },
		func(s *State) { s.Projects[0].Canceled = true },
		func(s *State) { s.Version++ },
		func(s *State) { s.Busy = "running" },
		func(s *State) { s.Plan.Branching = "unknown" },
		func(s *State) {
			s.Plan.Features = []Feature{{ID: "done", Confirmed: true, FeatureDraft: FeatureDraft{TaskIDs: []string{"one"}}}}
		},
	} {
		s, _ = gitFixture(t, "github:1")
		tamper(&s)
		if _, e := candidate(); e == nil {
			t.Fatal("unsafe proposal")
		}
	}
}

func TestGitPatchReplay(t *testing.T) {
	for _, pair := range [][2]string{{"", "new"}, {"old", "new\n"}, {"old\n", "new"}, {"old\r\n", "new\r\n"}, {"x\ny\n", "x\n"}, {"x\n", "x\nmore\n"}, {strings.Repeat("prefix\n", 10) + "old\n" + strings.Repeat("end\n", 8), strings.Repeat("prefix\n", 10) + "new\n" + strings.Repeat("end\n", 8)}} {
		s, src := gitFixture(t, "gitlab:1")
		task := s.Tasks[0]
		var patch strings.Builder
		path := src.Files[0].Path
		src.Files[0].Content = pair[0]
		appendDiff(&patch, path, pair[0], pair[1])
		task.Code = patch.String()
		sign := func() {
			task.ApprovedRevision = task.revision()
			task.Workspace.Revision = task.revision()
			task.Check.Revision = task.revision()
			task.Check.Files[path] = digest(pair[1])
		}
		sign()
		files, e := verifiedReplacements(task, src)
		if e != nil || len(files) != 1 || files[0].Content != pair[1] {
			t.Fatal(e, pair)
		}
		task.Code += "diff --git a/other.go b/other.go\n"
		sign()
		if _, e := verifiedReplacements(task, src); e == nil {
			t.Fatal("unexpected file accepted")
		}
	}
}

func mockPlanProvider(t *testing.T, provider string) (*hub, State, *SourceSnapshot, *string, *string, *bool) {
	t.Helper()
	h := integrationFixture(t)
	s, src := gitFixture(t, provider+":1")
	h.machines[s.ID] = &machine{State: s, seen: time.Now()}
	b := h.integrations
	x := connection{Config: b.settings[provider].fingerprint(), Auth: credentials{Access: "demo-access"}, selection: selection{Resources: []Resource{{"1", "org", "lib"}}, Selected: []string{"1"}, Checked: time.Now()}}
	if err := b.put(provider, x, true); err != nil {
		t.Fatal(err)
	}
	commit := src.Commit
	data := src.Files[0].Content
	tree := strings.Repeat("f", 40)
	invalidate := false
	b.client.Transport = providerTransport(func(r *http.Request) string {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer demo-access" {
			t.Fatal("unexpected provider operation")
		}
		blob := fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(data), data))))
		switch u := r.URL.RequestURI(); u {
		case "/repositories/1/branches/main", "/api/v4/projects/1/repository/branches/main":
			return fmt.Sprintf(`{"name":"main","commit":{"id":%q,"sha":%q,"commit":{"tree":{"sha":%q}}}}`, commit, commit, tree)
		case "/repositories/1/git/trees/" + tree + "?recursive=1":
			return fmt.Sprintf(`{"sha":%q,"tree":[{"path":"src/lib.go","type":"blob","mode":"100644","sha":%q}]}`, tree, blob)
		case "/repositories/1/git/blobs/" + blob, "/api/v4/projects/1/repository/files/src%2Flib.go?ref=" + commit:
			if invalidate {
				b.generation.Add(1)
			}
			return fmt.Sprintf(`{"file_path":"src/lib.go","blob_id":%q,"commit_id":%q,"encoding":"base64","content":%q,"size":%d,"sha":%q}`, blob, commit, base64.StdEncoding.EncodeToString([]byte(data)), len(data), blob)
		default:
			t.Fatal("unintended endpoint", u)
		}
		return ""
	})

	return h, s, src, &commit, &data, &invalidate
}
func TestGitPlanReadOnlyProviders(t *testing.T) {
	for _, provider := range []string{"github", "gitlab"} {
		t.Run(provider, func(t *testing.T) {
			h, s, src, commit, data, invalidate := mockPlanProvider(t, provider)
			key := mintMCP(t, h, "read")
			handler := h.handler()
			call := func() string {
				return rpc(t, handler, key.Secret, "", "tools/call", fields{"name": "cude_git_plan", "arguments": fields{"machine": "runner", "project": "first", "task": "one", "version": 1, "approvedRevision": s.Tasks[0].ApprovedRevision}}, 200)
			}
			result := call()
			if !strings.Contains(result, `"writesEnabled":false`) || !strings.Contains(result, "sourceBranch") || strings.Contains(result, "demo-access") || strings.Contains(result, "package lib") {
				t.Fatal("bad plan", result[:min(200, len(result))])
			}
			var reply struct {
				Result struct {
					Plan gitProposal `json:"structuredContent"`
				}
			}
			if err := json.Unmarshal([]byte(result), &reply); err != nil {
				t.Fatal(err)
			}
			dir := directory(t)
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			r := runner{o: options{Dir: dir}, state: s}
			if err := r.save(); err != nil {
				t.Fatal(err)
			}
			if _, err := bundleTask(dir, reply.Result.Plan); err != nil {
				t.Fatal("MCP plan did not match the saved Runner task", err)
			}
			*commit = strings.Repeat("b", 40)
			if strings.Contains(call(), "sourceBranch") {
				t.Fatal("branch moved")
			}
			*commit = src.Commit
			*data = "different data"
			if strings.Contains(call(), "sourceBranch") {
				t.Fatal("wrong content")
			}
			*data = src.Files[0].Content
			*invalidate = true
			if strings.Contains(call(), "sourceBranch") {
				t.Fatal("stale grant")
			}
		})
	}
}

func TestGitPlanningPermit(t *testing.T) {
	dsn := isolatedRecords(t)
	h := newHub(directory(t))
	if err := openRecords(t.Context(), h, dsn); err != nil {
		t.Fatal(err)
	}
	defer h.records.db.Close()
	key := token(32)
	if err := h.register(digest(key)); err != nil {
		t.Fatal(err)
	}
	st := historyFixture(digest(key)[:16])
	st.SupportsGitPlan = true
	poll := func() response {
		var r response
		if e := json.Unmarshal(apiCheck(t, h, "poll", key, st, 200).Body.Bytes(), &r); e != nil {
			t.Fatal(e)
		}
		return r
	}
	poll()
	poll()
	m := h.machines[st.ID]
	access := mintMCP(t, h, "manage")
	args := fields{"machine": st.ID, "version": 1, "project": "first", "policy": "branching", "value": "task"}
	out := rpc(t, h.handler(), access.Secret, "", "tools/call", fields{"name": "cude_project_policy", "arguments": args}, 200)
	if !strings.Contains(out, "accepted") {
		t.Fatal("missing policy command", out[:min(200, len(out))])
	}
	cmd := poll().Command
	if cmd == nil || cmd.RecordPermit == "" {
		t.Fatal("missing policy permit")
	}
	r := runner{state: st}
	if err := r.apply(t.Context(), *cmd); err != nil {
		t.Fatal(err)
	}
	st = r.state
	st.RecordPermit = cmd.RecordPermit
	st.Version++
	poll()
	poll()
	if m.heads["first"].Revision != 2 || m.RecordProblem != "" || st.Plan.Branching != "task" {
		t.Fatal("policy was not recorded", m.RecordProblem)
	}
	apiCheck(t, h, "action", h.admin, Action{Machine: st.ID, PlanID: "first", Version: st.Version, Op: "mergeAuthority", Choice: "authorized-bot"}, 200)
	cmd = poll().Command
	if cmd == nil {
		t.Fatal("missing merge policy command")
	}
	st.RecordPermit = cmd.RecordPermit
	st.Version++
	st.Plan.MergeAuthority = "authorized-bot"
	st.Plan.Branching = "feature"
	poll()
	if m.RecordProblem == "" || m.heads["first"].Revision != 2 {
		t.Fatal("policy escalation")
	}
}

// Two disposable working copies share a local bare repository. Git can
// only use file transport and cannot read system or operator configuration.
func TestGitPlanDisposableRepository(t *testing.T) {
	git, e := exec.LookPath("git")
	if e != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	execute := func(dir, stdin string, success bool, args ...string) string {
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Dir = dir
		cmd.Env = []string{
			"HOME=" + root, "GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_ALLOW_PROTOCOL=file",
			"GIT_TERMINAL_PROMPT=0",
			"GIT_AUTHOR_NAME=Cude Bot",
			"GIT_COMMITTER_NAME=Cude Bot",
			"GIT_AUTHOR_EMAIL=cude@example.invalid",
			"GIT_COMMITTER_EMAIL=cude@example.invalid",
			"GIT_AUTHOR_DATE=2026-01-03T01:02:03Z",
			"GIT_COMMITTER_DATE=2026-01-03T01:02:03Z",
		}
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if success != (err == nil) {
			t.Fatalf("git %s: %v %s", args[0], err, out)
		}
		return strings.TrimSpace(string(out))
	}
	remote := filepath.Join(root, "review.git")
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	execute(root, "", true, "init", "--bare", "--template=", "--initial-branch=main", remote)
	execute(root, "", true, "clone", "--template=", remote, first)
	s, snapshot := gitFixture(t, "github:1")
	if e := writeSources(first, snapshot.Files); e != nil {
		t.Fatal(e)
	}
	execute(first, "", true, "add", "src/lib.go")
	execute(first, "", true, "commit", "-m", "Fixture baseline")
	execute(first, "", true, "push", "origin", "HEAD:refs/heads/main")
	execute(root, "", true, "clone", "--template=", remote, second)
	snapshot.Commit = execute(first, "", true, "rev-parse", "HEAD")
	task := &s.Tasks[0]
	task.Workspace.Commit = snapshot.Commit
	task.Workspace.Revision = task.revision()
	task.ApprovedRevision = task.revision()
	task.Check.Revision = task.revision()
	plan, _, err := s.gitCandidate("first", "one", 1, task.ApprovedRevision)
	if err != nil {
		t.Fatal(err)
	}
	files, err := verifiedReplacements(*task, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	ref := "refs/heads/" + plan.Branch
	proposed := func(dir string) string {
		execute(dir, "", true, "switch", "-c", plan.Branch, plan.Base)
		if dir == first {
			execute(dir, task.Code, true, "apply", "--index", "-")
		} else {
			if e := writeSources(dir, files); e != nil {
				t.Fatal(e)
			}
			execute(dir, "", true, "add", "--", files[0].Path)
		}
		result, e := os.ReadFile(filepath.Join(dir, files[0].Path))
		if e != nil || digest(string(result)) != task.Check.Files[files[0].Path] {
			t.Fatal("unapproved file content")
		}
		execute(dir, "", true, "commit", "-m", plan.CommitMessage)
		return execute(dir, "", true, "rev-parse", "HEAD")
	}
	// Compare native patch application with the Hub reconstruction under identical metadata.
	id := proposed(first)
	if id != proposed(second) {
		t.Fatal("different replay commit")
	}
	execute(first, "", true, "push", "origin", "HEAD:"+ref)
	execute(second, "", true, "push", "origin", "HEAD:"+ref)
	if id != execute(remote, "", true, "rev-parse", ref) {
		t.Fatal("replay changed head")
	}
	// A conflicting second attempt must leave both the reviewer and main untouched.
	execute(second, "", true, "commit", "--allow-empty", "-m", "Independent review")
	execute(second, "", true, "push", "origin", "HEAD:"+ref)
	current := execute(second, "", true, "rev-parse", "HEAD")
	execute(first, "", true, "commit", "--allow-empty", "-m", "Stale second author")
	execute(first, "", false, "push", "origin", "HEAD:"+ref)
	if current != execute(remote, "", true, "rev-parse", ref) || plan.Base != execute(remote, "", true, "rev-parse", "main") {
		t.Fatal("protected head overwritten")
	}
	if execute(remote, "", true, "rev-list", "--count", ref) != "3" {
		t.Fatal("unexpected commit count")
	}
}
