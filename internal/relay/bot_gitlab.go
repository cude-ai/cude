package relay

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Require a project bot with a pinned user and token, not a human PAT,
// personal session or the organization's OAuth credential.
func (b *botProbe) gitlab(ctx context.Context) error {
	auth := b.binding.secret
	cfg := b.binding.status
	id := strconv.FormatInt(b.id, 10)
	prefix := "/projects/" + id
	var self struct {
		ID      int64
		UID     int64 `json:"user_id"`
		Active  bool
		Revoked *bool
		Scopes  []string
		Expires string `json:"expires_at"`
	}
	if b.read(ctx, auth, "/personal_access_tokens/self", &self) != nil || self.ID != cfg.TokenID || self.UID != cfg.UserID || !self.Active || self.Revoked == nil || *self.Revoked || len(self.Scopes) != 1 || self.Scopes[0] != "read_api" {
		return errBotIdentity
	}
	expiry, e := time.Parse("2006-01-02", self.Expires)
	if e != nil || !expiry.After(time.Now().Add(20*time.Second)) {
		return errBotIdentity
	}
	var user struct {
		ID              int64
		Bot             bool
		Username, State string
	}
	if b.read(ctx, auth, "/user", &user) != nil || user.ID != cfg.UserID || !user.Bot || user.State != "active" || !strings.HasPrefix(user.Username, "project_"+id+"_bot_") {
		return errBotIdentity
	}
	var project struct {
		ID          int64
		Archived    *bool
		Permissions struct {
			Project struct {
				Level int `json:"access_level"`
			} `json:"project_access"`
			Group json.RawMessage `json:"group_access"`
		}
	}
	if b.read(ctx, auth, prefix, &project) != nil || project.ID != b.id || project.Archived == nil || *project.Archived || project.Permissions.Project.Level != 20 || string(project.Permissions.Group) != "null" {
		return errBotIdentity
	}
	if !b.gitlabRules(ctx, auth, prefix) {
		return errBotRules
	}
	b.report.Identity = "gitlab-project-bot:" + strconv.FormatInt(cfg.UserID, 10)
	return b.branches(ctx, auth, prefix+"/repository/branches/")
}

func (b *botProbe) gitlabRules(ctx context.Context, auth, prefix string) bool {
	var protections []struct {
		Name  string
		Force *bool `json:"allow_force_push"`
		Push  []struct {
			Level     *int   `json:"access_level"`
			User      *int64 `json:"user_id"`
			Group     *int64 `json:"group_id"`
			DeployKey *int64 `json:"deploy_key_id"`
		} `json:"push_access_levels"`
	}
	if b.read(ctx, auth, prefix+"/protected_branches?per_page=100", &protections) != nil || len(protections) >= 100 {
		return false
	}
	// Check every applicable rule, including broader wildcard rules. A more
	// permissive overlapping rule can allow direct or forced pushes.
	exact := false
	for _, p := range protections {
		if p.Name == "" || len(p.Name) > 255 || strings.ContainsAny(p.Name, "?[]\\") {
			return false
		}
		pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(p.Name), `\*`, ".*") + "$"
		matched, err := regexp.MatchString(pattern, b.plan.Final)
		if err != nil {
			return false
		}
		if !matched {
			continue
		}
		if p.Force == nil || *p.Force || len(p.Push) == 0 {
			return false
		}
		for _, grant := range p.Push {
			if grant.Level == nil || *grant.Level != 0 || grant.User != nil || grant.Group != nil || grant.DeployKey != nil {
				return false
			}
		}
		exact = exact || p.Name == b.plan.Final
	}
	if !exact {
		return false
	}
	var control struct {
		Author            *bool `json:"merge_requests_author_approval"`
		DisableCommitters bool  `json:"merge_requests_disable_committers_approval"`
		Lock              bool  `json:"disable_overriding_approvers_per_merge_request"`
		Reset             bool  `json:"reset_approvals_on_push"`
	}
	if b.read(ctx, auth, prefix+"/approvals", &control) != nil || control.Author == nil || *control.Author || !control.DisableCommitters || !control.Lock || !control.Reset {
		return false
	}
	var rules []struct {
		Kind         string                  `json:"rule_type"`
		Reviews      int                     `json:"approvals_required"`
		Protected    []struct{ Name string } `json:"protected_branches"`
		AllProtected bool                    `json:"applies_to_all_protected_branches"`
	}
	if b.read(ctx, auth, prefix+"/approval_rules?per_page=100", &rules) != nil || len(rules) >= 100 {
		return false
	}
	for _, r := range rules {
		if r.Kind != "regular" && r.Kind != "any_approver" {
			continue
		}
		applies := r.AllProtected || r.Protected != nil && len(r.Protected) == 0
		for _, branch := range r.Protected {
			if branch.Name == b.plan.Final {
				applies = true
			}
		}
		if applies {
			b.report.ReviewCount = max(b.report.ReviewCount, r.Reviews)
		}
	}
	return b.report.ReviewCount > 0
}
