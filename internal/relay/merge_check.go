package relay

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

var unmerged = errors.New("No verified merge into the requested branch. Check the request number, repository, branch and merge status.")

// Resolve one immutable change reference before the normal version-checked dispatch.
// Hold no machine lock during provider I/O. The caller holds the integration lock.
func (h *hub) checkMerge(ctx context.Context, a *Action) error {
	h.mu.Lock()
	m := h.machines[a.Machine]
	if m == nil || m.State.Version != a.Version || m.next != nil || m.State.Busy != "" || time.Since(m.seen) >= 12*time.Second || m.State.validateFeature(*a) != nil {
		h.mu.Unlock()
		return versionConflict
	}
	plan := m.State.Plan
	change := plan.feature(a.FeatureID).Changes[a.ChangeIndex]
	h.mu.Unlock()
	if change.Number < 1 || !repositoryID.MatchString(change.Repository) || (plan.Kind == "connected" && !slices.Contains(plan.ResourceKeys, change.Repository)) {
		return invalidChange
	}
	b := h.integrations
	sources := forProject(b.sources(), []string{change.Repository})
	if len(sources) != 1 {
		return errors.New("Refresh the shared repository in Development integrations and try again.")
	}
	src := sources[0]
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	x, err := b.renew(ctx, src.Provider, b.data.Connections[src.Provider])
	if err != nil {
		return invalidConnection
	}
	evidence, err := b.mergeRecord(ctx, src, x.Auth.Access, change)
	if err != nil {
		return err
	}
	a.Sources = sources
	a.Merge = evidence
	a.grantGeneration = b.generation.Load()
	return nil
}

// Only the configured provider and previously selected numeric repository ID can address a request.
func (b *integrationStore) mergeRecord(ctx context.Context, src Source, access string, ch ChangeRef) (*MergeEvidence, error) {
	if !repositoryID.MatchString(src.Key) || ch.Repository != src.Key || ch.Number <= 0 || access == "" {
		return nil, invalidChange
	}
	provider, id, _ := strings.Cut(src.Key, ":")
	if provider != src.Provider {
		return nil, invalidChange
	}
	repository, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return nil, invalidChange
	}
	get := func(path string, data any) error {
		_, err := b.call(ctx, b.settings[provider].api+path, access, "", "", data)
		if err != nil {
			return errors.New("Could not read the change. Check the request number and the provider’s read permissions.")
		}
		return nil
	}
	var e MergeEvidence
	switch provider {
	case "github":
		var pr struct {
			Number   int
			Merged   bool
			MergedAt string `json:"merged_at"`
			Commit   string `json:"merge_commit_sha"`
			Head     struct{ SHA string }
			Base     struct {
				Ref  string
				Repo struct{ ID int64 }
			}
		}
		slug := src.Group + "/" + src.Name
		if !validRepo(slug, true) {
			return nil, invalidChange
		}
		if err := get(fmt.Sprintf("/repos/%s/pulls/%d", slug, ch.Number), &pr); err != nil {
			return nil, err
		}
		if !pr.Merged || pr.Number != ch.Number || pr.Base.Repo.ID != repository || pr.Base.Ref != ch.Branch {
			return nil, unmerged
		}
		e = MergeEvidence{pr.Head.SHA, pr.Commit, pr.MergedAt}
	case "gitlab":
		var mr struct {
			IID        int
			Target     int64  `json:"target_project_id"`
			Branch     string `json:"target_branch"`
			State, SHA string
			MergedAt   string `json:"merged_at"`
			Commit     string `json:"merge_commit_sha"`
			Squash     string `json:"squash_commit_sha"`
		}
		if err := get(fmt.Sprintf("/projects/%s/merge_requests/%d", id, ch.Number), &mr); err != nil {
			return nil, err
		}
		if mr.IID != ch.Number || mr.Target != repository || mr.Branch != ch.Branch || mr.State != "merged" {
			return nil, unmerged
		}
		if mr.Commit == "" {
			mr.Commit = mr.Squash
		}
		e = MergeEvidence{mr.SHA, mr.Commit, mr.MergedAt}
	default:
		return nil, invalidChange
	}
	if !e.valid() {
		return nil, unmerged
	}
	return &e, nil
}
