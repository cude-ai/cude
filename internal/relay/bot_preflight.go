package relay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type gitPreflightInput struct {
	taskInput
	Version     uint64 `json:"version"`
	Revision    string `json:"approvedRevision"`
	Fingerprint string `json:"fingerprint"`
}
type gitStatusInput struct {
	gitPreflightInput
	ExpectedHead string `json:"expectedHead"`
}

type botReport struct {
	Review        *botReview `json:"review,omitempty"`
	Repository    string     `json:"repository"`
	Fingerprint   string     `json:"fingerprint"`
	Destination   string     `json:"destination"`
	Base          string     `json:"baseCommit"`
	Identity      string     `json:"identity"`
	ReviewCount   int        `json:"requiredReviews"`
	Source        string     `json:"sourceState"`
	Intermediate  string     `json:"featureBranchState,omitempty"`
	Checked       time.Time  `json:"checkedAt"`
	WritesEnabled bool       `json:"writesEnabled"`
}

var (
	errBotIdentity  = errors.New("Could not verify the dedicated read-only bot, repository or credential expiry.")
	errBotRules     = errors.New("Cannot verify protection and independent review requirements on this destination.")
	errBotChanged   = errors.New("The plan, grant, bot binding or branch changed. Read the current plan again.")
	errBotRemote    = errors.New("The bot could not read complete provider evidence. Check permissions, connectivity and rate limits.")
	errBotCollision = errors.New("The proposed source branch exists or the feature branch has diverged. Review it before retrying.")
	errBotRevoke    = errors.New("Could not confirm revocation of the temporary GitHub installation token. Check its expiry before retrying.")
)

type botProbe struct {
	h        *hub
	binding  *botBinding
	plan     gitProposal
	provider string
	id       int64
	report   botReport
	hashes   map[string]string
}

func (h *hub) gitPreflight(parent context.Context, q gitPreflightInput, actor Actor, client string) (any, error) {
	return h.runBotProbe(parent, q, actor, client, "")
}

func (h *hub) gitStatus(parent context.Context, q gitStatusInput, actor Actor, client string) (any, error) {
	if !revisionID.MatchString(q.ExpectedHead) || strings.Trim(q.ExpectedHead, "0") == "" {
		return nil, errToolFields
	}
	return h.runBotProbe(parent, q.gitPreflightInput, actor, client, q.ExpectedHead)
}

func (h *hub) runBotProbe(parent context.Context, q gitPreflightInput, actor Actor, client, expected string) (any, error) {
	if actor.Role != adminRole || !hashPattern.MatchString(q.Fingerprint) || !hashPattern.MatchString(q.Revision) {
		return nil, errToolFields
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	draft, _, _, err := h.gitCandidate(q.Machine, q.Project, q.Task, q.Version, q.Revision)
	if err != nil || draft.Fingerprint != q.Fingerprint {
		return nil, errBotChanged
	}
	action := "Sandbox bot check"
	if expected != "" {
		if expected == draft.Base || len(expected) != len(draft.Base) {
			return nil, errToolFields
		}
		action = "Sandbox bot status · " + expected[:12]
	}
	key := botScope{q.Machine, q.Project, draft.Repository}
	v, err := h.bots.acquire(key, draft.Final)
	if err != nil {
		return nil, err
	}
	defer h.bots.release(v)
	tag := action + " · " + q.Machine + " · " + q.Project + " · " + draft.Repository + " · " + q.Fingerprint[:12]
	if client != "" {
		tag = "MCP · " + client + " · " + tag
	}
	if h.access.record(actor, tag+" · started") != nil {
		return nil, accessFailure
	}
	report, err := h.probeGit(ctx, q, v, expected)
	outcome := " · blocked"
	if err == nil {
		outcome = " · read checks passed"
	}
	if h.access.record(actor, tag+outcome) != nil {
		return nil, accessFailure
	}
	if err != nil {
		return nil, err
	}
	return report, nil
}

func (h *hub) probeGit(ctx context.Context, q gitPreflightInput, v *botBinding, expected string) (botReport, error) {
	p, err := h.planGit(ctx, q.Machine, q.Project, q.Task, q.Version, q.Revision)
	if err != nil {
		return botReport{}, err
	}
	if p.Fingerprint != q.Fingerprint || p.Repository != v.status.Repository || p.Final != v.status.Branch {
		return botReport{}, errBotChanged
	}
	provider, raw, _ := strings.Cut(p.Repository, ":")
	id, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || id <= 0 {
		return botReport{}, errBotIdentity
	}
	b := botProbe{h: h, binding: v, plan: p, provider: provider, id: id, report: botReport{Repository: p.Repository, Destination: p.Final, Base: p.Base, Fingerprint: p.Fingerprint}}
	if expected != "" {
		current, task, _, e := h.gitCandidate(q.Machine, q.Project, q.Task, q.Version, q.Revision)
		if e != nil || current.Fingerprint != p.Fingerprint {
			return botReport{}, errBotChanged
		}
		b.hashes = task.Check.Files
		b.report.Review = &botReview{ExpectedHead: expected, Route: p.Requests[0], State: "not-found"}
	}
	switch provider {
	case "github":
		err = b.github(ctx)
	case "gitlab":
		err = b.gitlab(ctx)
	default:
		return botReport{}, errBotIdentity
	}
	if err != nil {
		return botReport{}, err
	}
	latest, _, _, err := h.gitCandidate(q.Machine, q.Project, q.Task, q.Version, q.Revision)
	if err != nil || latest.Fingerprint != p.Fingerprint || !b.current(ctx) {
		return botReport{}, errBotChanged
	}
	b.report.Checked = time.Now().UTC()
	return b.report, nil
}
func (b *botProbe) current(ctx context.Context) bool {
	return ctx.Err() == nil && b.h.integrations.generation.Load() == b.plan.generation && b.h.bots.current(b.binding)
}

func botToken(v string) bool {
	return len(v) >= 16 && len(v) <= 4096 && !strings.ContainsFunc(v, func(r rune) bool { return r < 33 || r > 126 })
}

// Only a GitHub App token exchange and the corresponding revocation may
// change remote state. Neither endpoint can change repository contents.
func (b *botProbe) request(ctx context.Context, auth, method, path, body string, dst any) (int, error) {
	base := "https://api.github.com"
	if b.provider == "gitlab" {
		base = "https://gitlab.com/api/v4"
	}
	exchange := "/app/installations/" + strconv.FormatInt(b.binding.status.InstallationID, 10) + "/access_tokens"
	cleanup := b.provider == "github" && method == "DELETE" && path == "/installation/token"
	if method != "GET" && !cleanup && !(b.provider == "github" && method == "POST" && path == exchange) {
		return 0, errBotRemote
	}
	if !cleanup && !b.current(ctx) {
		return 0, errBotChanged
	}
	if !botToken(auth) {
		return 0, errBotIdentity
	}
	r, err := http.NewRequestWithContext(ctx, method, base+path, strings.NewReader(body))
	if err != nil {
		return 0, errBotRemote
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if b.provider == "github" {
		r.Header.Set("Authorization", "Bearer "+auth)
		r.Header.Set("X-GitHub-Api-Version", "2026-03-10")
		r.Header.Set("Accept", "application/vnd.github+json")
	} else {
		r.Header.Set("PRIVATE-TOKEN", auth)
	}
	// The shared integration client refuses all redirects. Never expose a
	// provider body, signed assertion, credential or request URL in errors.
	res, err := b.h.integrations.client.Do(r)
	if err != nil {
		return 0, errBotRemote
	}
	defer res.Body.Close()
	code := res.StatusCode
	if cleanup && code == 204 {
		return code, nil
	}
	if method == "GET" && code != 200 || method == "POST" && code != 201 || cleanup {
		return code, errBotRemote
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 || json.Unmarshal(data, dst) != nil {
		return code, errBotRemote
	}
	if res.Header.Get("X-Next-Page") != "" || strings.Contains(res.Header.Get("Link"), `rel="next"`) {
		return code, errBotRemote
	}
	return code, nil
}
func (b *botProbe) read(ctx context.Context, auth, path string, dst any) error {
	_, err := b.request(ctx, auth, "GET", path, "", dst)
	return err
}

func (b *botProbe) branches(ctx context.Context, auth, repo string) error {
	prefix := repo + "/branches/"
	if b.provider == "gitlab" {
		prefix = repo + "/repository/branches/"
	}
	head := func(branch string, optional bool) (string, error) {
		var data struct {
			Name      string
			Protected *bool
			CanPush   *bool `json:"can_push"`
			Commit    struct{ SHA, ID string }
		}
		code, err := b.request(ctx, auth, "GET", prefix+url.PathEscape(branch), "", &data)
		if optional && code == 404 {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		sha := data.Commit.SHA
		if b.provider == "gitlab" {
			sha = data.Commit.ID
		}
		if data.Name != branch || !revisionID.MatchString(sha) {
			return "", errBotRemote
		}
		if !optional && (data.Protected == nil || !*data.Protected || b.provider == "gitlab" && (data.CanPush == nil || *data.CanPush)) {
			return "", errBotRules
		}
		return sha, nil
	}
	// Establish access to the intended destination before interpreting 404s.
	base, err := head(b.plan.Final, false)
	if err != nil {
		return err
	}
	if base != b.plan.Base {
		return errBotChanged
	}
	sha, err := head(b.plan.Branch, true)
	if err != nil {
		return err
	}
	b.report.Source = "not-found"
	if sha != "" {
		if b.report.Review == nil || sha != b.report.Review.ExpectedHead {
			return errBotCollision
		}
		b.report.Source = "at-expected-head"
	}
	var intermediate string
	if b.plan.Target != b.plan.Final {
		intermediate, err = head(b.plan.Target, true)
		if err != nil {
			return err
		}
		switch intermediate {
		case "":
			b.report.Intermediate = "not-found"
		case base:
			b.report.Intermediate = "at-base"
		default:
			return errBotCollision
		}
	}
	if b.report.Review != nil {
		if err = b.inspectReview(ctx, auth, repo); err != nil {
			return err
		}
		if after, e := head(b.plan.Branch, true); e != nil || after != sha {
			return errBotChanged
		}
		if b.plan.Target != b.plan.Final {
			if after, e := head(b.plan.Target, true); e != nil || after != intermediate {
				return errBotChanged
			}
		}
	}
	// A provider can mask authorization failures as a missing branch. The
	// observed 404 is advisory. Ensure the destination remains accessible
	// and unchanged, even after the last optional lookup.
	latest, err := head(b.plan.Final, false)
	if err != nil {
		return err
	}
	if latest != base {
		return errBotChanged
	}
	return nil
}
