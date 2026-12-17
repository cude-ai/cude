package relay

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func historyFixture(id string) State {
	p := Project{ID: "first", Name: "Catalog"}
	return State{ID: id, Name: "Example", Version: 1, SupportsRecords: true, SupportsEvaluation: true, SupportsProjectStatus: true, Phase: "active", Plan: &Plan{ID: p.ID, Features: []Feature{verifiedFixture()}}, Projects: []Project{p}, Current: p, Tasks: []Task{approvedTask("one")}}
}

func TestImportValidation(t *testing.T) {
	s := historyFixture("runner")
	b := canonicalBoard(board{Plan: s.Plan, Tasks: s.Tasks}, s.Current)
	if err := validateBoard(b); err != nil {
		t.Fatal(err)
	}
	b.Tasks = append(b.Tasks, b.Tasks[0])
	if validateBoard(b) == nil {
		t.Fatal("duplicate id")
	}
	b.Tasks = b.Tasks[:1]
	b.Plan.Features[0].Links = map[string][]string{"github:1/22": {"other"}}
	if validateBoard(b) == nil {
		t.Fatal("unknown mapping")
	}
	b.Plan.Features = nil
	b.Plan.ID = "other"
	if validateBoard(b) == nil {
		t.Fatal("wrong project")
	}
}

func TestRecordPermitScope(t *testing.T) {
	h := newHub(directory(t))
	s := &recordStore{key: h.access.aead, org: "one"}
	m := &machine{State: historyFixture("runner")}
	a := Action{PlanID: "first", Op: "add"}
	if err := s.authorize(t.Context(), m, &a, localAdmin); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.permission(s.projectID("runner", "first"), a.RecordPermit); !ok {
		t.Fatal("valid permit")
	}
	for _, id := range []string{s.projectID("runner", "other"), s.projectID("other", "first")} {
		if _, ok := s.permission(id, a.RecordPermit); ok {
			t.Fatal("cross-project permit")
		}
	}
}

func isolatedRecords(t *testing.T) string {
	t.Helper()
	url := os.Getenv("CUDE_TEST_POSTGRES")
	if url == "" {
		t.Skip("Set CUDE_TEST_POSTGRES to a disposable PostgreSQL keyword DSN")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_cude_" + token(8)
	if _, err = db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("DROP SCHEMA " + schema + " CASCADE"); db.Close() })
	// Embedded single-session PostgreSQL can ignore startup settings. Set the
	// same path on this connection and verify a fresh connection before DDL.
	if _, err := db.Exec("SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	dsn := url + " search_path=" + schema
	probe, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	var current string
	if err := probe.QueryRow("SELECT current_schema()").Scan(&current); err != nil || current != schema {
		t.Fatal("test schema not isolated", err)
	}
	return dsn
}

func TestPostgresProjectHistory(t *testing.T) {
	dsn := isolatedRecords(t)
	dir := directory(t)
	open := func() *hub {
		h := newHub(dir)
		if e := openRecords(t.Context(), h, dsn); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { h.records.db.Close() })
		return h
	}
	h := open()
	key := token(32)
	if h.register(digest(key)) != nil {
		t.Fatal("registration")
	}
	st := historyFixture(digest(key)[:16])
	poll := func(h *hub) response {
		var r response
		if e := json.Unmarshal(apiCheck(t, h, "poll", key, st, 200).Body.Bytes(), &r); e != nil {
			t.Fatal(e)
		}
		return r
	}
	poll(h)
	poll(h)
	m := h.machines[st.ID]
	head := m.heads["first"]
	if head.Revision != 1 || head.Project.Stats.Completed != 1 {
		t.Fatal("initial import", m.RecordProblem)
	}
	a := Action{Machine: st.ID, PlanID: "first", Version: st.Version, Op: "verification", Choice: "strict"}
	apiCheck(t, h, "action", h.admin, a, 200)
	command := poll(h).Command
	if command == nil || command.RecordPermit == "" {
		t.Fatal("missing authorization")
	}
	st.RecordPermit = command.RecordPermit
	st.Version++
	st.Plan.Verification = "strict"
	poll(h)
	poll(h)
	if m.heads["first"].Revision != 2 {
		t.Fatal("duplicate revision", m.RecordProblem)
	}
	st.Plan.Verification = "autonomous"
	poll(h)
	if m.RecordProblem == "" || m.heads["first"].Revision != 2 {
		t.Fatal("replayed permit")
	}
	st.Plan.Verification = "strict"
	poll(h)
	if m.RecordProblem != "" {
		t.Fatal(m.RecordProblem)
	}
	st.Projects = append(st.Projects, Project{ID: "second", Name: "Catalog"})
	if poll(h).Fetch != "second" {
		t.Fatal("missing board not requested")
	}
	st.Transfer = &board{Project: st.Projects[1], Plan: &Plan{ID: "second"}}
	poll(h)
	st.Transfer = nil
	if m.heads["second"].ID == head.ID || m.heads["second"].Revision != 1 {
		t.Fatal("merged by name")
	}
	if err := h.records.db.Close(); err != nil {
		t.Fatal(err)
	}
	apiCheck(t, h, "action", h.admin, a, 503)
	restart := open()
	view := apiCheck(t, restart, "workspace", restart.admin, nil, 200).Body.String()
	if !strings.Contains(view, head.ID) || !strings.Contains(view, `"Online":false`) || strings.Contains(view, st.Tasks[0].Code) {
		t.Fatal("offline directory")
	}
	q := map[string]any{"Machine": st.ID, "Project": "first", "ID": head.ID}
	var page recordPage
	if err := json.Unmarshal(apiCheck(t, restart, "records", restart.admin, q, 200).Body.Bytes(), &page); err != nil || len(page.Entries) != 2 || page.Entries[0].Change.Actor != localAdmin || page.Entries[1].Change.Operation != "import" {
		t.Fatal("history", err, page)
	}
	var report projectMetrics
	if err := json.Unmarshal(apiCheck(t, restart, "metrics", restart.admin, q, 200).Body.Bytes(), &report); err != nil || report.Last != 2 || report.Utilization != nil {
		t.Fatal("metrics baseline", err)
	}
	apiCheck(t, restart, "metrics", key, q, http.StatusForbidden)
	q["Project"] = "second"
	apiCheck(t, restart, "metrics", restart.admin, q, 404)
	q["Project"] = "first"
	q["Revision"] = 1
	apiCheck(t, restart, "metrics", restart.admin, q, 400)
	detail := apiCheck(t, restart, "records", restart.admin, q, 200).Body.String()
	if !strings.Contains(detail, `"Current":1`) || strings.Contains(detail, "export const") {
		t.Fatal("history leaked code or lost verification")
	}
	q["Project"] = "second"
	apiCheck(t, restart, "records", restart.admin, q, 404)
	q["Project"] = "first"
	apiCheck(t, restart, "records", key, q, http.StatusForbidden)
	poll(restart)
	if restart.machines[st.ID].heads["first"].Revision != 2 {
		t.Fatal("reimport")
	}
	other := newHub(directory(t))
	if err := openRecords(t.Context(), other, dsn); !errors.Is(err, recordUnavailable) {
		t.Fatal("foreign organization")
	}
	if err := restart.revoke(st.ID); err != nil {
		t.Fatal(err)
	}
	apiCheck(t, restart, "records", restart.admin, q, 404)
	delete(q, "Revision")
	apiCheck(t, restart, "metrics", restart.admin, q, 404)
}

func TestPreserveLegacyBoards(t *testing.T) {
	r := runner{o: options{Dir: directory(t)}}
	st := historyFixture("demo")
	st.SupportsRecords = false
	r.state = st
	dir := filepath.Join(r.o.Dir, "projects", st.Current.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "board.json")
	if err := writePrivate(path, []byte("legacy data")); err != nil {
		t.Fatal(err)
	}
	if err := r.save(); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(r.stateFile(st.ID))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := r.initialize(st.ID); err != nil {
			t.Fatal(err)
		}
	}
	for path, expected := range map[string]string{path: "legacy data", r.stateFile(st.ID): string(original)} {
		b, err := os.ReadFile(path + ".pre-0.14")
		if err != nil || string(b) != expected {
			t.Fatal("missing or changed backup", err)
		}
	}
	if err := writePrivate(path, []byte("different")); err != nil {
		t.Fatal(err)
	}
	if r.backupLegacyBoards(st.ID, st, original) == nil {
		t.Fatal("backup overwritten")
	}
}
