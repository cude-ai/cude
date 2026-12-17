package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Only non-secret installation preferences travel from the hub to a runner.
type ToolPreferences struct {
	Version uint64
	Tools   []string
}

func (p ToolPreferences) valid() bool {
	if p.Version == 0 || len(p.Tools) > len(toolList) {
		return false
	}
	seen := map[string]bool{}
	for _, k := range p.Tools {
		if !knownTool(k) || seen[k] {
			return false
		}
		seen[k] = true
	}
	return true
}
func (h *hub) loadTools() error {
	h.tools = ToolPreferences{Version: 1, Tools: []string{}}
	data, err := os.ReadFile(filepath.Join(h.dir, "tool-defaults.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || json.Unmarshal(data, &h.tools) != nil || !h.tools.valid() {
		return errors.New("invalid tool preferences")
	}
	return nil
}
func validCLIAction(a Action) bool {
	if !cliAction(a.Op) {
		return true
	}
	return knownTool(a.Choice) && a.Text == "" && a.Criteria == "" && a.Priority == "" && a.TaskID == "" && len(a.Steps) == 0 && len(a.Sources) == 0 && len(a.ResourceKeys) == 0 && len(a.Runs) == 0
}
func terminalActive() bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		info, err := f.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 || info.Name() == "null" {
			return false
		}
	}
	return true
}

var loginArgs = map[string][]string{
	"claude":   {"auth", "login"},
	"codex":    {"login", "--device-auth"},
	"gemini":   {},
	"opencode": {"auth", "login", "--provider", "openai", "--pure"},
}

func toolCommand(ctx context.Context, key, bin string, args ...string) *exec.Cmd {
	if key == "gemini" && filepath.Base(bin) == "gemini.js" {
		args = append([]string{bin}, args...)
		bin = filepath.Join(filepath.Dir(filepath.Dir(bin)), "node-runtime", "bin", "node")
	}
	return exec.CommandContext(ctx, bin, args...)
}

// A native interactive sign-in owns its terminal. Never capture or forward its output.
func nativeLogin(ctx context.Context, home, key string) error {
	args, ok := loginArgs[key]
	if !ok {
		return errors.New("choose claude, codex, gemini or opencode")
	}
	bin := toolPath(home, key)
	if bin == "" {
		return errors.New("install the selected CLI first")
	}
	if !terminalActive() {
		return errors.New("Open a terminal as the runner user and run cude auth for this tool.")
	}
	tmp, err := os.MkdirTemp(filepath.Join(home, "jobs"), "session-")
	if err != nil {
		return storageFailed
	}
	defer os.RemoveAll(tmp)
	cmd := toolCommand(ctx, key, bin, args...)
	cmd.Dir = tmp
	cmd.Env = sessionEnv(key, true)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if key == "gemini" {
		fmt.Println("Select Sign in with Google. After signing in, use /quit to return to cude.")
	}
	if key == "opencode" {
		fmt.Println("Select the ChatGPT subscription sign-in method.")
	}
	if err = cmd.Run(); err != nil {
		return errors.New("Native sign-in did not finish. Check the runner terminal.")
	}
	return nil
}
func (r *runner) connectCLI(ctx context.Context, a Action) error {
	if !r.state.InteractiveLogin || !terminalActive() {
		return errors.New("Start the runner in an interactive terminal or use cude auth on this machine.")
	}
	key := a.Choice
	r.stage("Complete " + key + " sign-in in the runner terminal")
	sub, cancel := context.WithTimeout(ctx, 16*time.Minute)
	defer cancel()
	err := nativeLogin(sub, r.o.Dir, key)
	if err != nil {
		return err
	}
	r.state.auth(key, "unknown")
	for _, m := range r.state.Models {
		if m.Engine == key {
			delete(r.state.Checked, m.ID)
		}
	}
	r.stage("Checking CLI sessions")
	return r.probeOneWithoutRequest(ctx, key)
}
func sessionEnv(key string, interactive bool) []string {
	keys := []string{"HOME", "USER", "LOGNAME", "PATH", "LANG", "LC_ALL", "SSL_CERT_FILE"}
	switch key {
	case "codex":
		keys = append(keys, "CODEX_HOME")
	case "claude":
		keys = append(keys, "CLAUDE_CONFIG_DIR")
	case "gemini":
		keys = append(keys, "GEMINI_CLI_HOME", "GOOGLE_CLOUD_PROJECT", "GOOGLE_CLOUD_LOCATION")
	case "opencode":
		keys = append(keys, "XDG_DATA_HOME")
	}
	if interactive {
		keys = append(keys, "TERM", "COLORTERM", "TERM_PROGRAM", "SSH_TTY", "SSH_CONNECTION", "DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS")
	}
	env := []string{"DISABLE_AUTOUPDATER=1", "OPENCODE_DISABLE_AUTOUPDATE=1"}
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

var ansiColor = regexp.MustCompile("\x1b\\[[0-9;]*m")
var openAIAccount = regexp.MustCompile(`(?im)(?:^|\s)OpenAI\s+oauth\s*$`)

func subscriptionStatus(key string, raw []byte) bool {
	switch key {
	case "codex":
		return strings.Contains(strings.ToLower(string(raw)), "logged in using chatgpt")
	case "claude":
		var result struct {
			LoggedIn   bool
			AuthMethod string
		}
		return json.Unmarshal(raw, &result) == nil && result.LoggedIn && result.AuthMethod == "claude.ai"
	case "opencode":
		return openAIAccount.Match(ansiColor.ReplaceAll(raw, nil))
	}
	return false
}

// A CLI flag or a successful process exit does not prove which account method is active.
func googleSignIn() bool {
	home := os.Getenv("GEMINI_CLI_HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(home, ".gemini", "settings.json"))
	var settings struct {
		Security struct{ Auth struct{ SelectedType string } }
	}
	return err == nil && len(data) <= 2<<20 && json.Unmarshal(data, &settings) == nil && settings.Security.Auth.SelectedType == "oauth-personal"
}

func openCodeText(raw []byte) ([]byte, error) {
	var out strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event struct {
			Type  string
			Part  struct{ Text string }
			Error json.RawMessage
		}
		if json.Unmarshal([]byte(line), &event) != nil {
			return nil, errors.New("Invalid OpenCode event.")
		}
		switch event.Type {
		case "text":
			out.WriteString(event.Part.Text)
		case "error":
			if authPattern.Match(event.Error) {
				return nil, loginFailed
			}
			if quotaPattern.Match(event.Error) {
				return nil, quota
			}
			return nil, errors.New("OpenCode request failed.")
		case "tool_use":
			return nil, errors.New("Unexpected tool call.")
		}
	}
	if out.Len() == 0 {
		return nil, errors.New("Missing OpenCode response.")
	}
	return []byte(out.String()), nil
}
