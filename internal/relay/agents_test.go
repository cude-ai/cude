package relay

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testWorkspace(t *testing.T) *hub {
	t.Helper()
	h := newHub(directory(t))
	for _, name := range []string{"east", "west"} {
		state := State{ID: name, Name: name, Models: defaults(), Auth: map[string]Status{"codex": {Value: "ok"}}, Engines: []Runtime{{Key: "codex", Installed: true}}, SupportsAgents: true, SupportsWorkflows: true}
		h.machines[name] = &machine{State: state, seen: time.Now()}
	}
	return h
}

func applyChange(t *testing.T, h *hub, change AgentChange) {
	t.Helper()
	version := h.catalog.Version
	change.Version = version
	if err := h.changeAgent(change); err != nil || h.catalog.Version != version+1 {
		t.Fatalf("%s failed: %v", change.Op, err)
	}
}

func assertRejected(t *testing.T, h *hub, change AgentChange) {
	t.Helper()
	change.Version = h.catalog.Version
	before := encoded(h.catalog)
	if h.changeAgent(change) == nil || encoded(h.catalog) != before {
		t.Fatalf("Invalid %s changed the catalog", change.Op)
	}
}

func TestGlobalSpecIsSharedAndMachineModelsAreIndependent(t *testing.T) {
	h := testWorkspace(t)
	const role = "Product Owner"
	for machineName, id := range map[string]string{"east": "gpt55-high", "west": "gpt53-medium"} {
		change := AgentChange{Op: "assign", AgentID: "product-owner", Machine: machineName}
		applyChange(t, h, change)
		a := Action{Op: "planTasks", CatalogVersion: h.catalog.Version}
		if err := h.catalog.prepare(h.machines[machineName].State, &a); err == nil {
			t.Fatal("Unconfigured assignment was allowed to run")
		}
		change.Op = "configure"
		change.Profiles = runFor(role, id).Profiles
		applyChange(t, h, change)
	}
	first := Action{Op: "planTasks", CatalogVersion: h.catalog.Version}
	if err := h.catalog.prepare(h.machines["east"].State, &first); err != nil {
		t.Fatal(err)
	}
	_, spec := h.catalog.find("product-owner")
	spec.Instructions = "Keep every task independently testable."
	applyChange(t, h, AgentChange{Op: "update", AgentID: spec.ID, Spec: spec})
	if len(first.Runs) != 1 || first.Runs[role].Spec.Revision != 1 || first.Runs[role].Spec.Instructions == spec.Instructions {
		t.Fatal("The dispatched run changed")
	}
	reloaded := newHub(h.dir)
	if reloaded.catalogErr != nil || encoded(reloaded.catalog) != encoded(h.catalog) {
		t.Fatal("Hub failed to restore saved specs and profiles")
	}
	for machineName, id := range map[string]string{"east": "gpt55-high", "west": "gpt53-medium"} {
		a := Action{Op: "planTasks", CatalogVersion: h.catalog.Version}
		if err := reloaded.catalog.prepare(h.machines[machineName].State, &a); err != nil {
			t.Fatal(err)
		}
		run := a.Runs[role]
		if run.Spec.Revision != 2 || run.Spec.Instructions != spec.Instructions || len(run.Profiles) != 1 || run.Profiles[0].ID != id {
			t.Fatal("Machine configuration leaked or the global spec was not applied")
		}
	}
	delete(h.machines, "east")
	applyChange(t, h, AgentChange{Op: "unassign", AgentID: spec.ID, Machine: "east"})
	if len(h.catalog.Assignments) != 1 || h.catalog.Assignments[0].Machine != "west" || len(h.catalog.Agents) != 4 {
		t.Fatal("Unassign affected another machine or a global spec")
	}
}

func TestAssignmentValidationAndSpecConflicts(t *testing.T) {
	h := testWorkspace(t)
	_, spec := h.catalog.find("product-owner")
	spec.Name = "Release owner"
	applyChange(t, h, AgentChange{Op: "create", Spec: spec})
	extra := h.catalog.Agents[len(h.catalog.Agents)-1]
	if extra.ID == spec.ID || extra.Revision != 1 {
		t.Fatal("Missing new agent identity")
	}
	assertRejected(t, h, AgentChange{Op: "create", Spec: extra})
	change := AgentChange{Op: "assign", Machine: "east", AgentID: "product-owner"}
	if !errors.Is(h.changeAgent(change), versionConflict) {
		t.Fatal("Stale catalog accepted")
	}
	m := h.machines["east"]
	m.seen = time.Now().Add(-1 * time.Minute)
	assertRejected(t, h, change)
	m.seen = time.Now()
	m.State.SupportsAgents = false
	assertRejected(t, h, change)
	m.State.SupportsAgents = true
	m.State.Busy = "Reviewing"
	assertRejected(t, h, change)
	m.State.Busy = ""
	change.Profiles = runFor(spec.ID, "codex").Profiles
	assertRejected(t, h, change)
	change.Profiles = nil
	applyChange(t, h, change)
	applyChange(t, h, AgentChange{Op: "assign", Machine: "east", AgentID: extra.ID})
	assertRejected(t, h, AgentChange{Op: "assign", Machine: "east", AgentID: extra.ID})
	assertRejected(t, h, AgentChange{Op: "assign", Machine: "east", AgentID: "product-owner"})
	extra.Role = "Planner"
	assertRejected(t, h, AgentChange{Op: "update", AgentID: extra.ID, Spec: extra})
	change.Op = "configure"
	for _, ids := range [][]string{{}, {"codex", "codex"}, {"claude"}, {"codex", "gpt55-high", "gpt53-medium", "gemini"}} {
		change.Profiles = runFor(spec.ID, ids...).Profiles
		assertRejected(t, h, change)
	}
	profile := runFor(spec.ID, "gpt55-high").Profiles[0]
	change.Profiles = []Model{profile}
	change.Profiles[0].Name = "foreign"
	assertRejected(t, h, change)
	change.Profiles[0] = profile
	m.State.Auth["codex"] = Status{Value: "login"}
	assertRejected(t, h, change)
	m.State.Auth["codex"] = Status{Value: "ok"}
	applyChange(t, h, change)
	for _, a := range []Action{{Op: "route"}, {Op: "planTasks", Runs: AgentRuns{}, CatalogVersion: h.catalog.Version}, {Op: "planTasks", CatalogVersion: 1}} {
		if h.catalog.prepare(m.State, &a) == nil {
			t.Fatal("Catalog bypass was allowed")
		}
	}
	m.State.Models = nil
	a := Action{Op: "planTasks", CatalogVersion: h.catalog.Version}
	if h.catalog.prepare(m.State, &a) == nil {
		t.Fatal("Removed model was allowed to run")
	}
}

func TestSpecGuidesModelInvocation(t *testing.T) {
	r := fixture(t)
	bin := t.TempDir()
	fake(t, bin, "codex", `if test "$1" = login; then echo "Logged in using ChatGPT"; exit 0; fi
prompt=$(/bin/cat)
case "$prompt" in
 *'Only target mobile search.'*'Use plain language.'*'A testable story.'*'Controller task: Draft task suggestions'*) printf '%s' '{"items":[{"title":"Search","criteria":"Query filters item list","priority":"P2"}]}' ;;
 *) exit 5 ;;
esac`)
	t.Setenv("PATH", bin)
	r.state.Plan = templatePlan("api")
	r.state.Phase = "active"
	r.state.Path = t.TempDir()
	must(t, r, Action{Op: "refresh"})
	run := runFor("Product Owner", "gpt55-high")
	run.Spec.Purpose = "Only target mobile search."
	run.Spec.Instructions = "Use plain language."
	run.Spec.Output = "A testable story."
	must(t, r, Action{Op: "planTasks", Text: "Find items", Runs: AgentRuns{"Product Owner": run}})
	if len(r.state.Ideas) != 1 || r.runs != nil {
		t.Fatal("Spec missing or run was retained")
	}
	clean(t, r)
}

func TestCatalogFailsClosedAndRejectsFailedWrites(t *testing.T) {
	h := testWorkspace(t)
	path := filepath.Join(h.dir, "agent-catalog.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := newHub(h.dir).catalogErr; err == nil || !strings.Contains(err.Error(), "Restore") {
		t.Fatal("Invalid catalog ignored")
	}
	h.dir = path
	assertRejected(t, h, AgentChange{Op: "assign", Machine: "west", AgentID: "architect"})
}

func TestCatalogEndpointIsolationAndDispatch(t *testing.T) {
	h := testWorkspace(t)
	srv := httptest.NewServer(h.handler())
	defer srv.Close()
	key := token(32)
	hash := digest(key)
	if err := h.register(hash); err != nil {
		t.Fatal(err)
	}
	s := h.machines["east"].State
	s.ID = hash[:16]
	s.Version = 10
	ctx := context.Background()
	var reply response
	if err := post(ctx, srv.URL, "poll", key, s, &reply); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"agents", "workspace"} {
		var result any
		if post(ctx, srv.URL, endpoint, key, AgentChange{Op: "assign", Version: 1, Machine: s.ID, AgentID: "product-owner"}, &result) == nil {
			t.Fatal("Machine key granted administrator access")
		}
	}
	var work struct {
		Catalog  AgentCatalog
		Machines []machine
	}
	if err := post(ctx, srv.URL, "workspace", h.admin, nil, &work); err != nil || work.Catalog.Version != 1 || len(work.Machines) != 3 {
		t.Fatal(err)
	}
	for _, id := range []string{"product-owner", "architect"} {
		for _, op := range []string{"assign", "configure"} {
			change := AgentChange{Version: work.Catalog.Version, Machine: s.ID, AgentID: id, Op: op}
			if op == "configure" {
				change.Profiles = runFor("Product Owner", "gpt55-high").Profiles
			}
			if err := post(ctx, srv.URL, "agents", h.admin, change, &work.Catalog); err != nil {
				t.Fatal(err)
			}
		}
	}
	var ok bool
	a := Action{Machine: s.ID, Op: "planTasks", Version: s.Version, CatalogVersion: work.Catalog.Version, Text: "Improve search"}
	if err := post(ctx, srv.URL, "action", h.admin, a, &ok); err != nil || !ok {
		t.Fatal(err)
	}
	if err := post(ctx, srv.URL, "poll", key, s, &reply); err != nil || reply.Command == nil || len(reply.Command.Runs) != 1 || reply.Command.Runs["Product Owner"].Spec.ID != "product-owner" {
		t.Fatal("Dispatched unrelated or missing agent data")
	}
}

func TestSetupAndRemainingTaskAssignments(t *testing.T) {
	h := testWorkspace(t)
	s := h.machines["east"].State
	setup := Action{Op: "install", CatalogVersion: 1}
	if err := h.catalog.prepare(s, &setup); err != nil || len(setup.Runs) != 0 {
		t.Fatal("Local setup should not use an unassigned model")
	}
	for _, id := range []string{"setup", "explore"} {
		assertRejected(t, h, AgentChange{Op: "assign", AgentID: id, Machine: "east"})
	}
	s.Plan = templatePlan("api")
	s.Tasks = []Task{{ID: "test", Status: "waiting", Results: []Result{{Role: "Developer"}}}}
	applyChange(t, h, AgentChange{Op: "assign", AgentID: "reviewer", Machine: "east"})
	applyChange(t, h, AgentChange{Op: "configure", AgentID: "reviewer", Machine: "east", Profiles: runFor("Reviewer", "codex").Profiles})
	resume := Action{Op: "task", TaskID: "test", CatalogVersion: h.catalog.Version}
	if err := h.catalog.prepare(s, &resume); err != nil || len(resume.Runs) != 1 || resume.Runs[s.Plan.Roles[1]].Spec.ID != "reviewer" {
		t.Fatal("Resuming should only require the remaining role")
	}
}
