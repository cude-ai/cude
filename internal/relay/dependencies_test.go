package relay

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestTaskPrerequisites(t *testing.T) {
	s := historyFixture("runner")
	s.SupportsDependencies = true
	s.Tasks = append(s.Tasks, Task{ID: "two", Status: "backlog", DependsOn: []string{"one"}}, Task{ID: "three", Status: "backlog", DependsOn: []string{"two"}})
	check := func(id string, expected bool) {
		t.Helper()
		err := s.validateProjectAction(Action{Op: "task", TaskID: id, PlanID: "first"})
		if (err == nil) != expected {
			t.Fatalf("unexpected eligibility for %s: %v", id, err)
		}
	}
	check("two", true)
	check("three", false)
	s.Tasks[0].Code += " "
	check("two", false)
	s.Tasks[0] = approvedTask("one")
	s.Tasks[0].Check.Status = "fail"
	check("two", false)
	for _, ids := range [][]string{{"one", "one"}, {"two"}, {"three"}, {"another-project"}} {
		if !errors.Is(s.validateProjectAction(Action{Op: "edit", TaskID: "two", DependsOn: ids}), invalidDependency) {
			t.Fatal(ids)
		}
	}
	var cleared Action
	if err := json.Unmarshal([]byte(encoded(Action{Op: "edit", TaskID: "two", DependsOn: []string{}})), &cleared); err != nil || cleared.DependsOn == nil || s.validateProjectAction(cleared) != nil {
		t.Fatal("cannot clear dependencies")
	}
	stale := approvedTask("one")
	stale.DependsOn = []string{"two"}
	if dependencyReady(stale) {
		t.Fatal("approval survived a changed prerequisite")
	}
}

func TestPostgresIndependentSlots(t *testing.T) {
	h := newHub(directory(t))
	if err := openRecords(t.Context(), h, isolatedRecords(t)); err != nil {
		t.Fatal(err)
	}
	s := h.records
	defer s.db.Close()
	ctx := t.Context()
	lease := func(m *machine) recordPermit {
		t.Helper()
		a := Action{Op: "task", PlanID: m.State.Current.ID, TaskID: "two"}
		if err := s.authorize(ctx, m, &a, localAdmin); err != nil {
			t.Fatal(err)
		}
		p, ok := s.permission(s.projectID(m.State.ID, m.State.Current.ID), a.RecordPermit)
		if !ok || p.Change.Generation < 1 || p.Change.StartedAt == nil {
			t.Fatal("lease")
		}
		return p
	}
	create := func(name string) (*machine, board) {
		st := historyFixture(name)
		st.Current.ID = name
		st.Projects[0].ID = name
		st.Plan.ID = name
		st.Tasks = append(st.Tasks, Task{ID: "two", Status: "backlog", Title: "Check"})
		b := canonicalBoard(board{Tasks: st.Tasks, Plan: st.Plan}, st.Current)
		m := &machine{State: st}
		if err := s.commitBoard(ctx, m, st, b); err != nil {
			t.Fatal(err)
		}
		b.Tasks[1].Status = "review"
		b.Tasks[1].Code = name
		return m, b
	}
	a, first := create("first-runner")
	b, second := create("second-runner")
	old, other := lease(a), lease(b)
	current := lease(a)
	if current.Change.Generation <= old.Change.Generation {
		t.Fatal("generation reused")
	}
	submit := func(m *machine, p recordPermit, b board) error {
		_, err := s.append(ctx, m.State.ID, b, p.Base, p.Change)
		return err
	}
	if !errors.Is(submit(a, old, first), recordConflict) {
		t.Fatal("superseded generation wrote before replacement")
	}
	if err := submit(b, other, second); err != nil {
		t.Fatal(err)
	}
	if err := submit(a, current, first); err != nil {
		t.Fatal(err)
	}
	if err := submit(a, current, first); err != nil {
		t.Fatal("duplicate completion", err)
	}
	first.Tasks[1].Code = "late"
	if !errors.Is(submit(a, old, first), recordConflict) {
		t.Fatal("late overwrite")
	}
	for _, m := range []*machine{a, b} {
		head := m.heads[m.State.Current.ID]
		head.Revision = 2
		snap, err := s.snapshotFrom(ctx, s.db, head)
		if err != nil || snap.Board.Tasks[1].Code != m.State.ID {
			t.Fatal("cross-runner write", err)
		}
		page, err := s.page(ctx, head, 0)
		if err != nil || len(page.Entries) != 2 || page.Entries[0].Change.FinishedAt == nil || page.Entries[0].Change.FinishedAt.After(time.Now().Add(time.Minute)) {
			t.Fatal("missing durable interval", err)
		}
	}
	a.heads[a.State.Current.ID] = recordHead{ID: a.heads[a.State.Current.ID].ID, Revision: 2}
	expired := lease(a)
	if _, err := s.db.ExecContext(ctx, "UPDATE cude_slots SET expires_at=clock_timestamp() WHERE machine=$1", a.State.ID); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(submit(a, expired, first), recordConflict) {
		t.Fatal("expired lease")
	}
}
