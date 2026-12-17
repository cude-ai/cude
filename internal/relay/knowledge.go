package relay

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Versions are append-only. Only the latest assignment of each note is
// available to a new run. Historical pins stay resolvable by ID and revision.
type Note struct {
	ID, Kind, Title, Body string
	Revision              uint64
	TaskIDs               []string
}
type InputRef struct {
	ID       string
	Revision uint64
	Checksum string
}

var invalidKnowledge = errors.New("Check the knowledge type, content, revision and selected tasks.")

func (n Note) valid(tasks []Task) bool {
	if !slices.Contains([]string{"Decision", "Specification", "Contract", "Reference"}, n.Kind) || !validText(strings.TrimSpace(n.Title), 100) || !validText(strings.TrimSpace(n.Body), 3000) || len(n.TaskIDs) > len(tasks) {
		return false
	}
	for i, id := range n.TaskIDs {
		if slices.Contains(n.TaskIDs[:i], id) || !slices.ContainsFunc(tasks, func(t Task) bool { return t.ID == id }) {
			return false
		}
	}
	return true
}
func (p *Plan) contextFor(id string) ([]Note, []InputRef) {
	var notes []Note
	var refs []InputRef
	if p == nil {
		return notes, refs
	}
	latest := map[string]uint64{}
	for _, n := range p.Knowledge {
		latest[n.ID] = n.Revision
	}
	for _, n := range p.Knowledge {
		if n.Revision != latest[n.ID] || !slices.Contains(n.TaskIDs, id) {
			continue
		}
		refs = append(refs, InputRef{n.ID, n.Revision, digest(encoded(n))})
		n.TaskIDs = nil
		notes = append(notes, n)
	}
	return notes, refs
}
func sameInputs(a, b []InputRef) bool { return slices.Equal(a, b) }
func (b board) validKnowledge() bool {
	if len(b.Plan.Knowledge) > 80 {
		return false
	}
	versions := map[string]uint64{}
	for _, n := range b.Plan.Knowledge {
		if !flowKey.MatchString(n.ID) || n.Revision != versions[n.ID]+1 || !n.valid(b.Tasks) {
			return false
		}
		versions[n.ID]++
	}
	for _, t := range b.Tasks {
		_, refs := b.Plan.contextFor(t.ID)
		if len(refs) > 4 {
			return false
		}
		if len(t.Inputs) > 0 || t.Status == "accepted" || t.Status == "review" || t.Status == "waiting" {
			if !sameInputs(refs, t.Inputs) {
				return false
			}
		}
	}
	return true
}

func (s State) proposeKnowledge(n Note) ([]string, error) {
	if !n.valid(s.Tasks) || len(s.Plan.Knowledge) >= 80 {
		return nil, invalidKnowledge
	}
	var previous Note
	for _, prior := range s.Plan.Knowledge {
		if prior.ID == n.ID {
			previous = prior
		}
	}
	if n.ID != previous.ID || n.Revision != previous.Revision {
		return nil, versionConflict
	}
	if previous.ID != "" && n.Kind == previous.Kind && n.Title == previous.Title && n.Body == previous.Body && slices.Equal(n.TaskIDs, previous.TaskIDs) {
		return nil, errors.New("Change a field or task assignment before saving a revision.")
	}
	affected := slices.Clone(n.TaskIDs)
	for _, id := range previous.TaskIDs {
		if !slices.Contains(affected, id) {
			affected = append(affected, id)
		}
	}
	for i := 0; i < len(affected); i++ {
		id := affected[i]
		for _, f := range s.Plan.Features {
			if f.Confirmed && slices.Contains(f.TaskIDs, id) {
				return nil, errors.New("A completed feature uses this revision. Create a separate reference for future work.")
			}
		}
		for _, t := range s.Tasks {
			if slices.Contains(t.DependsOn, id) && !slices.Contains(affected, t.ID) {
				affected = append(affected, t.ID)
			}
		}
		_, refs := s.Plan.contextFor(id)
		if len(refs) >= 4 && slices.Contains(n.TaskIDs, id) && !slices.Contains(previous.TaskIDs, id) {
			return nil, errors.New("A task can use up to four project references.")
		}
	}
	return affected, nil
}
func (r *runner) reviseKnowledge(n Note) error {
	s := &r.state
	affected, err := s.proposeKnowledge(n)
	if err != nil {
		return err
	}
	if n.ID == "" {
		n.ID = token(8)
	}
	n.Revision++
	s.Plan.Knowledge = append(s.Plan.Knowledge, n)
	for i, t := range s.Tasks {
		if !slices.Contains(affected, t.ID) {
			continue
		}
		if t.Status == "backlog" && len(t.Inputs) == 0 && t.Code == "" {
			continue
		}
		s.Tasks[i] = Task{ID: t.ID, Title: t.Title, Criteria: t.Criteria, Priority: t.Priority, Output: t.Output, DependsOn: t.DependsOn, Status: "backlog", Conversation: t.Conversation, EarlierTurns: t.EarlierTurns, Decision: "Project context changed. Run this task again."}
	}
	for i := range s.Plan.Features {
		f := &s.Plan.Features[i]
		if slices.ContainsFunc(f.TaskIDs, func(id string) bool { return slices.Contains(affected, id) }) {
			f.Decision = nil
			f.Review = nil
			for _, results := range f.Comparisons {
				for _, id := range affected {
					delete(results, id)
				}
			}
		}
	}
	r.message(fmt.Sprintf("Project reference saved · %s v%d", n.Title, n.Revision))
	return nil
}

// A compatible Runner must preserve every revision it received. Reject a
// downgrade that silently drops fields, even with a current board permit.
func (b board) permitsKnowledge(next board, op string) bool {
	if b.Plan == nil || next.Plan == nil {
		return false
	}
	old, updated := b.Plan.Knowledge, next.Plan.Knowledge
	expected := len(old)
	if op == "knowledge" {
		expected++
	}
	if len(updated) != expected {
		return false
	}
	for i, n := range old {
		if encoded(n) != encoded(updated[i]) {
			return false
		}
	}
	if op != "knowledge" {
		return true
	}
	n := updated[len(old)]
	if n.Revision == 0 {
		return false
	}
	n.Revision--
	if n.Revision == 0 {
		n.ID = ""
	}
	_, err := (State{Tasks: b.Tasks, Plan: b.Plan}).proposeKnowledge(n)
	return err == nil
}
