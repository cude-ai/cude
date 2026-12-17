package relay

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sampleExecution(t *testing.T, data, runnerID, project string) executionRecord {
	t.Helper()
	r := runner{o: options{Dir: data}, state: State{ID: runnerID, Plan: &Plan{ID: project}}}
	x, e := r.beginExecution(Action{Op: "task", TaskID: "same"})
	if e != nil {
		t.Fatal(e)
	}
	zero := int64(0)
	x.Attempts = []agentAttempt{{ID: token(8), Agent: "developer", Revision: 2, Model: "codex", Engine: "codex", Started: x.Started, Ended: &x.Started, Outcome: "succeeded", Cleanup: "removed", CPU: &zero}}
	if err := x.finish("review"); err != nil {
		t.Fatal(err)
	}
	return x.executionRecord
}

func TestWebExecutionPage(t *testing.T) {
	data := directory(t)
	q := executionQuery{Machine: "runner", Project: "project"}
	sampleExecution(t, data, "other", q.Project)
	sampleExecution(t, data, q.Machine, "second")
	first := sampleExecution(t, data, q.Machine, q.Project)
	for i := 0; i < executionPageSize; i++ {
		sampleExecution(t, data, q.Machine, q.Project)
	}
	p := q.page(t.Context(), data)
	if p == nil || p.Partial || !p.More || len(p.Runs) != executionPageSize || p.Runs[0].Attempts[0].CPU == nil || *p.Runs[0].Attempts[0].CPU != 0 || p.Runs[0].Attempts[0].RSS != nil {
		t.Fatal("page or measurement boundaries")
	}
	q.Before = p.Runs[len(p.Runs)-1].ID
	p = q.page(t.Context(), data)
	if len(p.Runs) != 1 || p.More || p.Runs[0].ID != first.ID {
		t.Fatal("cursor crossed a boundary")
	}
	q.Run = first.ID
	if q.valid() {
		t.Fatal("mixed query")
	}
	q.Before = ""
	raw := encoded(first)
	file := filepath.Join(data, "executions", first.ID+".json")
	if writePrivate(file, []byte(`{"Prompt":"private-text",`+raw[1:])) != nil {
		t.Fatal("fixture")
	}
	if p = q.page(t.Context(), data); len(p.Runs) != 1 || strings.Contains(encoded(p), "private-text") {
		t.Fatal("unknown field leaked")
	}
	first.Attempts[0].Model = "/private/clone"
	if writePrivate(file, []byte(encoded(first))) != nil {
		t.Fatal("fixture")
	}
	if p = q.page(t.Context(), data); len(p.Runs) != 0 || !p.Partial || strings.Contains(encoded(p), "private") {
		t.Fatal("unexpected value leaked")
	}
	q.Run = "../invalid"
	if q.valid() {
		t.Fatal("non-identifier accepted")
	}
}

func TestWebExecutionAccess(t *testing.T) {
	h := newHub(directory(t))
	handler := h.handler()
	send := func(ctx context.Context, route, key string, in any) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, "POST", "/api/"+route, strings.NewReader(encoded(in)))
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	key, other := token(32), token(32)
	for _, k := range []string{key, other} {
		if h.register(digest(k)) != nil {
			t.Fatal("register")
		}
	}
	id := digest(key)[:16]
	s := State{ID: id, Name: "test", Projects: []Project{{ID: "project"}}, Busy: "Existing task"}
	ctx := t.Context()
	q := executionQuery{Machine: id, Project: "project"}
	if send(ctx, "poll", key, s).Code != 200 || send(ctx, "executions", h.admin, q).Code != 404 {
		t.Fatal("sharing by default")
	}
	s.ShareExecutions = true
	if send(ctx, "poll", key, s).Code != 200 {
		t.Fatal("poll")
	}
	if send(ctx, "executions", "", q).Code != 401 || send(ctx, "executions", key, q).Code != 403 ||
		send(ctx, "executions", h.admin, executionQuery{Machine: id, Project: "not-registered"}).Code != 404 ||
		send(ctx, "executions", h.admin, executionQuery{Machine: id, Project: "project", Run: "../../bad"}).Code != 400 {
		t.Fatal("authentication or scope")
	}
	read := func(parent context.Context) (executionRead, chan *httptest.ResponseRecorder) {
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- send(parent, "executions", h.admin, q) }()
		for i := 0; i < 200; i++ {
			var answer response
			if json.Unmarshal(send(ctx, "poll", key, s).Body.Bytes(), &answer) != nil || answer.Command != nil || answer.Cancel {
				t.Fatal("read changed job")
			}
			if len(answer.ReadExecutions) == 1 {
				return answer.ReadExecutions[0], result
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("no read received")
		return executionRead{}, nil
	}
	r, result := read(ctx)
	x := sampleExecution(t, directory(t), id, q.Project)
	v := executionReply{r.Ticket, &executionPage{Runs: []executionRecord{x}}}
	if send(ctx, "execution-report", other, v).Code != 403 || send(ctx, "execution-report", h.admin, v).Code != 403 {
		t.Fatal("wrong Runner accepted")
	}
	v.Page.Runs[0].Project = "second"
	if send(ctx, "execution-report", key, v).Code != 400 {
		t.Fatal("wrong project accepted")
	}
	v.Page.Runs[0].Project = q.Project
	if send(ctx, "execution-report", key, v).Code != 200 || send(ctx, "execution-report", key, v).Code != 404 {
		t.Fatal("ticket replay")
	}
	rec := <-result
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), x.ID) || strings.Contains(rec.Body.String(), r.Ticket) {
		t.Fatal("read failed")
	}
	if w := send(ctx, "workspace", h.admin, nil); w.Code != 200 || strings.Contains(w.Body.String(), x.ID) {
		t.Fatal("workspace leak")
	}
	sub, cancel := context.WithCancel(ctx)
	r, result = read(sub)
	cancel()
	if (<-result).Code != 504 {
		t.Fatal("canceled read")
	}
	v.Ticket = r.Ticket
	if send(ctx, "execution-report", key, v).Code != 404 {
		t.Fatal("late reply")
	}
	_, result = read(ctx)
	s.ShareExecutions = false
	if send(ctx, "poll", key, s).Code != 200 || (<-result).Code != 503 {
		t.Fatal("opt out did not stop pending read")
	}
	if h.machines[id].State.Busy != "Existing task" || len(h.machines[id].readers) != 0 {
		t.Fatal("pending reader changed task")
	}
}

func TestExecutionReadNeverFollowsSessionLink(t *testing.T) {
	data := directory(t)
	x := sampleExecution(t, data, "runner", "project")
	root := filepath.Join(data, "executions")
	if os.Rename(root, root+"-moved") != nil || os.Symlink(root+"-moved", root) != nil {
		t.Fatal("setup")
	}
	q := executionQuery{Machine: x.Runner, Project: x.Project}
	if q.page(t.Context(), data) != nil {
		t.Fatal("unexpected symlink read")
	}
}

func checkExecutionBrowser(t *testing.T, data, root, key, machine, project, first string) {
	t.Helper()
	for i := 0; i < executionPageSize; i++ {
		sampleExecution(t, data, machine, project)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../../scripts/test-execution-browser.cjs")
	cmd.Stdin = strings.NewReader(encoded(map[string]string{"root": root, "admin": key, "project": machine + "~" + project, "first": first}))
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("execution browser: %s", output)
	}
	t.Log(string(output))
}
