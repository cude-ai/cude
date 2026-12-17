package relay

import "context"

type checkInput struct {
	boardInput
	Run string `json:"run"`
}

func (t mcpTools) findCheck(q checkInput) (VerificationRun, error) {
	s, e := t.board(q.boardInput)
	if e != nil {
		return VerificationRun{}, e
	}
	for _, v := range s.Plan.Verifications {
		if v.ID == q.Run {
			return v, nil
		}
	}
	return VerificationRun{}, absent
}

func (t mcpTools) addCheckReads() {
	tool(t, "verification_profile", "Read one repository profile and its saved quality policy.", true, func(_ context.Context, q struct {
		boardInput
		Repository string `json:"repository"`
	}) (any, error) {
		s, e := t.board(q.boardInput)
		if e != nil {
			return nil, e
		}
		profile, ok := s.Plan.Profiles[q.Repository]
		if !ok {
			return nil, absent
		}
		return profile, nil
	})
	tool(t, "quality_gates", "Read current task and feature gates, their evidence and eligibility to run.", true, func(_ context.Context, q boardInput) (any, error) {
		s, e := t.board(q)
		if e != nil {
			return nil, e
		}
		return fields{"version": s.Version, "running": s.Checking, "gates": s.Quality}, nil
	})
	tool(t, "verification_runs", "List recent verification runs, newest first. Use run IDs for details.", true, func(_ context.Context, q boardInput) (any, error) {
		s, e := t.board(q)
		if e != nil {
			return nil, e
		}
		rows := []fields{}
		for _, v := range s.Plan.Verifications {
			rows = append(rows, fields{"id": v.ID, "task": v.Task, "feature": v.Feature, "title": v.Title, "status": v.Status, "finished": v.Finished})
		}
		return fields{"runs": rows, "running": s.Checking}, nil
	})
	tool(t, "verification_result", "Read the recorded verification evidence for one run. Raw output stays on the Runner.", true, func(_ context.Context, q checkInput) (any, error) { return t.findCheck(q) })
	for _, name := range []string{"test_results", "review_findings"} {
		tool(t, name, "Read per-repository verification details for one run. Test cases are sampled after comparison.", true, func(_ context.Context, q checkInput) (any, error) {
			v, e := t.findCheck(q)
			if e != nil {
				return nil, e
			}
			rows := []fields{}
			for _, r := range v.Repositories {
				if name == "test_results" {
					rows = append(rows, fields{"repository": r.Repository, "steps": r.Steps, "baseline": r.Baseline})
				} else {
					rows = append(rows, fields{"repository": r.Repository, "qa": r.QA, "review": r.Review})
				}
			}
			return fields{"run": v.ID, "repositories": rows}, nil
		})
	}
}

func (t mcpTools) addCheckActions() {
	tool(t, "run_verification", "Run checks for exactly one task or feature. Uses the Runner account, repository commands and configured agents.", false, func(ctx context.Context, q struct {
		changeInput
		Task    string `json:"task,omitempty"`
		Feature string `json:"feature,omitempty"`
		Catalog uint64 `json:"catalogVersion"`
	}) (any, error) {
		a := q.command("runChecks")
		a.TaskID = q.Task
		a.FeatureID = q.Feature
		a.CatalogVersion = q.Catalog
		return t.submit(ctx, a)
	})
	tool(t, "retry_verification", "Re-evaluate this run's subject with current drafts and settings.", false, func(ctx context.Context, q struct {
		changeInput
		Run     string `json:"run"`
		Catalog uint64 `json:"catalogVersion"`
	}) (any, error) {
		v, e := t.findCheck(checkInput{q.boardInput, q.Run})
		if e != nil {
			return nil, e
		}
		a := q.command("runChecks")
		a.TaskID = v.Task
		a.FeatureID = v.Feature
		a.CatalogVersion = q.Catalog
		return t.submit(ctx, a)
	})
	tool(t, "cancel_verification", "Request cancellation of the current verification on this project.", false, func(ctx context.Context, q changeInput) (any, error) { return t.submit(ctx, q.command("stopChecks")) })
}
