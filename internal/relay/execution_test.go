package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func readRuns(t *testing.T, r *runner, args ...string) executionReport {
	t.Helper()
	var buf bytes.Buffer
	if err := runnerExecutions(append([]string{"--data", r.o.Dir}, args...), &buf); err != nil {
		t.Fatal(err)
	}
	var v executionReport
	if json.Unmarshal(buf.Bytes(), &v) != nil || v.Runs == nil || v.ProcessScope == "" || v.DiskScope == "" {
		t.Fatal("missing or invalid execution report")
	}
	return v
}

func TestExecutionIdentityAndUsage(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "codex", actor)
	fake(t, bin, "claude", `if test "$1" = auth; then echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0; fi
printf 12345 > "$TMPDIR/probe"
echo "private-diagnostic usage_limit_reached" >&2; exit 1`)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("CUDE_GITLAB_READ_TOKEN", "private-credential")
	r.state.Engines = runtimes()
	if len(readRuns(t, r).Runs) != 0 {
		t.Fatal("nonempty fresh history")
	}
	for i, project := range []string{"first", "second"} {
		r.state.Plan = templatePlan("api")
		r.state.Plan.ID = project
		r.state.Current = Project{ID: project}
		r.state.Phase = "active"
		r.state.Path = t.TempDir()
		r.state.Tasks = nil
		must(t, r, Action{Op: "add", Text: "secret-test-title", Priority: "P1"})
		r.state.Tasks[0].ID = "same"
		a := Action{Op: "task", TaskID: "same", Choice: "codex"}
		if i == 0 {
			a.Runs = AgentRuns{r.state.Plan.Roles[0]: runFor("developer", "claude", "codex")}
		}
		must(t, r, a)
		v := readRuns(t, r, "--project", project, "--task", "same", "--runner", r.state.ID)
		if len(v.Runs) != 1 {
			t.Fatal("incorrect scope")
		}
		x := v.Runs[0]
		if x.Project != project || x.Task != "same" || x.Outcome != "review" || x.Ended == nil || x.Cleanup != "removed" || x.Bytes == nil || *x.Bytes != 0 {
			t.Fatal("run record", x)
		}
		if i == 0 && (len(x.Attempts) != 3 || x.Attempts[0].Outcome != "quota" || x.Attempts[0].SessionBytes == nil || *x.Attempts[0].SessionBytes != 5 || x.Attempts[1].Outcome != "succeeded" || x.Attempts[0].ID == x.Attempts[1].ID) {
			t.Fatal("fallback not recorded", x)
		}
		for _, attempt := range x.Attempts {
			if attempt.Agent == "" || attempt.CPU == nil || *attempt.CPU < 0 || attempt.Ended == nil || attempt.Cleanup != "removed" {
				t.Fatal("attempt", attempt)
			}
		}
		raw, e := os.ReadFile(filepath.Join(r.o.Dir, "executions", x.ID+".json"))
		if e != nil {
			t.Fatal(e)
		}
		for _, excluded := range []string{"secret-test-title", "private-credential", "private-diagnostic", "Added export", r.o.Dir, "export const"} {
			if bytes.Contains(raw, []byte(excluded)) {
				t.Fatal("unexpected data in history")
			}
		}
		clean(t, r)
	}
	one := readRuns(t, r, "--limit", "1")
	if !one.More || len(one.Runs) != 1 || one.Runs[0].Project != "second" || len(readRuns(t, r, "--runner", "other").Runs) != 0 {
		t.Fatal("history limit or filter")
	}
	if runnerExecutions([]string{"--limit", "101"}, &bytes.Buffer{}) != historyUsage {
		t.Fatal("unbounded history")
	}
}

func TestExecutionCrashRecovery(t *testing.T) {
	r := fixture(t)
	r.state.Plan = templatePlan("api")
	lock, e := acquire(r.o.Dir)
	if e != nil {
		t.Fatal(e)
	}
	x, e := r.beginExecution(Action{Op: "task", TaskID: "one"})
	if e != nil {
		t.Fatal(e)
	}
	x.Attempts = []agentAttempt{{ID: "one", Outcome: "succeeded", Cleanup: "removed"}, {ID: "two", Outcome: "running", Cleanup: "pending"}}
	if e = x.save(); e != nil {
		t.Fatal(e)
	}
	dirs := []string{x.dir, filepath.Join(r.o.Dir, "jobs", "session-123"), filepath.Join(r.o.Dir, "jobs", "setup-456"), filepath.Join(r.o.Dir, "projects", "alpha", ".workspace-123")}
	for _, d := range dirs {
		if os.MkdirAll(d, 0700) != nil || os.WriteFile(filepath.Join(d, "keep"), []byte("preserve"), 0600) != nil {
			t.Fatal("cannot create fixture")
		}
	}
	if another, e := acquire(r.o.Dir); e == nil {
		another.Close()
		t.Fatal("active Runner reclaimed")
	}
	if readRuns(t, r).Runs[0].Outcome != "running" {
		t.Fatal("active execution changed")
	}
	x.owner.Close()
	lock.Close()
	lock, e = acquire(r.o.Dir)
	if e != nil {
		t.Fatal(e)
	}
	lock.Close()
	v := readRuns(t, r).Runs[0]
	if v.Outcome != "interrupted" || v.Cleanup != "needs-attention" || v.Ended != nil || v.Recovered == nil || v.Bytes != nil || v.Attempts[0].Outcome != "succeeded" || v.Attempts[1].Outcome != "interrupted" || v.Attempts[1].CPU != nil {
		t.Fatal(v)
	}
	var warnings bytes.Buffer
	if recoverExecutions(r.o.Dir, &warnings) != nil || !strings.Contains(warnings.String(), "legacy workspace") || encoded(readRuns(t, r).Runs[0]) != encoded(v) {
		t.Fatal("unstable recovery")
	}
	for _, d := range dirs {
		if data, e := os.ReadFile(filepath.Join(d, "keep")); e != nil || string(data) != "preserve" {
			t.Fatal("unknown data lost")
		}
	}
}

func TestExecutionCleanupOwnership(t *testing.T) {
	r := fixture(t)
	r.state.Plan = templatePlan("api")
	x, e := r.beginExecution(Action{Op: "task", TaskID: "one"})
	if e != nil {
		t.Fatal(e)
	}
	other := t.TempDir()
	if os.WriteFile(filepath.Join(other, "keep"), []byte("keep"), 0600) != nil || os.Rename(x.dir, x.dir+".saved") != nil || os.Symlink(other, x.dir) != nil {
		t.Fatal("cannot prepare replacement")
	}
	if x.finish("failed") != errRunCleanup || readRuns(t, r).Runs[0].Cleanup != "needs-attention" {
		t.Fatal("replacement removed or ignored")
	}
	if data, e := os.ReadFile(filepath.Join(x.dir, "keep")); e != nil || string(data) != "keep" {
		t.Fatal("unrelated directory affected")
	}
	if err := r.execute(t.Context(), Action{Op: "task", TaskID: "two"}, func(ctx context.Context) error {
		dir := currentExecution(ctx).dir
		if os.Symlink(other, filepath.Join(dir, "link")) != nil || os.WriteFile(filepath.Join(dir, "temp"), []byte("123"), 0600) != nil {
			t.Fatal("workspace setup")
		}
		return invalidDraft
	}); err != invalidDraft {
		t.Fatal(err)
	}
	record := readRuns(t, r, "--task", "two").Runs[0]
	if record.Outcome != "failed" || record.Bytes == nil || *record.Bytes != 3 || record.Cleanup != "removed" {
		t.Fatal("logical byte measurement")
	}
}

func TestExecutionStopsOnlyTaskGroup(t *testing.T) {
	r := fixture(t)
	r.state.Plan = templatePlan("api")
	bin := t.TempDir()
	ready := filepath.Join(bin, "child-started")
	// The background child inherits the CLI's process group. Its heartbeat
	// must stop while the unrelated process remains alive.
	fake(t, bin, "claude", `if test "$1" = auth; then echo '{"loggedIn":true,"authMethod":"claude.ai"}'; exit 0; fi
(while :; do echo tick >> "$(dirname "$0")/child-started"; /bin/sleep 0.05; done) &
wait`)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	other := exec.CommandContext(t.Context(), "/bin/sleep", "20")
	if other.Start() != nil {
		t.Fatal("cannot start unrelated process")
	}
	defer func() { _ = other.Process.Kill(); _ = other.Wait() }()
	r.runs = AgentRuns{"step": runFor("developer", "claude")}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- r.execute(ctx, Action{Op: "task", TaskID: "one"}, func(ctx context.Context) error {
			return r.invoke(ctx, "step", func(sub context.Context, s session) error { return s.ask(sub, "test", &struct{}{}) })
		})
	}()
	for {
		if info, e := os.Stat(ready); e == nil && info.Size() > 5 {
			break
		}
		select {
		case e := <-done:
			t.Fatal("early exit", e)
		case <-ctx.Done():
			t.Fatal("missing child")
		case <-time.After(15 * time.Millisecond):
		}
	}
	cancel()
	if e := <-done; !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation", e)
	}
	before, _ := os.ReadFile(ready)
	time.Sleep(180 * time.Millisecond)
	after, _ := os.ReadFile(ready)
	if !bytes.Equal(before, after) || other.Process.Signal(syscall.Signal(0)) != nil {
		t.Fatal("wrong process group stopped")
	}
	v := readRuns(t, r).Runs[0]
	if v.Outcome != "canceled" || v.Attempts[0].Outcome != "canceled" || v.Cleanup != "removed" {
		t.Fatal("cancellation history")
	}
	clean(t, r)
}
