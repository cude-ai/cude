package relay

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
)

// This command runs locally even during a Hub outage. Never initialize a
// directory, repair state, spawn a provider CLI or read a machine credential.
type runnerHealth struct {
	Version                       string
	Private, Jobs, Bound, History bool
	Checked, Unreadable, Open     int
	Interrupted, Cleanup          int
	More                          bool
}

func runnerDiagnostics(args []string, out io.Writer) error {
	f := flag.NewFlagSet("diagnostics", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	data := f.String("data", "", "Runner data")
	if f.Parse(args) != nil || f.NArg() != 0 {
		return errors.New("Usage: cude runner diagnostics [--data DIR]")
	}
	if *data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return errors.New("Specify the Runner data directory.")
		}
		*data = filepath.Join(home, ".cude")
	}
	return json.NewEncoder(out).Encode(inspectRunner(*data))
}

func inspectRunner(dir string) runnerHealth {
	v := runnerHealth{Version: version, Private: privateDirectory(dir)}
	if !v.Private {
		return v
	}
	v.Jobs = privateDirectory(filepath.Join(dir, "jobs"))
	marker, err := readProtected(filepath.Join(dir, "runner.organization"))
	v.Bound = err == nil && (string(marker) == "default" || hashPattern.Match(marker))
	files, err := executionFiles(dir)
	if err != nil {
		return v
	}
	v.History = true
	for i := len(files) - 1; i >= 0; i-- {
		name := files[i].Name()
		if !executionFile.MatchString(name) {
			continue
		}
		if v.Checked >= 100 {
			v.More = true
			break
		}
		v.Checked++
		x, err := loadExecution(filepath.Join(dir, "executions", name))
		if err != nil {
			v.Unreadable++
			continue
		}
		if x.Recovered != nil || x.Outcome == "interrupted" {
			v.Interrupted++
		} else if x.Ended == nil {
			v.Open++
		}
		if x.Cleanup == "needs-attention" {
			v.Cleanup++
		}
	}
	return v
}
