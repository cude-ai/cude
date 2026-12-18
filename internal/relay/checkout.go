package relay

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Only the request comes from the browser. Snapshot contents travel from the
// Hub to one runner, never as part of the task or a board heartbeat.
type CheckoutRequest struct {
	Repository, Branch string
	Paths              []string
}
type SourceFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}
type SourceSnapshot struct {
	Commit string
	Files  []SourceFile
}
type Workspace struct {
	CheckoutRequest
	Label, Commit, Revision string
	Changed                 []string
}

var invalidCheckout = errors.New("Choose a shared GitHub or GitLab repository, a branch and 1–8 distinct source paths.")
var unreadableSource = errors.New("Cannot read the selected files. Check paths, branch, read permissions and the 24 KiB text limit.")
var movedCheckout = errors.New("The branch or file selection changed. Edit this task to restart from a new snapshot.")

func (s State) checkoutBinding(a Action) (string, error) {
	c := a.Checkout
	if a.Op != "task" || !s.SupportsWorkspaces || !s.SupportsIntegrations || !s.SupportsWorkflows ||
		s.Phase != "active" || s.Plan == nil || s.Plan.ID != a.PlanID || s.Current.ID != a.PlanID || s.readOnlyProject() {
		return "", invalidCheckout
	}
	if c == nil || !validRepositoryBranch(c.Repository, c.Branch) || !validPaths(c.Paths) ||
		(s.Plan.Kind == "connected" && !slices.Contains(s.Plan.ResourceKeys, c.Repository)) {
		return "", invalidCheckout
	}
	var binding string
	for _, t := range s.Tasks {
		if (t.ID == a.TaskID || s.Slots == 0) && (t.Status == "review" || t.Status == "running" || (t.ID != a.TaskID && t.Status == "waiting")) {
			return "", versionConflict
		}
		if t.ID != a.TaskID {
			continue
		}
		if t.ID == "" || t.Output != "" || t.Status == "accepted" {
			return "", versionConflict
		}
		if t.Status == "waiting" {
			w := t.Workspace
			if w == nil || w.Repository != c.Repository || w.Branch != c.Branch || !slices.Equal(w.Paths, c.Paths) || (a.Snapshot != nil && w.Commit != a.Snapshot.Commit) {
				return "", movedCheckout
			}
		}
		binding = digest(encoded([]any{s.Current, s.Plan, t, c}))
	}
	if binding == "" {
		return "", versionConflict
	}
	return binding, nil
}

func (h *hub) prepareCheckout(ctx context.Context, a *Action) error {
	h.mu.Lock()
	m := h.machines[a.Machine]
	if m == nil || m.State.Version != a.Version || m.next != nil || m.State.Busy != "" || time.Since(m.seen) >= 12*time.Second {
		h.mu.Unlock()
		return versionConflict
	}
	s := m.State
	binding, err := s.checkoutBinding(*a)
	if err == nil && (h.schedule == nil || s.Slots == 0) {
		probe := *a
		err = h.catalog.prepare(s, &probe)
	}
	h.mu.Unlock()
	if err != nil {
		return err
	}
	a.checkoutFingerprint = binding
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	b := h.integrations
	access, err := b.repositoryAccess(ctx, s.Plan, []string{a.Checkout.Repository}, a)
	if err != nil {
		return err
	}
	src := a.Sources[0]
	a.Snapshot, err = b.readSnapshot(ctx, src, access[src.Provider], *a.Checkout, a.grantGeneration)
	if err != nil {
		return err
	}
	_, err = s.checkoutBinding(*a)
	return err
}

type blobResponse struct {
	Content, Encoding, SHA string
	Size                   *int
	Path                   string `json:"file_path"`
	Commit                 string `json:"commit_id"`
	Blob                   string `json:"blob_id"`
}

// Verify Git object identity, including the length header. SHA-1 is used only
// to match an existing provider object in repositories with that object format.
func (f blobResponse) decode(id string, remaining int) (string, error) {
	if f.Encoding != "base64" || f.Size == nil || *f.Size < 0 || *f.Size > remaining || !revisionID.MatchString(id) || len(f.Content) > 2*maxSourceBytes {
		return "", unreadableSource
	}
	raw, err := base64.StdEncoding.DecodeString(f.Content)
	if err != nil || len(raw) != *f.Size || !sourceText(string(raw)) {
		return "", unreadableSource
	}
	object := append([]byte(fmt.Sprintf("blob %d\x00", len(raw))), raw...)
	if (len(id) == 40 && fmt.Sprintf("%x", sha1.Sum(object)) != id) || (len(id) == 64 && fmt.Sprintf("%x", sha256.Sum256(object)) != id) {
		return "", unreadableSource
	}
	return string(raw), nil
}

func (b *integrationStore) readSnapshot(ctx context.Context, src Source, access string, c CheckoutRequest, generation uint64) (*SourceSnapshot, error) {
	return b.readFiles(ctx, src, access, c, generation, "")
}

// When checking a merge, address the immutable integration commit directly.
// The branch may have advanced since the request was merged.
func (b *integrationStore) readFiles(ctx context.Context, src Source, access string, c CheckoutRequest, generation uint64, commit string) (*SourceSnapshot, error) {
	provider, id, _ := strings.Cut(src.Key, ":")
	if src.Key != c.Repository || provider != src.Provider || access == "" || !validRepositoryBranch(src.Key, c.Branch) || !validPaths(c.Paths) {
		return nil, invalidCheckout
	}
	get := func(path string, data any) bool {
		if ctx.Err() != nil || generation != b.generation.Load() {
			return false
		}
		_, err := b.call(ctx, b.settings[provider].api+path, access, "", "", data)
		return err == nil
	}
	// Numeric IDs bind reads to the shared repository even after a rename.
	prefix := "/projects/" + id + "/repository"
	if provider == "github" {
		prefix = "/repositories/" + id
	}
	var branch struct {
		Name   string
		Commit struct {
			SHA, ID string
			Commit  struct{ Tree struct{ SHA string } }
		}
	}
	if commit == "" {
		if !get(prefix+"/branches/"+url.PathEscape(c.Branch), &branch) || branch.Name != c.Branch {
			return nil, unreadableSource
		}
	} else if !revisionID.MatchString(commit) {
		return nil, unreadableSource
	} else if provider == "github" {
		var gitCommit struct {
			SHA  string
			Tree struct{ SHA string }
		}
		if !get(prefix+"/git/commits/"+commit, &gitCommit) || gitCommit.SHA != commit {
			return nil, unreadableSource
		}
		branch.Commit.SHA = commit
		branch.Commit.Commit.Tree.SHA = gitCommit.Tree.SHA
	} else {
		branch.Commit.ID = commit
	}
	snapshot := &SourceSnapshot{Commit: branch.Commit.ID}
	ids := map[string]string{}
	if provider == "github" {
		snapshot.Commit = branch.Commit.SHA
		tree := branch.Commit.Commit.Tree.SHA
		var index struct {
			SHA       string
			Truncated bool
			Tree      []struct{ Path, Mode, Type, SHA string }
		}
		if !revisionID.MatchString(tree) || !get(prefix+"/git/trees/"+tree+"?recursive=1", &index) || index.Truncated || index.SHA != tree {
			return nil, unreadableSource
		}
		for _, item := range index.Tree {
			if item.Type == "blob" && (item.Mode == "100644" || item.Mode == "100755") && slices.Contains(c.Paths, item.Path) {
				ids[item.Path] = item.SHA
			}
		}
	}
	if !revisionID.MatchString(snapshot.Commit) {
		return nil, unreadableSource
	}
	remaining := maxSourceBytes
	for _, path := range c.Paths {
		var file blobResponse
		if provider == "github" {
			if !revisionID.MatchString(ids[path]) || !get(prefix+"/git/blobs/"+ids[path], &file) || file.SHA != ids[path] {
				return nil, unreadableSource
			}
		} else {
			if !get(prefix+"/files/"+url.PathEscape(path)+"?ref="+snapshot.Commit, &file) || file.Path != path || file.Commit != snapshot.Commit {
				return nil, unreadableSource
			}
			ids[path] = file.Blob
		}
		content, err := file.decode(ids[path], remaining)
		if err != nil {
			return nil, err
		}
		snapshot.Files = append(snapshot.Files, SourceFile{path, content})
		remaining -= len(content)
	}
	return snapshot, nil
}
