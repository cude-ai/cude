package relay

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// These settings describe proposed changes only. They are never credentials,
// permission to write or a substitute for the feature's approval manifest.
type gitPolicy struct {
	Branching      string `json:"branching"`
	MergeAuthority string `json:"mergeAuthority"`
	WritesEnabled  bool   `json:"writesEnabled"`
}

func gitSetting(op string) bool { return op == "branching" || op == "mergeAuthority" }
func validGitSetting(op, v string) bool {
	switch op {
	case "branching":
		return v == "task" || v == "feature" || v == "hybrid"
	case "mergeAuthority":
		return v == "manual" || v == "authorized-bot"
	}
	return false
}
func (p Plan) validGitPolicy() bool {
	return (p.Branching == "" || validGitSetting("branching", p.Branching)) && (p.MergeAuthority == "" || validGitSetting("mergeAuthority", p.MergeAuthority))
}
func (p Plan) gitPolicy() gitPolicy {
	v := gitPolicy{Branching: p.Branching, MergeAuthority: p.MergeAuthority}
	if v.Branching == "" {
		v.Branching = "hybrid"
	}
	if v.MergeAuthority == "" {
		v.MergeAuthority = "manual"
	}
	return v
}

// The signed project permit pins the actor, operation and exact value.
// Other commands, including unrelated changes by administrators, must
// preserve both fields. A settings command may only change one field.
func (old board) permitsGitSettings(next board, change recordChange) bool {
	before, after := *old.Plan, *next.Plan
	if !gitSetting(change.Operation) {
		return before.Branching == after.Branching && before.MergeAuthority == after.MergeAuthority
	}
	if change.Actor.Role != adminRole || !validGitSetting(change.Operation, change.GitSetting) {
		return false
	}
	if change.Operation == "branching" {
		before.Branching = change.GitSetting
	} else {
		before.MergeAuthority = change.GitSetting
	}
	old.Plan = &before
	return encoded(old) == encoded(next)
}

// Routes are review suggestions only. Every final target needs a human
// decision, including a direct request under task or hybrid branching.
type reviewRoute struct {
	Kind                  string `json:"kind"`
	Source                string `json:"source"`
	Target                string `json:"target"`
	RequiresHumanApproval bool   `json:"requiresHumanApproval"`
}

type gitProposal struct {
	Requests        []reviewRoute `json:"reviewRequests"`
	generation      uint64
	Policy          gitPolicy `json:"policy"`
	Machine         string    `json:"machine"`
	Project         string    `json:"project"`
	Task            string    `json:"task"`
	Feature         string    `json:"feature,omitempty"`
	FeatureRevision uint64    `json:"featureRevision,omitempty"`
	Version         uint64    `json:"version"`
	Revision        string    `json:"approvedRevision"`
	Repository      string    `json:"repository"`
	Base            string    `json:"baseCommit"`
	Branch          string    `json:"sourceBranch"`
	Target          string    `json:"requestTarget"`
	Final           string    `json:"finalTarget"`
	Files           []string  `json:"changedFiles"`
	CommitMessage   string    `json:"commitMessage"`
	Fingerprint     string    `json:"fingerprint"`
}

var missingApproval = errors.New("Choose a current, approved repository patch with passing checks and approved prerequisites.")
var scopeConflict = errors.New("The feature scope is closed, ambiguous or missing. Check the task and Git strategy.")

func (s State) gitCandidate(project, id string, version uint64, revision string) (gitProposal, Task, error) {
	var p gitProposal
	var t Task
	if !s.SupportsGitPlan || !s.SupportsIntegrations || !s.SupportsWorkspaces || s.Phase != "active" || s.Plan == nil || s.Plan.ID != project || s.Current.ID != project || s.Version != version || s.Busy != "" || s.readOnlyProject() || s.registeredProject(project) == nil || !s.Plan.validGitPolicy() || !flowKey.MatchString(id) || !flowKey.MatchString(project) {
		return p, t, versionConflict
	}
	if validateGraph(s.Tasks) != nil {
		return p, t, missingApproval
	}
	for _, candidate := range s.Tasks {
		if candidate.ID == id {
			t = candidate
		}
	}
	w := t.Workspace
	if !s.gateAllows(t.ID, "") || w == nil || t.Output != "" || !dependencyReady(t) || t.ApprovedRevision != revision || w.Revision != revision || !revisionID.MatchString(w.Commit) || len(dependencyInputs(t, s.Tasks)) != len(t.DependsOn) ||
		!validRepositoryBranch(w.Repository, w.Branch) || !validPaths(w.Paths) || !validPaths(w.Changed) || len(w.Changed) != len(t.Check.Files) || len(t.Code) > 96<<10 || !sourceText(t.Code) {
		return p, t, missingApproval
	}
	_, refs := s.Plan.contextFor(id)
	if !sameInputs(refs, t.Inputs) || s.Plan.Kind == "connected" && !slices.Contains(s.Plan.ResourceKeys, w.Repository) {
		return p, t, missingApproval
	}
	for _, path := range w.Changed {
		if !slices.Contains(w.Paths, path) || !hashPattern.MatchString(t.Check.Files[path]) {
			return p, t, missingApproval
		}
	}
	p = gitProposal{Policy: s.Plan.gitPolicy(), Machine: s.ID, Project: project, Task: id, Version: version, Revision: revision, Repository: w.Repository, Base: w.Commit, Files: slices.Clone(w.Changed), Target: w.Branch, Final: w.Branch, CommitMessage: "Cude Bot: apply approved task " + id + " (" + revision[:12] + ")"}
	prefix := "cude/" + digest(encoded([]string{s.ID, project, w.Repository, w.Branch}))[:16]
	p.Branch = prefix + "/task/" + id + "-" + revision[:12]
	shared := false
	for _, f := range s.Plan.Features {
		if !slices.Contains(f.TaskIDs, id) {
			continue
		}
		if p.Feature != "" || f.Confirmed || f.Decision != nil || !flowKey.MatchString(f.ID) || f.Revision == 0 {
			return p, t, scopeConflict
		}
		p.Feature, p.FeatureRevision = f.ID, f.Revision
		for _, other := range s.Tasks {
			ow := other.Workspace
			if other.ID != id && slices.Contains(f.TaskIDs, other.ID) && ow != nil && ow.Repository == w.Repository && ow.Branch == w.Branch {
				shared = true
			}
		}
	}
	if p.Policy.Branching == "feature" || p.Policy.Branching == "hybrid" && shared {
		if p.Feature == "" {
			return p, t, scopeConflict
		}
		p.Target = fmt.Sprintf("%s/feature/%s-r%d", prefix, p.Feature, p.FeatureRevision)
	}
	if p.Branch == p.Final || p.Branch == p.Target || !validRepositoryBranch(w.Repository, p.Target) || !validRepositoryBranch(w.Repository, p.Branch) {
		return p, t, scopeConflict
	}
	kind := "pull-request"
	if strings.HasPrefix(p.Repository, "gitlab:") {
		kind = "merge-request"
	}
	p.Requests = []reviewRoute{{kind, p.Branch, p.Target, p.Target == p.Final || p.Policy.MergeAuthority == "manual"}}
	if p.Target != p.Final {
		p.Requests = append(p.Requests, reviewRoute{kind, p.Target, p.Final, true})
	}
	p.Fingerprint = digest(encoded([]any{p, t.Check.Files, t.DependsOn, t.Inputs}))
	return p, t, nil
}

func (h *hub) gitCandidate(machineID, project, task string, version uint64, revision string) (gitProposal, Task, *Plan, error) {
	m, err := h.mcpMachine(machineID)
	if err != nil || !m.Online || m.Pending || m.RecordProblem != "" {
		return gitProposal{}, Task{}, nil, versionConflict
	}
	p, t, err := m.State.gitCandidate(project, task, version, revision)
	if err != nil {
		return gitProposal{}, Task{}, nil, err
	}
	return p, t, m.State.Plan, nil
}

// Re-read the pinned branch using the current organization grant. No patch,
// provider credentials or file contents are returned to the calling client.
func (h *hub) planGit(parent context.Context, machineID, project, task string, version uint64, revision string) (gitProposal, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	p, t, plan, err := h.gitCandidate(machineID, project, task, version, revision)
	if err != nil {
		return gitProposal{}, err
	}
	b := h.integrations
	var a Action
	access, err := b.repositoryAccess(ctx, plan, []string{p.Repository}, &a)
	if err != nil || len(a.Sources) != 1 {
		return gitProposal{}, invalidConnection
	}
	src := a.Sources[0]
	snap, err := b.readSnapshot(ctx, src, access[src.Provider], t.Workspace.CheckoutRequest, a.grantGeneration)
	if err != nil {
		return gitProposal{}, unreadableSource
	}
	if snap.Commit != p.Base {
		return gitProposal{}, movedCheckout
	}
	if _, err = verifiedReplacements(t, snap); err != nil {
		return gitProposal{}, err
	}
	current, _, _, err := h.gitCandidate(machineID, project, task, version, revision)
	if err != nil || current.Fingerprint != p.Fingerprint || a.grantGeneration != b.generation.Load() || ctx.Err() != nil {
		return gitProposal{}, versionConflict
	}
	p.generation = a.grantGeneration
	return p, nil
}

func verifiedReplacements(t Task, snap *SourceSnapshot) ([]SourceFile, error) {
	if t.Workspace == nil || t.Check == nil || !dependencyReady(t) || t.Workspace.Revision != t.ApprovedRevision {
		return nil, missingApproval
	}
	return replayReplacements(t, snap)
}

// Rebuild selected files from the bounded, single-hunk patch format. This
// also supports an unapproved quota checkpoint and never grants Git authority.
func replayReplacements(t Task, snap *SourceSnapshot) ([]SourceFile, error) {
	w := t.Workspace
	if w == nil || t.Check == nil || snap == nil || w.Commit != snap.Commit || len(w.Paths) != len(snap.Files) || !validPaths(w.Changed) || len(w.Changed) != len(t.Check.Files) {
		return nil, missingApproval
	}
	var out []SourceFile
	var canonical strings.Builder
	rest := t.Code
	size := 0
	for i, file := range snap.Files {
		if file.Path != w.Paths[i] {
			return nil, invalidDraft
		}
		if !slices.Contains(w.Changed, file.Path) {
			continue
		}
		if len(out) >= len(w.Changed) || w.Changed[len(out)] != file.Path {
			return nil, invalidDraft
		}
		header := fmt.Sprintf("diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", file.Path, file.Path, file.Path, file.Path)
		hunk, ok := strings.CutPrefix(rest, header)
		if !ok {
			return nil, invalidDraft
		}
		line, body, ok := strings.Cut(hunk, "\n")
		var start, removed, offset, added int
		if !ok {
			return nil, invalidDraft
		}
		if n, err := fmt.Sscanf(line, "@@ -%d,%d +%d,%d @@", &start, &removed, &offset, &added); n != 4 || err != nil || start < 0 || removed < 0 {
			return nil, invalidDraft
		}
		before := slices.Collect(strings.Lines(file.Content))
		first := max(0, start-1)
		if first > len(before) || removed > len(before)-first {
			return nil, invalidDraft
		}
		var candidate strings.Builder
		candidate.WriteString(strings.Join(before[:first], ""))
		for body != "" && !strings.HasPrefix(body, "diff --git ") {
			part, more, ok := strings.Cut(body, "\n")
			if !ok || len(part) == 0 || !strings.ContainsAny(part[:1], " +-") {
				return nil, invalidDraft
			}
			tail := "\n"
			body = more
			if more, found := strings.CutPrefix(body, "\\ No newline at end of file\n"); found {
				body = more
				tail = ""
			}
			if part[0] != '-' {
				candidate.WriteString(part[1:])
				candidate.WriteString(tail)
			}
		}
		rest = body
		candidate.WriteString(strings.Join(before[first+removed:], ""))
		value := candidate.String()
		size += len(value)
		if size > maxSourceBytes || strings.TrimSpace(value) == "" || value == file.Content || !sourceText(value) || digest(value) != t.Check.Files[file.Path] {
			return nil, invalidDraft
		}
		appendDiff(&canonical, file.Path, file.Content, value)
		out = append(out, SourceFile{Path: file.Path, Content: value})
	}
	if rest != "" || len(out) != len(w.Changed) || canonical.String() != t.Code {
		return nil, invalidDraft
	}
	return out, nil
}
