package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// All provider targets come from the local operator. Panel actions never carry paths, hosts or arguments.
type options struct {
	Concurrency                                         int
	Capabilities                                        string
	ShareExecutions                                     bool
	WorktreeRepos                                       map[string]string
	Interactive                                         bool
	Tools                                               []string
	Azure, Worker, Account                              string
	Name, Dir, Project, GitHub, GitLab, GitLabHost, Hub string
	Port                                                int
}
type Finding struct{ Source, Status, Detail string }
type Snapshot struct {
	Findings              []Finding
	Tools                 []string
	Multi, Cloud, IaC, CI bool
}
type Probe func(name string, args []string, envKey, secret string) ([]byte, error)

var repoSegment = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}$")
var domain = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")

func validRepo(path string, github bool) bool {
	parts := strings.Split(path, "/")
	if len(parts) < 2 || (github && len(parts) != 2) || len(parts) > 12 {
		return false
	}
	for _, part := range parts {
		if !repoSegment.MatchString(part) {
			return false
		}
	}
	return true
}
func validHost(host string) bool {
	if len(host) > 253 || host == "" {
		return false
	}
	for _, s := range strings.Split(host, ".") {
		if !domain.MatchString(s) {
			return false
		}
	}
	return true
}
func lookup(name string) string {
	path, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

func cliProbe(parent context.Context, dir, account, name string, args []string, envKey, secret string) ([]byte, error) {
	binary := lookup(name)
	if binary == "" {
		return nil, fmt.Errorf("missing CLI")
	}
	tmp, err := os.MkdirTemp(dir, "provider-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	isolate(cmd)
	cmd.Dir = tmp
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + tmp, "XDG_CONFIG_HOME=" + tmp, "GH_CONFIG_DIR=" + tmp, "GLAB_CONFIG_DIR=" + tmp, "GH_NO_UPDATE_NOTIFIER=1", "GH_PROMPT_DISABLED=1", "GLAB_NO_PROMPT=1", "GLAB_CHECK_UPDATE=false", "NO_COLOR=1", envKey + "=" + secret}
	switch name {
	case "wrangler":
		if lookup("node") == "" {
			return nil, fmt.Errorf("node required")
		}
		cmd.Env = append(cmd.Env, "CLOUDFLARE_ACCOUNT_ID="+account, "WRANGLER_SEND_METRICS=false", "CI=1", "PATH="+filepath.Dir(lookup("node"))+":/usr/bin:/bin")
	case "az":
		ext := os.Getenv("AZURE_EXTENSION_DIR")
		if ext == "" {
			ext = filepath.Join(os.Getenv("HOME"), ".azure", "cliextensions")
		}
		if !filepath.IsAbs(ext) {
			return nil, fmt.Errorf("absolute extension path required")
		}
		cmd.Env = append(cmd.Env, "AZURE_CONFIG_DIR="+tmp, "AZURE_EXTENSION_DIR="+ext, "AZURE_EXTENSION_USE_DYNAMIC_INSTALL=no", "AZURE_CORE_COLLECT_TELEMETRY=no", "AZURE_CORE_ONLY_SHOW_ERRORS=yes")
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	defer cmd.Cancel()
	data, err := io.ReadAll(io.LimitReader(out, 1024*1024+1))
	if err != nil || len(data) > 1024*1024 {
		cancel()
		cmd.Wait()
		return nil, fmt.Errorf("invalid output")
	}
	if err = cmd.Wait(); err != nil {
		return nil, err
	}
	return data, nil
}

func provider(o options, github bool, probe Probe) Finding {
	name, project, program, key, env := "GitLab", o.GitLab, "glab", "CUDE_GITLAB_READ_TOKEN", "GITLAB_TOKEN"
	args := []string{"api", "--hostname", o.GitLabHost, "--method", "GET", "projects/" + url.PathEscape(project)}
	if github {
		name, project, program, key, env = "GitHub", o.GitHub, "gh", "CUDE_GITHUB_READ_TOKEN", "GH_TOKEN"
		args = []string{"api", "--hostname", "github.com", "--method", "GET", "repos/" + project}
	}
	if !validRepo(project, github) || !validHost(o.GitLabHost) {
		return Finding{name, "unknown", "Invalid project or host name."}
	}
	secret := os.Getenv(key)
	if secret == "" {
		return Finding{name, "unknown", key + " is missing. No request was sent."}
	}
	raw, err := probe(program, args, env, secret)
	var v struct {
		Full     string `json:"full_name"`
		Path     string `json:"path_with_namespace"`
		Branch   string `json:"default_branch"`
		Archived bool   `json:"archived"`
	}
	if err != nil || json.Unmarshal(raw, &v) != nil {
		return Finding{name, "unknown", "Check the CLI, connection and project read permission."}
	}
	actual := v.Path
	if github {
		actual = v.Full
	}
	if !strings.EqualFold(actual, project) {
		return Finding{name, "unknown", "The returned project is outside the selected scope."}
	}
	if v.Archived {
		return Finding{name, "archived", actual + " · Archived project"}
	}
	detail := actual + " · Default branch unavailable"
	if v.Branch != "" && len(v.Branch) < 128 {
		detail = actual + " · " + v.Branch
	}
	return Finding{name, "read", detail}
}

func inspect(o options, probe Probe) Snapshot {
	s := Snapshot{Tools: []string{}, Findings: []Finding{}}
	for _, n := range []string{"git", "glab", "gh", "az", "wrangler", "terraform", "tofu", "docker", "codex", "claude", "gemini", "opencode"} {
		if toolPath(o.Dir, n) != "" {
			s.Tools = append(s.Tools, n)
		}
	}
	add := func(a, b, c string) { s.Findings = append(s.Findings, Finding{a, b, c}) }
	if o.Project != "" {
		root, err := os.OpenRoot(o.Project)
		if err != nil {
			add("Project", "unknown", "Cannot open the directory.")
		} else {
			defer root.Close()
			// Only inspect entry names. Never open project files or launch their scripts.
			list := func(dir string) []os.DirEntry {
				info, err := root.Lstat(dir)
				if err != nil || !info.IsDir() {
					return nil
				}
				f, err := root.Open(dir)
				if err != nil {
					return nil
				}
				defer f.Close()
				entries, err := f.ReadDir(1025)
				if err != nil && err != io.EOF {
					add("Project", "unknown", "Some directory entries could not be read.")
				}
				if len(entries) > 1024 {
					add("Project", "unknown", "Showing partial results for the first 1,024 entries.")
					entries = entries[:1024]
				}
				return entries
			}
			count := 0
			for _, d := range []string{"apps", "services", "packages"} {
				for _, f := range list(d) {
					if f.IsDir() && !strings.HasPrefix(f.Name(), ".") && f.Name() != "node_modules" {
						count++
					}
				}
			}
			roots := list(".")
			for _, f := range roots {
				if !f.Type().IsRegular() {
					continue
				}
				n := f.Name()
				switch n {
				case "package.json", "go.mod", "pyproject.toml", "Cargo.toml", "Dockerfile":
					add("Project", "marker", n)
				case "pnpm-workspace.yaml", "turbo.json", "lerna.json":
					s.Multi = true
					add("Workspace", "marker", n)
				case "wrangler.toml", "wrangler.json", "wrangler.jsonc":
					s.Cloud = true
					add("Cloudflare", "marker", n)
				case ".gitlab-ci.yml", "azure-pipelines.yml", "azure-pipelines.yaml":
					s.CI = true
					add("CI", "marker", n)
				}
			}
			if info, err := root.Lstat(".github"); err == nil && info.IsDir() {
				for _, f := range list(".github/workflows") {
					if f.Type().IsRegular() && (strings.HasSuffix(f.Name(), ".yml") || strings.HasSuffix(f.Name(), ".yaml")) {
						s.CI = true
						add("CI", "marker", ".github/workflows")
						break
					}
				}
			}
			for _, set := range [][]os.DirEntry{roots, list("infra"), list("terraform")} {
				for _, f := range set {
					if f.Type().IsRegular() && strings.HasSuffix(f.Name(), ".tf") {
						s.IaC = true
						break
					}
				}
			}
			if s.IaC {
				add("Terraform", "marker", "*.tf · Checked file names only.")
			}
			if count > 0 {
				add("Components", "marker", fmt.Sprintf("Found %d subdirectories under apps, services and packages", count))
			}
			s.Multi = s.Multi || count >= 2
			if len(s.Findings) == 0 {
				add("Project", "unknown", "No recognized project markers found.")
			}
		}
	} else {
		add("Project", "unknown", "No local project selected. Use --project to include a directory.")
	}
	if o.Worker != "" {
		result := workerMetadata(o, probe)
		s.Findings = append(s.Findings, result)
		s.Cloud = s.Cloud || result.Status == "read"
	}
	if o.Azure != "" {
		s.Findings = append(s.Findings, azureMetadata(o, probe))
	}
	if o.GitHub != "" {
		s.Findings = append(s.Findings, provider(o, true, probe))
	}
	if o.GitLab != "" {
		s.Findings = append(s.Findings, provider(o, false, probe))
	}
	return s
}

var accountID = regexp.MustCompile("^[a-fA-F0-9]{32}$")
var workerID = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$")

func validTargets(o options) bool {
	return (o.Azure == "" || (strings.Count(o.Azure, "/") == 2 && validRepo(o.Azure, false))) && ((o.Worker == "" && o.Account == "") || (workerID.MatchString(o.Worker) && accountID.MatchString(o.Account)))
}
func workerMetadata(o options, probe Probe) Finding {
	failure := Finding{"Cloudflare", "unknown", "Cannot read Worker deployments. Check Wrangler and the read-only token."}
	token := os.Getenv("CUDE_CF_READ_TOKEN")
	if token == "" || !validTargets(o) {
		return failure
	}
	data, err := probe("wrangler", []string{"deployments", "list", "--name", o.Worker, "--json"}, "CLOUDFLARE_API_TOKEN", token)
	if err != nil {
		return failure
	}
	var items []json.RawMessage
	if json.Unmarshal(data, &items) != nil {
		var envelope struct{ Deployments []json.RawMessage }
		if json.Unmarshal(data, &envelope) != nil {
			return failure
		}
		items = envelope.Deployments
	}
	if items == nil {
		return failure
	}
	return Finding{"Cloudflare", "read", fmt.Sprintf("%s · Deployment records returned · %d", o.Worker, len(items))}
}
func azureMetadata(o options, probe Probe) Finding {
	failure := Finding{"Azure DevOps", "unknown", "Cannot read the repository. Check the Azure DevOps extension and Code Read permission."}
	token := os.Getenv("CUDE_AZURE_READ_TOKEN")
	if token == "" || o.Azure == "" || !validTargets(o) {
		return failure
	}
	parts := strings.Split(o.Azure, "/")
	raw, err := probe("az", []string{"repos", "show", "--organization", "https://dev.azure.com/" + parts[0], "--project", parts[1], "--repository", parts[2], "--detect", "false", "--output", "json"}, "AZURE_DEVOPS_EXT_PAT", token)
	var info struct {
		Name, DefaultBranch string
		Project             struct{ Name string }
	}
	if err != nil || json.Unmarshal(raw, &info) != nil || !strings.EqualFold(parts[1], info.Project.Name) || !strings.EqualFold(parts[2], info.Name) {
		return failure
	}
	detail := o.Azure
	if info.DefaultBranch != "" && len(info.DefaultBranch) < 128 {
		detail += " · " + strings.TrimPrefix(info.DefaultBranch, "refs/heads/")
	}
	return Finding{"Azure DevOps", "read", detail}
}
