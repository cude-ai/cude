package relay

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func sampleCheckout() Action {
	c := &CheckoutRequest{"github:1", "topic/search", []string{"src/api.ts", "tests/api.test.ts"}}
	return Action{Op: "task", Choice: "codex", Checkout: c, Sources: []Source{{"github", "org", "api", "github:1"}},
		Snapshot: &SourceSnapshot{strings.Repeat("a", 40), []SourceFile{{c.Paths[0], "alpha\n"}, {c.Paths[1], "bravo"}}}}
}

func TestRepositoryDispatch(t *testing.T) {
	for _, provider := range []string{"github", "gitlab"} {
		t.Run(provider, func(t *testing.T) {
			h := integrationFixture(t)
			b := h.integrations
			x := connection{Config: b.settings[provider].fingerprint(), Auth: credentials{Access: "demo-access"}, selection: selection{Resources: []Resource{{"1", "org", "api"}, {"2", "org", "other"}}, Selected: []string{"1", "2"}, Checked: time.Now()}}
			if err := b.put(provider, x, true); err != nil {
				t.Fatal(err)
			}
			key := provider + ":1"
			r := statusFixture(t)
			s := &r.state
			s.Tasks = s.Tasks[1:]
			s.Tasks[0].Status = "backlog"
			s.Tasks[0].Code = ""
			s.Plan.Kind = "connected"
			s.Plan.ResourceKeys = []string{key}
			s.Plan.recommendDefault(false)
			s.Auth = map[string]Status{"codex": {Value: "ok"}}
			s.Engines = []Runtime{{Key: "codex", Installed: true}}
			s.Models = defaults()
			m := &machine{State: *s, seen: time.Now()}
			h.machines[s.ID] = m
			for _, role := range s.Plan.Roles {
				id := s.Plan.step(role).AgentID
				applyChange(t, h, AgentChange{Op: "assign", Machine: s.ID, AgentID: id})
				applyChange(t, h, AgentChange{Op: "configure", Machine: s.ID, AgentID: id, Profiles: runFor(id, "codex").Profiles})
			}
			sample := sampleCheckout()
			a := Action{Op: "task", Machine: s.ID, PlanID: "first", TaskID: "two", Version: s.Version, CatalogVersion: h.catalog.Version, Checkout: sample.Checkout}
			a.Checkout.Repository = key
			commit := sample.Snapshot.Commit
			tree := strings.Repeat("f", 40)
			data := "export const sample = 1\n"
			blob := fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(data), data))))
			count := 0
			b.client.Transport = providerTransport(func(req *http.Request) string {
				count++
				if req.Method != "GET" || req.Header.Get("Authorization") != "Bearer demo-access" || req.URL.Hostname() != map[string]string{"github": "api.github.com", "gitlab": "gitlab.com"}[provider] {
					t.Fatal("Unexpected request")
				}
				switch u := req.URL.RequestURI(); u {
				case "/repositories/1/branches/topic%2Fsearch", "/api/v4/projects/1/repository/branches/topic%2Fsearch":
					return fmt.Sprintf(`{"name":"topic/search","commit":{"id":%q,"sha":%q,"commit":{"tree":{"sha":%q}}}}`, commit, commit, tree)
				case "/repositories/1/git/trees/" + tree + "?recursive=1":
					return fmt.Sprintf(`{"sha":%q,"tree":[{"path":"src/api.ts","type":"blob","mode":"100644","sha":%q},{"path":"tests/api.test.ts","type":"blob","mode":"100755","sha":%q}]}`, tree, blob, blob)
				case "/repositories/1/git/blobs/" + blob, "/api/v4/projects/1/repository/files/src%2Fapi.ts?ref=" + commit, "/api/v4/projects/1/repository/files/tests%2Fapi.test.ts?ref=" + commit:
					path := a.Checkout.Paths[0]
					if strings.Contains(u, "tests%2F") {
						path = a.Checkout.Paths[1]
					}
					return fmt.Sprintf(`{"file_path":%q,"blob_id":%q,"commit_id":%q,"encoding":"base64","content":%q,"size":%d,"sha":%q}`, path, blob, commit, base64.StdEncoding.EncodeToString([]byte(data)), len(data), blob)
				default:
					t.Fatalf("Unintended endpoint %s", u)
				}
				return ""
			})
			a.Snapshot = sample.Snapshot
			apiCheck(t, h, "action", h.admin, a, 400)
			a.Snapshot = nil
			a.Checkout.Repository = provider + ":2"
			apiCheck(t, h, "action", h.admin, a, 409)
			a.Checkout.Repository = key
			m.State.SupportsWorkspaces = false
			apiCheck(t, h, "action", h.admin, a, 409)
			m.State.SupportsWorkspaces = true
			a.CatalogVersion++
			apiCheck(t, h, "action", h.admin, a, 409)
			a.CatalogVersion--
			if count != 0 {
				t.Fatal("Read before authorization")
			}
			apiCheck(t, h, "action", h.admin, a, 200)
			cmd := m.next
			if cmd == nil || !h.grantCurrent(m.State, cmd) || cmd.Snapshot.Commit != commit || len(cmd.Snapshot.Files) != 2 || cmd.Snapshot.Files[1].Content != data || len(cmd.Sources) != 1 || strings.Contains(encoded(cmd), "demo-access") || strings.Contains(encoded(m.State), data) {
				t.Fatal("Invalid checkout dispatch")
			}
			m.State.Plan.ResourceKeys = []string{provider + ":2"}
			if h.grantCurrent(m.State, cmd) {
				t.Fatal("Dispatched across project boundary")
			}
			m.State.Plan.ResourceKeys = []string{key}
			h.catalog.Version++
			if h.grantCurrent(m.State, cmd) {
				t.Fatal("Dispatched after model assignment changed")
			}
			h.catalog.Version--
			b.generation.Add(1)
			if h.grantCurrent(m.State, cmd) {
				t.Fatal("Read survived revoked grant")
			}
		})
	}
}

func TestSourceBoundaries(t *testing.T) {
	for _, name := range []string{"../api.ts", "/api.ts", "repo/.env", "repo/.git/hooks/post.js", "x/../../a.js", "secrets.js", "a.ts\nb.ts", "a.ts\\b.ts", "🐛.ts", "build.yml", "API.ts", "src//app.js"} {
		if validPaths([]string{"api.ts", name}) {
			t.Errorf("Accepted %q", name)
		}
	}
	for _, raw := range []string{"abc\x00", "\x80", "a\u202eb", "-----BEGIN PRIVATE KEY-----"} {
		if sourceText(raw) {
			t.Fatal("Accepted invalid content")
		}
	}
	n := 3
	b := blobResponse{Size: &n, Content: "YWJj", Encoding: "base64"}
	if _, err := b.decode(strings.Repeat("1", 40), 100); err == nil {
		t.Fatal("Unverified blob")
	}
	if _, err := b.decode("f2ba8f84ab5c1bce84a7b441cb1959cfc7093b7f", 2); err == nil {
		t.Fatal("Size bound ignored")
	}
	a := sampleCheckout()
	task := Task{ID: "two", Workspace: &Workspace{CheckoutRequest: *a.Checkout}}
	for _, bad := range [][]SourceFile{nil, {{"src/api.ts", ""}}, {{"src/api.ts", "alpha\n"}}, {{"src/other.ts", "bad"}}, {{"src/api.ts", "x"}, {"src/api.ts", "y"}}, {{"src/api.ts", strings.Repeat("x", maxSourceBytes+1)}}} {
		if task.stagePatch(t.Context(), t.TempDir(), a.Snapshot, bad) == nil {
			t.Fatal("Unexpected draft allowed")
		}
	}
}

func TestWorkspaceRoundTrip(t *testing.T) {
	r := fixture(t)
	must(t, r, Action{Op: "ready", Choice: "api"})
	must(t, r, Action{Op: "install", Text: "Sample"})
	must(t, r, Action{Op: "add", Text: "Improve search", Priority: "P1"})
	p := r.state.Plan
	task := &r.state.Tasks[0]
	a := sampleCheckout()
	a.TaskID = task.ID
	bin := t.TempDir()
	fake(t, bin, "codex", `if [ "$1" = login ]; then echo "Logged in using ChatGPT" >&2; exit 0; fi
prompt=$(/bin/cat)
case "$prompt" in
 *'Output: draft'*'alpha'*'bravo'*) printf '%s' '{"text":"Two edits","files":[{"path":"src/api.ts","content":"new alpha\n"},{"path":"tests/api.test.ts","content":"new bravo"}],"ok":true}';;
 *'Output: review'*'diff --git a/src/api.ts'*'diff --git a/tests/api.test.ts'*) printf '%s' '{"text":"Checked both files","ok":true}';;
 *) exit 2;;
esac`)
	fake(t, bin, "claude", `if test "$1" = auth; then echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0; fi; echo 'usage_limit_reached' >&2; exit 1`)
	t.Setenv("PATH", bin)
	r.state.Engines = runtimes()
	a.Runs = AgentRuns{p.Roles[1]: runFor("Reviewer", "claude")}
	if err := command(r, a); err == nil || task.Status != "waiting" || task.Workspace == nil || task.Workspace.Revision == "" {
		t.Fatalf("Checkpoint lost %v, %s", err, task.Status)
	}
	rev := task.Workspace.Revision
	a.Runs = nil
	a.Snapshot.Commit = strings.Repeat("b", 40)
	if command(r, a) != movedCheckout || command(r, Action{Op: "task", Choice: "codex", TaskID: task.ID}) != movedCheckout {
		t.Fatal("Source changed on resume")
	}
	a.Snapshot.Commit = task.Workspace.Commit
	must(t, r, a)
	if task.Status != "review" || task.Workspace.Revision != rev || !slices.Equal(task.Workspace.Changed, a.Checkout.Paths) || len(task.Results) != 2 {
		t.Fatal("Invalid review")
	}
	accept := Action{Op: "accept", TaskID: task.ID, DraftRevision: strings.Repeat("a", 64)}
	if command(r, accept) == nil {
		t.Fatal("Accepted stale draft")
	}
	accept.DraftRevision = rev
	must(t, r, accept)
	stored, err := os.ReadFile(filepath.Join(r.state.Path, task.File))
	if err != nil || task.File != "accepted-"+task.ID+".patch" || string(stored) != task.Code {
		t.Fatal("Incorrect patch")
	}
	if dirs, _ := filepath.Glob(filepath.Join(r.state.Path, ".workspace-*")); len(dirs) > 0 {
		t.Fatal("Workspace retained")
	}
	clean(t, r)
}

func TestPatchAppliesToUnmodifiedTree(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git unavailable for interoperability check")
	}
	dir := t.TempDir()
	var patch strings.Builder
	cases := [][2]string{{"abc", "new\n"}, {"", "empty before"}, {"remove\n", ""}, {"a\nb\nc\nd\ne\nf\ng\nh\ni\n", "a\nb\nc\nd\nreplaced\nf\ng\nh\ni\n"}, {"line\r\n", "new\r\n"}, {"a\nb", "a\nb\n"}, {"a\nb\n", "a\nb"}}
	for i, pair := range cases {
		name := fmt.Sprintf("file%d.ts", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(pair[0]), 0600); err != nil {
			t.Fatal(err)
		}
		appendDiff(&patch, name, pair[0], pair[1])
	}
	cmd := exec.CommandContext(context.Background(), git, "apply", "--no-index", "--whitespace=nowarn", "-")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(patch.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	for i, pair := range cases {
		got, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("file%d.ts", i)))
		if err != nil || string(got) != pair[1] {
			t.Fatalf("Mismatch at %d", i)
		}
	}
}
