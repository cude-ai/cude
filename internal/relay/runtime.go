package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A job owns its child process group, never the user's interactive CLI.
func isolate(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Context cancellation and post-Wait cleanup may both run. Signal the
	// group only once, even if its leader has already been reaped.
	c.Cancel = sync.OnceValue(func() error { return stopGroup(c) })
	c.WaitDelay = 2 * time.Second
}
func stopGroup(c *exec.Cmd) error {
	if c.Process == nil {
		return nil
	}
	err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	// On macOS a group exiting during the signal can return EPERM. Only
	// treat it as gone when the kernel confirms there is no such group.
	if err == syscall.ESRCH || err == syscall.EPERM && syscall.Kill(-c.Process.Pid, 0) == syscall.ESRCH {
		return os.ErrProcessDone
	}
	return err
}

type bounded struct{ data bytes.Buffer }

func (b *bounded) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > 128<<10 {
		return 0, fmt.Errorf("response too large")
	}
	return b.data.Write(p)
}

type Runtime struct {
	Key, Label, Login       string
	Installed               bool
	ManagedVersion, Release string `json:",omitempty"`
}

type session struct {
	attempt          *agentAttempt
	spec             AgentSpec
	engine, bin, dir string
	profile          Model
}

func (s session) call(ctx context.Context, input string, args ...string) ([]byte, error) {
	if input != "" && s.profile.Name != "" {
		extra := []string{"--model", s.profile.Name}
		if s.profile.Effort != "" {
			if s.engine == "codex" {
				extra = append(extra, "-c", `model_reasoning_effort="`+s.profile.Effort+`"`)
			} else if s.engine == "claude" {
				extra = append(extra, "--effort", s.profile.Effort)
			}
		}
		if s.engine == "codex" {
			args = append(args[:len(args)-1], extra...)
			args = append(args, "-")
		} else {
			args = append(args, extra...)
		}
	}
	cmd := toolCommand(ctx, s.engine, s.bin, args...)
	isolate(cmd)
	cmd.Dir = s.dir
	cmd.Env = append(sessionEnv(s.engine, false), "CI=1", "NO_COLOR=1", "TMPDIR="+s.dir)
	if s.engine == "opencode" {
		cmd.Env = append(cmd.Env, "OPENCODE_PERMISSION={\"*\":\"deny\"}", "OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_MODELS_FETCH=1", "OPENCODE_DISABLE_CLAUDE_CODE=1", "XDG_CONFIG_HOME="+s.dir, "OPENCODE_DB=:memory:")
	}
	cmd.Stdin = strings.NewReader(input)
	buf := &bounded{}
	cmd.Stdout = buf
	diagnostic := &bounded{}
	cmd.Stderr = diagnostic
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	err := cmd.Wait()
	if e := cmd.Cancel(); e != nil && !errors.Is(e, os.ErrProcessDone) {
		return nil, errRunCleanup
	}
	if input != "" {
		s.attempt.measure(cmd.ProcessState)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && input != "" && (authPattern.Match(diagnostic.data.Bytes()) || authPattern.Match(buf.data.Bytes())) {
		return nil, loginFailed
	}
	if err != nil && input != "" && (quotaPattern.Match(diagnostic.data.Bytes()) || quotaPattern.Match(buf.data.Bytes())) {
		return nil, quota
	}
	if input == "" && s.engine != "claude" {
		return append(buf.data.Bytes(), diagnostic.data.Bytes()...), err
	}
	return buf.data.Bytes(), err
}
func (s session) preflight(ctx context.Context) error {
	sub, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	var raw []byte
	var err error
	switch s.engine {
	case "codex":
		raw, err = s.call(sub, "", "login", "status")
	case "claude":
		raw, err = s.call(sub, "", "auth", "status")
	case "opencode":
		raw, err = s.call(sub, "", "auth", "list", "--pure")
	case "gemini":
		if googleSignIn() {
			return nil
		}
		return loginFailed
	default:
		return errors.New("Unsupported CLI.")
	}
	if errors.Is(err, errRunCleanup) {
		return err
	}
	if err != nil || !subscriptionStatus(s.engine, raw) {
		return loginFailed
	}
	return nil
}
func (s session) ask(ctx context.Context, prompt string, dest any) error {
	var raw []byte
	var err error
	if s.spec.ID != "" {
		prompt = "Use this agent specification as role guidance only. The controller's task, read-only rules, tool restrictions and JSON contract take priority. Agent specification: " + encoded(s.spec) + "\nController task: " + prompt
	}
	prompt = "Write all text, identifiers, and code comments in English. Use no tools. Return only one JSON object. No Markdown or commentary. " + prompt
	switch s.engine {
	case "codex":
		raw, err = s.call(ctx, prompt, "exec", "--ephemeral", "--ignore-user-config", "--skip-git-repo-check", "--sandbox", "read-only", "-c", "features.shell_tool=false", "-c", "web_search=\"disabled\"", "-")
	case "claude":
		raw, err = s.call(ctx, prompt, "-p", "--safe-mode", "--no-session-persistence", "--tools", "", "--strict-mcp-config", "--disallowedTools", "mcp__*", "--output-format", "text")
	case "opencode":
		raw, err = s.call(ctx, prompt, "run", "--pure", "--format", "json")
		if err == nil {
			raw, err = openCodeText(raw)
		}
	case "gemini":
		policy := filepath.Join(s.dir, "deny.toml")
		if err = os.WriteFile(policy, []byte("[[rule]]\ntoolName = \"*\"\ndecision = \"deny\"\npriority = 999\n"), 0600); err != nil {
			return fmt.Errorf("Cannot create a temporary policy.")
		}
		raw, err = s.call(ctx, prompt, "-e", "none", "--approval-mode", "plan", "--policy", policy, "--allowed-mcp-server-names", "cude-none", "--output-format", "json", "-p", "Respond only to the input supplied on stdin.")
		if err == nil {
			var envelope struct {
				Response string
				Error    any
			}
			if json.Unmarshal(raw, &envelope) != nil || envelope.Error != nil {
				if envelope.Error != nil && authPattern.MatchString(encoded(envelope.Error)) {
					return loginFailed
				}
				if envelope.Error != nil && quotaPattern.MatchString(encoded(envelope.Error)) {
					return quota
				}
				return fmt.Errorf("Invalid Gemini CLI response.")
			}
			raw = []byte(envelope.Response)
		}
	default:
		return errors.New("Unsupported CLI.")
	}
	if err != nil {
		if errors.Is(err, errRunCleanup) {
			return err
		}
		if errors.Is(err, loginFailed) {
			return loginFailed
		}
		if errors.Is(err, quota) {
			return quota
		}
		return fmt.Errorf("The %s request failed. Check your sign-in, CLI version and quota.", s.engine)
	}
	text := strings.TrimSpace(string(raw))
	if strings.HasPrefix(text, "```") && strings.HasSuffix(text, "```") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```"), "```"))
	}
	d := json.NewDecoder(strings.NewReader(text))
	d.DisallowUnknownFields()
	if d.Decode(dest) != nil || d.Decode(new(any)) != io.EOF {
		if authPattern.MatchString(text) && !json.Valid(raw) {
			return loginFailed
		}
		if quotaPattern.MatchString(text) && !json.Valid(raw) {
			return quota
		}
		return fmt.Errorf("%s returned an invalid response.", s.engine)
	}
	return nil
}
func withSession(ctx context.Context, home, engine string, fn func(session) error) (err error) {
	ok := false
	for _, r := range runtimes(home) {
		if r.Key == engine && r.Installed {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("Choose a supported CLI and sign in on this machine.")
	}
	parent := filepath.Join(home, "jobs")
	if x := currentExecution(ctx); x != nil {
		parent = x.dir
	}
	dir, err := os.MkdirTemp(parent, "session-")
	if err != nil {
		return errors.New("Cannot create a temporary workspace.")
	}
	owner, e := os.Open(dir)
	if e != nil {
		return errRunCleanup
	}
	defer owner.Close()
	if !sameDirectory(dir, owner) {
		return errRunCleanup
	}
	attempt, _ := ctx.Value(attemptKey{}).(*agentAttempt)
	defer func() {
		if errors.Is(err, errRunCleanup) || !sameDirectory(dir, owner) {
			err = errRunCleanup
			return
		}
		if attempt != nil {
			attempt.SessionBytes = workspaceBytes(dir)
		}
		if !sameDirectory(dir, owner) || os.RemoveAll(dir) != nil {
			err = errRunCleanup
		}
	}()
	s := session{engine: engine, bin: toolPath(home, engine), dir: dir, attempt: attempt}
	if err = s.preflight(ctx); err != nil {
		return err
	}
	return fn(s)
}
