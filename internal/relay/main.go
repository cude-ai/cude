package relay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var errRevoked = errors.New("Machine access denied. Verify the hub and re-enroll with join --pair if needed.")

func post(ctx context.Context, base, endpoint, secret string, in, out any) error {
	raw, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/api/"+endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		if res.StatusCode == http.StatusForbidden && endpoint == "poll" {
			return errRevoked
		}
		return fmt.Errorf("panel status %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out)
}
func acquire(dir string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(dir, "runner.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, errors.New("runner already active in this data directory")
	}
	if err = recoverExecutions(dir, os.Stderr); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

type jobStop string

func (jobStop) Error() string { return "job stopped" }
func (r *runner) loop(ctx context.Context, key string) error {
	if err := r.initialize(digest(key)[:16]); err != nil {
		return err
	}
	r.state.Slots = max(1, r.o.Concurrency)
	r.state.Capabilities = runnerCapabilities(r.o)
	r.jump = make(chan string, 1)
	if err := r.probeAuth(ctx, ""); err != nil {
		return err
	}
	// Publish immutable snapshots. Only the worker touches live state during an action.
	type update struct {
		value State
		done  bool
		err   error
	}
	updates := make(chan update, 24)
	r.publish = func(s State) {
		var frozen State
		json.Unmarshal([]byte(encoded(s)), &frozen)
		updates <- update{value: frozen}
	}
	readSlots := make(chan struct{}, maxExecutionReaders)
	startup := r.o.Tools
	var current State
	json.Unmarshal([]byte(encoded(r.state)), &current)
	var cancel context.CancelFunc
	var stopJob context.CancelCauseFunc
	timer := time.NewTimer(0)
	defer timer.Stop()
	disconnected := false
	var pool *workerPool
	defer func() {
		if pool != nil {
			pool.stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			if cancel != nil {
				cancel()
				for {
					u := <-updates
					if u.done {
						return u.err
					}
				}
			}
			return nil
		case u := <-updates:
			current = u.value
			if u.done {
				cancel()
				cancel = nil
				if u.err != nil {
					return u.err
				}
			}
			timer.Reset(0)
		case <-timer.C:
			var answer response
			err := post(ctx, r.o.Hub, "poll", key, current, &answer)
			current.Transfer = nil
			timer.Reset(1300 * time.Millisecond)
			if err != nil {
				if errors.Is(err, errRevoked) && cancel == nil {
					return err
				}
				if !disconnected && ctx.Err() == nil {
					fmt.Fprintln(os.Stderr, "Panel unavailable, reconnecting.", err)
				}
				disconnected = true
				continue
			}
			if answer.Scheduled && pool == nil {
				pool = startWorkers(ctx, key, r.o, current.ID, current.Slots)
			}
			serveExecutionReads(ctx, r.o, key, current, answer.ReadExecutions, readSlots)
			if disconnected {
				fmt.Println("Connected.")
				disconnected = false
			}
			if cancel != nil {
				if answer.Jump != "" {
					select {
					case r.jump <- answer.Jump:
					default:
					}
				}
				if answer.Cancel {
					stopJob(jobStop(answer.StopRef))
				}
				continue
			}
			if b := answer.Refresh; b != nil && b.Project.ID == current.Current.ID && current.Phase == "active" {
				r.state.Plan = b.Plan
				r.state.Tasks = b.Tasks
				r.state.Ideas = b.Ideas
				r.state.RecordPermit = ""
				r.state.Error = ""
				r.state.Version++
				if err := r.saveBoard(); err != nil {
					return err
				}
				if err := r.save(); err != nil {
					return err
				}
				current = copyJSON(r.state)
				timer.Reset(0)
				continue
			}
			if answer.Fetch != "" {
				current.Transfer = r.transfer(answer.Fetch)
				timer.Reset(0)
				continue
			}
			if answer.Command == nil && len(startup) > 0 {
				tool := startup[0]
				startup = startup[1:]
				if toolPath(r.o.Dir, tool) != "" {
					fmt.Println("Keeping existing CLI:", tool)
					timer.Reset(0)
					continue
				}
				fmt.Println("Installing CLI:", tool)
				answer.Command = &Action{Machine: current.ID, Version: current.Version, Op: "installCLI", Choice: tool}
			}
			if a := answer.Command; a != nil && a.Machine == current.ID && a.Version == current.Version {
				deadline := 5 * time.Minute
				if cliAction(a.Op) {
					deadline = 26 * time.Minute
				}
				if a.Op == "runChecks" || a.Op == "task" {
					deadline = 12 * time.Minute
				}
				var sub context.Context
				sub, cancel = context.WithTimeout(ctx, deadline)
				sub, stop := context.WithCancelCause(sub)
				stopJob = stop
				go func(a Action) {
					defer stop(nil)
					r.auditRef = a.AuditRef
					r.state.Error = ""
					r.state.Busy = "Processing request"
					err := r.save()
					if err != nil {
						updates <- update{done: true, err: err}
						return
					}
					err = r.apply(sub, a)
					if err != nil {
						if sub.Err() != nil {
							if ref, ok := context.Cause(sub).(jobStop); ok && ref != "" {
								r.auditRef = string(ref)
							}
							err = errors.New("The job was canceled or timed out.")
						}
						r.state.Error = err.Error()
						r.message(err.Error())
					}
					r.state.RecordPermit = a.RecordPermit
					r.state.Version++
					r.state.Busy = ""
					r.state.Engines = runtimes(r.o.Dir)
					var saveErr error
					if !cliAction(a.Op) && !projectChange(a.Op) {
						saveErr = r.saveBoard()
					}
					if saveErr == nil {
						saveErr = r.save()
					}
					var frozen State
					json.Unmarshal([]byte(encoded(r.state)), &frozen)
					updates <- update{value: frozen, done: true, err: saveErr}
				}(*a)
			}
		}
	}
}
func validURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))
}
func Run() error {
	args := os.Args
	if len(args) == 3 && args[1] == "hub-diagnostics" {
		return hubDiagnostics(args[2], os.Stdout)
	}
	if len(args) > 1 && args[1] == "jobs" {
		return jobsCLI(args[2:], os.Stdin, os.Stdout)
	}
	if len(args) == 3 && args[1] == "bot-control" {
		return runBotControl(botSocket, args[2], os.Stdin, os.Stdout)
	}
	if len(args) > 1 && (managedStart(args) || args[1] == "update" || args[1] == "verify" || args[1] == "agent" || (args[1] == "hub" && len(args) > 2 && !strings.HasPrefix(args[2], "-")) || (args[1] == "runner" && len(args) > 2 && (args[2] == "install" || args[2] == "update" || args[2] == "rollback"))) {
		return manage(args[1:])
	}
	if len(args) > 1 && args[1] == "runner" {
		if len(args) == 2 || args[2] == "-h" || args[2] == "--help" {
			fmt.Println("Cude Runner · cude runner install | update | rollback | join | start | auth | bundle | executions | diagnostics | version [flags]")
			return nil
		}
		switch args[2] {
		case "diagnostics":
			return runnerDiagnostics(args[3:], os.Stdout)
		case "executions":
			return runnerExecutions(args[3:], os.Stdout)
		case "bundle":
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runnerBundle(ctx, args[3:], os.Stdin, os.Stdout)
		case "join", "start", "auth", "version":
			args = append([]string{args[0]}, args[2:]...)
		default:
			return errors.New("unknown Cude Runner command")
		}
	}
	if len(args) == 2 {
		switch args[1] {
		case "health":
			return checkHealth()
		case "dashboard":
			return dashboardLink()
		case "version":
			fmt.Println("cude", version)
			return nil
		}
	}

	if len(args) < 2 || !(args[1] == "auth" || args[1] == "start" || args[1] == "hub" || args[1] == "join") {
		fmt.Println("Cude · cude hub install | update · cude runner install | update · cude start | hub | join | auth [flags]")
		fmt.Println("Project website: https://cude.ai")
		return nil
	}
	mode := args[1]
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	var o options
	flags := flag.NewFlagSet(mode, flag.ExitOnError)
	container := flags.Bool("container", false, "serve the hub inside the bundled container")
	rePair := flags.Bool("pair", false, "re-pair a disconnected runner with a fresh code")
	flags.StringVar(&o.Name, "name", host, "machine display name")
	flags.StringVar(&o.Dir, "data", filepath.Join(home, ".cude"), "dedicated private data directory")
	flags.IntVar(&o.Port, "port", 7341, "loopback panel port")
	flags.StringVar(&o.Hub, "hub", "http://127.0.0.1:7341", "panel origin for join (HTTPS or loopback)")
	flags.StringVar(&o.Project, "project", "", "optional local project directory for Explore")
	flags.StringVar(&o.GitHub, "github", "", "optional owner/repo for read-only GitHub metadata")
	flags.StringVar(&o.GitLab, "gitlab", "", "optional group/project for read-only GitLab metadata")
	flags.StringVar(&o.GitLabHost, "gitlab-host", "gitlab.com", "trusted GitLab host for the dedicated token")
	flags.StringVar(&o.Azure, "azure", "", "optional Azure DevOps organization/project/repository")
	flags.StringVar(&o.Worker, "worker", "", "optional Cloudflare Worker name")
	flags.StringVar(&o.Account, "cf-account", "", "Cloudflare account ID for --worker")
	flags.BoolVar(&o.Interactive, "interactive-login", false, "allow the private hub to open native subscription sign-in in this terminal")
	rawTools := flags.String("tools", "", "optional comma-separated tools to install after pairing: claude,codex,gemini,opencode")
	if mode == "start" || mode == "join" {
		flags.BoolVar(&o.ShareExecutions, "share-executions", false, "let workspace members read local project execution history and measurements on demand")
		flags.IntVar(&o.Concurrency, "concurrency", 1, "maximum simultaneous Hub jobs (1-64)")
		flags.StringVar(&o.Capabilities, "capabilities", "", "comma-separated Runner capability labels")
		flags.Func("worktree-repo", "repository ID and trusted full clone, e.g. github:123=/path/to/clone", o.addWorktreeRepo)
	}
	flags.Parse(args[2:])
	if (mode == "start" || mode == "join") && (o.Concurrency < 1 || o.Concurrency > 64 || len(o.Capabilities) > 500) {
		return errors.New("invalid Runner capacity")
	}
	if mode == "auth" {
		if flags.NArg() != 1 || !knownTool(flags.Arg(0)) {
			return errors.New("usage: cude auth [--data DIR] claude|codex|gemini|opencode")
		}
		path, err := filepath.Abs(o.Dir)
		if err != nil {
			return err
		}
		return nativeLogin(context.Background(), path, flags.Arg(0))
	}
	if *rawTools != "organization" {
		o.Tools, err = parseTools(*rawTools)
	}
	if err != nil {
		return err
	}
	if mode == "hub" && (*rawTools != "" || o.Interactive) {
		return errors.New("use --tools with join or start on the runner")
	}
	if (*container && (mode != "hub" || o.Port != 7341)) || (*rePair && mode != "join") || !validTargets(o) || flags.NArg() != 0 || len(o.Name) > 128 || o.Port < 0 || o.Port > 65535 || !validHost(o.GitLabHost) || (o.GitHub != "" && !validRepo(o.GitHub, true)) || (o.GitLab != "" && !validRepo(o.GitLab, false)) {
		return errors.New("invalid arguments")
	}
	o.Dir, err = filepath.Abs(o.Dir)
	if err != nil {
		return err
	}
	if o.Project != "" {
		o.Project, err = filepath.Abs(o.Project)
		if err != nil {
			return err
		}
	}
	for _, d := range []string{"", "jobs", "projects", "registry"} {
		path := filepath.Join(o.Dir, d)
		if err = os.MkdirAll(path, 0700); err != nil {
			return err
		}
		info, e := os.Lstat(path)
		if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return errors.New("data directory must be private (0700), not a symlink")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var h *hub
	if mode != "join" {
		h = newHub(o.Dir)
		if h.catalogErr != nil {
			return h.catalogErr
		}
		if dsn := os.Getenv("CUDE_DATABASE_URL"); dsn != "" {
			start, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = openRecords(start, h, dsn)
			cancel()
			if err != nil {
				return err
			}
			defer h.records.db.Close()
		} else if _, e := os.Stat(filepath.Join(o.Dir, "records.bound")); *container || !os.IsNotExist(e) {
			return recordUnavailable
		}
		bind := "127.0.0.1"
		if *container {
			bind = "0.0.0.0"
			h.downloads = "/downloads"
			if err := writePrivate(containerKey, []byte(h.admin)); err != nil {
				return err
			}
			defer os.Remove(containerKey)
		}
		l, err := net.Listen("tcp", fmt.Sprintf("%s:%d", bind, o.Port))
		if err != nil {
			return err
		}
		o.Hub = "http://" + l.Addr().String()
		origin := o.Hub
		if *container {
			origin = "http://127.0.0.1:" + os.Getenv("CUDE_PORT")
		}
		h.integrations.configure(origin)
		h.access.configure(origin)
		if err := h.openOrganizations(ctx); err != nil {
			l.Close()
			return err
		}
		if *container {
			control, err := h.startBotControl(botSocket)
			if err != nil {
				l.Close()
				return err
			}
			defer control.Close()
		}
		server := &http.Server{Handler: h.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second}
		defer server.Close()
		go func() {
			if err := server.Serve(l); err != nil && err != http.ErrServerClosed {
				stop()
			}
		}()
		if *container {
			fmt.Println("cude hub ready. Run cude hub dashboard for the private dashboard link.")
		} else {
			fmt.Printf("Private dashboard (do not share)\n%s/#%s\n", o.Hub, h.admin)
		}
		if mode == "hub" {
			<-ctx.Done()
			return nil
		}
	}
	o.Hub = strings.TrimSuffix(o.Hub, "/")
	if !validHubURL(o.Hub) {
		return errors.New("hub must be an HTTPS origin or an HTTP loopback origin")
	}
	lock, err := acquire(o.Dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := bindRunnerOrganization(o.Dir, o.Hub); err != nil {
		return err
	}
	keyPath := filepath.Join(o.Dir, "machine-"+digest(o.Hub)[:16])
	data, err := readProtected(keyPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	key := string(data)
	if os.IsNotExist(err) || *rePair {
		key = token(32)
		if h == nil {
			fmt.Println("Paste the one-time pairing code from the dashboard:")
			v, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			var ok bool
			if err = post(ctx, o.Hub, "pair", strings.TrimSpace(v), map[string]string{"Key": key}, &ok); err != nil || !ok {
				return errors.New("pairing failed, check code and panel")
			}
		}
		if err = writePrivate(keyPath, []byte(key)); err != nil {
			return err
		}
	}
	if len(key) != 64 {
		return errors.New("invalid machine key")
	}
	if h != nil {
		if err = h.register(digest(key)); err != nil {
			return err
		}
	}
	if *rawTools == "organization" {
		var prefs ToolPreferences
		if post(ctx, o.Hub, "tool-defaults", key, struct{}{}, &prefs) != nil || !prefs.valid() {
			return errors.New("could not load organization CLI defaults")
		}
		o.Tools = prefs.Tools
	}
	fmt.Println("Machine:", o.Name, "·", digest(key)[:16])
	fmt.Println("Cude Runner ·", o.Name)
	return (&runner{o: o}).loop(ctx, key)
}
