package relay

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

var errWorktree = errors.New("Cannot prepare the configured worktree. Check Git, the local clone and the exact source commit.")

// Only the machine owner supplies local paths. Hub actions identify the
// approved repository and snapshot and cannot provide a filesystem path.
func (o *options) addWorktreeRepo(raw string) error {
	id, path, ok := strings.Cut(raw, "=")
	if !ok || !repositoryID.MatchString(id) || !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n:") || o.WorktreeRepos[id] != "" {
		return errors.New("use a unique repository ID and an absolute clone path")
	}
	if o.WorktreeRepos == nil {
		o.WorktreeRepos = map[string]string{}
	}
	o.WorktreeRepos[id] = filepath.Clean(path)
	return nil
}

// Keep the worktree registration and index in a private bare repository.
// The original clone contributes objects only, including for a dirty checkout.
func (x *execution) prepareWorktree(ctx context.Context, clone string, t *Task, src *SourceSnapshot) error {
	g, e := x.borrowObjects(ctx, clone, src.Commit)
	if e != nil {
		return e
	}
	p := gitProposal{Base: src.Commit}
	local, modes, e := g.snapshot(p, *t)
	if e != nil || !slices.Equal(local.Files, src.Files) {
		return errWorktree
	}
	dir := filepath.Join(x.dir, "candidate")
	if _, e = g.run("", "worktree", "add", "--detach", "--no-checkout", dir, src.Commit); e != nil {
		return errWorktree
	}
	g.root = dir
	if head, e := g.line("", "rev-parse", "--verify", "HEAD"); e != nil || head != src.Commit {
		return errWorktree
	}
	// Populate the index without executing checkout filters or materializing
	// unselected files. Mark those paths as intentionally absent.
	if _, e = g.run("", "read-tree", src.Commit); e != nil {
		return errWorktree
	}
	paths, e := g.run("", "ls-files", "-z")
	if e != nil {
		return errWorktree
	}
	var skipped strings.Builder
	for _, path := range strings.Split(paths, "\x00") {
		if path != "" && modes[path] == "" {
			skipped.WriteString(path)
			skipped.WriteByte(0)
		}
	}
	if skipped.Len() != 0 {
		if _, e = g.run(skipped.String(), "update-index", "--skip-worktree", "-z", "--stdin"); e != nil {
			return errWorktree
		}
	}
	if e = writeSources(dir, src.Files); e != nil {
		return e
	}
	if t.Status == "waiting" && t.Code != "" {
		if t.Check == nil || t.Check.Revision != t.revision() || t.Workspace.Revision != t.revision() {
			return invalidDraft
		}
		changes, err := replayReplacements(*t, src)
		if err != nil {
			return err
		}
		if err = writeSources(dir, changes); err != nil {
			return err
		}
	}
	x.modes = modes
	return x.setModes()
}

func (x *execution) setModes() error {
	for name, mode := range x.modes {
		if mode == "100755" && os.Chmod(filepath.Join(x.dir, "candidate", filepath.FromSlash(name)), 0700) != nil {
			return errWorktree
		}
	}
	return nil
}

func (x *execution) borrowObjects(ctx context.Context, clone, commit string) (bundleGit, error) {
	if clone == "" || !revisionID.MatchString(commit) {
		return bundleGit{}, errWorktree
	}
	_, db, e := cloneObjects(clone)
	if e != nil {
		return bundleGit{}, errWorktree
	}
	bin, e := exec.LookPath("git")
	if e != nil || !filepath.IsAbs(bin) {
		return bundleGit{}, errWorktree
	}
	repo := filepath.Join(x.dir, "source.git")
	if os.Mkdir(repo, 0700) != nil {
		return bundleGit{}, errWorktree
	}
	g := bundleGit{ctx: ctx, bin: bin, root: repo}
	format := "sha1"
	if len(commit) == 64 {
		format = "sha256"
	}
	if _, e = g.run("", "init", "--bare", "--template=", "--object-format="+format, "."); e != nil {
		return bundleGit{}, errWorktree
	}
	if writePrivate(filepath.Join(repo, "objects", "info", "alternates"), []byte(db+"\n")) != nil {
		return bundleGit{}, errWorktree
	}
	if kind, err := g.line("", "cat-file", "-t", commit); err != nil || kind != "commit" {
		return bundleGit{}, errWorktree
	}
	return g, nil
}
