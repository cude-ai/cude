package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Bundle creation is an explicit, local operator command. There is deliberately
// no Hub or model action that accepts a repository path or starts Git.
var (
	bundleUsage      = errors.New("Usage: cude runner bundle --repo /path/to/clone --out /path/to/new.bundle [--data DIR] < plan.json")
	bundleState      = errors.New("Cannot match a unique approved task in the private Runner state. Refresh cude_git_plan on the original Runner.")
	bundleRepository = errors.New("Cannot verify the local branch or Git objects. Use a trusted full clone at the approved base.")
	bundleOutput     = errors.New("Cannot create the bundle. Choose a new .bundle path outside the repository and Runner data.")
)

type bundleReceipt struct {
	Branch       string        `json:"sourceBranch"`
	Base         string        `json:"baseCommit"`
	Head         string        `json:"commit"`
	Fingerprint  string        `json:"fingerprint"`
	SHA256       string        `json:"bundleSHA256"`
	Requests     []reviewRoute `json:"reviewRequests"`
	RemoteWrites bool          `json:"remoteWrites"`
}

func runnerBundle(parent context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("bundle", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("data", "", "Runner data")
	repo := flags.String("repo", "", "local clone")
	dest := flags.String("out", "", "new bundle")
	if flags.Parse(args) != nil || flags.NArg() != 0 || !filepath.IsAbs(*repo) || !filepath.IsAbs(*dest) || filepath.Ext(*dest) != ".bundle" {
		return bundleUsage
	}
	if *dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return bundleUsage
		}
		*dir = filepath.Join(home, ".cude")
	}
	var plan gitProposal
	raw, err := io.ReadAll(io.LimitReader(in, botInputLimit+1))
	if err != nil || len(raw) > botInputLimit {
		return bundleUsage
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&plan) != nil || dec.Decode(new(any)) != io.EOF || !hashPattern.MatchString(plan.Fingerprint) {
		return bundleUsage
	}
	task, err := bundleTask(*dir, plan)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	receipt, err := makeBundle(ctx, *dir, *repo, *dest, plan, task)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(receipt)
}

// Rebuild the proposal from local state. The caller cannot supply a patch,
// custom Git flags, commit message, paths or ref names via the plan.
func bundleTask(dir string, plan gitProposal) (Task, error) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return Task{}, bundleState
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Task{}, bundleState
	}
	var task Task
	for _, ent := range entries {
		name := ent.Name()
		if !strings.HasPrefix(name, "state-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		fi, e := ent.Info()
		if e != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() > 16<<20 {
			return Task{}, bundleState
		}
		b, e := os.ReadFile(filepath.Join(dir, name))
		var saved struct {
			Scope string
			State State
		}
		if e != nil || json.Unmarshal(b, &saved) != nil || !hashPattern.MatchString(saved.Scope) || name != "state-"+saved.Scope[:16]+".json" {
			return Task{}, bundleState
		}
		s := saved.State
		if s.ID != plan.Machine {
			continue
		}
		current, candidate, e := s.gitCandidate(plan.Project, plan.Task, plan.Version, plan.Revision)
		if task.ID != "" || e != nil || encoded(current) != encoded(plan) {
			return Task{}, bundleState
		}
		task = candidate
	}
	if task.ID == "" {
		return Task{}, bundleState
	}
	return task, nil
}

// The temporary bare repository borrows immutable objects only. Never check out
// files, inherit user credentials, read the working index or run clean filters.
type bundleGit struct {
	ctx                      context.Context
	bin, root, objects, date string
}

type limitedGitOutput struct{ data bytes.Buffer }

func (w *limitedGitOutput) Write(p []byte) (int, error) {
	if w.data.Len()+len(p) > 4<<20 {
		return 0, bundleRepository
	}
	return w.data.Write(p)
}

func (g bundleGit) run(input string, args ...string) (string, error) {
	options := []string{
		"--no-replace-objects", "-c", "core.hooksPath=/dev/null",
		"-c", "core.fsmonitor=false", "-c", "pack.threads=1",
	}
	cmd := exec.CommandContext(g.ctx, g.bin, append(options, args...)...)
	isolate(cmd)
	cmd.Dir = g.root
	cmd.Env = []string{
		"HOME=" + g.root, "PATH=/usr/bin:/bin", "LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_ATTR_NOSYSTEM=1",
		"GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1",
		"GIT_LITERAL_PATHSPECS=1", "GIT_OPTIONAL_LOCKS=0",
		"GIT_AUTHOR_NAME=Cude Bot", "GIT_COMMITTER_NAME=Cude Bot",
		"GIT_AUTHOR_EMAIL=cude-bot@cude.invalid", "GIT_COMMITTER_EMAIL=cude-bot@cude.invalid",
	}
	if g.objects != "" {
		cmd.Env = append(cmd.Env, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+g.objects)
	}
	if g.date != "" {
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+g.date, "GIT_COMMITTER_DATE="+g.date)
	}
	cmd.Stdin = strings.NewReader(input)
	var out limitedGitOutput
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return "", bundleRepository
	}
	err := cmd.Wait()
	if e := stopGroup(cmd); e != nil && !errors.Is(e, os.ErrProcessDone) {
		return "", errRunCleanup
	}
	if err != nil {
		return "", bundleRepository
	}
	return out.data.String(), nil
}

func (g bundleGit) line(input string, args ...string) (string, error) {
	s, e := g.run(input, args...)
	return strings.TrimSuffix(s, "\n"), e
}

func (g bundleGit) snapshot(p gitProposal, t Task) (*SourceSnapshot, map[string]string, error) {
	snap := &SourceSnapshot{Commit: p.Base}
	modes := map[string]string{}
	remaining := maxSourceBytes
	for _, path := range t.Workspace.Paths {
		entry, e := g.line("", "ls-tree", p.Base, "--", path)
		meta, name, ok := strings.Cut(entry, "\t")
		v := strings.Fields(meta)
		if e != nil || !ok || name != path || len(v) != 3 || (v[0] != "100644" && v[0] != "100755") || v[1] != "blob" || !revisionID.MatchString(v[2]) {
			return nil, nil, bundleRepository
		}
		data, e := g.run("", "cat-file", "blob", v[2])
		remaining -= len(data)
		if e != nil || remaining < 0 || !sourceText(data) {
			return nil, nil, bundleRepository
		}
		modes[path] = v[0]
		snap.Files = append(snap.Files, SourceFile{path, data})
	}
	return snap, modes, nil
}

func (g bundleGit) commit(p gitProposal, t Task) (string, error) {
	snap, modes, err := g.snapshot(p, t)
	if err != nil {
		return "", err
	}
	files, err := verifiedReplacements(t, snap)
	if err != nil {
		return "", err
	}
	if _, err = g.run("", "read-tree", p.Base); err != nil {
		return "", err
	}
	for _, f := range files {
		id, e := g.line(f.Content, "hash-object", "-w", "--stdin")
		if e != nil || !revisionID.MatchString(id) {
			return "", bundleRepository
		}
		if _, e = g.run("", "update-index", "--add", "--cacheinfo", modes[f.Path], id, f.Path); e != nil {
			return "", e
		}
	}
	tree, e := g.line("", "write-tree")
	if e != nil || !revisionID.MatchString(tree) {
		return "", bundleRepository
	}
	// Stable Git identity across retries, even on different operators' machines.
	when, e := g.line("", "show", "-s", "--format=%ct", p.Base)
	seconds, parseErr := strconv.ParseInt(when, 10, 64)
	if e != nil || parseErr != nil || seconds < 0 || seconds >= 253402300799 {
		return "", bundleRepository
	}
	g.date = fmt.Sprintf("@%d +0000", seconds+1)
	head, e := g.line(p.CommitMessage+"\n", "commit-tree", tree, "-p", p.Base)
	if e != nil || !revisionID.MatchString(head) {
		return "", bundleRepository
	}
	diff, e := g.line("", "diff-tree", "--no-renames", "-r", "--no-commit-id", "--name-only", p.Base, head)
	names := slices.Clone(p.Files)
	slices.Sort(names)
	if e != nil || diff != strings.Join(names, "\n") {
		return "", bundleRepository
	}
	for _, f := range files {
		data, e := g.run("", "cat-file", "blob", head+":"+f.Path)
		if e != nil || digest(data) != t.Check.Files[f.Path] {
			return "", bundleRepository
		}
	}
	return head, nil
}

// Read the named local destination, even when a different branch is checked out.
// A matching task branch can be reused. Never update any ref in this clone.
func (g bundleGit) checkRefs(repo string, p gitProposal, head string) error {
	g.objects = ""
	names := []string{p.Final, p.Branch}
	if p.Target != p.Final {
		names = append(names, p.Target)
	}
	args := []string{"--git-dir=" + filepath.Join(repo, ".git"), "for-each-ref", "--format=%(refname) %(objectname) %(symref)"}
	for _, name := range names {
		args = append(args, "refs/heads/"+name)
	}
	result, e := g.run("", args...)
	if e != nil {
		return e
	}
	found := false
	for line := range strings.Lines(result) {
		parts := strings.Fields(line)
		if len(parts) != 2 || !revisionID.MatchString(parts[1]) {
			return bundleRepository
		}
		switch strings.TrimPrefix(parts[0], "refs/heads/") {
		case p.Final:
			if parts[1] != p.Base {
				return movedCheckout
			}
			found = true
		case p.Branch:
			if parts[1] != head {
				return errBotCollision
			}
		case p.Target:
			if parts[1] != p.Base {
				return errBotCollision
			}
		default:
			return errBotCollision
		}
	}
	if !found {
		return movedCheckout
	}
	return nil
}

func cloneObjects(repo string) (string, string, error) {
	clone, e := filepath.EvalSymlinks(repo)
	if e != nil {
		return "", "", bundleRepository
	}
	db := filepath.Join(clone, ".git", "objects")
	for _, path := range []string{filepath.Dir(db), db} {
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return "", "", bundleRepository
		}
	}
	if strings.ContainsAny(db, ":\n\r") {
		return "", "", bundleRepository
	}
	for _, path := range []string{filepath.Join(db, "info", "alternates"), filepath.Join(filepath.Dir(db), "shallow")} {
		if _, e = os.Lstat(path); !os.IsNotExist(e) {
			return "", "", bundleRepository
		}
	}
	return clone, db, nil
}

func makeBundle(ctx context.Context, data, repo, dest string, p gitProposal, t Task) (bundleReceipt, error) {
	var empty bundleReceipt
	clone, db, e := cloneObjects(repo)
	if e != nil {
		return empty, e
	}
	baseDir, e := filepath.EvalSymlinks(filepath.Dir(dest))
	if e != nil {
		return empty, bundleOutput
	}
	private, e := filepath.Abs(data)
	if e != nil {
		return empty, bundleOutput
	}
	private, e = filepath.EvalSymlinks(private)
	if e != nil {
		return empty, bundleOutput
	}
	for _, root := range []string{clone, private} {
		if rel, err := filepath.Rel(root, baseDir); err != nil || filepath.IsLocal(rel) {
			return empty, bundleOutput
		}
	}
	dest = filepath.Join(baseDir, filepath.Base(dest))
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		return empty, bundleOutput
	}
	bin, e := exec.LookPath("git")
	if e != nil || !filepath.IsAbs(bin) {
		return empty, bundleRepository
	}
	tmp, e := os.MkdirTemp("", "cude-bundle-")
	if e != nil {
		return empty, bundleOutput
	}
	defer os.RemoveAll(tmp)
	g := bundleGit{ctx: ctx, bin: bin, root: tmp}
	format := "sha1"
	if len(p.Base) == 64 {
		format = "sha256"
	}
	if _, e = g.run("", "init", "--bare", "--template=", "--object-format="+format, "."); e != nil {
		return empty, e
	}
	g.objects = db
	head, e := g.commit(p, t)
	if e != nil {
		return empty, e
	}
	if e = g.checkRefs(clone, p, head); e != nil {
		return empty, e
	}
	ref := "refs/heads/" + p.Branch
	if _, e = g.run("", "update-ref", ref, head, ""); e != nil {
		return empty, e
	}
	pack, e := g.run("", "bundle", "create", "-", ref, "^"+p.Base)
	if e != nil || pack == "" {
		return empty, bundleRepository
	}
	// Publish only verified bytes, with a no-replace link in the same directory.
	stage, e := os.CreateTemp(baseDir, ".cude-bundle-*")
	if e != nil {
		return empty, bundleOutput
	}
	defer os.Remove(stage.Name())
	_, e = io.WriteString(stage, pack)
	if ce := stage.Close(); e != nil || ce != nil {
		return empty, bundleOutput
	}
	if _, e = g.run("", "bundle", "verify", stage.Name()); e != nil {
		return empty, e
	}
	refs, e := g.line("", "bundle", "list-heads", stage.Name())
	if e != nil || refs != head+" "+ref {
		return empty, bundleRepository
	}
	if e = g.checkRefs(clone, p, head); e != nil {
		return empty, e
	}
	if _, e = bundleTask(data, p); e != nil {
		return empty, e
	}
	if ctx.Err() != nil || os.Link(stage.Name(), dest) != nil {
		return empty, bundleOutput
	}
	return bundleReceipt{Branch: p.Branch, Base: p.Base, Head: head, Fingerprint: p.Fingerprint, SHA256: digest(pack), Requests: p.Requests}, nil
}
