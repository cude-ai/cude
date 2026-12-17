package relay

import (
	"context"
	"net/url"
	"strings"
)

// The expected object ID comes from the caller. Check the observed changes
// separately against the approved task, using only the dedicated bot for reads.
func (b *botProbe) verifyTaskCommit(ctx context.Context, auth, repo string) error {
	sha := b.report.Review.ExpectedHead
	var paths map[string]string
	var err error
	if b.provider == "github" {
		paths, err = b.githubChanges(ctx, auth, repo, sha)
	} else {
		paths, err = b.gitlabChanges(ctx, auth, repo, sha)
	}
	if err != nil {
		return err
	}
	if len(paths) != len(b.hashes) {
		return errBotCommit
	}
	remaining := maxSourceBytes
	for _, path := range b.plan.Files {
		id, ok := paths[path]
		if !ok {
			return errBotCommit
		}
		var file blobResponse
		if b.provider == "github" {
			if !revisionID.MatchString(id) || len(id) != len(sha) {
				return errBotCommit
			}
			if err = b.read(ctx, auth, repo+"/git/blobs/"+id, &file); err != nil {
				return err
			}
			if file.SHA != id {
				return errBotCommit
			}
		} else {
			if err = b.read(ctx, auth, repo+"/repository/files/"+url.PathEscape(path)+"?ref="+sha, &file); err != nil {
				return err
			}
			if file.Path != path || file.Commit != sha || len(file.Blob) != len(sha) {
				return errBotCommit
			}
			id = file.Blob
		}
		content, err := file.decode(id, remaining)
		if err != nil || digest(content) != b.hashes[path] {
			return errBotCommit
		}
		remaining -= len(content)
	}
	return nil
}

func (b *botProbe) githubChanges(ctx context.Context, auth, repo, sha string) (map[string]string, error) {
	var v struct {
		SHA     string
		Commit  struct{ Message string }
		Parents []struct{ SHA string }
		Files   []struct{ Filename, Status, SHA string }
	}
	if err := b.read(ctx, auth, repo+"/commits/"+sha+"?per_page=100", &v); err != nil {
		return nil, err
	}
	if v.SHA != sha || len(v.Parents) != 1 || v.Parents[0].SHA != b.plan.Base || strings.TrimSuffix(v.Commit.Message, "\n") != b.plan.CommitMessage || len(v.Files) != len(b.plan.Files) {
		return nil, errBotCommit
	}
	paths := map[string]string{}
	for _, f := range v.Files {
		if f.Status != "modified" {
			return nil, errBotCommit
		}
		paths[f.Filename] = f.SHA
	}
	return paths, nil
}

func (b *botProbe) gitlabChanges(ctx context.Context, auth, repo, sha string) (map[string]string, error) {
	path := repo + "/repository/commits/" + sha
	var v struct {
		ID, Message string
		Parents     []string `json:"parent_ids"`
	}
	if err := b.read(ctx, auth, path, &v); err != nil {
		return nil, err
	}
	if v.ID != sha || len(v.Parents) != 1 || v.Parents[0] != b.plan.Base || strings.TrimSuffix(v.Message, "\n") != b.plan.CommitMessage {
		return nil, errBotCommit
	}
	var files []struct {
		Before    string `json:"old_path"`
		After     string `json:"new_path"`
		Mode      string `json:"a_mode"`
		NewMode   string `json:"b_mode"`
		Added     *bool  `json:"new_file"`
		Removed   *bool  `json:"deleted_file"`
		Renamed   *bool  `json:"renamed_file"`
		TooLarge  bool   `json:"too_large"`
		Collapsed bool
	}
	if err := b.read(ctx, auth, path+"/diff?per_page=100", &files); err != nil {
		return nil, err
	}
	if len(files) != len(b.plan.Files) {
		return nil, errBotCommit
	}
	paths := map[string]string{}
	for _, f := range files {
		if f.Before != f.After || (f.Mode != "100644" && f.Mode != "100755") || f.Mode != f.NewMode ||
			f.Added == nil || *f.Added || f.Removed == nil || *f.Removed || f.Renamed == nil || *f.Renamed || f.TooLarge || f.Collapsed {
			return nil, errBotCommit
		}
		paths[f.After] = ""
	}
	return paths, nil
}
