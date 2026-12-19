package relay

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"time"
)

type jobOffer struct {
	verified                     []string
	Planning                     *planningCheckpoint `json:",omitempty"`
	RevisionInput                *Task               `json:",omitempty"`
	execution, provider, profile string
	ID, Lease                    string
	State                        State
	Action                       Action
	Minutes                      int
	Days                         map[string]int
	Environment                  projectRule
}
type workReport struct {
	Verified                                       []string            `json:",omitempty"`
	Planning                                       *planningCheckpoint `json:",omitempty"`
	RetrySeconds                                   int                 `json:",omitempty"`
	Model                                          string              `json:",omitempty"`
	Proposal                                       *Proposal           `json:",omitempty"`
	ID, Lease, Stage, Outcome, Execution, Provider string
	Task                                           *Task
	Turn                                           *TaskTurn
	Ideas                                          []Idea
	Check                                          *VerificationRun
	Profile                                        *CheckProfile
}
type workPoll struct {
	Active []workReport
	Free   bool
}
type workReply struct {
	Offer *jobOffer
	Keep  []string
	Days  map[string]int
}

func (h *hub) workHTTP(w http.ResponseWriter, r *http.Request, d *json.Decoder, key string) {
	hash := digest(key)
	id := hash[:16]
	if key == "" || !h.known(hash) {
		w.WriteHeader(403)
		return
	}
	var p workPoll
	if d.Decode(&p) != nil || len(p.Active) > 64 {
		w.WriteHeader(400)
		return
	}
	b := h.integrations
	b.mu.Lock()
	defer b.mu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.machines[id]
	if m == nil || m.hash != hash || h.schedule == nil || m.State.Slots < 1 || m.State.Slots > 64 || !h.known(hash) {
		w.WriteHeader(403)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	now := time.Now().UTC()
	q := h.schedule
	reply := workReply{Days: q.policy.Days}
	if err := q.sweep(ctx, now); err != nil {
		w.WriteHeader(503)
		return
	}
	sources := b.sources()
	for _, v := range p.Active {
		j, ok := q.jobs[v.ID]
		if !ok || !j.active() || j.Runner != id || !equal(v.Lease, j.Lease) || !now.Before(j.Until) {
			continue
		}
		keep, e := h.report(ctx, j, v, sources, now)
		if e != nil {
			w.WriteHeader(503)
			return
		}
		if keep {
			reply.Keep = append(reply.Keep, j.ID)
		}
	}
	if p.Free && len(reply.Keep) < m.State.Slots {
		offer, e := h.claim(ctx, id, sources, now)
		if e != nil {
			w.WriteHeader(503)
			return
		}
		reply.Offer = offer
	}
	json.NewEncoder(w).Encode(reply)
}
func (j *dispatchJob) transient(now time.Time) {
	if j.Failures >= 3 {
		j.finish("failed", "Recovery limit reached")
		return
	}
	wait := []time.Duration{15 * time.Second, time.Minute, 5 * time.Minute}[j.Failures]
	j.Failures++
	j.RetryAt = now.Add(wait + time.Duration(now.Nanosecond()%1000)*time.Millisecond)
	j.finish("waiting", "Retry after interruption")
}
func (q *scheduler) sweep(ctx context.Context, now time.Time) error {
	if now.Sub(q.lastSweep) < time.Second {
		return nil
	}
	var update []dispatchJob
	for id, j := range q.jobs {
		if j.active() && !now.Before(j.Until) {
			if j.Status == "stopping" {
				j.finish("canceled", "Stopped after lease expiry")
			} else if j.Kind == "runChecks" || j.Hooks {
				j.finish("failed", "Inspect external effects before retrying")
			} else {
				j.transient(now)
			}
			update = append(update, j)
		} else if j.terminal() {
			age := int(now.Sub(j.Updated) / (24 * time.Hour))
			if days := q.policy.Days["jobs"]; days > 0 && age >= days {
				res, err := q.store.db.ExecContext(ctx, "DELETE FROM cude_dispatch WHERE organization=$1 AND id=$2 AND version=$3", q.store.org, id, j.Version)
				if err != nil {
					return recordUnavailable
				}
				if n, _ := res.RowsAffected(); n == 1 {
					delete(q.jobs, id)
				}
			} else if days := q.policy.Days["attempts"]; days > 0 && age >= days && len(j.Attempts) > 0 {
				j.Attempts = nil
				j.Checkpoint = nil
				update = append(update, j)
			}
		}
	}
	if e := q.save(ctx, update...); e != nil {
		return e
	}
	q.lastSweep = now
	return nil
}
func (h *hub) report(ctx context.Context, j dispatchJob, v workReport, sources []Source, now time.Time) (bool, error) {
	q := h.schedule
	s, reason, e := h.ready(ctx, j, sources)
	if e != nil {
		return false, e
	}
	if j.Status == "stopping" || reason != "" {
		if v.Outcome == "" {
			if j.Status != "stopping" {
				j.set("stopping", reason)
				return false, q.save(ctx, j)
			}
			return false, nil
		}
		if reason != "" {
			j.finish("stale", reason)
		} else {
			j.finish("canceled", "Canceled by operator")
		}
		return false, q.save(ctx, j)
	}
	if v.Outcome == "" {
		if len(v.Stage) > 160 {
			v.Stage = ""
		}
		if j.Stage == v.Stage && j.Until.Sub(now) > 70*time.Second {
			return true, nil
		}
		if j.Stage != v.Stage {
			j.Stage = v.Stage
			j.Progress = now
			j.Reason = "Assigned to " + j.Attempts[len(j.Attempts)-1].Name
		}
		j.Until = now.Add(90 * time.Second)
		if now.Sub(j.Progress) > 15*time.Minute {
			j.Reason = "No progress reported for 15 minutes"
		}
		return true, q.save(ctx, j)
	}
	home := h.machines[j.Action.Machine]
	// Let an already-issued control-plane edit commit first. On the next
	// report re-evaluate the exact effective scope against that revision.
	if home.next != nil || home.State.Busy != "" || home.fetch != "" {
		if time.Since(home.seen) < 12*time.Second {
			j.Until = now.Add(90 * time.Second)
			return true, q.save(ctx, j)
		}
	}
	j.Attempts = slices.Clone(j.Attempts)
	attempt := &j.Attempts[len(j.Attempts)-1]
	if !j.recordModels(q.policy, v, now) {
		j.finish("failed", "Invalid model report")
		return false, q.save(ctx, j)
	}
	if executionFile.MatchString(v.Execution + ".json") {
		attempt.Execution = v.Execution
	}
	if recoverableProvider(v.Outcome) {
		group, _ := q.policy.group(j.Runner, v.Provider)
		if !slices.Contains(attempt.Groups, group) || !j.assignedProvider(v) {
			j.finish("failed", "Invalid model report")
			return false, q.save(ctx, j)
		}

		if !v.Planning.valid(j, s) {
			j.finish("failed", "Invalid planning checkpoint")
			return false, q.save(ctx, j)
		}
		if v.Planning != nil {
			j.Planning = v.Planning
		}
		if j.Kind == "task" && v.Task != nil && v.Task.Status == "waiting" {
			if before := jobTask(s.Tasks, j.Task); before != nil && (before.Status == "blocked" || before.Status == "rejected") {
				j.RevisionInput = before
			}
			if err := validateDraft(s, j, v.Task, true); err != nil {
				j.finish("failed", "Invalid checkpoint")
				return false, q.save(ctx, j)
			}
			j.Checkpoint = v.Task
		}
		j.providerWait(v, group, now)
		return false, q.save(ctx, j)
	}
	if v.Outcome == "checkout" && v.Execution == "" {
		j.Avoid = maps.Clone(j.Avoid)
		if j.Avoid == nil {
			j.Avoid = map[string]time.Time{}
		}
		j.Avoid[j.Runner] = now.Add(time.Minute)
		j.transient(now)
		return false, q.save(ctx, j)
	}
	if v.Outcome == "transient" && !j.Hooks && j.Kind != "runChecks" {
		j.transient(now)
		return false, q.save(ctx, j)
	}
	if v.Outcome != "succeeded" && (j.Kind != "runChecks" || v.Check == nil) {
		reason := "Execution failed. Inspect the Runner record."
		switch v.Outcome {
		case "invalid-response":
			reason = "Invalid model response. Review the CLI version and output contract."
		case "oversized":
			reason = "Result exceeds the Hub report size limit"
		case "timed-out":
			reason = "Execution timed out"
		case "checkout":
			reason = "Cannot prepare the exact repository checkout"
		case "environment":
			reason = "Development environment setup or cleanup failed"
		}
		j.finish("failed", reason)
		return false, q.save(ctx, j)
	}
	b, e := q.latest(ctx, home, j.Project)
	if e != nil {
		return false, e
	}
	next := copyJSON(b)
	change := recordChange{Operation: j.Kind, Job: j.ID, Worker: j.Runner, Actor: j.Actor, TaskID: j.Task, FeatureID: j.Action.FeatureID, Generation: int64(len(j.Attempts)), StartedAt: &attempt.Start, FinishedAt: &now}
	status, msg := "completed", "Results recorded"
	invalid := func() (bool, error) {
		j.finish("failed", "Result rejected by Hub validation")
		return false, q.save(ctx, j)
	}
	switch j.Kind {
	case "task":
		if validateDraft(s, j, v.Task, false) != nil {
			return invalid()
		}
		t := jobTask(next.Tasks, j.Task)
		v.Task.Conversation = t.Conversation
		v.Task.EarlierTurns = t.EarlierTurns
		*t = *v.Task
		if t.Status == "review" && t.Brief != nil && t.Check != nil && t.Check.Status == "fail" {
			t.Status = "blocked"
			t.Decision = "Local verification failed: " + t.Check.Label
		}
		if t.Status == "blocked" {
			var retry bool
			retry, msg = j.revise(t, q.policy.Projects[j.Project])
			if retry {
				return false, q.save(ctx, j)
			}
			status = "failed"
		} else {
			msg = "Draft ready for human review"
		}
	case "askTask":
		t := jobTask(next.Tasks, j.Task)
		if t == nil || v.Turn == nil || v.Turn.ID != j.Action.MessageID || !validText(v.Turn.Answer, 4000) || !slices.Contains(attempt.Agents, v.Turn.AgentID) {
			return invalid()
		}
		t.Conversation = append(t.Conversation, *v.Turn)
		if len(t.Conversation) > retainedExchanges {
			t.EarlierTurns = true
			t.Conversation = t.Conversation[1:]
		}
	case "planTasks":
		if j.Feature != "" {
			f := next.Plan.feature(j.Feature)
			p := v.Proposal
			if p == nil || p.ID != p.fingerprint() || !p.valid(next.Plan, next.Tasks, f) || !j.Planning.matches(p) || p.Owner != j.Roles["Product Owner"] || p.Architect != j.Roles[designRole] {
				return invalid()
			}
			f.Proposal = p
			msg = "Plan ready for administrator review"
			if p.Question != "" {
				msg = "Planning needs a human decision"
			}
			break
		}
		if len(v.Ideas) == 0 || len(v.Ideas) > 4 {
			return invalid()
		}
		for _, idea := range v.Ideas {
			if !validText(idea.Title, 180) || !validText(idea.Criteria, 1600) || !validPriority(idea.Priority) {
				return invalid()
			}
		}
		next.Ideas = v.Ideas
	case "scanProfile":
		if v.Profile == nil || j.Action.Profile == nil || j.Action.Snapshot == nil {
			return invalid()
		}
		p := j.Action.Profile
		change.Profile = &profileGrant{Repository: p.Repository, Branch: p.Branch, Commit: j.Action.Snapshot.Commit, WithQA: p.WithQA}
		if next.Plan.Profiles == nil {
			next.Plan.Profiles = map[string]CheckProfile{}
		}
		next.Plan.Profiles[p.Repository] = *v.Profile
		if !b.permitsProfiles(next, change) {
			return invalid()
		}
	case "runChecks":
		if v.Check == nil || v.Check.Machine != j.Runner || v.Check.ID != v.Execution || v.Check.Environment != h.machines[j.Runner].State.CheckEnvironment {
			return invalid()
		}
		scope, err := s.checkScope(j.Task, j.Feature)
		if err != nil {
			return invalid()
		}
		change.CheckKey = scope.key
		next.Plan.recordCheck(*v.Check, next.Tasks)
		if !b.permitsChecks(next, change, j.Runner) {
			return invalid()
		}
		if !allows(v.Check.Status) {
			status, msg = "failed", "Quality gate requires attention"
		}
	default:
		return invalid()
	}
	if validateBoard(next) != nil || len(encoded(next)) > 9<<20 {
		return invalid()
	}
	j.finish(status, msg)
	j.Checkpoint = nil
	j.Planning = nil
	j.RevisionInput = nil
	j.Version++
	tx, e := q.store.db.BeginTx(ctx, nil)
	if e != nil {
		return false, recordUnavailable
	}
	defer tx.Rollback()
	if e = q.put(ctx, tx, j.ID, j.Version, j); e != nil {
		return false, e
	}
	head, e := q.store.appendRevision(ctx, tx, home.State.ID, next, home.heads[j.Project].Revision, change, true)
	if e != nil {
		return false, e
	}
	if tx.Commit() != nil {
		return false, recordUnavailable
	}
	q.jobs[j.ID] = j
	home.remember(head)
	q.cache[j.Project] = cachedBoard{head.Revision, next}
	if home.State.Current.ID == j.Project {
		home.refreshing = true
	}
	return false, nil
}
func validPriority(p string) bool { return p == "P1" || p == "P2" || p == "P3" }
func validateDraft(s State, j dispatchJob, t *Task, checkpoint bool) error {
	orig := jobTask(s.Tasks, j.Task)
	if orig == nil || t == nil || encoded(orig.Brief) != encoded(t.Brief) || t.ID != orig.ID || t.Title != orig.Title || t.Criteria != orig.Criteria || t.Priority != orig.Priority || t.Output != orig.Output || t.File != orig.File || t.Order != orig.Order || t.ApprovedRevision != "" || !slices.Equal(t.DependsOn, orig.DependsOn) || len(t.Code) > 128<<10 {
		return invalidDraft
	}
	_, pins := s.Plan.contextFor(t.ID)
	steps := s.Plan.taskSteps(*t)
	if !validContinuation(s.Plan, orig, t, j) {
		return invalidDraft
	}
	if t.Escalated && (t.Brief == nil || t.Status != "blocked") {
		return invalidDraft
	}
	if t.Brief != nil {
		if t.Status == "blocked" && (len(t.Results) == 0 || t.Decision != t.Results[len(t.Results)-1].Text) {
			return invalidDraft
		}
		if orig.Status == "waiting" && len(t.Results) < len(orig.Results) || len(t.Decision) > 3200 || len(t.Results) > len(steps) || len(t.Results) == 0 && !checkpoint {
			return invalidDraft
		}
		if t.Status == "review" {
			completed := *t
			completed.Status = "waiting"
			if !reviewersSeparate(s.Plan, completed, nil) {
				return invalidDraft
			}
		}
	}
	if !sameInputs(pins, t.Inputs) || len(t.Results) > len(steps) || len(steps) == 0 {
		return invalidDraft
	}
	if checkpoint {
		if t.Status != "waiting" || len(t.Results) >= len(steps) {
			return invalidDraft
		}
	} else if t.Status == "review" {
		if len(t.Results) != len(steps) || !t.matchesReview(t.revision()) || t.Check == nil || t.Check.Revision != t.revision() {
			return invalidDraft
		}
	} else if t.Status != "blocked" {
		return invalidDraft
	}
	if j.Action.Checkout != nil {
		if t.Workspace == nil || encoded(t.Workspace.CheckoutRequest) != encoded(*j.Action.Checkout) || t.Workspace.Commit != j.Action.Snapshot.Commit {
			return invalidDraft
		}
		if t.Code != "" {
			if _, e := replayReplacements(*t, j.Action.Snapshot); e != nil {
				return e
			}
		}
	} else if t.Workspace != nil {
		return invalidDraft
	}
	return nil
}
