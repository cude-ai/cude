package relay

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// A point-in-time comparison with an operator's receipt. Nothing in this
// response is a capability, a provider approval or feature completion evidence.
type botReview struct {
	ExpectedHead string      `json:"expectedHead"`
	Route        reviewRoute `json:"route"`
	State        string      `json:"state"`
	Number       int64       `json:"number,omitempty"`
	Draft        bool        `json:"draft"`
	Conflict     string      `json:"conflict"`
	FilesChecked bool        `json:"filesChecked"`
}

var errBotReview = errors.New("Ambiguous, inconsistent or unexpected review request. Inspect the repository before taking action.")
var errBotCommit = errors.New("The observed commit does not match the approved parent, message, changed paths or file contents.")

// Do not filter by target or by open state. A retargeted, closed or merged
// request must never look like a missing request after an interrupted response.
func (b *botProbe) inspectReview(ctx context.Context, auth, repo string) error {
	r := b.report.Review
	r.Conflict = "unknown"
	q := url.Values{"state": {"all"}, "per_page": {"2"}}
	path := repo + "/merge_requests"
	if b.provider == "github" {
		owner, _, _ := strings.Cut(strings.TrimPrefix(repo, "/repos/"), "/")
		q.Set("head", owner+":"+b.plan.Branch)
		path = repo + "/pulls"
	} else {
		q.Set("source_branch", b.plan.Branch)
		q.Set("scope", "all")
	}
	list := path + "?" + q.Encode()
	first, err := b.findReview(ctx, auth, list)
	if err != nil {
		return err
	}
	if first.Number != 0 {
		var detail reviewResponse
		if err = b.read(ctx, auth, path+"/"+strconv.FormatInt(first.Number, 10), &detail); err != nil {
			return err
		}
		got, e := b.identifyReview(detail)
		if e != nil || got != first || (first.State == "open" && (b.report.Source == "not-found" || b.report.Intermediate == "not-found")) {
			return errBotReview
		}
		r.Number, r.Draft, r.State = first.Number, first.Draft, first.State
		if b.provider == "github" {
			if detail.Merged == nil || *detail.Merged != (r.State == "merged") {
				return errBotReview
			}
			if r.State == "open" && detail.Mergeable != nil {
				if *detail.Mergeable {
					r.Conflict = "none-reported"
				} else {
					r.Conflict = "conflicting"
				}
			}
		} else if r.State == "open" {
			// A false has_conflicts while GitLab is calculating the diff
			// cannot be treated as evidence that conflicts were ruled out.
			if detail.MergeStatus == "conflict" || detail.Conflicts != nil && *detail.Conflicts {
				r.Conflict = "conflicting"
			} else if detail.MergeStatus == "mergeable" && detail.Conflicts != nil {
				r.Conflict = "none-reported"
			}
		}
	}
	if first.Number != 0 || b.report.Source != "not-found" {
		if err = b.verifyTaskCommit(ctx, auth, repo); err != nil {
			return err
		}
		r.FilesChecked = true
	}
	last, err := b.findReview(ctx, auth, list)
	if err != nil {
		return err
	}
	if first != last {
		return errBotChanged
	}
	return nil
}

type reviewRef struct {
	Ref, SHA string
	Repo     struct{ ID int64 }
}
type reviewResponse struct {
	State string
	Draft *bool
	// GitHub
	Number            int64
	Head, Base        reviewRef
	MergedAt          json.RawMessage `json:"merged_at"`
	Merged, Mergeable *bool
	// GitLab
	IID           int64
	Project       int64  `json:"project_id"`
	SourceProject int64  `json:"source_project_id"`
	TargetProject int64  `json:"target_project_id"`
	Source        string `json:"source_branch"`
	Target        string `json:"target_branch"`
	SHA           string
	MergeStatus   string `json:"detailed_merge_status"`
	Conflicts     *bool  `json:"has_conflicts"`
}
type reviewIdentity struct {
	Number int64
	State  string
	Draft  bool
}

func (b *botProbe) findReview(ctx context.Context, auth, path string) (reviewIdentity, error) {
	var rows []reviewResponse
	if err := b.read(ctx, auth, path, &rows); err != nil {
		return reviewIdentity{}, err
	}
	if rows == nil || len(rows) > 1 {
		return reviewIdentity{}, errBotReview
	}
	if len(rows) == 0 {
		return reviewIdentity{}, nil
	}
	return b.identifyReview(rows[0])
}

func (b *botProbe) identifyReview(v reviewResponse) (reviewIdentity, error) {
	var id reviewIdentity
	if v.Draft == nil {
		return id, errBotReview
	}
	expected := b.report.Review.ExpectedHead
	if b.provider == "github" {
		if v.Number < 1 || v.Head.Repo.ID != b.id || v.Base.Repo.ID != b.id || v.Head.Ref != b.plan.Branch || v.Base.Ref != b.plan.Target ||
			v.Head.SHA != expected || v.Base.SHA != b.plan.Base || (v.State != "open" && v.State != "closed") {
			return id, errBotReview
		}
		if string(v.MergedAt) != "null" {
			var at time.Time
			if v.State != "closed" || json.Unmarshal(v.MergedAt, &at) != nil || at.IsZero() {
				return id, errBotReview
			}
			v.State = "merged"
		}
		return reviewIdentity{v.Number, v.State, *v.Draft}, nil
	}
	if v.IID < 1 || v.Project != b.id || v.SourceProject != b.id || v.TargetProject != b.id || v.Source != b.plan.Branch || v.Target != b.plan.Target ||
		v.SHA != expected || (v.State != "opened" && v.State != "closed" && v.State != "merged") {
		return id, errBotReview
	}
	if v.State == "opened" {
		v.State = "open"
	}
	return reviewIdentity{v.IID, v.State, *v.Draft}, nil
}
