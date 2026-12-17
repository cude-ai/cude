package relay

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var executionFile = regexp.MustCompile(`^[0-9]{19}-[a-f0-9]{24}\.json$`)
var historyUsage = errors.New("Usage: cude runner executions [--data DIR] [--runner ID] [--project ID] [--task ID] [--limit 1..100]")
var historyFailure = errors.New("Cannot inspect the local execution history. Check the private Runner data directory.")

type executionReport struct {
	Runs         []executionRecord `json:"runs"`
	Unreadable   int               `json:"unreadableRecords"`
	More         bool              `json:"more"`
	ProcessScope string            `json:"processScope"`
	DiskScope    string            `json:"diskScope"`
}

func executionFiles(data string) ([]os.DirEntry, error) {
	root := filepath.Join(data, "executions")
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil, nil
	}
	if !privateDirectory(root) {
		return nil, historyFailure
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, historyFailure
	}
	return entries, nil
}

func loadExecution(path string) (*execution, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 128<<10 {
		return nil, historyFailure
	}
	raw, err := os.ReadFile(path)
	x := &execution{path: path}
	if err != nil || json.Unmarshal(raw, &x.executionRecord) != nil || x.ID+".json" != filepath.Base(path) || x.Started.IsZero() ||
		!flowKey.MatchString(x.Runner) || !flowKey.MatchString(x.Project) || (x.Task != "" && !flowKey.MatchString(x.Task)) {
		return nil, historyFailure
	}
	return x, nil
}

func runnerExecutions(args []string, out io.Writer) error {
	f := flag.NewFlagSet("executions", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	data := f.String("data", "", "Runner data")
	machine := f.String("runner", "", "Runner ID")
	project := f.String("project", "", "Project ID")
	task := f.String("task", "", "Task ID")
	limit := f.Int("limit", 20, "Maximum entries")
	if f.Parse(args) != nil || f.NArg() != 0 || *limit < 1 || *limit > 100 {
		return historyUsage
	}
	for _, v := range []string{*machine, *project, *task} {
		if v != "" && !flowKey.MatchString(v) {
			return historyUsage
		}
	}
	if *data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return historyUsage
		}
		*data = filepath.Join(home, ".cude")
	}
	entries, err := executionFiles(*data)
	if err != nil {
		return err
	}
	report := executionReport{Runs: []executionRecord{},
		ProcessScope: "Per model CLI invocation, excluding sign-in checks. OS CPU time in microseconds and peak resident memory in bytes.",
		DiskScope:    "Logical file bytes before each cleanup. Session bytes cover one CLI directory. Workspace bytes cover remaining run files. Symlink targets are excluded."}
	for i := len(entries) - 1; i >= 0; i-- {
		name := entries[i].Name()
		if !executionFile.MatchString(name) {
			continue
		}
		x, e := loadExecution(filepath.Join(*data, "executions", name))
		if e != nil {
			report.Unreadable++
			continue
		}
		if *machine != "" && x.Runner != *machine || *project != "" && x.Project != *project || *task != "" && x.Task != *task {
			continue
		}
		if len(report.Runs) == *limit {
			report.More = true
			break
		}
		report.Runs = append(report.Runs, x.executionRecord)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

// Called only after taking the exclusive Runner lock. No PID or directory
// name is sufficient evidence to signal a process or delete files on restart.
func recoverExecutions(data string, warnings io.Writer) error {
	entries, err := executionFiles(data)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !executionFile.MatchString(entry.Name()) {
			continue
		}
		x, e := loadExecution(filepath.Join(data, "executions", entry.Name()))
		if e != nil {
			fmt.Fprintln(warnings, "An unreadable execution record was preserved. Inspect the Runner executions directory.")
			continue
		}
		if x.Outcome != "running" {
			continue
		}
		now := time.Now().UTC()
		x.Outcome, x.Recovered, x.Cleanup = "interrupted", &now, "needs-attention"
		for i := range x.Attempts {
			a := &x.Attempts[i]
			if a.Outcome == "running" {
				a.Outcome, a.Cleanup = "interrupted", "needs-attention"
			}
		}
		if err = x.save(); err != nil {
			return err
		}
		fmt.Fprintf(warnings, "Interrupted execution %s. Check cude runner executions before retrying.\n", x.ID)
	}
	jobs, err := os.ReadDir(filepath.Join(data, "jobs"))
	if err != nil {
		return historyFailure
	}
	if len(jobs) > 0 {
		fmt.Fprintf(warnings, "Preserved %d existing entries in the Runner jobs directory. Inspect them before removal.\n", len(jobs))
	}
	// Older versions kept repository drafts inside project directories.
	projects, err := os.ReadDir(filepath.Join(data, "projects"))
	if err != nil && !os.IsNotExist(err) {
		return historyFailure
	}
	for _, p := range projects {
		if !p.IsDir() || !flowKey.MatchString(p.Name()) {
			continue
		}
		files, e := os.ReadDir(filepath.Join(data, "projects", p.Name()))
		if e != nil {
			fmt.Fprintln(warnings, "Could not inspect a project for abandoned workspaces.")
			continue
		}
		for _, file := range files {
			if strings.HasPrefix(file.Name(), ".workspace-") {
				fmt.Fprintf(warnings, "Preserved a legacy workspace in project %s. Inspect it before removal.\n", p.Name())
				break
			}
		}
	}
	return nil
}
