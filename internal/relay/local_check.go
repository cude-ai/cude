package relay

import (
	"context"
	"go/parser"
	gotoken "go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Local checks are deliberately limited to parsing. No generated module,
// package script, repository configuration or CLI-proposed command is run.
type LocalCheck struct {
	Revision, Status, Label string
	Files                   map[string]string `json:",omitempty"`
}

func localCheck(ctx context.Context, t Task, files []SourceFile) *LocalCheck {
	c := &LocalCheck{Revision: t.revision(), Status: "pass", Label: "Syntax passed", Files: map[string]string{}}
	if len(files) == 0 {
		c.Status = "unavailable"
		c.Label = "No files checked"
		return c
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	for _, file := range files {
		c.Files[file.Path] = digest(file.Content)
		result := "pass"
		switch {
		case !sourceText(file.Content) || strings.TrimSpace(file.Content) == "":
			result = "fail"
		case t.Output != "":
			c.Label = "Text checked"
		case filepath.Ext(file.Path) == ".go":
			if _, err := parser.ParseFile(gotoken.NewFileSet(), file.Path, file.Content, parser.SkipObjectResolution); err != nil {
				result = "fail"
			}
		case filepath.Ext(file.Path) == ".js" || filepath.Ext(file.Path) == ".mjs":
			result = checkModule(ctx, file.Content)
		default:
			result = "unavailable"
		}
		if result == "fail" {
			c.Status = "fail"
			c.Label = "Check failed"
		} else if result == "unavailable" && c.Status == "pass" {
			c.Status = "unavailable"
			c.Label = "Syntax unavailable"
		}
	}
	return c
}

func checkModule(ctx context.Context, code string) string {
	dir, err := os.MkdirTemp("", "cude-parse-")
	if err != nil {
		return "unavailable"
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, "node", "--check", "--input-type=module")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir}
	cmd.Stdin = strings.NewReader(code)
	if err = cmd.Run(); err == nil {
		return "pass"
	}
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1 && ctx.Err() == nil {
		return "fail"
	}
	return "unavailable"
}
