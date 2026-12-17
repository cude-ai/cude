package relay

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var unmerged = errors.New("No verified merge into the requested branch. Check the request number, repository, branch and merge status.")

func (p *Plan) featureFingerprint(id string) string {
	return digest(encoded(struct {
		Kind      string
		Resources []string
		Feature   *Feature
	}{p.Kind, p.ResourceKeys, p.feature(id)}))
}

// Recheck both the organization grant and the feature seen during the provider
// reads. A runner can poll again before dispatch, even with the same version.
func (h *hub) grantCurrent(s State, a *Action) bool {
	if (len(a.Sources) > 0 || a.verifiedFeature != "") && a.grantGeneration != h.integrations.generation.Load() {
		return false
	}
	if a.Op == "runChecks" {
		q, e := s.checkScope(a.TaskID, a.FeatureID)
		return e == nil && q.key == a.checkoutFingerprint && q.granted(a.Sources) && (len(q.roles()) == 0 || a.CatalogVersion == h.catalog.Version)
	}
	if profileAction(a.Op) {
		return s.validateProfile(*a) == nil && digest(encoded(s.Plan)) == a.checkoutFingerprint && len(a.Sources) == 1 && a.Sources[0].Key == a.Profile.Repository &&
			(!a.Profile.WithQA || a.CatalogVersion == h.catalog.Version) && (a.Op == "saveProfile" || a.Snapshot != nil && revisionID.MatchString(a.Snapshot.Commit))
	}
	if a.Checkout != nil {
		binding, err := s.checkoutBinding(*a)
		return err == nil && a.Snapshot != nil && a.checkoutFingerprint == binding &&
			a.CatalogVersion == h.catalog.Version && len(a.Sources) == 1 && a.Sources[0].Key == a.Checkout.Repository
	}
	if a.verifiedFeature == "" {
		return true
	}
	return s.SupportsIntegrations && s.Plan != nil && s.Plan.ID == a.PlanID &&
		s.validateFeature(*a) == nil && a.verifiedFeature == s.Plan.featureFingerprint(a.FeatureID)
}

type mergeRead struct {
	source   Source
	change   ChangeRef
	observed *MergeEvidence
}

// Take one snapshot of the active grants. Access tokens stay in this request.
// The mutex protects credential renewal, never the subsequent repository reads.
func (b *integrationStore) prepareMergeReads(ctx context.Context, plan *Plan, changes []ChangeRef, a *Action) ([]mergeRead, map[string]string, error) {
	keys := make([]string, len(changes))
	for i, ch := range changes {
		if !validChangeRef(ch) {
			return nil, nil, invalidChange
		}
		keys[i] = ch.Repository
	}
	access, err := b.repositoryAccess(ctx, plan, keys, a)
	if err != nil {
		return nil, nil, err
	}
	reads := make([]mergeRead, len(changes))
	for i, ch := range changes {
		reads[i] = mergeRead{source: forProject(a.Sources, []string{ch.Repository})[0], change: ch}
	}
	return reads, access, nil
}

func (b *integrationStore) repositoryAccess(ctx context.Context, plan *Plan, keys []string, a *Action) (map[string]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	available := b.sources()
	if plan.Kind == "connected" {
		available = forProject(available, plan.ResourceKeys)
	}
	for _, key := range keys {
		if len(forProject(available, []string{key})) != 1 {
			return nil, errors.New("Refresh the shared repository in Development integrations and try again.")
		}
	}
	a.Sources = forProject(available, keys)
	access := map[string]string{}
	for _, src := range a.Sources {
		if _, ok := access[src.Provider]; ok {
			continue
		}
		x, err := b.renew(ctx, src.Provider, b.data.Connections[src.Provider])
		if err != nil {
			return nil, invalidConnection
		}
		access[src.Provider] = x.Auth.Access
	}
	a.grantGeneration = b.generation.Load()
	return access, nil
}

func (h *hub) checkMerge(ctx context.Context, a *Action) error {
	h.mu.Lock()
	m := h.machines[a.Machine]
	if m == nil || !m.State.SupportsIntegrations || m.State.Version != a.Version || m.next != nil || m.State.Busy != "" || time.Since(m.seen) >= 12*time.Second || m.State.validateFeature(*a) != nil {
		h.mu.Unlock()
		return versionConflict
	}
	tasks := m.State.Tasks
	plan := m.State.Plan
	feature := plan.feature(a.FeatureID)
	a.verifiedFeature = plan.featureFingerprint(a.FeatureID)
	changes := feature.Changes
	if a.Op == "checkMerge" {
		changes = changes[a.ChangeIndex : a.ChangeIndex+1]
	}
	h.mu.Unlock()
	if len(changes) == 0 || len(changes) > maxChanges {
		return invalidChange
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	b := h.integrations
	reads, access, err := b.prepareMergeReads(ctx, plan, changes, a)
	if err != nil {
		return err
	}
	// Bound simultaneous reads within this synchronous request. Never send
	// partial evidence or silently replace a revision after human review.
	review := a.Op == "reviewHeads" || a.Op == "authorizeMerge"
	var wg sync.WaitGroup
	errs := make([]error, len(reads))
	for start := range min(4, len(reads)) {
		wg.Go(func() {
			for i := start; i < len(reads); i += 4 {
				row := &reads[i]
				if b.generation.Load() != a.grantGeneration {
					errs[i] = versionConflict
					return
				}
				row.observed, errs[i] = b.readRevision(ctx, row.source, access[row.source.Provider], row.change, review)
				if errs[i] != nil {
					return
				}
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return errors.New("Merge verification timed out. No changes were accepted. Try again.")
	}
	for i, read := range reads {
		if errs[i] != nil {
			return errs[i]
		}
		if review {
			if read.observed == nil || !revisionID.MatchString(read.observed.Head) {
				return unmerged
			}
			if previous := feature.Evidence[i]; previous != nil && *previous != *read.observed {
				return errors.New("A verified merge changed. Renew the feature scope before approval.")
			}
			a.Heads = append(a.Heads, read.observed.Head)
			continue
		}
		if !read.observed.valid() {
			return unmerged
		}
		if a.Op == "confirmFeature" && *read.observed != *feature.Evidence[i] {
			return errors.New("A merge record changed. Save the scope again, verify all merges and review the new revisions.")
		}
	}
	if a.Op == "authorizeMerge" && !slices.Equal(feature.Review.Heads, a.Heads) {
		return errors.New("A request changed. Refresh the revisions before approving.")
	}
	if a.Op == "checkMerge" {
		a.Merge = reads[0].observed
		read := reads[0]
		a.Comparison = b.compareFiles(ctx, read.source, access[read.source.Provider], a.grantGeneration, read.change, *a.Merge, feature.Links[read.change.key()], tasks)
	}
	return nil
}

// Only the configured provider and previously selected numeric repository ID can address a request.
func (b *integrationStore) mergeRecord(ctx context.Context, src Source, access string, ch ChangeRef) (*MergeEvidence, error) {
	return b.readRevision(ctx, src, access, ch, false)
}

func (b *integrationStore) readRevision(ctx context.Context, src Source, access string, ch ChangeRef, allowOpen bool) (*MergeEvidence, error) {
	if !validChangeRef(ch) || ch.Repository != src.Key || access == "" {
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
			State    string
			Draft    bool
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
		if pr.Number != ch.Number || pr.Base.Repo.ID != repository || pr.Base.Ref != ch.Branch {
			return nil, unmerged
		}
		if !pr.Merged {
			if allowOpen && pr.State == "open" && !pr.Draft && revisionID.MatchString(pr.Head.SHA) {
				return &MergeEvidence{Head: pr.Head.SHA}, nil
			}
			return nil, unmerged
		}
		e = MergeEvidence{pr.Head.SHA, pr.Commit, pr.MergedAt}
	case "gitlab":
		var mr struct {
			IID        int
			Target     int64  `json:"target_project_id"`
			Branch     string `json:"target_branch"`
			State, SHA string
			Draft      bool
			MergedAt   string `json:"merged_at"`
			Commit     string `json:"merge_commit_sha"`
			Squash     string `json:"squash_commit_sha"`
		}
		if err := get(fmt.Sprintf("/projects/%s/merge_requests/%d", id, ch.Number), &mr); err != nil {
			return nil, err
		}
		if mr.IID != ch.Number || mr.Target != repository || mr.Branch != ch.Branch {
			return nil, unmerged
		}
		if mr.State != "merged" {
			if allowOpen && mr.State == "opened" && !mr.Draft && revisionID.MatchString(mr.SHA) {
				return &MergeEvidence{Head: mr.SHA}, nil
			}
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

// A comparison is advisory. Missing files, permissions and unsupported file
// sets never turn into positive evidence or invalidate a real provider record.
func (b *integrationStore) compareFiles(ctx context.Context, src Source, access string, generation uint64, ch ChangeRef, merge MergeEvidence, linked []string, tasks []Task) map[string]Comparison {
	var result map[string]Comparison
	for _, t := range tasks {
		if !slices.Contains(linked, t.ID) || t.Status != "accepted" || t.Workspace == nil ||
			t.Workspace.Repository != ch.Repository || t.Check == nil || t.ApprovedRevision != t.revision() || t.Check.Revision != t.ApprovedRevision || !validPaths(t.Workspace.Changed) {
			continue
		}
		if result == nil {
			result = map[string]Comparison{}
		}
		c := Comparison{Revision: t.ApprovedRevision, Head: merge.Head, Commit: merge.Commit, Result: "unavailable"}
		files, err := b.readFiles(ctx, src, access, CheckoutRequest{ch.Repository, ch.Branch, t.Workspace.Changed}, generation, merge.Commit)
		if err == nil && files.Commit == merge.Commit && len(files.Files) == len(t.Check.Files) {
			c.Result = "match"
			for _, file := range files.Files {
				if t.Check.Files[file.Path] != digest(file.Content) {
					c.Result = "different"
					break
				}
			}
		}
		result[t.ID] = c
	}
	return result
}
