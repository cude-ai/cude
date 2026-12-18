package relay

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type workerPool struct {
	cancel context.CancelFunc
	done   chan struct{}
}
type slotWork struct {
	cancel  context.CancelFunc
	latest  atomic.Pointer[workReport]
	expires time.Time
}

// The Hub can acknowledge a heartbeat without extending a lease that has
// more than 70 seconds left. Leave room for a slow or lost poll.
const workerSafetyWindow = 60 * time.Second

// Fit multiple results in a single request. A deferred result remains in
// its slot for the next poll. No individual result can starve the pool.
func boundedReport(v workReport, budget *int) workReport {
	n := len(encoded(v))
	if n > 9<<20 {
		return workReport{ID: v.ID, Lease: v.Lease, Outcome: "oversized", Execution: v.Execution}
	}
	if n > *budget {
		return workReport{ID: v.ID, Lease: v.Lease, Stage: v.Stage}
	}
	*budget -= n
	return v
}

func runnerCapabilities(o options) []string {
	var out []string
	for _, label := range strings.Split(o.Capabilities, ",") {
		if v := strings.TrimSpace(label); v != "" {
			out = uniqueAppend(out, v)
		}
	}
	for _, name := range []string{"git", "node", "go", "npm", "pnpm", "docker", "python3", "java", "swift", "cargo"} {
		if _, e := exec.LookPath(name); e == nil {
			out = uniqueAppend(out, name)
		}
	}
	for id := range o.WorktreeRepos {
		out = append(out, id)
	}
	if slices.Contains(out, "git") {
		out = append(out, "auto-clone")
	}
	slices.Sort(out)
	return out
}
func (p *workerPool) stop() { p.cancel(); <-p.done }
func startWorkers(parent context.Context, key string, o options, id string, slots int) *workerPool {
	ctx, cancel := context.WithCancel(parent)
	p := &workerPool{cancel, make(chan struct{})}
	go func() {
		defer close(p.done)
		var wg sync.WaitGroup
		defer wg.Wait()
		defer cancel()
		active := map[string]*slotWork{}
		wake := make(chan struct{}, 1)
		timer := time.NewTimer(0)
		defer timer.Stop()
		var cleaned time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-timer.C:
			}
			now := time.Now()
			poll := workPoll{Free: len(active) < slots}
			budget := 9 << 20
			for _, w := range active {
				if now.After(w.expires) {
					w.cancel()
				}
				poll.Active = append(poll.Active, boundedReport(*w.latest.Load(), &budget))
			}
			var reply workReply
			timer.Reset(1250 * time.Millisecond)
			if err := post(ctx, o.Hub, "work", key, poll, &reply); err != nil {
				continue
			}
			for _, sent := range poll.Active {
				w := active[sent.ID]
				if slices.Contains(reply.Keep, sent.ID) {
					w.expires = now.Add(workerSafetyWindow)
					continue
				}
				w.cancel()
				if sent.Outcome != "" {
					delete(active, sent.ID)
				}
			}
			if offer := reply.Offer; offer != nil && offer.State.ID == id && offer.Action.Machine == id && len(active) < slots && active[offer.ID] == nil {
				sub, stop := context.WithCancel(ctx)
				work := &slotWork{cancel: stop, expires: now.Add(workerSafetyWindow)}
				active[offer.ID] = work
				work.latest.Store(&workReport{ID: offer.ID, Lease: offer.Lease})
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer stop()
					result := executeOffer(sub, o, offer, func(v workReport) { work.latest.Store(&v) })
					work.latest.Store(&result)
					select {
					case wake <- struct{}{}:
					default:
					}
				}()
				if len(active) < slots {
					timer.Reset(0)
				}
			}
			if len(active) == 0 && time.Since(cleaned) > time.Hour {
				cleaned = now
				pruneOwnedData(o, reply.Days, now)
			}
		}
	}()
	return p
}
func executeOffer(ctx context.Context, o options, offer *jobOffer, progress func(workReport)) workReport {
	if offer.Minutes > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(offer.Minutes)*time.Minute)
		defer cancel()
	}
	a := offer.Action
	v := workReport{ID: offer.ID, Lease: offer.Lease}
	r := runner{o: o, state: offer.State, worker: offer}
	r.o.WorktreeRepos = maps.Clone(o.WorktreeRepos)
	if r.o.WorktreeRepos == nil {
		r.o.WorktreeRepos = map[string]string{}
	}
	r.state.Path = filepath.Join(o.Dir, "jobs")
	r.publish = func(s State) { v.Stage = s.Busy; progress(v) }
	if a.Checkout != nil || a.Op == "scanProfile" || a.Op == "runChecks" {
		for _, src := range a.Sources {
			if r.o.WorktreeRepos[src.Key] != "" {
				continue
			}
			path, e := cachedCheckout(ctx, o, src)
			if e != nil {
				v.Outcome = "checkout"
				return v
			}
			r.o.WorktreeRepos[src.Key] = path
		}
	}
	err := r.apply(ctx, a)
	v.Outcome = executionOutcome(ctx, err)
	v.Execution = offer.execution
	v.Provider = offer.provider
	v.Model = offer.profile
	v.Verified = offer.verified
	if recoverableProvider(v.Outcome) {
		v.Planning = offer.Planning
	}
	var hint retryFault
	if errors.As(err, &hint) {
		v.RetrySeconds = hint.seconds
	}
	if errors.Is(err, errWorktree) {
		v.Outcome = "checkout"
	}
	if errors.Is(err, errEnvironment) {
		v.Outcome = "environment"
	}
	switch a.Op {
	case "task":
		v.Task = jobTask(r.state.Tasks, a.TaskID)
		if recoverableProvider(v.Outcome) && v.Task != nil {
			v.Task.Status = "waiting"
		}
	case "askTask":
		if t := jobTask(r.state.Tasks, a.TaskID); t != nil && len(t.Conversation) > 0 {
			v.Turn = &t.Conversation[len(t.Conversation)-1]
		}
	case "planTasks":
		if a.FeatureID != "" {
			if f := r.state.Plan.feature(a.FeatureID); f != nil {
				v.Proposal = f.Proposal
			}
		} else {
			v.Ideas = r.state.Ideas
		}
	case "scanProfile":
		p := r.state.Plan.Profiles[a.Profile.Repository]
		v.Profile = &p
	case "runChecks":
		if len(r.state.Plan.Verifications) > 0 && r.state.Plan.Verifications[0].ID == v.Execution {
			v.Check = &r.state.Plan.Verifications[0]
		}
	}
	return v
}

var cacheLocks sync.Map
var errEnvironment = errors.New("Cannot prepare the development environment.")

func privateRoot(base, name string) (string, error) {
	dir := filepath.Join(base, name)
	if e := os.Mkdir(dir, 0700); e != nil && !os.IsExist(e) {
		return "", e
	}
	if !privateDirectory(dir) {
		return "", errEnvironment
	}
	return dir, nil
}

// Derive the remote exclusively from the shared provider identity. Credentials
// are resolved locally by Git. Never put tokens or arbitrary remote URLs on the wire.
func cachedCheckout(ctx context.Context, o options, src Source) (string, error) {
	host := map[string]string{"github": "github.com", "gitlab": "gitlab.com"}[src.Provider]
	if host == "" || !repositoryID.MatchString(src.Key) || !strings.HasPrefix(src.Key, src.Provider+":") || !repoSegment.MatchString(src.Name) {
		return "", errWorktree
	}
	for _, part := range strings.Split(src.Group, "/") {
		if !repoSegment.MatchString(part) {
			return "", errWorktree
		}
	}
	url := "https://" + host + "/" + src.Group + "/" + src.Name + ".git"
	root, err := privateRoot(o.Dir, "repository-cache")
	if err != nil {
		return "", errWorktree
	}
	dir := filepath.Join(root, digest(encoded(src)))
	lock, _ := cacheLocks.LoadOrStore(dir, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	run := func(args ...string) error {
		cmd := exec.CommandContext(ctx, "git", args...)
		isolate(cmd)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		e := cmd.Run()
		_ = cmd.Cancel()
		return e
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		tmp, e := os.MkdirTemp(root, "incoming-")
		if e != nil {
			return "", errWorktree
		}
		defer os.RemoveAll(tmp)
		if run("clone", "--no-checkout", "--no-recurse-submodules", "--", url, tmp) != nil || os.Rename(tmp, dir) != nil {
			return "", errWorktree
		}
	} else if !privateDirectory(dir) || run("-C", dir, "fetch", "--no-auto-maintenance", "--no-recurse-submodules", url, "+refs/heads/*:refs/remotes/origin/*") != nil {
		return "", errWorktree
	}
	now := time.Now()
	_ = os.Chtimes(dir, now, now)
	return dir, nil
}
func (r *runner) environment(ctx context.Context, x *execution, a Action, fn func() error) (err error) {
	if r.worker == nil || a.Op != "task" {
		return fn()
	}
	env := r.worker.Environment
	dir := x.dir
	if a.Checkout != nil {
		clone := r.o.WorktreeRepos[a.Checkout.Repository]
		tree, e := materializeChecks(ctx, filepath.Join(x.dir, "development"), clone, a.Snapshot.Commit, nil, nil)
		if e != nil {
			return errWorktree
		}
		dir = tree.git.root
	} else if env.Setup == "" && env.Cleanup == "" {
		return fn()
	}
	root, e := privateRoot(r.o.Dir, "dependency-cache")
	if e != nil {
		return errEnvironment
	}
	cache, e := privateRoot(root, digest(a.PlanID))
	if e != nil {
		return errEnvironment
	}
	now := time.Now()
	_ = os.Chtimes(cache, now, now)
	run := func(ctx context.Context, script string) error {
		if script == "" {
			return nil
		}
		cmd := exec.CommandContext(ctx, "sh", "-ec", script)
		cmd.Dir = dir
		isolate(cmd)
		cmd.Env = append(os.Environ(), "CI=1", "npm_config_cache="+filepath.Join(cache, "npm"), "GOMODCACHE="+filepath.Join(cache, "go"), "PIP_CACHE_DIR="+filepath.Join(cache, "pip"))
		e := cmd.Run()
		_ = cmd.Cancel()
		if e != nil {
			return errEnvironment
		}
		return nil
	}
	if env.Cleanup != "" {
		defer func() {
			sub, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer stop()
			err = errors.Join(err, run(sub, env.Cleanup))
		}()
	}
	setup := env.Setup
	if setup == "" && a.Checkout != nil {
		for _, pair := range [][2]string{{"pnpm-lock.yaml", "pnpm install --frozen-lockfile"}, {"package-lock.json", "npm ci"}, {"go.mod", "go mod download"}, {"requirements.txt", "python3 -m pip install --target .cude-python -r requirements.txt"}} {
			if info, e := os.Lstat(filepath.Join(dir, pair[0])); e == nil && info.Mode().IsRegular() {
				setup = pair[1]
				break
			}
		}
	}
	if e := run(ctx, setup); e != nil {
		return e
	}
	return fn()
}
func pruneOwnedData(o options, days map[string]int, now time.Time) {
	for name, key := range map[string]string{"repository-cache": "cache", "dependency-cache": "cache", "failed-jobs": "failed", "verification": "logs"} {
		root := filepath.Join(o.Dir, name)
		if days[key] < 1 || !privateDirectory(root) {
			continue
		}
		entries, _ := os.ReadDir(root)
		for _, v := range entries {
			if !v.IsDir() || !(hashPattern.MatchString(v.Name()) && key == "cache" || executionFile.MatchString(v.Name()+".json") && key != "cache") {
				continue
			}
			path := filepath.Join(root, v.Name())
			info, e := v.Info()
			if e != nil || !privateDirectory(path) || now.Sub(info.ModTime()) < time.Duration(days[key])*24*time.Hour {
				continue
			}
			if key == "logs" {
				files, _ := os.ReadDir(path)
				for _, f := range files {
					step := filepath.Join(path, f.Name())
					if f.IsDir() && privateDirectory(step) {
						for _, log := range []string{"stdout", "stderr", "tests", "coverage"} {
							raw := filepath.Join(step, log)
							if info, e := os.Lstat(raw); e == nil && info.Mode().IsRegular() {
								_ = os.Remove(raw)
							}
						}
					}
				}
			} else {
				_ = os.RemoveAll(path)
			}
		}
	}
}
