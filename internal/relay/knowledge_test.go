package relay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestVersionedProjectKnowledge(t *testing.T) {
	r := statusFixture(t)
	s := &r.state
	s.Tasks[1].DependsOn = []string{"one"}
	s.Tasks = append(s.Tasks, approvedTask("other"))
	other := encoded(s.Tasks[2])
	note := Note{Title: "Pagination", Kind: "Contract", Body: "20 results", TaskIDs: []string{"one"}}
	save := func(n Note) Action { return Action{Op: "knowledge", Note: &n} }
	for _, ids := range [][]string{{"missing"}, {"one", "one"}} {
		bad := note
		bad.TaskIDs = ids
		if command(r, save(bad)) == nil {
			t.Fatal("invalid task assignment")
		}
	}
	must(t, r, save(note))
	p := s.Plan
	if s.Tasks[0].Status != "backlog" || s.Tasks[1].Status != "backlog" || len(s.Tasks[0].Conversation) != 1 || encoded(s.Tasks[2]) != other {
		t.Fatal("incorrect invalidation")
	}
	notes, refs := p.contextFor("one")
	if len(notes) != 1 || notes[0].TaskIDs != nil || len(refs) != 1 || refs[0].Revision != 1 {
		t.Fatal("missing context")
	}
	if x, _ := p.contextFor("two"); len(x) != 0 {
		t.Fatal("transitive reference disclosed")
	}
	s.Tasks[0].Inputs = refs
	s.Tasks[0].Status = "accepted"
	s.Tasks[0].Code = "old"
	s.Tasks[1].Status = "review"
	s.Tasks[1].Code = "draft"
	changed := p.Knowledge[0]
	changed.Body = "50 results"
	p.Features = []Feature{{Confirmed: true, FeatureDraft: FeatureDraft{TaskIDs: []string{"two"}}}}
	if command(r, save(changed)) == nil {
		t.Fatal("confirmed result replaced")
	}
	p.Features = nil
	must(t, r, save(changed))
	if command(r, save(changed)) == nil {
		t.Fatal("stale revision")
	}
	_, current := p.contextFor("one")
	if sameInputs(refs, current) || current[0].Revision != 2 || p.Knowledge[0].Body != "20 results" || s.Tasks[0].Code != "" || s.Tasks[1].Code != "" || encoded(s.Tasks[2]) != other {
		t.Fatal("incorrect revision")
	}
	data, err := os.ReadFile(filepath.Join(s.Path, "board.json"))
	var b board
	if err != nil || json.Unmarshal(data, &b) != nil || !b.validKnowledge() {
		t.Fatal("restart lost context")
	}
	b.Tasks[0].Status = "review"
	b.Tasks[0].Inputs = refs
	if b.validKnowledge() {
		t.Fatal("replayed superseded inputs")
	}
	b.Tasks[0].Inputs = current
	if !b.validKnowledge() {
		t.Fatal("correct inputs rejected")
	}
	b.Plan.Knowledge[1].Body = "modified"
	if b.validKnowledge() {
		t.Fatal("unbound content")
	}
}

func TestHubRejectsDroppedOrRewrittenKnowledge(t *testing.T) {
	n := Note{ID: "pages", Kind: "Contract", Title: "Pagination", Body: "Twenty", Revision: 1}
	before := board{Plan: &Plan{Knowledge: []Note{n}}}
	if !before.permitsKnowledge(before, "task") || before.permitsKnowledge(board{Plan: &Plan{}}, "task") {
		t.Fatal("downgrade guard")
	}
	after := board{Plan: &Plan{Knowledge: []Note{n, n}}}
	after.Plan.Knowledge[1].Revision = 2
	after.Plan.Knowledge[1].Body = "Thirty"
	if !before.permitsKnowledge(after, "knowledge") || before.permitsKnowledge(after, "task") {
		t.Fatal("revision authorization")
	}
	after.Plan.Knowledge[0].Body = "Rewritten"
	if before.permitsKnowledge(after, "knowledge") {
		t.Fatal("history rewritten")
	}
}
