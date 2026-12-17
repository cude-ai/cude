package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunnerBundle(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			root := t.TempDir()
			repo := filepath.Join(root, "trusted clone")
			data := filepath.Join(root, "data")
			for _, path := range []string{repo, data} {
				if e := os.Mkdir(path, 0700); e != nil {
					t.Fatal(e)
				}
			}
			run := func(args ...string) string {
				t.Helper()
				c := exec.CommandContext(t.Context(), git, args...)
				c.Dir = repo
				c.Env = []string{"HOME=" + root, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_ALLOW_PROTOCOL=file", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid"}
				result, e := c.CombinedOutput()
				if e != nil {
					t.Fatalf("git %s: %v %s", args[0], e, result)
				}
				return strings.TrimSuffix(string(result), "\n")
			}
			run("init", "--template=", "--object-format="+format, "--initial-branch=main", ".")
			provider := "github:1"
			if format == "sha256" {
				provider = "gitlab:2"
			}
			s, snap := gitFixture(t, provider)
			if format == "sha256" {
				s.Plan.Branching, s.Plan.MergeAuthority = "feature", "authorized-bot"
				s.Plan.Features = []Feature{{ID: "search", Revision: 2, FeatureDraft: FeatureDraft{TaskIDs: []string{"one"}}}}
			}
			snap.Files = append(snap.Files, SourceFile{"cmd/main.go", "package main\nfunc main(){}\n"})
			if e := writeSources(repo, append(snap.Files, SourceFile{"keep.md", "original\n"})); e != nil {
				t.Fatal(e)
			}
			run("add", ".")
			run("update-index", "--chmod=+x", "cmd/main.go")
			run("commit", "-m", "Baseline")
			snap.Commit = run("rev-parse", "HEAD")
			task := &s.Tasks[0]
			task.Workspace.Paths = append(task.Workspace.Paths, "cmd/main.go")
			task.Workspace.Commit = snap.Commit
			changed := []SourceFile{{"cmd/main.go", "package main\nfunc main(){println(42)}\n"}, {"src/lib.go", "package lib\nconst Size = 3\n"}}
			if e := task.stagePatch(t.Context(), t.TempDir(), snap, changed); e != nil {
				t.Fatal(e)
			}
			task.ApprovedRevision = task.revision()
			r := runner{o: options{Dir: data}, state: s}
			if e := r.save(); e != nil {
				t.Fatal(e)
			}
			p, _, e := s.gitCandidate("first", "one", s.Version, task.ApprovedRevision)
			if e != nil {
				t.Fatal(e)
			}
			if e = writeSources(repo, []SourceFile{{"keep.md", "uncommitted\n"}, {"src/lib.go", "unrelated local edit\n"}}); e != nil {
				t.Fatal(e)
			}
			run("add", "keep.md")
			status := run("status", "--porcelain")
			refs := run("show-ref")
			// A checkout hook or global configuration must never be involved.
			marker := filepath.Join(root, "hook-ran")
			hook := filepath.Join(repo, ".git", "hooks", "reference-transaction")
			if e = os.MkdirAll(filepath.Dir(hook), 0700); e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(hook, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0700); e != nil {
				t.Fatal(e)
			}
			t.Setenv("GIT_CONFIG_COUNT", "1")
			t.Setenv("GIT_CONFIG_KEY_0", "core.hooksPath")
			t.Setenv("GIT_CONFIG_VALUE_0", filepath.Dir(hook))
			t.Setenv("GIT_DIR", filepath.Join(root, "missing"))
			invoke := func(ctx context.Context, plan gitProposal, dest string, want error) bundleReceipt {
				t.Helper()
				var b bytes.Buffer
				err := runnerBundle(ctx, []string{"--data", data, "--repo", repo, "--out", dest}, strings.NewReader(encoded(plan)), &b)
				if err != want {
					t.Fatalf("%s: got %v, want %v", filepath.Base(dest), err, want)
				}
				var receipt bundleReceipt
				if err == nil {
					if e = json.Unmarshal(b.Bytes(), &receipt); e != nil {
						t.Fatal(e)
					}
					content, readErr := os.ReadFile(dest)
					info, statErr := os.Stat(dest)
					if readErr != nil || statErr != nil || info.Mode().Perm() != 0600 || digest(string(content)) != receipt.SHA256 || receipt.RemoteWrites || receipt.Fingerprint != p.Fingerprint || receipt.Branch != p.Branch || receipt.Base != snap.Commit || !revisionID.MatchString(receipt.Head) || strings.Contains(b.String(), "package lib") {
						t.Fatal("invalid receipt or file")
					}
				} else if b.Len() != 0 {
					t.Fatal("unexpected output on failure")
				}
				return receipt
			}
			path := filepath.Join(root, "one.bundle")
			first := invoke(t.Context(), p, path, nil)
			second := invoke(t.Context(), p, filepath.Join(root, "two.bundle"), nil)
			if first.Head != second.Head || run("show-ref") != refs || run("status", "--porcelain") != status {
				t.Fatal("unstable commit or mutation of original work")
			}
			if _, e = os.Stat(marker); !os.IsNotExist(e) {
				t.Fatal("hook executed")
			}
			if e = os.Remove(hook); e != nil {
				t.Fatal(e)
			}
			invoke(t.Context(), p, path, bundleOutput)
			if original, e := os.ReadFile(path); e != nil || digest(string(original)) != first.SHA256 {
				t.Fatal("overwritten output")
			}
			run("bundle", "verify", path)
			ref := "refs/heads/" + p.Branch
			// Import the real bundle in another clone and discard the first push
			// result. A retry must leave exactly one task commit on the server.
			server := filepath.Join(root, "server.git")
			reviewer := filepath.Join(root, "reviewer")
			run("clone", "--bare", "--template=", "--no-local", repo, server)
			run("clone", "--template=", "--no-local", server, reviewer)
			run("-C", reviewer, "fetch", "--no-tags", path, ref+":"+ref)
			if p.Target != p.Final {
				run("-C", reviewer, "switch", "-c", p.Target, p.Base)
				run("-C", reviewer, "push", "origin", "HEAD:refs/heads/"+p.Target)
			}
			for range 2 {
				run("-C", reviewer, "push", "origin", ref+":"+ref)
				if run("-C", server, "rev-parse", ref) != first.Head || run("-C", server, "rev-list", "--count", p.Base+".."+ref) != "1" || run("-C", server, "rev-parse", p.Target) != p.Base {
					t.Fatal("push retry changed task or target")
				}
			}
			if p.Target != p.Final {
				if len(first.Requests) != 2 || first.Requests[0].RequiresHumanApproval || !first.Requests[1].RequiresHumanApproval {
					t.Fatal("unexpected feature review route")
				}
				run("-C", reviewer, "merge", "--no-ff", "--no-edit", first.Head)
				run("-C", reviewer, "push", "origin", "HEAD:refs/heads/"+p.Target)
				if run("-C", server, "rev-parse", p.Target+"^2") != first.Head {
					t.Fatal("feature branch missing task")
				}
			}
			if run("-C", server, "rev-parse", p.Final) != p.Base {
				t.Fatal("final branch changed")
			}
			run("-C", server, "fsck", "--strict")
			run("fetch", path, ref+":"+ref)
			if run("rev-parse", ref) != first.Head || run("rev-parse", ref+"^") != snap.Commit || run("rev-list", "--count", snap.Commit+".."+ref) != "1" || run("show", ref+":keep.md") != "original" || !strings.HasPrefix(run("ls-tree", ref, "cmd/main.go"), "100755 ") {
				t.Fatal("incorrect branch or tree")
			}
			for _, f := range changed {
				if run("show", ref+":"+f.Path)+"\n" != f.Content {
					t.Fatal("unexpected file", f.Path)
				}
			}
			if retry := invoke(t.Context(), p, filepath.Join(root, "retry.bundle"), nil); retry.Head != first.Head {
				t.Fatal("branch retry")
			}
			fail := filepath.Join(root, "reject.bundle")
			tampered := p
			tampered.Branch = "main"
			invoke(t.Context(), tampered, fail, bundleState)
			tampered = p
			tampered.Policy.WritesEnabled = true
			invoke(t.Context(), tampered, fail, bundleState)
			invoke(t.Context(), p, filepath.Join(repo, "bad.bundle"), bundleOutput)
			invoke(t.Context(), p, filepath.Join(data, "bad.bundle"), bundleOutput)
			run("update-ref", ref, snap.Commit)
			invoke(t.Context(), p, fail, errBotCollision)
			run("update-ref", "-d", ref)
			run("commit", "-m", "New base")
			invoke(t.Context(), p, fail, movedCheckout)
			r.state.Version++
			if e = r.save(); e != nil {
				t.Fatal(e)
			}
			invoke(t.Context(), p, fail, bundleState)
			if _, e = os.Stat(fail); !os.IsNotExist(e) {
				t.Fatal("partial output")
			}
		})
	}
}

func TestReviewRoutes(t *testing.T) {
	s, _ := gitFixture(t, "gitlab:2")
	s.Plan.MergeAuthority = "authorized-bot"
	plan := func() gitProposal {
		p, _, err := s.gitCandidate("first", "one", 1, s.Tasks[0].ApprovedRevision)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := plan()
	if len(p.Requests) != 1 || p.Requests[0] != (reviewRoute{"merge-request", p.Branch, "main", true}) {
		t.Fatal("direct target must require a human")
	}
	s.Plan.Branching = "feature"
	s.Plan.Features = []Feature{{ID: "search", Revision: 1, FeatureDraft: FeatureDraft{TaskIDs: []string{"one"}}}}
	p = plan()
	if len(p.Requests) != 2 || p.Requests[0] != (reviewRoute{"merge-request", p.Branch, p.Target, false}) || p.Requests[1] != (reviewRoute{"merge-request", p.Target, "main", true}) || p.Policy.WritesEnabled {
		t.Fatal("staged request policy")
	}
	s.Plan.MergeAuthority = "manual"
	if !plan().Requests[0].RequiresHumanApproval {
		t.Fatal("manual authority ignored")
	}
}
