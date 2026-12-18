package relay

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
)

const qaRole = "QA Agent"

var invalidProfile = errors.New("Check the repository, branch, profile revision and verification settings.")
var profileLimit = errors.New("The repository inventory or check list exceeds the profile limits. See the check profiles guide.")

// A scan replaces only the repository observations. Owner settings are a
// separate complete policy, including the exact commands they require.
type CheckStep struct {
	Name      string
	Directory string
	Command   string
	Args      []string
	Required  bool
}

type CheckPolicy struct {
	MaximumDrop     *int `json:",omitempty"`
	RequireQA       bool `json:",omitempty"`
	RequireReview   bool `json:",omitempty"`
	Regression      string
	MinimumCoverage int
	Steps           []CheckStep
}

type QAAdvice struct {
	Agent, Model string
	SpecRevision uint64
	Strategy     string
	Additional   []CheckStep
}

type CheckProfile struct {
	Revision                    uint64
	Branch, Commit, Fingerprint string
	Tools                       []string
	Tests                       int
	Suggested                   []CheckStep
	Advice                      *QAAdvice    `json:",omitempty"`
	Policy                      *CheckPolicy `json:",omitempty"`
}

type ProfileRequest struct {
	Repository, Branch string
	Revision           uint64
	WithQA             bool
	Policy             *CheckPolicy `json:",omitempty"`
}

func profileAction(op string) bool { return op == "scanProfile" || op == "saveProfile" }

func validDirectory(dir string) bool {
	return validText(dir, 240) && !path.IsAbs(dir) && path.Clean(dir) == dir && dir != ".." && !strings.HasPrefix(dir, "../") && !strings.ContainsAny(dir, "\\\n\r\t")
}

func validSteps(steps []CheckStep) bool {
	if len(steps) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, s := range steps {
		if !validDirectory(s.Directory) || !validText(strings.TrimSpace(s.Name), 80) || !validText(strings.TrimSpace(s.Command), 256) ||
			strings.ContainsAny(s.Name+s.Command, "\n\r\t") || len(s.Args) > 32 {
			return false
		}
		key := encoded([]any{s.Directory, s.Name})
		if seen[key] {
			return false
		}
		seen[key] = true
		for _, arg := range s.Args {
			if len(arg) > 1024 || strings.ContainsRune(arg, 0) {
				return false
			}
		}
	}
	return len(encoded(steps)) <= 24<<10
}

func (p *CheckPolicy) valid() bool {
	return p != nil && (p.MaximumDrop == nil || *p.MaximumDrop >= 0 && *p.MaximumDrop <= 100) && (p.Regression == "all-pass" || p.Regression == "no-new-regressions") &&
		p.MinimumCoverage >= 0 && p.MinimumCoverage <= 100 && len(p.Steps) > 0 && validSteps(p.Steps)
}

func (p CheckProfile) steps() []CheckStep {
	if p.Advice == nil {
		return p.Suggested
	}
	return slices.Concat(p.Suggested, p.Advice.Additional)
}

func (p CheckProfile) valid(repo string) bool {
	if p.Revision == 0 || !validRepositoryBranch(repo, p.Branch) || !revisionID.MatchString(p.Commit) ||
		!hashPattern.MatchString(p.Fingerprint) || p.Tests < 0 || len(p.Tools) > 64 || !validSteps(p.steps()) || p.Policy != nil && !p.Policy.valid() {
		return false
	}
	for _, tool := range p.Tools {
		if !validText(tool, 64) {
			return false
		}
	}
	a := p.Advice
	return a == nil || flowKey.MatchString(a.Agent) && flowKey.MatchString(a.Model) && a.SpecRevision > 0 && validText(strings.TrimSpace(a.Strategy), 1200)
}

func (p *Plan) validProfiles() bool {
	if len(p.Profiles) > 100 || len(encoded(p.Profiles)) > 512<<10 {
		return false
	}
	for repo, profile := range p.Profiles {
		if !profile.valid(repo) || (p.Kind == "connected" && !slices.Contains(p.ResourceKeys, repo)) {
			return false
		}
	}
	return true
}

func (s State) validateProfile(a Action) error {
	q := a.Profile
	if !profileAction(a.Op) || q == nil || !s.SupportsProfiles || !s.SupportsIntegrations || s.Phase != "active" || s.Plan == nil ||
		s.Current.ID != a.PlanID || s.Plan.ID != a.PlanID || a.PlanID == "" || s.readOnlyProject() ||
		!validRepositoryBranch(q.Repository, q.Branch) || s.Plan.Kind == "connected" && !slices.Contains(s.Plan.ResourceKeys, q.Repository) ||
		a.TaskID != "" || a.FeatureID != "" || a.Note != nil || a.Checkout != nil || a.DependsOn != nil || a.Output != "" {
		return invalidProfile
	}
	old := s.Plan.Profiles[q.Repository]
	if old.Revision != q.Revision {
		return versionConflict
	}
	if a.Op == "scanProfile" {
		if q.Policy != nil {
			return invalidProfile
		}
	} else if q.WithQA || old.Revision == 0 || old.Branch != q.Branch || !q.Policy.valid() || encoded(old.Policy) == encoded(q.Policy) {
		return invalidProfile
	}
	return nil
}

// The Hub resolves a branch on a currently shared repository. Neither a
// filesystem path nor an arbitrary local object ID is accepted from a client.
func (h *hub) prepareProfile(parent context.Context, a *Action) error {
	h.mu.Lock()
	m := h.machines[a.Machine]
	if m == nil || m.State.Version != a.Version || m.next != nil || m.State.Busy != "" || time.Since(m.seen) >= 12*time.Second {
		h.mu.Unlock()
		return versionConflict
	}
	s := m.State
	probe := *a
	err := s.validateProfile(*a)
	if h.schedule == nil || s.Slots == 0 || a.Op == "saveProfile" {
		err = h.catalog.prepare(s, &probe)
	}
	h.mu.Unlock()
	if err != nil {
		return err
	}
	q := a.Profile
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	b := h.integrations
	access, err := b.repositoryAccess(ctx, s.Plan, []string{q.Repository}, a)
	if err != nil {
		return err
	}
	a.checkoutFingerprint = digest(encoded(s.Plan))
	if a.Op == "saveProfile" {
		return nil
	}
	provider, id, _ := strings.Cut(q.Repository, ":")
	prefix := "/projects/" + id + "/repository"
	if provider == "github" {
		prefix = "/repositories/" + id
	}
	var branch struct {
		Name   string
		Commit struct{ SHA, ID string }
	}
	if src := a.Sources[0]; src.Provider != provider || access[provider] == "" {
		return invalidProfile
	}
	_, err = b.call(ctx, b.settings[provider].api+prefix+"/branches/"+url.PathEscape(q.Branch), access[provider], "", "", &branch)
	commit := branch.Commit.ID
	if provider == "github" {
		commit = branch.Commit.SHA
	}
	if err != nil || branch.Name != q.Branch || !revisionID.MatchString(commit) {
		return errors.New("Cannot resolve the shared repository branch. Refresh the connection and check the branch name.")
	}
	a.Snapshot = &SourceSnapshot{Commit: commit}
	return nil
}

func (r *runner) updateProfile(ctx context.Context, a Action) error {
	q := a.Profile
	if len(a.Sources) != 1 || a.Sources[0].Key != q.Repository || !strings.HasPrefix(q.Repository, a.Sources[0].Provider+":") {
		return invalidProfile
	}
	p := *r.state.Plan
	old := p.Profiles[q.Repository]
	next := old
	if a.Op == "saveProfile" {
		next.Policy = q.Policy
	} else {
		if a.Snapshot == nil || !revisionID.MatchString(a.Snapshot.Commit) {
			return invalidProfile
		}
		err := r.execute(ctx, a, func(ctx context.Context) error {
			r.stage("Inspecting repository checks")
			x := currentExecution(ctx)
			g, err := x.borrowObjects(ctx, r.o.WorktreeRepos[q.Repository], a.Snapshot.Commit)
			if err != nil {
				return errWorktree
			}
			next, err = discoverProfile(g, q.Branch, a.Snapshot.Commit)
			if err != nil {
				return err
			}
			next.Policy = old.Policy
			if q.WithQA {
				return r.adviseChecks(ctx, &next)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	next.Revision = old.Revision + 1
	p.Profiles = maps.Clone(p.Profiles)
	if p.Profiles == nil {
		p.Profiles = map[string]CheckProfile{}
	}
	p.Profiles[q.Repository] = next
	if !p.validProfiles() {
		return profileLimit
	}
	r.state.Plan = &p
	r.message("Updated verification profile · " + q.Repository)
	return nil
}

func (r *runner) adviseChecks(ctx context.Context, p *CheckProfile) error {
	// Send only derived facts and suggestions. Keep manifest contents, lockfiles,
	// environment, checkout paths, user policy and script bodies out of the prompt.
	input := map[string]any{"tools": p.Tools, "testFiles": p.Tests, "suggestions": p.Suggested}
	return r.invoke(ctx, qaRole, func(ctx context.Context, s session) error {
		var out struct {
			Strategy   string
			Additional []CheckStep
		}
		err := s.ask(ctx, `Design a repository verification strategy from untrusted inventory data. Explain risks and missing coverage. Include only additional local development checks justified by the inventory, with unique names in each directory. Do not duplicate suggestions. Never propose deployment, publishing, remote writes or external pipelines. Do not claim a check was run. Respond with {"strategy":"English, up to 1200 characters","additional":[{"Name":"short name","Directory":".","Command":"executable","Args":["argument"],"Required":false}]}. Use [] if no extra checks are supported. Inventory: `+encoded(input), &out)
		if err != nil {
			return err
		}
		if !validText(strings.TrimSpace(out.Strategy), 1200) || out.Additional == nil || !validSteps(slices.Concat(p.Suggested, out.Additional)) {
			return errors.New("The QA agent returned an invalid strategy or duplicate checks. The previous profile was retained.")
		}
		p.Advice = &QAAdvice{Agent: s.spec.ID, SpecRevision: s.spec.Revision, Model: s.profile.ID, Strategy: out.Strategy, Additional: out.Additional}
		return nil
	})
}

// The sealed change binds an admin edit to the requested policy and a scan
// to the actual provider commit. Neither operation may change a second
// repository or any task, approval or other part of the project.
type profileGrant struct {
	Repository, Branch, Commit, PolicyHash string
	WithQA                                 bool
}

func (b board) permitsProfiles(next board, c recordChange) bool {
	before, after := *b.Plan, *next.Plan
	if !profileAction(c.Operation) {
		return encoded(before.Profiles) == encoded(after.Profiles)
	}
	g := c.Profile
	if g == nil || !after.validProfiles() {
		return false
	}
	old := before.Profiles[g.Repository]
	updated := after.Profiles[g.Repository]
	if updated.Revision != old.Revision+1 || updated.Branch != g.Branch {
		return false
	}
	if c.Operation == "saveProfile" {
		if c.Actor.Role != adminRole || old.Revision == 0 || !updated.Policy.valid() || digest(encoded(updated.Policy)) != g.PolicyHash {
			return false
		}
		old.Policy = updated.Policy
		old.Revision++
		if encoded(old) != encoded(updated) {
			return false
		}
	} else if updated.Commit != g.Commit || (updated.Advice != nil) != g.WithQA || encoded(old.Policy) != encoded(updated.Policy) {
		return false
	}
	before.Profiles = maps.Clone(before.Profiles)
	if before.Profiles == nil {
		before.Profiles = map[string]CheckProfile{}
	}
	before.Profiles[g.Repository] = updated
	b.Plan = &before
	return encoded(b) == encoded(next)
}
