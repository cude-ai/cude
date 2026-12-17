package relay

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskWorktrees(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := fixture(t)
			must(t, r, Action{Op: "ready", Choice: "api"})
			must(t, r, Action{Op: "install", Text: "Sample"})
			must(t, r, Action{Op: "add", Text: "Update search", Priority: "P1"})
			a := sampleCheckout()
			a.TaskID = r.state.Tasks[0].ID
			a.PlanID = r.state.Plan.ID
			repo := filepath.Join(t.TempDir(), "trusted = clone")
			if e := os.Mkdir(repo, 0700); e != nil {
				t.Fatal(e)
			}
			run := func(dir string, args ...string) string {
				t.Helper()
				c := exec.CommandContext(t.Context(), git, args...)
				c.Dir = dir
				c.Env = []string{"HOME=" + repo, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_ALLOW_PROTOCOL=file", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid"}
				b, e := c.CombinedOutput()
				if e != nil {
					t.Fatalf("git %s: %v %s", args[0], e, b)
				}
				return strings.TrimSuffix(string(b), "\n")
			}
			run(repo, "init", "--template=", "--object-format="+format, "--initial-branch=main", ".")
			if e := writeSources(repo, append(a.Snapshot.Files, SourceFile{"outside.md", "unselected\n"})); e != nil {
				t.Fatal(e)
			}
			if e := os.Chmod(filepath.Join(repo, "src", "api.ts"), 0700); e != nil {
				t.Fatal(e)
			}
			run(repo, "add", ".")
			run(repo, "commit", "-m", "original")
			a.Snapshot.Commit = run(repo, "rev-parse", "HEAD")
			if e := writeSources(repo, []SourceFile{{"outside.md", "new base\n"}}); e != nil {
				t.Fatal(e)
			}
			run(repo, "commit", "-am", "later")
			if e := writeSources(repo, []SourceFile{{"outside.md", "staged\n"}, {"src/api.ts", "unsaved changes\n"}}); e != nil {
				t.Fatal(e)
			}
			run(repo, "add", "outside.md")
			inspect := func() string {
				return run(repo, "status", "--branch", "--porcelain") + run(repo, "diff", "--cached") + run(repo, "diff") + run(repo, "worktree", "list", "--porcelain")
			}
			before := inspect()
			if e := r.o.addWorktreeRepo("github:1=" + repo); e != nil {
				t.Fatal(e)
			}
			for _, bad := range []string{"github:1=" + repo, "gitlab:1=relative", "other:3=" + repo, "github:1"} {
				if r.o.addWorktreeRepo(bad) == nil {
					t.Fatal("invalid binding accepted")
				}
			}
			// Two independent working copies anchored to a commit behind HEAD.
			var dirs []string
			var runs []*execution
			for i, change := range []string{"first\n", "second\n"} {
				x, e := r.beginExecution(a)
				if e != nil {
					t.Fatal(e)
				}
				runs = append(runs, x)
				task := r.state.Tasks[0]
				if e = r.state.startWorkspace(a, &task, x.dir); e != nil {
					t.Fatal(e)
				}
				if e = x.prepareWorktree(t.Context(), repo, &task, a.Snapshot); e != nil {
					t.Fatal(e)
				}
				dir := filepath.Join(x.dir, "candidate")
				dirs = append(dirs, dir)
				if run(dir, "rev-parse", "HEAD") != a.Snapshot.Commit || run(dir, "rev-parse", "--abbrev-ref", "HEAD") != "HEAD" || run(dir, "status", "--porcelain") != "" {
					t.Fatal("wrong worktree or dirty index")
				}
				if _, e = os.Stat(filepath.Join(dir, "outside.md")); !os.IsNotExist(e) {
					t.Fatal("unselected file copied")
				}
				ctx := context.WithValue(t.Context(), executionKey{}, x)
				if e = task.stagePatch(ctx, x.dir, a.Snapshot, []SourceFile{{"src/api.ts", change}}); e != nil {
					t.Fatal(e)
				}
				if run(dir, "diff", "--name-only") != "src/api.ts" || run(dir, "diff", "--summary") != "" {
					t.Fatal("incorrect worktree changes", i)
				}
			}
			for i, dir := range dirs {
				data, e := os.ReadFile(filepath.Join(dir, "src/api.ts"))
				if e != nil || string(data) != []string{"first\n", "second\n"}[i] {
					t.Fatal("crossed task edits")
				}
				if e = runs[i].finish("review"); e != nil {
					t.Fatal(e)
				}
			}
			bin := t.TempDir()
			fake(t, bin, "codex", `if test "$1" = login; then echo 'Logged in using ChatGPT'; exit 0; fi
prompt=$(/bin/cat)
case "$prompt" in
  *'Output: draft'*) printf '%s' '{"text":"One edit","files":[{"path":"src/api.ts","content":"new alpha\n"}],"ok":true}';;
  *'Output: review'*) test "$(/bin/cat ../candidate/src/api.ts)" = 'new alpha' || exit 4; printf '%s' '{"text":"Checked","ok":true}';;
  *) exit 2;;
esac`)
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			r.state.Engines = runtimes()
			original := a.Snapshot.Files[0].Content
			a.Snapshot.Files[0].Content = "different"
			if err := command(r, a); err != errWorktree {
				t.Fatal("unverified local file accepted", err)
			}
			a.Snapshot.Files[0].Content = original
			must(t, r, a)
			if r.state.Tasks[0].Status != "review" || !strings.Contains(r.state.Tasks[0].Code, "+new alpha") {
				t.Fatal("draft missing")
			}
			report := readRuns(t, r, "--task", a.TaskID)
			if len(report.Runs) != 4 || report.Runs[0].Workspace != "worktree" || report.Runs[0].Base != a.Snapshot.Commit || len(report.Runs[0].Attempts) != 2 || report.Runs[1].Outcome != "failed" || len(report.Runs[1].Attempts) != 0 {
				t.Fatal("worktree history")
			}
			// Resume restores a checked draft only from the same immutable
			// input. A local checkpoint cannot stand in for Git approval.
			draft := r.state.Tasks[0]
			draft.Status = "waiting"
			if _, e := verifiedReplacements(draft, a.Snapshot); e != missingApproval {
				t.Fatal("unapproved draft accepted")
			}
			for _, tamper := range []bool{false, true} {
				x, e := r.beginExecution(a)
				if e != nil {
					t.Fatal(e)
				}
				if tamper {
					draft.Code += "altered"
				}
				e = x.prepareWorktree(t.Context(), repo, &draft, a.Snapshot)
				if tamper {
					if e != invalidDraft {
						t.Fatal("tampered checkpoint restored", e)
					}
				} else {
					if e != nil {
						t.Fatal(e)
					}
					raw, e := os.ReadFile(filepath.Join(x.dir, "candidate", "src/api.ts"))
					if e != nil || string(raw) != "new alpha\n" {
						t.Fatal("missing checkpoint")
					}
				}
				if err := x.finish("failed"); err != nil {
					t.Fatal(err)
				}
			}
			if inspect() != before {
				t.Fatal("original checkout mutated")
			}
			clean(t, r)
		})
	}
}
