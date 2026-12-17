package relay

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
)

// The native binary exposes the same lifecycle commands as the lightweight client.
// Existing hub --container and runner join commands stay on the native path.
//
//go:embed manager.sh
var manager string

func manage(args []string) error {
	cmd := exec.Command("bash", append([]string{"-c", manager, "cude"}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func managedStart(args []string) bool {
	if len(args) < 3 || args[1] != "runner" || args[2] != "start" {
		return false
	}
	for _, flag := range args[3:] {
		if flag != "--share-executions" && flag != "--pair" {
			return false
		}
	}
	dir := os.Getenv("CUDE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		dir = filepath.Join(home, ".local", "share", "cude")
	}
	_, err := os.Stat(filepath.Join(dir, "runner", "args"))
	return err == nil
}
