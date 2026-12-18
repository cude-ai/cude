package relay

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// Local records deliberately exclude command arguments, provider output,
// prompts, workspace paths, environment values and the Hub's signed permits.
type executionRecord struct {
	ID         string         `json:"id"`
	Runner     string         `json:"runner"`
	Project    string         `json:"project"`
	Task       string         `json:"task,omitempty"`
	Operation  string         `json:"operation"`
	Repository string         `json:"repository,omitempty"`
	Base       string         `json:"baseCommit,omitempty"`
	Workspace  string         `json:"workspace"`
	Started    time.Time      `json:"startedAt"`
	Ended      *time.Time     `json:"endedAt"`
	Recovered  *time.Time     `json:"interruptionDetectedAt,omitempty"`
	Outcome    string         `json:"outcome"`
	Cleanup    string         `json:"cleanup"`
	Bytes      *int64         `json:"workspaceBytes"`
	Attempts   []agentAttempt `json:"attempts"`
}

type agentAttempt struct {
	ID           string     `json:"id"`
	Agent        string     `json:"agent"`
	Revision     uint64     `json:"agentRevision"`
	Model        string     `json:"model"`
	Engine       string     `json:"engine"`
	Started      time.Time  `json:"startedAt"`
	Ended        *time.Time `json:"endedAt"`
	Outcome      string     `json:"outcome"`
	Cleanup      string     `json:"cleanup"`
	SessionBytes *int64     `json:"sessionBytes"`
	CPU          *int64     `json:"cpuMicros"`
	RSS          *int64     `json:"peakRSSBytes"`
}

type execution struct {
	retain bool
	executionRecord
	checkBlocked bool
	dir, path    string
	owner        *os.File
	modes        map[string]string
}

type executionKey struct{}
type attemptKey struct{}

var errExecution = errors.New("Cannot record this run. Check the Runner data directory and free space.")
var errRunCleanup = errors.New("Could not confirm task cleanup. Check cude runner executions and inspect the Runner jobs directory.")

func currentExecution(ctx context.Context) *execution {
	x, _ := ctx.Value(executionKey{}).(*execution)
	return x
}

func (x *execution) save() error {
	if writePrivate(x.path, []byte(encoded(x.executionRecord))) != nil {
		return errExecution
	}
	return nil
}

func (r *runner) beginExecution(a Action) (*execution, error) {
	if r.state.Plan == nil {
		return nil, errExecution
	}
	project := r.state.Plan.ID
	if !flowKey.MatchString(project) || !flowKey.MatchString(r.state.ID) || (a.TaskID != "" && !flowKey.MatchString(a.TaskID)) {
		return nil, errExecution
	}
	root := filepath.Join(r.o.Dir, "executions")
	if err := os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
		return nil, errExecution
	}
	if !privateDirectory(root) || !privateDirectory(filepath.Join(r.o.Dir, "jobs")) {
		return nil, errExecution
	}
	now := time.Now().UTC()
	id := fmt.Sprintf("%019d-%s", now.UnixNano(), token(12))
	x := &execution{
		executionRecord: executionRecord{
			ID: id, Runner: r.state.ID, Project: project, Task: a.TaskID, Operation: a.Op,
			Started: now, Workspace: "temporary", Outcome: "running", Cleanup: "pending",
			Attempts: []agentAttempt{},
		},
		dir:  filepath.Join(r.o.Dir, "jobs", "run-"+id),
		path: filepath.Join(root, id+".json"),
	}
	if a.Op == "scanProfile" && a.Profile != nil && a.Snapshot != nil {
		x.Repository, x.Base, x.Workspace = a.Profile.Repository, a.Snapshot.Commit, "inventory"
	}
	if a.Checkout != nil && a.Snapshot != nil && repositoryID.MatchString(a.Checkout.Repository) && revisionID.MatchString(a.Snapshot.Commit) {
		x.Repository, x.Base, x.Workspace = a.Checkout.Repository, a.Snapshot.Commit, "snapshot"
		if r.o.WorktreeRepos[x.Repository] != "" {
			x.Workspace = "worktree"
		}
	}
	if err := os.Mkdir(x.dir, 0700); err != nil {
		return nil, workspaceFailure
	}
	owner, err := os.Open(x.dir)
	if err != nil {
		return nil, workspaceFailure
	}
	x.owner = owner
	if !x.ownsDirectory() {
		owner.Close()
		return nil, errRunCleanup
	}
	if err = x.save(); err != nil {
		defer owner.Close()
		if x.ownsDirectory() {
			_ = os.Remove(x.dir)
		}
		return nil, err
	}
	return x, nil
}

func privateDirectory(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && info.Mode().Perm()&0077 == 0
}

func (x *execution) ownsDirectory() bool {
	return sameDirectory(x.dir, x.owner)
}

// Holding an open descriptor also prevents inode reuse during the run.
func sameDirectory(path string, owner *os.File) bool {
	before, e := owner.Stat()
	info, err := os.Lstat(path)
	return e == nil && err == nil && info.IsDir() && os.SameFile(info, before)
}

// Count logical file bytes just before cleanup, without following symlinks.
// Failure to measure must never convert missing data into a zero reading.
func workspaceBytes(dir string) *int64 {
	var total int64
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() {
			info, e := entry.Info()
			if e != nil {
				return e
			}
			if info.Mode().IsRegular() {
				total += info.Size()
			}
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return &total
}

func (x *execution) finish(outcome string) error {
	defer x.owner.Close()
	end := time.Now().UTC()
	x.Ended, x.Outcome, x.Cleanup = &end, outcome, "needs-attention"
	safe := true
	for i := range x.Attempts {
		a := &x.Attempts[i]
		if a.Outcome == "running" {
			a.Outcome, a.Ended, a.Cleanup = "failed", &end, "needs-attention"
		}
		if a.Cleanup == "needs-attention" {
			safe = false
		}
	}
	if x.retain && safe && x.ownsDirectory() && (outcome == "failed" || outcome == "blocked" || outcome == "timed-out") {
		if root, e := privateRoot(filepath.Dir(filepath.Dir(x.dir)), "failed-jobs"); e == nil && x.ownsDirectory() && os.Rename(x.dir, filepath.Join(root, x.ID)) == nil {
			x.Cleanup = "retained"
			return x.save()
		}
	}
	if safe && x.ownsDirectory() {
		x.Bytes = workspaceBytes(x.dir)
		if x.ownsDirectory() && os.RemoveAll(x.dir) == nil {
			x.Cleanup = "removed"
		}
	}
	if err := x.save(); err != nil {
		return err
	}
	if x.Cleanup != "removed" {
		return errRunCleanup
	}
	return nil
}

func executionOutcome(ctx context.Context, err error) string {
	switch {
	case errors.Is(context.Cause(ctx), skipped):
		return "switched"
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timed-out"
	case ctx.Err() != nil:
		return "canceled"
	case errors.Is(err, loginFailed):
		return "login-required"
	case errors.Is(err, quota):
		return "quota"
	case err != nil:
		return "failed"
	default:
		return "succeeded"
	}
}

func (r *runner) execute(ctx context.Context, a Action, fn func(context.Context) error) (err error) {
	x, e := r.beginExecution(a)
	if e != nil {
		return e
	}
	outcome := "failed"
	defer func() {
		if e := x.finish(outcome); e != nil {
			r.message(e.Error())
			err = errors.Join(err, e)
		}
	}()
	if r.worker != nil {
		r.worker.execution = x.ID
		x.retain = r.worker.Days["failed"] > 0
	}
	err = r.environment(ctx, x, a, func() error { return fn(context.WithValue(ctx, executionKey{}, x)) })
	outcome = executionOutcome(ctx, err)
	if a.Op == "runChecks" && outcome == "succeeded" && x.checkBlocked {
		outcome = "blocked"
	}
	if a.Op == "task" && outcome == "succeeded" {
		for _, t := range r.state.Tasks {
			if t.ID == a.TaskID && (t.Status == "review" || t.Status == "blocked") {
				outcome = t.Status
			}
		}
	}
	return err
}

// Record each provider attempt separately, including quota fallback and manual switches.
func (r *runner) agentSession(ctx context.Context, spec AgentSpec, model Model, fn func(session) error) error {
	x := currentExecution(ctx)
	if x == nil {
		return withSession(ctx, r.o.Dir, model.Engine, fn)
	}
	x.Attempts = append(x.Attempts, agentAttempt{
		ID: r.state.Attempt, Agent: spec.ID, Revision: spec.Revision, Engine: model.Engine,
		Model: model.ID, Started: time.Now().UTC(), Outcome: "running", Cleanup: "pending",
	})
	a := &x.Attempts[len(x.Attempts)-1]
	if err := x.save(); err != nil {
		return err
	}
	err := withSession(context.WithValue(ctx, attemptKey{}, a), r.o.Dir, model.Engine, fn)
	now := time.Now().UTC()
	a.Ended, a.Outcome, a.Cleanup = &now, executionOutcome(ctx, err), "removed"
	if errors.Is(err, errRunCleanup) {
		a.Cleanup = "needs-attention"
	}
	if e := x.save(); e != nil {
		return e
	}
	return err
}

// Measure the model invocation only. Authentication probes, other jobs and
// the Runner itself are outside this scope.
func (a *agentAttempt) measure(p *os.ProcessState) {
	if a == nil || p == nil {
		return
	}
	cpu := (p.UserTime() + p.SystemTime()).Microseconds()
	a.CPU = &cpu
	if usage, ok := p.SysUsage().(*syscall.Rusage); ok && usage != nil {
		rss := int64(usage.Maxrss)
		if runtime.GOOS == "linux" {
			rss *= 1024
		}
		if rss > 0 {
			a.RSS = &rss
		}
	}
}
