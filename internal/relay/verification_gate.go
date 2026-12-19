package relay

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func (p CheckPolicy) baseline() bool {
	return p.Regression == "no-new-regressions" || p.MaximumDrop != nil
}

func severity(status string) int {
	switch status {
	case "failed":
		return 4
	case "unavailable", "canceled", "timed-out", "interrupted":
		return 3
	case "warning":
		return 2
	case "passed":
		return 1
	}
	return 0
}
func (v *VerificationRun) aggregate() {
	v.Status, v.Reason = "passed", "All required checks passed."
	for _, repo := range v.Repositories {
		if severity(repo.Status) > severity(v.Status) {
			v.Status, v.Reason = repo.Status, repo.Repository+" · "+repo.Reason
		}
	}
	if len(v.Repositories) == 0 {
		v.Status, v.Reason = "unavailable", "No repository was checked."
	}
}
func (g checkGroup) evaluate(result *RepositoryCheck) {
	policy := g.profile.Policy
	result.Status, result.Reason = "passed", "All required checks passed."
	issue := func(status, reason string) {
		if severity(status) > severity(result.Status) {
			result.Status, result.Reason = status, reason
		}
	}
	if !revisionID.MatchString(result.Tree) || len(result.Steps) < len(policy.Steps) || policy.baseline() && len(result.Baseline) != len(policy.Steps) {
		issue("unavailable", "Cannot reproduce the checkout, combined draft, reviewed tree or baseline. Check the mapped clone.")
		return
	}
	measured, required := false, false
	for i, s := range result.Steps {
		supplemental := i >= len(policy.Steps)
		if !supplemental && (s.CommandHash != digest(encoded(policy.Steps[i])) || s.Required != policy.Steps[i].Required) {
			issue("unavailable", "Step does not match the saved policy.")
			continue
		}
		required = required || s.Required
		reason := s.Name + " · "
		status := s.Status
		if status != "passed" && status != "failed" {
			status = "unavailable"
		}
		if s.Required && s.Format != "" && s.Tests.Passed+s.Tests.Failed == 0 {
			issue("unavailable", reason+"No reported tests executed.")
		}
		if status == "passed" && (s.Exit != 0 || s.Tests.Failed > 0) {
			status = "failed"
		}
		if s.Coverage != nil && !supplemental {
			measured = true
			if *s.Coverage < float64(policy.MinimumCoverage) {
				issue("failed", reason+"Coverage is below the minimum.")
			}
		}
		if policy.baseline() && !supplemental {
			b := result.Baseline[i]
			comparable := b.CommandHash == s.CommandHash && b.ToolHash != "" && b.ToolHash == s.ToolHash && (b.Status == "passed" || b.Status == "failed" && b.Tests.Failed > 0 && b.Exit >= 0)
			if policy.MaximumDrop != nil && (s.Coverage != nil || b.Coverage != nil) {
				if !comparable || s.Coverage == nil || b.Coverage == nil {
					issue("unavailable", reason+"Missing comparable coverage.")
				} else if *b.Coverage-*s.Coverage > float64(*policy.MaximumDrop)+1e-8 {
					issue("failed", reason+"Coverage dropped beyond the allowed threshold.")
				}
			}
			if policy.Regression == "no-new-regressions" {
				if !comparable || s.Format != b.Format || s.Tests.Removed > 0 || s.Tests.Skipped > b.Tests.Skipped || s.Tests.Lost > 0 {
					if s.Required {
						issue("unavailable", reason+"Baseline or test identities are incomplete.")
					} else {
						issue("warning", reason+"Optional baseline is incomplete.")
					}
					continue
				}
				if status == "failed" && s.Format != "" && s.Tests.NewFailures == 0 && s.Tests.ExistingFailures == s.Tests.Failed && s.Tests.Failed > 0 && b.Tests.Failed >= s.Tests.Failed && s.Exit == b.Exit && s.Exit >= 0 {
					issue("warning", reason+"Only existing test failures remain.")
					continue
				}
			}
		}
		if status != "passed" {
			if s.Required || supplemental {
				issue(status, reason+s.Reason)
			} else {
				issue("warning", reason+"Optional check did not pass.")
			}
		}
	}
	if !required {
		issue("warning", "No required checks were configured.")
	}
	if (policy.MinimumCoverage > 0 || policy.MaximumDrop != nil) && !measured {
		issue("unavailable", "A measured coverage report is required.")
	}
	for _, t := range g.tasks {
		if t.Check.Status == "fail" {
			issue("failed", "A local syntax check failed.")
		}
		if (t.Check.Status == "unavailable" || t.Check.Label == "Project checks passed") && !slices.ContainsFunc(policy.Steps, func(step CheckStep) bool { return step.Required && step.Name != "Dependencies" }) {
			issue("unavailable", "A required project check is needed for unsupported syntax.")
		}
	}
	if policy.RequireQA {
		if result.QA == nil || !result.QA.valid() {
			issue("unavailable", "Independent QA evidence is missing.")
		} else if result.QA.Verdict != "verified" {
			issue("failed", "QA found unmet acceptance criteria.")
		}
	}
	if policy.RequireReview {
		if result.Review == nil || !result.Review.valid() {
			issue("unavailable", "Independent review is missing.")
		} else {
			if result.Review.Verdict != "approved" {
				issue("failed", "Review requires changes or human attention.")
			}
			for _, f := range result.Review.Findings {
				if f.Severity == "critical" || f.Severity == "high" {
					issue("failed", "Resolve blocking review findings.")
				} else {
					issue("warning", "Review has non-blocking findings.")
				}
			}
		}
	}
}

func (q checkScope) validResult(v VerificationRun) bool {
	if !allows(v.Status) {
		return true
	}
	if len(q.groups) != len(v.Repositories) {
		return false
	}
	status, reason := v.Status, v.Reason
	for i, g := range q.groups {
		r := v.Repositories[i]
		if g.profile.Fingerprint != r.Fingerprint || g.repo != r.Repository || g.profile.Commit != r.Base || g.profile.Revision != r.Revision || !slices.Equal(g.heads, r.Heads) {
			return false
		}
		g.evaluate(&r)
		if r.Status != v.Repositories[i].Status || r.Reason != v.Repositories[i].Reason {
			return false
		}
	}
	v.aggregate()
	return status == v.Status && reason == v.Reason
}

func (r *runner) verifyRepository(ctx context.Context, g checkGroup, root, logs string) RepositoryCheck {
	p := g.profile
	policy := p.Policy
	rc := RepositoryCheck{Repository: g.repo, Base: p.Commit, Revision: p.Revision, Fingerprint: p.Fingerprint, Heads: g.heads}

	r.stage("Preparing verification · " + g.repo)
	clone := r.o.WorktreeRepos[g.repo]
	c, e := materializeChecks(ctx, root+"-candidate", clone, p.Commit, g.tasks, g.heads)
	if e != nil {
		g.evaluate(&rc)
		return rc
	}
	rc.Tree = c.tree
	var base checkTree
	if policy.baseline() {
		base, e = materializeChecks(ctx, root+"-baseline", clone, p.Commit, nil, nil)
		if e != nil {
			g.evaluate(&rc)
			return rc
		}
	}
	reports := map[int]testReport{}
	run := func(tree checkTree, phase string, i int, step CheckStep) (StepResult, testReport) {
		if ctx.Err() == nil {
			r.stage("Verification · " + phase + " · " + step.Name)
		}
		id := fmt.Sprintf("%s-%s-%02d", filepath.Base(root), phase, i+1)
		return runCheck(ctx, tree, step, logs, id)
	}
	if policy.baseline() {
		for i, s := range policy.Steps {
			b, data := run(base, "baseline", i, s)
			rc.Baseline = append(rc.Baseline, b)
			reports[i] = data
		}
	}
	for i, s := range policy.Steps {
		result, data := run(c, "candidate", i, s)
		if b, ok := reports[i]; ok && b.format != "" && data.format == b.format {
			result.Tests = summarizeTests(data, b)
		}
		rc.Steps = append(rc.Steps, result)
	}
	if policy.RequireQA && ctx.Err() == nil {
		r.stage("Planning independent QA · " + g.repo)
		plan, e := r.qaPlan(ctx, g, rc)
		if e == nil {
			for i, s := range plan.Commands {
				s.Required = true
				result, _ := run(c, "qa", i, s)
				rc.Steps = append(rc.Steps, result)
			}
			r.stage("Evaluating acceptance criteria · " + g.repo)
			rc.QA = r.assessQA(ctx, g, rc, plan)
		}
	}
	if policy.RequireReview && ctx.Err() == nil {
		r.stage("Reviewing changes · " + g.repo)
		rc.Review = r.reviewChecks(ctx, g, rc)
	}
	g.evaluate(&rc)
	return rc
}

func (r *runner) verifyChanges(ctx context.Context, a Action) error {
	s := &r.state
	q, err := s.checkScope(a.TaskID, a.FeatureID)
	if err != nil || !q.granted(a.Sources) || !s.independent(a) {
		return errScope
	}
	s.Checking = true
	s.CheckEnvironment = checkEnvironment()
	defer func() { s.Checking = false }()
	v := VerificationRun{Machine: s.ID, Project: s.Plan.ID, Task: a.TaskID, Feature: a.FeatureID, Title: q.title, Binding: q.key, Revisions: q.revisions, Environment: checkEnvironment()}
	err = r.execute(ctx, a, func(ctx context.Context) error {
		x := currentExecution(ctx)
		v.ID, v.Started = x.ID, x.Started
		// Persist a recovery marker before the first command. Keep it out of
		// intermediate polls. A restart must not expose an older pass as current.
		marker := v
		s.PendingCheck = &marker
		s.RecordPermit = a.RecordPermit
		markerErr := r.save()
		s.PendingCheck = nil
		s.RecordPermit = ""
		if markerErr != nil {
			return errExecution
		}
		logs := filepath.Join(r.o.Dir, "verification", v.ID)
		if os.MkdirAll(logs, 0700) != nil || !privateDirectory(logs) {
			return errExecution
		}
		for i, g := range q.groups {
			item := r.verifyRepository(ctx, g, filepath.Join(x.dir, fmt.Sprintf("repo-%02d", i+1)), logs)
			v.Repositories = append(v.Repositories, item)
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
		v.aggregate()
		x.checkBlocked = !allows(v.Status)
		if checkEnvironment() != v.Environment {
			v.Status, v.Reason = "unavailable", "Runner environment changed during verification."
		}

		return nil
	})
	if v.ID == "" {
		return err
	}
	if err != nil || ctx.Err() != nil {
		v.Status, v.Reason = "unavailable", "Verification or cleanup could not finish."
		if ctx.Err() != nil {
			v.Status = executionOutcome(ctx, ctx.Err())
		}
	}
	v.Finished = time.Now().UTC()
	if writePrivate(filepath.Join(r.o.Dir, "verification", v.ID, "summary.json"), []byte(encoded(v))) != nil && err == nil {
		err = errExecution
		v.Status, v.Reason = "unavailable", "Cannot persist verification on the Runner."
	}
	if len(encoded(v)) > 256<<10 {
		for i, repo := range v.Repositories {
			for j := range repo.Steps {
				repo.Steps[j].Tests.Cases = nil
			}
			for j := range repo.Baseline {
				repo.Baseline[j].Tests.Cases = nil
			}
			v.Repositories[i] = repo
		}
		if len(encoded(v)) > 512<<10 {
			v.Repositories = nil
			v.Status, v.Reason = "unavailable", "Verification exceeded project history limits. Split the checks."
		}
	}
	p := *s.Plan
	p.recordCheck(v, s.Tasks)
	if !p.validCheckHistory() {
		return errExecution
	}
	s.Plan = &p
	r.message("Quality gate · " + q.title + " · " + v.Status)
	return err
}

func (r *runner) interruptChecks() error {
	s := &r.state
	v := *s.PendingCheck
	if s.Plan == nil || v.Project != s.Plan.ID || v.Machine != s.ID || s.Current.ID != v.Project {
		return errExecution
	}
	v.Status, v.Reason = "interrupted", "Runner stopped before verification completed. Inspect execution history and retry."
	v.Finished = time.Now().UTC()
	s.Plan.prependCheck(v)
	s.PendingCheck = nil
	if !s.Plan.validCheckHistory() {
		return errExecution
	}
	return r.saveBoard()
}
