package relay

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func scheduleFixture(t *testing.T) (*hub, State, string, string) {
	t.Helper()
	bin := t.TempDir()
	fake(t, bin, "codex", actor)
	t.Setenv("PATH", bin)
	h := newHub(directory(t))
	dsn := isolatedRecords(t)
	if e := openRecords(t.Context(), h, dsn); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { h.records.db.Close() })
	k := token(32)
	if e := h.register(digest(k)); e != nil {
		t.Fatal(e)
	}
	r := fixture(t)
	s := r.state
	s.ID = digest(k)[:16]
	s.Slots = 2
	s.Phase = "active"
	s.Engines = []Runtime{{Key: "codex", Installed: true}}
	s.Auth = map[string]Status{"codex": {Value: "ok"}}
	s.Current = Project{ID: "first", Name: "Test project"}
	s.Projects = []Project{s.Current}
	s.Plan = &Plan{ID: "first", Kind: "api"}
	s.Plan.pin(templates()[0])
	s.Tasks = []Task{{ID: "first", Priority: "P1", Title: "Write a guide", Output: "document", Status: "backlog"}, {ID: "second", Priority: "P2", Title: "Prepare a report", Output: "report", Status: "backlog"}, {ID: "third", Priority: "P3", Title: "Use first", Output: "document", DependsOn: []string{"first"}, Status: "backlog"}}
	s.Plan.Features = []Feature{{ID: "feature", Revision: 1, FeatureDraft: FeatureDraft{Title: "Documents", Criteria: "Check text", Priority: "P1", TaskIDs: []string{"first", "second", "third"}}}}
	apiCheck(t, h, "poll", k, s, 200)
	if m := h.machines[s.ID]; m.RecordProblem != "" || m.heads["first"].Revision != 1 {
		t.Fatal(m.RecordProblem)
	}
	p := defaultScheduling()
	p.Agents["developer"] = agentRule{Models: []string{"codex"}}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Policy: &p}, 200)
	return h, s, k, dsn
}
func approveFixture(t *testing.T, h *hub, s State) {
	t.Helper()
	a := Action{Op: "approvePlan", Machine: s.ID, Version: s.Version, PlanID: "first", FeatureID: "feature", PlanRevision: 1, CatalogVersion: h.catalog.Version}
	apiCheck(t, h, "action", h.admin, a, 200)
	apiCheck(t, h, "action", h.admin, a, 409)
}
func pullFixture(t *testing.T, h *hub, k string, p workPoll) workReply {
	t.Helper()
	var reply workReply
	if e := json.Unmarshal(apiCheck(t, h, "work", k, p, 200).Body.Bytes(), &reply); e != nil {
		t.Fatal(e)
	}
	return reply
}
func TestScheduledConcurrentResults(t *testing.T) {
	h, s, k, dsn := scheduleFixture(t)
	approveFixture(t, h, s)
	first := pullFixture(t, h, k, workPoll{Free: true}).Offer
	second := pullFixture(t, h, k, workPoll{Free: true}).Offer
	if first == nil || second == nil || first.Action.TaskID != "first" || second.Action.TaskID != "second" || pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("scheduling", h.jobsView(localAdmin, false).Jobs)
	}
	o := options{Dir: directory(t)}
	ctx := t.Context()
	ch := make(chan workReport, 2)
	for _, x := range []*jobOffer{first, second} {
		go func() { ch <- executeOffer(ctx, o, x, func(workReport) {}) }()
	}
	for range 2 {
		result := <-ch
		if result.Outcome != "succeeded" {
			t.Fatal(result.Outcome, result.Stage)
		}
		pullFixture(t, h, k, workPoll{Active: []workReport{result, result}})
		if h.schedule.jobs[result.ID].Status != "completed" {
			t.Fatal(h.schedule.jobs[result.ID].Reason)
		}
	}
	if n := h.machines[s.ID].heads["first"].Revision; n != 3 {
		t.Fatal("duplicate result", n)
	}
	var reply response
	if e := json.Unmarshal(apiCheck(t, h, "poll", k, s, 200).Body.Bytes(), &reply); e != nil || reply.Refresh == nil {
		t.Fatal("missing board refresh", e)
	}
	if reply.Refresh.Tasks[0].Status != "review" || reply.Refresh.Tasks[1].Status != "review" || reply.Refresh.Tasks[2].Status != "backlog" {
		t.Fatal("overwritten sibling")
	}
	s.Tasks = reply.Refresh.Tasks
	s.Plan = reply.Refresh.Plan
	s.Version++
	apiCheck(t, h, "poll", k, s, 200)
	if h.machines[s.ID].RecordProblem != "" {
		t.Fatal("board mismatch")
	}
	if pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("premature dependency")
	}
	a := Action{Op: "accept", PlanID: "first", TaskID: "first", Machine: s.ID, Version: s.Version, DraftRevision: s.Tasks[0].revision()}
	apiCheck(t, h, "action", h.admin, a, 200)
	a = *h.machines[s.ID].next
	s.Tasks[0].ApprovedRevision = s.Tasks[0].revision()
	s.Tasks[0].Status = "accepted"
	s.RecordPermit = a.RecordPermit
	s.Version++
	apiCheck(t, h, "poll", k, s, 200)
	third := pullFixture(t, h, k, workPoll{Free: true}).Offer
	if third == nil || third.Action.TaskID != "third" {
		t.Fatal("no dependency release", h.jobsView(localAdmin, false).Jobs)
	}
	restart := newHub(h.dir)
	if e := openRecords(ctx, restart, dsn); e != nil {
		t.Fatal(e)
	}
	defer restart.records.db.Close()
	if len(restart.schedule.jobs) != 3 || restart.schedule.jobs[third.ID].Lease != third.Lease || restart.schedule.policy.Version != 1 {
		t.Fatal("lost queue after restart")
	}
}
func TestScheduledPoolPolicy(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	second := token(32)
	h.register(digest(second))
	alt := s
	alt.ID = digest(second)[:16]
	alt.Current = Project{}
	alt.Projects = nil
	alt.Tasks = nil
	alt.Plan = nil
	alt.Phase = "choose"
	alt.Name = "Alternate"
	apiCheck(t, h, "poll", second, alt, 200)
	p := copyJSON(h.schedule.policy)
	p.Runners[alt.ID] = runnerRule{Groups: []string{"docs", "general"}}
	p.Projects["first"] = projectRule{Selection: "group", Target: "docs"}
	p.Connections["shared"] = connectionRule{Provider: "codex", Runners: []string{s.ID, alt.ID}, Limit: 1}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Version: p.Version, Policy: &p}, 200)
	approveFixture(t, h, s)
	if pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("project pin")
	}
	x := pullFixture(t, h, second, workPoll{Free: true}).Offer
	if x == nil || x.Action.Machine != alt.ID || x.State.Path != "" {
		t.Fatal("cross-runner placement")
	}
	if pullFixture(t, h, second, workPoll{Free: true}).Offer != nil {
		t.Fatal("capacity overflow")
	}
	v := workReport{ID: x.ID, Lease: x.Lease}
	pullFixture(t, h, k, workPoll{Active: []workReport{v}})
	j := h.schedule.jobs[x.ID]
	j.Progress = time.Now().Add(-16 * time.Minute)
	j.Until = time.Now().Add(65 * time.Second)
	h.schedule.jobs[x.ID] = j
	pullFixture(t, h, second, workPoll{Active: []workReport{v}})
	if !strings.HasPrefix(h.schedule.jobs[x.ID].Reason, "No progress") {
		t.Fatal("missing progress warning")
	}
	v.Stage = "Review"
	pullFixture(t, h, second, workPoll{Active: []workReport{v}})
	j = h.schedule.jobs[x.ID]
	if strings.HasPrefix(j.Reason, "No progress") || j.Stage != "Review" {
		t.Fatal("stale progress warning")
	}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "cancel", ID: j.ID, Version: j.Version}, 200)
	if len(pullFixture(t, h, second, workPoll{Active: []workReport{v}}).Keep) > 0 {
		t.Fatal("cancel not delivered")
	}
	v.Outcome = "succeeded"
	pullFixture(t, h, second, workPoll{Active: []workReport{v}})
	if h.schedule.jobs[x.ID].Status != "canceled" || h.machines[s.ID].heads["first"].Revision != 1 {
		t.Fatal("late write")
	}
	x = pullFixture(t, h, second, workPoll{Free: true}).Offer
	if x == nil {
		t.Fatal("slot not released")
	}
	pullFixture(t, h, second, workPoll{Active: []workReport{{ID: x.ID, Lease: x.Lease, Outcome: "quota", Provider: "codex"}}})
	if pullFixture(t, h, second, workPoll{Free: true}).Offer != nil {
		t.Fatal("group cooldown ignored")
	}
	if strings.Contains(apiCheck(t, h, "jobs", h.admin, scheduleRequest{}, 200).Body.String(), x.Lease) {
		t.Fatal("lease disclosed")
	}
}
func TestScheduledReportBudget(t *testing.T) {
	v := workReport{ID: "first", Lease: "lease", Stage: "checking", Outcome: "succeeded", Task: &Task{Code: "result"}}
	budget := len(encoded(v))
	if boundedReport(v, &budget).Outcome != "succeeded" || budget != 0 {
		t.Fatal("result missing")
	}
	if r := boundedReport(v, &budget); r.ID != v.ID || r.Stage != v.Stage || r.Outcome != "" || r.Task != nil {
		t.Fatal("expected heartbeat for deferred report")
	}
	v.Task.Code = strings.Repeat("x", 9<<20)
	budget = 9 << 20
	if r := boundedReport(v, &budget); r.Outcome != "oversized" || r.Task != nil || budget != 9<<20 {
		t.Fatal("oversized result blocked the poll")
	}
}
func TestScheduledWorkerLoop(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	approveFixture(t, h, s)
	ts := httptest.NewServer(h.handler())
	defer ts.Close()
	pool := startWorkers(t.Context(), k, options{Dir: directory(t), Hub: ts.URL}, s.ID, 2)
	defer pool.stop()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		rev := h.machines[s.ID].heads["first"].Revision
		h.mu.Unlock()
		if rev == 3 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("worker did not return both drafts")
}
func TestSchedulerOrderingAndConflict(t *testing.T) {
	now := time.Now()
	q := scheduler{jobs: map[string]dispatchJob{}}
	rows := make([]dispatchJob, 10000)
	for i := range rows {
		rows[i].ID = fmt.Sprint(i)
		rows[i].Project = fmt.Sprint(i % 100)
		rows[i].Priority = "P2"
		rows[i].Created = now
	}
	rows[212].Priority = "P3"
	rows[212].Created = now.Add(-40 * time.Minute)
	orderJobs(rows, q.reservations(), now)
	if rows[0].ID != "212" {
		t.Fatal("aging")
	}
	a, b := rows[1], rows[2]
	a.Kind = "task"
	b.Kind = "task"
	a.Action.Checkout = &CheckoutRequest{Repository: "github:1", Paths: []string{"a.go"}}
	b.Action.Checkout = &CheckoutRequest{Repository: "github:1", Paths: []string{"b.go"}}
	if jobConflict(a, b) {
		t.Fatal("independent files")
	}
	b.Action.Checkout.Paths = []string{"a.go"}
	if !jobConflict(a, b) {
		t.Fatal("shared file")
	}
	a.Action.Checkout.Paths = []string{"migrations/01.sql"}
	b.Action.Checkout.Paths = []string{"migrations/02.sql"}
	if !jobConflict(a, b) {
		t.Fatal("migration order")
	}
	b.Action.Checkout.Repository = "gitlab:1"
	if jobConflict(a, b) {
		t.Fatal("different repositories")
	}
}
func TestSchedulerRetention(t *testing.T) {
	o := options{Dir: directory(t)}
	root, _ := privateRoot(o.Dir, "dependency-cache")
	temp, _ := privateRoot(root, digest("owned"))
	foreign := filepath.Join(root, "unrelated")
	os.Mkdir(foreign, 0700)
	pruneOwnedData(o, defaultScheduling().Days, time.Now().Add(31*24*time.Hour))
	if _, e := os.Stat(temp); !os.IsNotExist(e) {
		t.Fatal("cache retained")
	}
	if _, e := os.Stat(foreign); e != nil {
		t.Fatal("unexpected removal")
	}
}

func TestScheduledLeaseAndStaleResults(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	approveFixture(t, h, s)
	first := pullFixture(t, h, k, workPoll{Free: true}).Offer
	if first == nil {
		t.Fatal("missing lease")
	}
	q := h.schedule
	initial := q.jobs[first.ID]
	now := initial.Until.Add(time.Second)
	if err := q.sweep(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	retry := q.jobs[first.ID]
	if retry.Status != "waiting" || retry.Failures != 1 || retry.RetryAt.Before(now.Add(15*time.Second)) {
		t.Fatal("unsafe immediate replay")
	}
	if err := q.save(t.Context(), initial); err == nil {
		t.Fatal("stale transaction")
	}
	m := h.machines[s.ID]
	m.seen = retry.RetryAt
	next, e := h.claim(t.Context(), s.ID, nil, retry.RetryAt)
	if e != nil || next == nil || next.ID != first.ID || next.Lease == first.Lease {
		t.Fatal("reassignment", e)
	}
	pullFixture(t, h, k, workPoll{Active: []workReport{{ID: first.ID, Lease: first.Lease, Outcome: "succeeded"}}})
	if q.jobs[first.ID].Lease != next.Lease {
		t.Fatal("stale delivery consumed a new attempt")
	}
	b, err := q.latest(t.Context(), m, "first")
	if err != nil {
		t.Fatal(err)
	}
	updated := copyJSON(b)
	updated.Tasks[0].Criteria = "New requirements"
	head, err := q.store.append(t.Context(), s.ID, updated, 1, recordChange{Operation: "edit", Actor: localAdmin})
	if err != nil {
		t.Fatal(err)
	}
	m.remember(head)
	v := workReport{ID: next.ID, Lease: next.Lease, Outcome: "succeeded"}
	pullFixture(t, h, k, workPoll{Active: []workReport{v}})
	if q.jobs[first.ID].Status != "stale" || m.heads["first"].Revision != 2 {
		t.Fatal("stale plan result committed")
	}
	var affected, other dispatchJob
	for _, job := range q.jobs {
		if job.Task == "second" {
			other = job
		}
		if job.Task == "third" {
			affected = job
		}
	}
	if jobScope(updated, other.Action) != other.Scope || jobScope(updated, affected.Action) == affected.Scope {
		t.Fatal("affected scope invalidation")
	}
}
func TestScheduledManualAndInbox(t *testing.T) {
	h, s, k, _ := scheduleFixture(t)
	q := h.schedule
	p := copyJSON(q.policy)
	p.Projects[s.Current.ID] = projectRule{Mode: "manual"}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "policy", Policy: &p, Version: p.Version}, 200)
	approveFixture(t, h, s)
	if pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("manual mode")
	}
	data := h.jobsView(localAdmin, true)
	if len(data.Notices) != 3 {
		t.Fatal("missing held notification")
	}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "readAll"}, 200)
	if !h.jobsView(localAdmin, false).Notices[0].Read || h.jobsView(Actor{ID: "different"}, false).Notices[0].Read {
		t.Fatal("read state crossed users")
	}
	var job jobSummary
	for _, j := range data.Jobs {
		if j.Task == "first" {
			job = j
		}
	}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "start", ID: job.ID, Version: job.Version}, 200)
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "start", ID: job.ID, Version: job.Version}, 409)
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "pause", Version: q.policy.Version}, 200)
	if pullFixture(t, h, k, workPoll{Free: true}).Offer != nil {
		t.Fatal("paused dispatch")
	}
	apiCheck(t, h, "jobs", h.admin, scheduleRequest{Op: "resume", Version: q.policy.Version}, 200)
	if pullFixture(t, h, k, workPoll{Free: true}).Offer == nil {
		t.Fatal("resume")
	}
	ts := httptest.NewServer(h.handler())
	defer ts.Close()
	var out strings.Builder
	if e := jobsCLI([]string{"--hub", ts.URL}, strings.NewReader(h.admin), &out); e != nil || !strings.Contains(out.String(), job.ID) || strings.Contains(out.String(), "Lease") {
		t.Fatal("CLI status", e)
	}
	for _, scope := range []string{"read", "work", "manage"} {
		grant := mintMCP(t, h, scope)
		list := rpc(t, h.handler(), grant.Secret, "", "tools/list", fields{}, 200)
		if !strings.Contains(list, "cude_jobs") || strings.Contains(list, "cude_drain_runner") != (scope == "manage") || strings.Contains(list, "cude_retry_job") != (scope != "read") {
			t.Fatal("MCP scope", scope)
		}
	}
}
func TestScheduledRepositoryChecks(t *testing.T) {
	r, a, _ := checkFixture(t)
	h := newHub(directory(t))
	if err := openRecords(t.Context(), h, isolatedRecords(t)); err != nil {
		t.Fatal(err)
	}
	defer h.records.db.Close()
	k := token(32)
	h.register(digest(k))
	s := r.state
	s.ID = digest(k)[:16]
	s.Slots = 3
	s.Capabilities = runnerCapabilities(r.o)
	s.CheckEnvironment = checkEnvironment()
	apiCheck(t, h, "poll", k, s, 200)
	m := h.machines[s.ID]
	a.Machine = s.ID
	a.PlanID = s.Current.ID
	a.Version = s.Version
	a.CatalogVersion = h.catalog.Version
	if err := h.enqueue(t.Context(), m, a, localAdmin); err != nil {
		t.Fatal(err, m.RecordProblem)
	}
	x, e := h.claim(t.Context(), s.ID, a.Sources, time.Now())
	if e != nil || x == nil {
		t.Fatal("missing check", e)
	}
	v := executeOffer(t.Context(), r.o, copyJSON(x), func(workReport) {})
	if v.Outcome != "succeeded" || v.Check == nil || v.Check.Status != "passed" {
		t.Fatal("check outcome", v.Outcome, v.Check)
	}
	if _, err := h.report(t.Context(), h.schedule.jobs[x.ID], v, a.Sources, time.Now()); err != nil {
		t.Fatal(err)
	}
	latest, err := h.schedule.latest(t.Context(), m, a.PlanID)
	if err != nil || len(latest.Plan.Verifications) != 1 || h.schedule.jobs[x.ID].Status != "completed" {
		t.Fatal("missing evidence", err, h.schedule.jobs[x.ID].Reason)
	}
}
func TestScheduledCapacitySimulation(t *testing.T) {
	h := newHub(directory(t))
	q := &scheduler{policy: defaultScheduling(), jobs: map[string]dispatchJob{}}
	h.schedule = q
	q.policy.Agents["developer"] = agentRule{Models: []string{"codex"}}
	now := time.Now()
	plan := &Plan{ID: "first"}
	plan.pin(templates()[0])
	state := State{Phase: "active", Plan: plan, Models: defaults(), Slots: 5, Engines: []Runtime{{Installed: true, Key: "codex"}}, Auth: map[string]Status{"codex": {Value: "ok"}}, Tasks: []Task{{ID: "task", Status: "backlog", Title: "Test", Priority: "P2"}}}
	for i := range 100 {
		w := state
		w.ID = fmt.Sprintf("worker-%03d", i)
		h.machines[w.ID] = &machine{State: w, seen: now}
	}
	rows := make([]dispatchJob, 10000)
	for i := range rows {
		rows[i] = dispatchJob{jobSummary: jobSummary{ID: fmt.Sprint(i), Kind: "task", Priority: "P2", Project: fmt.Sprint(i % 100), Created: now}, Action: Action{Op: "task", TaskID: "task"}}
	}
	usage := q.reservations()
	orderJobs(rows, usage, now)
	var samples []time.Duration
	for i, j := range rows[:501] {
		choice, _ := h.place(j, state, usage, now)
		if i == 500 {
			if choice.id != "" {
				t.Fatal("slot oversubscription")
			}
			break
		}
		if choice.id == "" {
			t.Fatal("capacity lost", i)
		}
		usage.used[choice.id]++
		samples = append(samples, time.Since(now))
	}
	for id := range h.machines {
		if usage.used[id] != 5 {
			t.Fatal("capacity skew")
		}
	}
	t.Logf("In-memory scheduling only. 10,000 jobs, 100 Runners, 500 assignments, p95 elapsed %v", samples[474])
}
