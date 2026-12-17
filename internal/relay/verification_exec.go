package relay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Each side has its own bare repository, worktree registry and index. No reset,
// stash, branch update or worktree registration touches the mapped clone.
type checkTree struct {
	git  bundleGit
	tree string
}

func (c checkTree) clean() bool {
	tree, e := c.git.line("", "write-tree")
	if e != nil || c.tree != tree {
		return false
	}
	_, e = c.git.run("", "diff-files", "--quiet", "--")
	return e == nil
}

func materializeChecks(ctx context.Context, root, clone, base string, tasks []Task, heads []string) (checkTree, error) {
	x := execution{dir: root}
	var c checkTree
	if os.Mkdir(root, 0700) != nil {
		return c, errWorktree
	}
	g, e := x.borrowObjects(ctx, clone, base)
	if e != nil {
		return c, e
	}
	dir := filepath.Join(root, "candidate")
	if _, e = g.run("", "worktree", "add", "--detach", dir, base); e != nil {
		return c, errWorktree
	}
	g.root = dir
	seen := map[string]string{}
	for _, t := range tasks {
		if t.Workspace == nil || t.Workspace.Commit != base || !validPaths(t.Workspace.Paths) || t.revision() != t.Workspace.Revision || t.Check == nil || t.Check.Revision != t.revision() {
			return c, invalidDraft
		}
		snap, modes, e := g.snapshot(gitProposal{Base: base}, t)
		if e != nil {
			return c, errWorktree
		}
		files, e := replayReplacements(t, snap)
		if e != nil {
			return c, e
		}
		for _, f := range files {
			key := strings.ToLower(f.Path)
			if other, ok := seen[key]; ok && other != digest(f.Content) {
				return c, invalidDraft
			}
			seen[key] = digest(f.Content)
		}
		x.modes = modes
		if writeSources(dir, files) != nil || x.setModes() != nil {
			return c, errWorktree
		}
		if _, e = g.run("", append([]string{"add", "--"}, t.Workspace.Changed...)...); e != nil {
			return c, errWorktree
		}
		for _, f := range files {
			content, e := g.run("", "show", ":"+f.Path)
			if e != nil || content != f.Content {
				return c, invalidDraft
			}
		}
	}
	tree, e := g.line("", "write-tree")
	if e != nil || !revisionID.MatchString(tree) {
		return c, errWorktree
	}
	// A reviewed final head must contain exactly the assembled candidate.
	for _, head := range heads {
		if !revisionID.MatchString(head) {
			return c, invalidDraft
		}
		actual, e := g.line("", "rev-parse", "--verify", head+"^{tree}")
		if e != nil || actual != tree {
			return c, invalidDraft
		}
	}
	c = checkTree{g, tree}
	if !c.clean() {
		return c, errWorktree
	}
	return c, nil
}

type StepResult struct {
	Name, Directory, Status, Reason, Format, CommandHash, ToolHash string
	Required                                                       bool
	Exit                                                           int
	DurationMS                                                     int64
	CPU, PeakRSS                                                   *int64
	Tests                                                          TestSummary
	Coverage                                                       *float64
	Truncated                                                      bool
	Log                                                            string
}

type captureOutput struct {
	buf       bytes.Buffer
	truncated bool
}

func (w *captureOutput) Write(p []byte) (int, error) {
	n := min(len(p), (1<<20)-w.buf.Len())
	w.buf.Write(p[:n])
	w.truncated = w.truncated || n < len(p)
	return len(p), nil
}

func reportBytes(file string) ([]byte, error) {
	info, e := os.Lstat(file)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
		return nil, badReport
	}
	f, e := os.Open(file)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if e != nil || len(b) == 0 || len(b) > 8<<20 {
		return nil, badReport
	}
	return b, nil
}
func checkEnvironment() string {
	// Do not transmit values or a reusable list of variable names.
	env := os.Environ()
	slices.Sort(env)
	return digest(encoded([]any{runtime.GOOS, runtime.GOARCH, env}))
}
func toolIdentity(cmd *exec.Cmd) string {
	path := cmd.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(cmd.Dir, path)
	}
	info, e := os.Stat(path)
	if e != nil {
		return ""
	}
	if !info.Mode().IsRegular() {
		return ""
	}
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func runCheck(ctx context.Context, c checkTree, step CheckStep, logs, id string) (StepResult, testReport) {
	out := StepResult{Name: step.Name, Directory: step.Directory, Required: step.Required, CommandHash: digest(encoded(step)), Status: "unavailable", Exit: -1, Log: id}
	var report testReport
	unavailable := func(reason string) (StepResult, testReport) {
		out.Status = "unavailable"
		out.Reason = reason
		return out, report
	}
	if ctx.Err() != nil {
		out.Status = "skipped"
		return out, report
	}
	if !c.clean() {
		return unavailable("Tracked inputs changed before this check.")
	}
	dir := filepath.Join(logs, id)
	if os.Mkdir(dir, 0700) != nil {
		return unavailable("Cannot create the private log directory.")
	}
	tests, coverage := filepath.Join(dir, "tests"), filepath.Join(dir, "coverage")
	cmd := exec.CommandContext(ctx, step.Command, step.Args...)
	cmd.Dir = filepath.Join(c.git.root, step.Directory)
	cmd.Env = append(cmd.Environ(), "CUDE_TEST_REPORT="+tests, "CUDE_COVERAGE_REPORT="+coverage)
	out.ToolHash = toolIdentity(cmd)
	var stdout, stderr captureOutput
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	isolate(cmd)
	start := time.Now()
	e := cmd.Run()
	cleanup := cmd.Cancel()
	out.DurationMS = time.Since(start).Milliseconds()
	var a agentAttempt
	a.measure(cmd.ProcessState)
	out.CPU, out.PeakRSS = a.CPU, a.RSS
	if cmd.ProcessState != nil {
		out.Exit = cmd.ProcessState.ExitCode()
	}
	out.Truncated = stdout.truncated || stderr.truncated
	if writePrivate(filepath.Join(dir, "stdout"), stdout.buf.Bytes()) != nil || writePrivate(filepath.Join(dir, "stderr"), stderr.buf.Bytes()) != nil {
		return unavailable("Cannot save the private logs.")
	}
	if ctx.Err() != nil {
		out.Status = executionOutcome(ctx, e)
		return out, report
	}
	if cleanup != nil && !errors.Is(cleanup, os.ErrProcessDone) {
		return unavailable("Process group cleanup failed.")
	}
	if cmd.ProcessState == nil || out.Exit == 126 || out.Exit == 127 {
		return unavailable("Check the working directory, installed tools and Runner permissions.")
	}
	if !c.clean() {
		return unavailable("A command changed tracked files or the index.")
	}
	out.Status = "passed"
	if e != nil {
		out.Status = "failed"
		out.Reason = fmt.Sprintf("Command exited with status %d.", out.Exit)
	}
	data, err := reportBytes(tests)
	if err != nil {
		return unavailable("Test report is unreadable, empty or too large.")
	}
	if data != nil {
		report, err = parseTests(bytes.ReplaceAll(data, []byte(c.git.root+"/"), nil))
		if err != nil {
			return unavailable("Invalid or ambiguous test report.")
		}
	} else if !stdout.truncated {
		raw := bytes.TrimSpace(stdout.buf.Bytes())
		if len(raw) > 0 && (raw[0] == '<' || raw[0] == '{') {
			if parsed, e := parseTests(bytes.ReplaceAll(raw, []byte(c.git.root+"/"), nil)); e == nil {
				report = parsed
			}
		}
	}
	out.Format = report.format
	out.Tests = summarizeTests(report, testReport{})
	if out.Tests.Failed > 0 {
		out.Status = "failed"
		out.Reason = "Test failures reported."
	}
	data, err = reportBytes(coverage)
	if err != nil {
		return unavailable("Coverage report is unreadable, empty or too large.")
	}
	if data != nil {
		out.Coverage, err = parseCoverage(data)
		if err != nil {
			return unavailable("Invalid coverage report.")
		}
	}
	return out, report
}
