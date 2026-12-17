package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Return summaries or one selected revision. Omit local source, conversations,
// model input, credentials and absolute paths from the history response.
type recordTask struct{ ID, Title, Status, Output, Decision, ApprovedRevision string }
type recordFeature struct {
	ID, Title string
	Revision  uint64
	Confirmed bool
}
type recordDetail struct {
	Revision   int64
	Project    Project
	Evaluation *Evaluation
	Tasks      []recordTask
	Features   []recordFeature
}

func (h *hub) history(w http.ResponseWriter, r *http.Request, d *json.Decoder) {
	var q struct {
		Machine, Project, ID string
		Before, Revision     int64
	}
	if d.Decode(&q) != nil || q.Revision < 0 || q.Before < 0 || q.Before > 0 && q.Revision > 0 || q.ID == "" {
		w.WriteHeader(400)
		return
	}
	h.mu.Lock()
	var head recordHead
	if m := h.machines[q.Machine]; m != nil {
		head = m.heads[q.Project]
	}
	h.mu.Unlock()
	if h.records == nil || q.ID != head.ID || q.Revision > head.Revision || q.Before > head.Revision {
		w.WriteHeader(404)
		return
	}
	if r.URL.Path == "/api/metrics" {
		if q.Before != 0 || q.Revision != 0 {
			w.WriteHeader(400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		data, err := h.records.metrics(ctx, head)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(data)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if q.Revision == 0 {
		data, err := h.records.page(ctx, head, q.Before)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(data)
		return
	}
	head.Revision = q.Revision
	snap, err := h.records.snapshotFrom(ctx, h.records.db, head)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	data := recordDetail{Revision: q.Revision, Project: snap.Board.Project, Evaluation: snap.Evaluation, Tasks: []recordTask{}, Features: []recordFeature{}}
	for _, t := range snap.Board.Tasks {
		data.Tasks = append(data.Tasks, recordTask{t.ID, t.Title, t.Status, t.Output, t.Decision, t.ApprovedRevision})
	}
	for _, f := range snap.Board.Plan.Features {
		data.Features = append(data.Features, recordFeature{f.ID, f.Title, f.Revision, f.Confirmed})
	}
	json.NewEncoder(w).Encode(data)
}
